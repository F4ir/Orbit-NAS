#!/bin/bash
# First start: install Orbit with the program that came on the USB stick.
LOG=/var/log/orbit-install.log
for i in $(seq 1 60); do getent hosts deb.debian.org >/dev/null && break; sleep 5; done
# use the newest Orbit from GitHub when it can be checked, else the one on the stick
BIN=/opt/orbit-setup/nasos
INSTALL=/opt/orbit-setup/install.sh
GET="curl -fsSL --connect-timeout 20 --max-time 600 --retry 3 --retry-delay 5 --retry-all-errors"
# IPv6 is often there seconds before IPv4, and GitHub only has IPv4: keep trying for 2 minutes
END=$((SECONDS + 120))
while :; do
  J=$(curl -fsSL --connect-timeout 10 --max-time 30 https://github.com/F4ir/Orbit-NAS/releases/latest/download/latest.json 2>/dev/null)
  [ -n "$J" ] && break
  [ $SECONDS -ge $END ] && break
  sleep 3
done
U=$(echo "$J" | sed -n 's/.*"url": *"\([^"]*\)".*/\1/p')
S=$(echo "$J" | sed -n 's/.*"sha256": *"\([0-9a-f]*\)".*/\1/p')
if [ -n "$U" ] && [ -n "$S" ] && $GET -o /root/nasos.new "$U" && echo "$S  /root/nasos.new" | sha256sum -c --quiet \
   && chmod +x /root/nasos.new && /root/nasos.new version >/dev/null 2>&1; then
  BIN=/root/nasos.new
  # a newer Orbit may need other packages: take its own install script too
  D=${U%/*}
  I=$($GET "$D/SHA256SUMS" 2>/dev/null | sed -n 's/^\([0-9a-f]\{64\}\)  install\.sh$/\1/p')
  if [ -n "$I" ] && $GET -o /root/install.new "$D/install.sh" && echo "$I  /root/install.new" | sha256sum -c --quiet; then
    INSTALL=/root/install.new
  fi
fi
echo "installing $($BIN version 2>/dev/null)" > "$LOG"
rm -f /var/lib/orbit-install-failed
# finish what a power cut may have stopped halfway
DEBIAN_FRONTEND=noninteractive dpkg --configure -a >> "$LOG" 2>&1
if bash "$INSTALL" "$BIN" >> "$LOG" 2>&1; then
  touch /var/lib/orbit-installed
  systemctl disable orbit-firstboot.service
  cat > /etc/issue <<'I'

  Orbit NAS is ready. Open  http://\4  in your browser.
  The Orbit screen with more options is on the first screen (Alt+F1).

I
else
  touch /var/lib/orbit-install-failed
fi
