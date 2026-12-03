#!/bin/bash
# First start: install Orbit with the program that came on the USB stick.
LOG=/var/log/orbit-install.log
for i in $(seq 1 60); do getent hosts deb.debian.org >/dev/null && break; sleep 5; done
# use the newest Orbit from GitHub when it can be checked, else the one on the stick
BIN=/opt/orbit-setup/nasos
J=$(curl -fsSL https://github.com/F4ir/Orbit-NAS/releases/latest/download/latest.json 2>/dev/null)
U=$(echo "$J" | sed -n 's/.*"url": *"\([^"]*\)".*/\1/p')
S=$(echo "$J" | sed -n 's/.*"sha256": *"\([0-9a-f]*\)".*/\1/p')
if [ -n "$U" ] && [ -n "$S" ] && curl -fsSL -o /root/nasos.new "$U" && echo "$S  /root/nasos.new" | sha256sum -c --quiet \
   && chmod +x /root/nasos.new && /root/nasos.new version >/dev/null 2>&1; then
  BIN=/root/nasos.new
fi
echo "installing $($BIN version 2>/dev/null)" > "$LOG"
rm -f /var/lib/orbit-install-failed
# finish what a power cut may have stopped halfway
DEBIAN_FRONTEND=noninteractive dpkg --configure -a >> "$LOG" 2>&1
if bash /opt/orbit-setup/install.sh "$BIN" >> "$LOG" 2>&1; then
  touch /var/lib/orbit-installed
  systemctl disable orbit-firstboot.service
  cat > /etc/issue <<'I'

  Orbit NAS is ready. Open  http://\4  in your browser.
  The Orbit screen with more options is on the first screen (Alt+F1).

I
else
  touch /var/lib/orbit-install-failed
fi
