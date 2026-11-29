#!/bin/bash
# Put the test VM back to a fresh install (setup wizard, all test disks empty).
SSH=${1:-nas-test}
ssh $SSH 'sudo bash -s' <<'R'
cd /
systemctl stop nasos
for d in /mnt/*/apps/*/compose.yml; do [ -f "$d" ] && docker compose -f "$d" -p "$(basename $(dirname $d))" down >/dev/null 2>&1; done
docker rm -f $(docker ps -aq) >/dev/null 2>&1
for p in $(zpool list -H -o name 2>/dev/null); do zpool destroy -f $p; done
for m in $(findmnt -rn -o TARGET | grep '^/mnt/'); do umount -l $m; done
sed -i '/# nasos$/d' /etc/fstab
G=$(getent group nasusers | cut -d: -f3)
for u in $(awk -F: -v g="$G" '$4==g{print $1}' /etc/passwd); do smbpasswd -x $u >/dev/null 2>&1; userdel $u; done
for d in $(lsblk -dn -o NAME,TYPE | awk '$2=="disk"{print $1}'); do
  findmnt -rn -S /dev/${d}1 >/dev/null || lsblk -n -o MOUNTPOINT /dev/$d | grep -q . || wipefs -aq /dev/$d* 2>/dev/null
done
find /mnt -mindepth 1 -maxdepth 1 -type d -empty -delete
for f in /etc/netplan/*.bak-nasos; do [ -f "$f" ] && mv "$f" "${f%.bak-nasos}"; done
rm -f /etc/systemd/network/10-nasos-* /etc/cloud/cloud.cfg.d/99-nasos-network.cfg
mv /var/lib/nasos /var/lib/nasos.old-$(date +%s)
hostnamectl set-hostname nas-test; timedatectl set-timezone UTC
systemctl start nasos
ls /mnt; lsblk -o NAME,FSTYPE,MOUNTPOINT | head -12
R
