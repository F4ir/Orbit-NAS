#!/bin/bash
# Orbit in a Proxmox VM (full version: ZFS, disks, NFS). Run on the Proxmox host as root:
#   bash -c "$(curl -fsSL https://github.com/F4ir/Orbit-NAS/releases/latest/download/proxmox-vm.sh)"
# Every question has a default: just press Enter.
# For scripts: set the answers as variables and YES=1.
set -euo pipefail

BASE="${ORBIT_BASE:-https://github.com/F4ir/Orbit-NAS/releases/latest/download}"
IMG_URL="https://cloud.debian.org/images/cloud/trixie/latest/debian-13-generic-amd64.qcow2"
C='\033[1;35m'; G='\033[1;32m'; R='\033[1;31m'; D='\033[2m'; N='\033[0m'
say()  { echo -e "${C}==>${N} $*"; }
die()  { echo -e "${R}Error:${N} $*" >&2; exit 1; }
ask()  {
  local var=$1 q=$2 def=$3
  if [ -n "${!var:-}" ]; then return; fi
  if [ "${YES:-}" = 1 ]; then printf -v "$var" '%s' "$def"; return; fi
  read -r -p "$(echo -e "$q ${D}[$def]${N}: ")" ans </dev/tty || true
  printf -v "$var" '%s' "${ans:-$def}"
}

[ "$(id -u)" = 0 ] || die "run this as root on the Proxmox host"
command -v qm >/dev/null || die "this is not a Proxmox host (qm not found)"

echo -e "\n${C}Orbit NAS${N} in a Proxmox VM\n"
echo "A VM gets the full Orbit: ZFS pools, disk health, NFS and network settings."
echo

ask VMID "VM number" "$(pvesh get /cluster/nextid)"
qm status "$VMID" >/dev/null 2>&1 && die "VM $VMID already exists"
ask NAME "Name" "orbit"
ask CORES "CPU cores" "2"
ask RAM "Memory in MB (ZFS likes 4096 or more)" "4096"
mapfile -t IMGST < <(pvesm status -content images 2>/dev/null | awk 'NR>1 && $3=="active"{print $1}')
[ ${#IMGST[@]} -gt 0 ] || die "no storage for VM disks found"
DEFST=${IMGST[0]}; for s in "${IMGST[@]}"; do [ "$s" = local-lvm ] || [ "$s" = local-zfs ] && DEFST=$s; done
echo -e "${D}Storages: ${IMGST[*]}${N}"
ask STORAGE "Storage for the system disk (16 GB)" "$DEFST"

echo
echo "Disks for your files:"
echo "  Give Orbit real disks (best), or virtual disks on a Proxmox storage, or nothing for now."
ask PASS "Real disks to give to the VM (ids from /dev/disk/by-id, space separated, or empty)" ""
ask VDISKS "Number of virtual disks for files" "0"
if [ "$VDISKS" -gt 0 ]; then
  ask VSTORAGE "Storage for the virtual disks" "$STORAGE"
  ask VSIZE "Size of each virtual disk in GB" "100"
fi
for d in $PASS; do
  [ -e "/dev/disk/by-id/$d" ] || [ -e "$d" ] || die "disk $d not found"
  real=$(readlink -f "/dev/disk/by-id/$d" 2>/dev/null || readlink -f "$d")
  findmnt -rn -S "$real" >/dev/null && die "$d is mounted on this host, it cannot be given to the VM"
  lsblk -n -o MOUNTPOINT "$real" | grep -q . && die "$d (or a part of it) is in use on this host"
done

BRIDGES=$(ip -br link show type bridge | awk '{print $1}' | tr '\n' ' ')
echo -e "${D}Bridges: $BRIDGES${N}"
ask BRIDGE "Network bridge" "vmbr0"
ask IP "IP address (dhcp, or for example 192.168.1.50/24)" "dhcp"
GW=""
[ "$IP" != dhcp ] && ask GW "Gateway (your router)" "$(ip route | awk '/default/{print $3; exit}')"
echo
# Linux login (SSH): user orbit. The first setup on the web page gives it the admin password.
# With CONPASS (and CONUSER) you choose your own, then it is not kept the same.
CONUSER="${CONUSER:-orbit}"
DEFPASS=""
if [ -z "${CONPASS:-}" ]; then CONUSER=orbit; CONPASS=orbit; DEFPASS=1; fi
ask ONBOOT "Start with Proxmox (yes/no)" "yes"

echo
say "Summary"
echo "  VM $VMID '$NAME', $CORES cores, ${RAM} MB, 16 GB system disk on $STORAGE"
[ -n "$PASS" ] && echo "  Real disks: $PASS"
[ "$VDISKS" -gt 0 ] && echo "  $VDISKS virtual disks of ${VSIZE} GB on $VSTORAGE"
echo "  Network: $BRIDGE, $IP"
if [ "${YES:-}" != 1 ]; then
  read -r -p "Create it? (y/n) " ok </dev/tty
  [[ "$ok" =~ ^[yYjJ] ]] || die "cancelled"
fi

# ---- cloud-init snippet (the first boot installs Orbit) ----
SNIPST=$(pvesm status -content snippets 2>/dev/null | awk 'NR>1 && $3=="active"{print $1; exit}')
if [ -z "$SNIPST" ]; then
  say "Turning on 'snippets' for the storage 'local' (needed for the first start)"
  CUR=$(pvesh get /storage/local --output-format json | python3 -c "import json,sys; print(json.load(sys.stdin)['content'])")
  pvesm set local --content "$CUR,snippets"
  SNIPST=local
fi
SNIPDIR=$(pvesh get /storage/$SNIPST --output-format json | python3 -c "import json,sys; print(json.load(sys.stdin).get('path','/var/lib/vz'))")/snippets
mkdir -p "$SNIPDIR"
HASH=$(openssl passwd -6 "$CONPASS")
cat > "$SNIPDIR/orbit-$VMID.yaml" <<EOF
#cloud-config
hostname: $NAME
users:
  - name: $CONUSER
    groups: [sudo]
    shell: /bin/bash
    lock_passwd: false
    passwd: "$HASH"
ssh_pwauth: true
package_update: true
packages: [qemu-guest-agent, curl, ca-certificates]
runcmd:
$( [ -n "$DEFPASS" ] && echo "  - /usr/local/sbin/orbit-remember-default" )
  - systemctl enable --now qemu-guest-agent
  - curl -fsSL "$BASE/install.sh" -o /root/install.sh
  - ORBIT_BASE="$BASE" bash /root/install.sh > /var/log/orbit-install.log 2>&1
  - nasos screen on
EOF
[ -n "$DEFPASS" ] && cat >> "$SNIPDIR/orbit-$VMID.yaml" <<'EOF'
bootcmd:
  - [ sh, -c, "mkdir -p /var/lib; touch /var/lib/orbit-linux-sync" ]
write_files:
  - path: /usr/local/sbin/orbit-remember-default
    permissions: '0755'
    content: |
      #!/bin/sh
      umask 077
      getent shadow orbit | cut -d: -f2 > /var/lib/orbit-default-password
EOF

# ---- VM ----
say "Downloading Debian 13"
TMP=$(mktemp -d)
curl -fsSL "$IMG_URL" -o "$TMP/debian.qcow2" || die "download failed"
say "Creating VM $VMID"
qm create "$VMID" --name "$NAME" --cores "$CORES" --cpu host --memory "$RAM" --machine q35 \
  --scsihw virtio-scsi-single --net0 "virtio,bridge=$BRIDGE" --ostype l26 --agent 1 --serial0 socket --vga std \
  --tags orbit --description "Orbit NAS" >/dev/null
qm importdisk "$VMID" "$TMP/debian.qcow2" "$STORAGE" >/dev/null
rm -rf "$TMP"
DISK=$(qm config "$VMID" | awk -F': ' '/^unused0/{print $2}')
qm set "$VMID" --scsi0 "$DISK,iothread=1,discard=on" --boot order=scsi0 --ide2 "$STORAGE:cloudinit" >/dev/null
qm resize "$VMID" scsi0 16G >/dev/null
IPC="ip=$IP"; [ -n "$GW" ] && IPC="$IPC,gw=$GW"
qm set "$VMID" --ipconfig0 "$IPC" --cicustom "user=$SNIPST:snippets/orbit-$VMID.yaml" >/dev/null
n=1
for d in $PASS; do
  p=/dev/disk/by-id/$d; [ -e "$p" ] || p=$d
  qm set "$VMID" --scsi$n "$p,iothread=1" >/dev/null; n=$((n+1))
done
for i in $(seq 1 "$VDISKS"); do
  qm set "$VMID" --scsi$n "$VSTORAGE:$VSIZE,iothread=1" >/dev/null; n=$((n+1))
done
[ "$ONBOOT" = yes ] && qm set "$VMID" --onboot 1 >/dev/null
qm start "$VMID"

say "Starting and installing Orbit (10 to 30 minutes, ZFS is built for this VM)"
ADDR=""
for i in $(seq 1 240); do
  ADDR=$(qm guest cmd "$VMID" network-get-interfaces 2>/dev/null | python3 -c "
import json,sys
try:
  for i in json.load(sys.stdin):
    if i['name']=='lo': continue
    for a in i.get('ip-addresses',[]):
      if a['ip-address-type']=='ipv4': print(a['ip-address']); raise SystemExit
except Exception: pass" || true)
  if [ -n "$ADDR" ] && curl -s -m 3 "http://$ADDR/api/hello" | grep -q version; then break; fi
  sleep 10
done
echo
if [ -n "$ADDR" ] && curl -s -m 3 "http://$ADDR/api/hello" | grep -q version; then
  echo -e "${G}Done!${N} Open ${C}http://$ADDR${N} to create your admin account."
else
  echo "The VM is still busy. Look at the console in Proxmox, or open the address of the VM in a few minutes."
fi
