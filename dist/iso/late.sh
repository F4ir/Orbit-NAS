#!/bin/bash
# Runs inside the new system at the end of the Debian installer.
# Orbit itself is installed on the first start (it needs the real kernel for ZFS).
cat > /etc/systemd/system/orbit-firstboot.service <<'U'
[Unit]
Description=Install Orbit NAS (first start)
After=network-online.target
Wants=network-online.target
ConditionPathExists=!/var/lib/orbit-installed

[Service]
Type=oneshot
ExecStart=/bin/bash /opt/orbit-setup/firstboot.sh
StandardOutput=journal
StandardError=journal
TimeoutStartSec=0

[Install]
WantedBy=multi-user.target
U
systemctl enable orbit-firstboot.service

# the Orbit screen on the NAS itself, instead of a login prompt on the first screen
install -m755 /opt/orbit-setup/orbit-console.sh /usr/local/sbin/orbit-console
cat > /etc/systemd/system/orbit-console.service <<'U'
[Unit]
Description=Orbit screen on the NAS itself
After=systemd-user-sessions.service plymouth-quit-wait.service
Conflicts=getty@tty1.service
Before=getty.target

[Service]
ExecStart=/usr/local/sbin/orbit-console
StandardInput=tty
StandardOutput=tty
TTYPath=/dev/tty1
TTYReset=yes
TTYVHangup=yes
TTYVTDisallocate=yes
Environment=TERM=linux
Restart=always
RestartSec=1

[Install]
WantedBy=multi-user.target
U
systemctl enable orbit-console.service
systemctl mask getty@tty1.service
# kernel messages would draw over the Orbit screen
echo "kernel.printk = 3 4 1 3" > /etc/sysctl.d/20-orbit-quiet.conf
cat > /etc/issue <<'I'

  Orbit NAS is being installed. This takes 10 to 30 minutes (ZFS is built for this PC).
  The screen shows the address when it is ready.

I
# one password: the first setup on the web page gives its password to Linux too.
# Until then orbit has the default one; its hash tells Orbit when it was changed.
touch /var/lib/orbit-linux-sync
(umask 077; getent shadow orbit | cut -d: -f2 > /var/lib/orbit-default-password)
