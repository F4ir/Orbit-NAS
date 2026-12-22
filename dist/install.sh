#!/bin/bash
# Turns a fresh Debian 13 (trixie) system into the NAS.
# Usage (as root):  bash install.sh               (downloads the latest version)
#                   bash install.sh ./nasos       (uses a binary you built)
set -euo pipefail

# GitHub repository with the releases (change when the project has its final name)
REPO="${REPO:-F4ir/Orbit-NAS}"
BIN="${1:-}"
[ "$(id -u)" = 0 ] || { echo "run as root (sudo)"; exit 1; }
[ "$(uname -m)" = x86_64 ] || { echo "only 64-bit PCs (x86_64) are supported for now"; exit 1; }
if [ -z "$BIN" ]; then
  command -v curl >/dev/null || { apt-get update -qq && apt-get install -y -qq curl ca-certificates >/dev/null; }
  BIN=$(mktemp)
  echo "== downloading the latest version"
  BASE="${ORBIT_BASE:-https://github.com/$REPO/releases/latest/download}"
  GET="curl -fsSL --connect-timeout 20 --max-time 600 --retry 3 --retry-delay 5 --retry-all-errors"
  SUM=$($GET "$BASE/latest.json" | sed -n 's/.*"sha256": *"\([0-9a-f]\{64\}\)".*/\1/p') || true
  [ -n "$SUM" ] || { echo "download failed: cannot read the version list"; exit 1; }
  $GET "$BASE/nasos" -o "$BIN" || { echo "download failed"; exit 1; }
  echo "$SUM  $BIN" | sha256sum -c --quiet || { echo "the download is damaged, please try again"; exit 1; }
  chmod +x "$BIN"
fi
[ -s "$BIN" ] || { echo "nasos binary not found: $BIN"; exit 1; }
. /etc/os-release
[ "${VERSION_CODENAME:-}" = trixie ] || echo "warning: made for Debian 13 (trixie), this is ${PRETTY_NAME:-unknown}"

export DEBIAN_FRONTEND=noninteractive

echo "== repositories (contrib for ZFS)"
if [ -f /etc/apt/sources.list.d/debian.sources ]; then
  sed -i 's/^Components: main.*/Components: main contrib non-free non-free-firmware/' /etc/apt/sources.list.d/debian.sources
elif [ -f /etc/apt/sources.list ]; then
  sed -i -E 's/^(deb\s.*\smain)(\s.*)?$/\1 contrib non-free non-free-firmware/' /etc/apt/sources.list
fi
apt-get update -qq

CT=$(systemd-detect-virt --container 2>/dev/null || true)
[ "$CT" = none ] && CT=""
COMMON="samba wsdd2 avahi-daemon docker.io docker-compose acl curl ca-certificates"

echo "== packages"
if [ -n "$CT" ]; then
  # container: the host owns the disks, ZFS and kernel NFS
  echo "running in a container ($CT): disks and ZFS are managed by the host"
  apt-get install -y -qq $COMMON >/dev/null
  systemctl enable --now docker avahi-daemon >/dev/null 2>&1 || true
else
  echo "zfs-dkms zfs-dkms/note-incompatible-licenses note true" | debconf-set-selections
  apt-get install -y -qq linux-headers-amd64 >/dev/null
  apt-get install -y -qq $COMMON zfs-dkms zfsutils-linux nfs-kernel-server smartmontools \
    xfsprogs btrfs-progs parted lm-sensors hdparm >/dev/null
  modprobe zfs
  systemctl enable --now zfs-zed smartmontools docker avahi-daemon >/dev/null 2>&1 || true
fi
groupadd --system nasusers 2>/dev/null || true

echo "== web interface"
install -m755 "$BIN" /usr/local/bin/nasos
sync # on the disk before anything restarts (power cut)
cat > /etc/systemd/system/nasos.service <<'EOF'
[Unit]
Description=NAS web interface
After=network-online.target zfs.target docker.service
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/nasos
Restart=always
RestartSec=2
# let running jobs (apt, docker compose) finish when the service restarts
KillMode=process

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable nasos
systemctl restart nasos # also when an older one is running

if [ -z "${ORBIT_QUIET:-}" ]; then
  IP=$(hostname -I | awk '{print $1}')
  echo
  echo "Done. Open http://$IP in your browser to finish the setup."
fi
