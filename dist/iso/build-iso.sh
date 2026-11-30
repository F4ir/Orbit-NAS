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
install -m755 "$HERE/../install.sh" "$HERE/late.sh" "$HERE/firstboot.sh" "$WORK/iso/orbit/"
cp "$HERE/preseed.cfg" "$WORK/iso/orbit/preseed.cfg"
cp "$HERE/splash.png" "$WORK/iso/isolinux/splash.png"
# Orbit look for the graphical installer: an extra cpio layer on top of Debian's
# initrd (the kernel reads them in order, so our files replace Debian's banner and colours)
OV="$WORK/overlay"
mkdir -p "$OV/usr/share/graphics" "$OV/etc/gtk-2.0"
(cd "$WORK" && zcat iso/install.amd/gtk/initrd.gz | cpio -id --quiet etc/gtk-2.0/gtkrc 2>/dev/null && cp etc/gtk-2.0/gtkrc "$OV/etc/gtk-2.0/gtkrc")
cat "$HERE/gtkrc-orbit" >> "$OV/etc/gtk-2.0/gtkrc"
cp "$HERE/banner.png" "$OV/usr/share/graphics/logo_debian.png"
cp "$HERE/banner.png" "$OV/usr/share/graphics/logo_debian_dark.png"
(cd "$OV" && find . -mindepth 1 | sed 's#^\./##' | cpio -o -H newc --quiet -R 0:0 | gzip -9) >> "$WORK/iso/install.amd/gtk/initrd.gz"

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
    linux    /install.amd/vmlinuz vga=788 {args} --- quiet
    initrd   /install.amd/gtk/initrd.gz
}}
menuentry 'Install Orbit NAS (text mode)' {{
    set background_color=black
    linux    /install.amd/vmlinuz vga=788 {args} --- quiet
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
	append vga=788 initrd=/install.amd/gtk/initrd.gz $ARGS --- quiet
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
