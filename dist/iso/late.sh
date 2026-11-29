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
StandardOutput=journal+console
StandardError=journal+console
TimeoutStartSec=0

[Install]
WantedBy=multi-user.target
U
systemctl enable orbit-firstboot.service
cat > /etc/issue <<'I'

  Orbit NAS is being installed. This takes 10 to 30 minutes (ZFS is built for this PC).
  The screen shows the address when it is ready.

I
