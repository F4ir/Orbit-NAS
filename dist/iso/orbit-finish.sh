#!/bin/sh
# End of the install: the Orbit screen says "installed" and restarts when you press the
# button (or after 30 seconds). Without the Orbit screen the installer restarts right away.
mkdir -p /tmp/orbit
touch /tmp/orbit/done
ui_alive() { [ -e /tmp/orbit/ui-ok ] && kill -0 "$(cat /tmp/orbit/ui-ok)" 2>/dev/null; }
i=0
while ui_alive && [ ! -e /tmp/orbit/reboot ] && [ $i -lt 120 ]; do
	sleep 1
	i=$((i + 1))
done
exit 0
