#!/bin/sh
# Runs at the start of partitioning in the Debian installer: one Orbit screen to pick the
# system disk. Choosing a disk and pressing Continue is the "yes, erase it" for that disk,
# so partman asks nothing more after it.
. /usr/share/debconf/confmodule
debconf-loadtemplate orbit /cdrom/orbit/orbit.templates

# the USB stick or DVD the installer runs from is not offered
SRCDISK=""
SRC=$(grep " /cdrom " /proc/mounts | cut -d' ' -f1 | head -n1)
if [ -n "$SRC" ]; then
	b=${SRC##*/}
	if [ -e "/sys/class/block/$b/partition" ]; then
		SRCDISK=$(readlink -f "/sys/class/block/$b/..")
		SRCDISK=${SRCDISK##*/}
	else
		SRCDISK=$b
	fi
fi

C=""; CC=""; LIST=""
for d in $(list-devices disk); do
	n=${d##*/}
	[ "$n" = "$SRCDISK" ] && continue
	case "$n" in sr*|loop*|ram*|zram*|fd*) continue ;; esac
	sz=$(cat "/sys/block/$n/size" 2>/dev/null)
	[ -n "$sz" ] && [ "$sz" -gt 0 ] 2>/dev/null || continue
	bytes=$(awk -v s="$sz" 'BEGIN { printf "%.0f", s * 512 }')
	gb=$(awk -v s="$sz" 'BEGIN { g = s * 512 / 1e9; if (g >= 1000) printf "%.1f TB", g / 1000; else printf "%d GB", g + 0.5 }')
	model=$(cat "/sys/block/$n/device/model" 2>/dev/null | tr -s ' ' | sed 's/^ //; s/ $//; s/,/ /g')
	kind=HDD
	[ "$(cat "/sys/block/$n/queue/rotational" 2>/dev/null)" = 0 ] && kind=SSD
	case "$n" in nvme*) kind=NVMe ;; vd*|xvd*) kind=Virtual ;; esac
	readlink -f "/sys/block/$n" | grep -q /usb && kind=USB
	if [ -z "$model" ]; then
		model="Disk"
		[ "$kind" = Virtual ] && model="Virtual disk"
	fi
	LIST="$LIST$d	$bytes	$model	$kind
"
	label="$gb    $model    ($n)"
	C="${C:+$C, }$label"
	CC="${CC:+$CC, }$d"
done

# the Orbit screen asks, when it runs; otherwise a plain installer screen does
DISK=""
ui_alive() { [ -e /tmp/orbit/ui-ok ] && kill -0 "$(cat /tmp/orbit/ui-ok)" 2>/dev/null; }
if ui_alive; then
	rm -f /tmp/orbit/choice
	printf '%s' "$LIST" > /tmp/orbit/disks.tmp && mv /tmp/orbit/disks.tmp /tmp/orbit/disks
	while ui_alive && [ ! -s /tmp/orbit/choice ]; do sleep 1; done
	[ -s /tmp/orbit/choice ] && DISK=$(head -n 1 /tmp/orbit/choice)
fi

if [ -z "$DISK" ]; then
	if [ -z "$CC" ]; then
		db_input critical orbit/nodisk || true
		db_go || true
		exit 0
	fi
	db_settitle orbit/title
	db_subst orbit/disk CHOICES "$C"
	db_subst orbit/disk CHOICES_C "$CC"
	db_set orbit/disk "${CC%%, *}"
	db_fset orbit/disk seen false
	db_input critical orbit/disk || true
	# Go Back: the normal Debian disk screens are shown instead
	db_go || exit 0
	db_get orbit/disk
	DISK=$RET
fi
[ -n "$DISK" ] || exit 0

set_seen() {
	db_set "$1" "$2"
	db_fset "$1" seen true
}
set_seen partman-auto/disk "$DISK"
set_seen partman/confirm true
set_seen partman/confirm_nooverwrite true
set_seen partman-lvm/confirm true
set_seen partman-lvm/confirm_nooverwrite true
set_seen partman-md/confirm true
set_seen partman-md/confirm_nooverwrite true
set_seen partman-partitioning/confirm_write_new_label true
exit 0
