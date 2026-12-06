#!/bin/bash
# Builds the Orbit installer ISO from the official Debian 13 netinst ISO.
# Usage: dist/iso/build-iso.sh <debian-netinst.iso> <nasos binary> [out.iso]
# TEST=1 makes a fully automatic ISO (disk /dev/sda, password "testpass1") for test VMs only.
set -euo pipefail
SRC=$1; BIN=$2
HERE=$(cd "$(dirname "$0")" && pwd)
VERSION=$("$BIN" version)
OUT=${3:-$PWD/orbit-$VERSION-amd64.iso}
WORK=$(mktemp -d)
trap 'chmod -R u+w "$WORK" 2>/dev/null; find "$WORK" -mindepth 1 -delete; rmdir "$WORK"' EXIT

echo "== unpacking Debian"
xorriso -osirrox on -indev "$SRC" -extract / "$WORK/iso" >/dev/null 2>&1
chmod -R u+w "$WORK/iso"

echo "== adding Orbit $VERSION"
mkdir -p "$WORK/iso/orbit"
install -m755 "$BIN" "$WORK/iso/orbit/nasos"
install -m755 "$HERE/../install.sh" "$HERE/late.sh" "$HERE/firstboot.sh" "$HERE/orbit-disk.sh" "$HERE/orbit-console.sh" "$WORK/iso/orbit/"
cp "$HERE/orbit.templates" "$WORK/iso/orbit/"
cp "$HERE/preseed.cfg" "$WORK/iso/orbit/preseed.cfg"
cp "$HERE/splash.png" "$WORK/iso/isolinux/splash.png"
# The Orbit installer screen: an extra cpio layer on top of Debian's initrd (the kernel
# reads them in order). orbit-ui draws on the screen from the first second, the Debian
# installer runs out of sight behind it and only asks questions through orbit-ui.
OV="$WORK/overlay"
mkdir -p "$OV/usr/bin" "$OV/usr/lib/debian-installer-startup.d" "$OV/usr/lib/debian-installer.d" "$OV/usr/lib/finish-install.d"
(cd "$HERE/ui" && CGO_ENABLED=0 GOFLAGS=-mod=mod go build -trimpath -ldflags "-s -w" -o "$OV/usr/bin/orbit-ui" .)
install -m755 "$HERE/S41orbit-ui" "$OV/usr/lib/debian-installer-startup.d/S41orbit-ui"
install -m644 "$HERE/S66orbit-colors" "$OV/usr/lib/debian-installer.d/S66orbit-colors"
# near the very end of the install (before the disks are unmounted): "Orbit is installed"
install -m755 "$HERE/orbit-finish.sh" "$OV/usr/lib/finish-install.d/93orbit-done"
(cd "$OV" && find . -mindepth 1 | sed 's#^\./##' | cpio -o -H newc --quiet -R 0:0 | gzip -9) >> "$WORK/iso/install.amd/initrd.gz"

PRI=high
if [ "${TEST:-}" = 1 ]; then
  PRI=critical
  cat >> "$WORK/iso/orbit/preseed.cfg" <<'EOF'
# TEST ONLY: answer everything
d-i partman-auto/disk string /dev/sda
d-i partman/confirm boolean true
d-i partman/confirm_nooverwrite boolean true
d-i passwd/user-password password testpass1
d-i passwd/user-password-again password testpass1
EOF
fi
ARGS="auto=true priority=$PRI preseed/file=/cdrom/orbit/preseed.cfg"

# UEFI: start the Orbit installer right away, no menu
G="$WORK/iso/boot/grub/grub.cfg"
python3 - "$G" "$ARGS" <<'PY'
import sys
p, args = sys.argv[1], sys.argv[2]
s = open(p).read()
entry = f"""set timeout_style=hidden
set timeout=0
set default=0
menuentry --hotkey=o 'Install Orbit NAS' {{
    set background_color=black
    linux    /install.amd/vmlinuz vga=791 fb=false {args} --- quiet
    initrd   /install.amd/initrd.gz
}}
"""
i = s.index("menuentry --hotkey=g 'Graphical install'")
s = s[:i] + entry + s[i:].replace("'Graphical install'", "'Debian graphical install (without Orbit)'", 1).replace("'Install' {", "'Debian install (without Orbit)' {", 1)
open(p, 'w').write(s)
PY

# GRUB theme: our splash carries the title
for th in $(find "$WORK/iso/boot/grub/theme" -type f ! -name "*.png"); do
  sed -i 's/^title-text: .*/title-text: ""/; s/text = "Debian GNU\/Linux UEFI Installer menu"/text = ""/' "$th"
done

# BIOS: start the Orbit installer right away, no menu
cat > "$WORK/iso/isolinux/isolinux.cfg" <<CFG
default orbit
prompt 0
timeout 0
label orbit
	kernel /install.amd/vmlinuz
	append vga=791 fb=false initrd=/install.amd/initrd.gz $ARGS --- quiet
CFG

# checksums the installer may verify
(cd "$WORK/iso" && find . -type f ! -name md5sum.txt ! -path './isolinux/*' -print0 | xargs -0 md5sum > md5sum.txt)

echo "== building $OUT"
xorriso -as mkisofs -r -V "ORBIT_NAS" -o "$OUT" \
  -isohybrid-mbr /usr/lib/ISOLINUX/isohdpfx.bin -partition_offset 16 \
  -c isolinux/boot.cat -b isolinux/isolinux.bin -no-emul-boot -boot-load-size 4 -boot-info-table \
  -eltorito-alt-boot -e boot/grub/efi.img -no-emul-boot -isohybrid-gpt-basdat \
  "$WORK/iso" 2>&1 | grep -v "^xorriso : UPDATE" | tail -2
ls -la "$OUT"
