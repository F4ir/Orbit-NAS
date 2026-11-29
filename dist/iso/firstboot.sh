#!/bin/bash
# First start: install Orbit with the program that came on the USB stick.
LOG=/var/log/orbit-install.log
for i in $(seq 1 60); do getent hosts deb.debian.org >/dev/null && break; sleep 5; done
if bash /opt/orbit-setup/install.sh /opt/orbit-setup/nasos > "$LOG" 2>&1; then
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
