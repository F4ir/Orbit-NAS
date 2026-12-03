#!/bin/bash
# Orbit in a Proxmox container (LXC). Run this on the Proxmox host as root:
#   bash -c "$(curl -fsSL https://github.com/F4ir/Orbit-NAS/releases/latest/download/proxmox-ct.sh)"
# Every question has a default: just press Enter.
# For scripts: set the answers as variables and YES=1, for example
#   CTID=120 STORAGE=local-lvm DATA=new DATA_STORAGE=local-lvm DATA_SIZE=100 YES=1 bash proxmox-ct.sh
set -euo pipefail

BASE="${ORBIT_BASE:-https://github.com/F4ir/Orbit-NAS/releases/latest/download}"
C='\033[1;35m'; G='\033[1;32m'; R='\033[1;31m'; D='\033[2m'; N='\033[0m'
say()  { echo -e "${C}==>${N} $*"; }
die()  { echo -e "${R}Error:${N} $*" >&2; exit 1; }
ask()  { # ask VAR "question" default
  local var=$1 q=$2 def=$3
  if [ -n "${!var:-}" ]; then return; fi
  if [ "${YES:-}" = 1 ]; then printf -v "$var" '%s' "$def"; return; fi
  read -r -p "$(echo -e "$q ${D}[$def]${N}: ")" ans </dev/tty || true
  printf -v "$var" '%s' "${ans:-$def}"
}

[ "$(id -u)" = 0 ] || die "run this as root on the Proxmox host"
command -v pct >/dev/null || die "this is not a Proxmox host (pct not found)"

echo -e "\n${C}Orbit NAS${N} in a Proxmox container\n"
echo "In a container Proxmox keeps the disks and ZFS. Orbit shares your storage"
echo "with Windows, macOS and Linux and runs apps (Docker)."
echo

# ---- questions ----
ask CTID "Container number" "$(pvesh get /cluster/nextid)"
pct status "$CTID" >/dev/null 2>&1 && die "container $CTID already exists"
ask HOSTN "Name" "orbit"
ask CORES "CPU cores" "2"
ask RAM "Memory in MB" "2048"

mapfile -t ROOTST < <(pvesm status -content rootdir 2>/dev/null | awk 'NR>1 && $3=="active"{print $1}')
[ ${#ROOTST[@]} -gt 0 ] || die "no storage for containers found"
DEFST=${ROOTST[0]}; for s in "${ROOTST[@]}"; do [ "$s" = local-lvm ] || [ "$s" = local-zfs ] && DEFST=$s; done
echo -e "${D}Storages: ${ROOTST[*]}${N}"
ask STORAGE "Storage for the system disk (8 GB)" "$DEFST"

echo
echo "Where should your files live?"
echo "  new   = a new disk for Orbit on a Proxmox storage"
echo "  path  = a folder or ZFS dataset that is already on this host, for example /tank/data"
echo "  later = no storage now, add it later"
ask DATA "Choice (new / path / later)" "new"
case "$DATA" in
  new)
    ask DATA_STORAGE "Storage for the files disk" "$STORAGE"
    ask DATA_SIZE "Size of the files disk in GB" "100" ;;
  path)
    ask DATA_PATH "Folder on the host" "/tank/data"
    [ -d "$DATA_PATH" ] || die "$DATA_PATH does not exist" ;;
  later) ;;
  *) die "choose new, path or later" ;;
esac

BRIDGES=$(ip -br link show type bridge | awk '{print $1}' | tr '\n' ' ')
echo -e "${D}Bridges: $BRIDGES${N}"
ask BRIDGE "Network bridge" "vmbr0"
ask IP "IP address (dhcp, or for example 192.168.1.50/24)" "dhcp"
GW=""
[ "$IP" != dhcp ] && ask GW "Gateway (your router)" "$(ip route | awk '/default/{print $3; exit}')"
ask ONBOOT "Start with Proxmox (yes/no)" "yes"

echo
say "Summary"
echo "  Container $CTID '$HOSTN', $CORES cores, ${RAM} MB, system disk on $STORAGE"
case "$DATA" in
  new) echo "  Files: new ${DATA_SIZE} GB disk on $DATA_STORAGE, at /mnt/data" ;;
  path) echo "  Files: $DATA_PATH from this host, at /mnt/data (owner set to the container)" ;;
  later) echo "  Files: add later" ;;
esac
echo "  Network: $BRIDGE, $IP"
if [ "${YES:-}" != 1 ]; then
  read -r -p "Create it? (y/n) " ok </dev/tty
  [[ "$ok" =~ ^[yYjJ] ]] || die "cancelled"
fi

# ---- template ----
say "Getting the Debian 13 template"
pveam update >/dev/null 2>&1 || true
TPL=$(pveam available --section system | awk '{print $2}' | grep -E '^debian-13-standard_.*_amd64' | sort -V | tail -1)
[ -n "$TPL" ] || die "Debian 13 template not found"
TPLST=$(pvesm status -content vztmpl | awk 'NR>1 && $3=="active"{print $1; exit}')
[ -n "$TPLST" ] || die "no storage for templates found"
pveam list "$TPLST" | grep -q "$TPL" || pveam download "$TPLST" "$TPL" >/dev/null

# ---- create ----
say "Creating container $CTID"
NET="name=eth0,bridge=$BRIDGE,ip=$IP"
[ -n "$GW" ] && NET="$NET,gw=$GW"
ARGS=(--hostname "$HOSTN" --unprivileged 1 --features nesting=1,keyctl=1 --cores "$CORES" --memory "$RAM" --swap 512
      --rootfs "$STORAGE:8" --net0 "$NET" --ostype debian --tags orbit --description "Orbit NAS")
[ "$ONBOOT" = yes ] && ARGS+=(--onboot 1)
case "$DATA" in
  new) ARGS+=(--mp0 "$DATA_STORAGE:$DATA_SIZE,mp=/mnt/data") ;;
  path) ARGS+=(--mp0 "$DATA_PATH,mp=/mnt/data")
        # root in an unprivileged container is uid 100000 on the host
        chown 100000:100000 "$DATA_PATH"; chmod 2777 "$DATA_PATH" ;;
esac
pct create "$CTID" "$TPLST:vztmpl/$TPL" "${ARGS[@]}" >/dev/null
pct start "$CTID"

say "Waiting for the network"
for i in $(seq 1 60); do
  pct exec "$CTID" -- bash -c 'getent hosts deb.debian.org >/dev/null 2>&1' && break
  sleep 2
done
pct exec "$CTID" -- bash -c 'getent hosts deb.debian.org >/dev/null' || die "the container has no internet"

say "Installing Orbit (this takes a few minutes)"
pct exec "$CTID" -- env LANG=C.UTF-8 LC_ALL=C.UTF-8 ORBIT_QUIET=1 bash -c "export DEBIAN_FRONTEND=noninteractive; apt-get update -qq && apt-get install -y -qq curl ca-certificates >/dev/null && curl -fsSL '$BASE/install.sh' -o /root/install.sh && ORBIT_BASE='$BASE' bash /root/install.sh"
# the console in Proxmox works without a login (the container has no password)
pct exec "$CTID" -- nasos screen on || true
# root gets the admin password at the first setup on the web page
pct exec "$CTID" -- touch /var/lib/orbit-linux-sync

ADDR=$(pct exec "$CTID" -- hostname -I | awk '{print $1}')
echo
echo -e "${G}Done!${N} Open ${C}http://$ADDR${N} to create your admin account."
