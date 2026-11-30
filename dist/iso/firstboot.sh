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
if bash /opt/orbit-setup/install.sh "$BIN" >> "$LOG" 2>&1; then
  touch /var/lib/orbit-installed
  systemctl disable orbit-firstboot.service
  cat > /etc/issue <<'I'

  Orbit NAS is ready.
  Open  http://\4  in your browser to set it up.

  Forgot your admin password? Log in here and run: sudo nasos reset-admin

I
else
  cat > /etc/issue <<'I'

  Orbit could not be installed. Is the network cable connected?
  Log in and look at /var/log/orbit-install.log, or restart to try again.

I
fi
systemctl restart getty@tty1 2>/dev/null || true
