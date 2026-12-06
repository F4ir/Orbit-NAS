#!/bin/bash
# The Orbit screen on the NAS itself (tty1), like the console menu of other NAS systems.
# No login: whoever stands at the machine can already do anything with it.
# While Orbit installs it shows the progress, after that the address and a small menu.

A=$'\e[95m'; B=$'\e[1m'; D=$'\e[2m'; G=$'\e[92m'; R=$'\e[91m'; Y=$'\e[93m'; N=$'\e[0m'
LOG=/var/log/orbit-install.log

ips() { ip -4 -o addr show scope global 2>/dev/null | awk '$2 !~ /^(docker|br-|veth|virbr|tailscale)/ { split($4, a, "/"); print a[1] }'; }

header() {
	printf '\e[2J\e[H\n%s%s' "$A" "$B"
	cat <<'L'
     ___       _     _ _
    / _ \ _ __| |__ (_) |_
   | | | | '__| '_ \| | __|
   | |_| | |  | |_) | | |_
    \___/|_|  |_.__/|_|\__|
L
	printf '%s   %sNAS  %s%s\n' "$N" "$D" "$(nasos version 2>/dev/null)" "$N"
	printf '\n   %s%s%s\n\n' "$D" "────────────────────────────────────────────────────" "$N"
}

confirm() {
	printf '\n   %s %s[y/N]%s ' "$1" "$D" "$N"
	local k; read -r -n 1 k; echo
	[ "$k" = y ] || [ "$k" = Y ]
}

pause() { printf '\n   %sPress a key to go back.%s' "$D" "$N"; read -r -n 1 -s; }

installing() {
	local spin='|/-\' i=0
	while [ ! -e /var/lib/orbit-installed ]; do
		header
		if [ -e /var/lib/orbit-install-failed ]; then
			printf '   %s%sOrbit could not be installed.%s\n\n' "$R" "$B" "$N"
			printf '   Is the network cable connected? Orbit needs internet to install.\n\n'
			printf '   %s1%s  Try again\n' "$A" "$N"
			printf '   %s2%s  Show the log\n' "$A" "$N"
			printf '   %s3%s  Open a shell\n' "$A" "$N"
			printf '   %s4%s  Restart\n\n   Choose: ' "$A" "$N"
			local k; read -r -n 1 -t 30 k; echo
			case "$k" in
				1) rm -f /var/lib/orbit-install-failed; systemctl restart --no-block orbit-firstboot.service ;;
				2) clear; tail -n 40 "$LOG"; pause ;;
				3) clear; echo "Type exit to go back."; bash -l ;;
				4) confirm "Restart now?" && systemctl reboot ;;
			esac
			continue
		fi
		printf '   %s%sOrbit is being installed%s  %s\n\n' "$B" "$A" "$N" "${spin:i++%4:1}"
		printf '   This takes 10 to 30 minutes. You can leave it alone.\n'
		printf '   The address to open appears here when it is ready.\n\n'
		local last; last=$(grep -v '^\s*$' "$LOG" 2>/dev/null | tail -n 1 | cut -c1-70)
		[ -n "$last" ] && printf '   %s%s%s\n' "$D" "$last" "$N"
		read -r -s -n 1 -t 2 _ 2>/dev/null
	done
}

menu() {
	while true; do
		header
		printf '   %s%sOrbit is ready.%s Open this address in your browser:\n\n' "$G" "$B" "$N"
		local any=""
		local port; port=$(cat /run/orbit-web 2>/dev/null); [ "${port:-80}" = 80 ] && port="" || port=":$port"
		for ip in $(ips); do printf '      %s%shttp://%s%s%s\n' "$B" "$A" "$ip" "$port" "$N"; any=1; done
		[ -n "$any" ] || printf '      %sNo network yet. Is the cable connected?%s\n' "$Y" "$N"
		printf '\n   %s1%s  Reset the admin password\n' "$A" "$N"
		printf '   %s2%s  Change the password  %s(web page, network drives and Linux)%s\n' "$A" "$N" "$D" "$N"
		printf '   %s3%s  Restart\n' "$A" "$N"
		printf '   %s4%s  Shut down\n' "$A" "$N"
		printf '   %s5%s  Open a shell  %s(advanced)%s\n\n' "$A" "$N" "$D" "$N"
		printf '   Choose: '
		local k=""; read -r -n 1 -t 10 k; echo
		case "$k" in
			1) if confirm "Remove the admin account? Your files, shares and apps stay. The next visit to the web page asks for a new admin account."; then nasos reset-admin; pause; fi ;;
			2) echo; read -r -s -p '   New password: ' p1; echo; read -r -s -p '   Again: ' p2; echo; echo
			   if [ "$p1" = "$p2" ]; then printf '%s\n' "$p1" | nasos set-password; else echo '   The two passwords are not the same.'; fi; pause ;;
			3) confirm "Restart now?" && systemctl reboot ;;
			4) confirm "Shut down now?" && systemctl poweroff ;;
			5) clear; echo "Type exit to go back to the Orbit screen."; bash -l ;;
		esac
	done
}

trap '' INT TSTP QUIT
# the graphical Orbit screen (same look as the installer); this text menu is the fallback
if [ -x /usr/local/sbin/orbit-ui ]; then
	/usr/local/sbin/orbit-ui -console
fi
setterm --blank 0 --powersave off 2>/dev/null
[ -e /var/lib/orbit-installed ] || installing
menu
