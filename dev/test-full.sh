#!/bin/bash
# End-to-end test of a FRESH NAS (setup not done yet) with free test disks.
# Usage: dev/test-full.sh <ip> <ssh-alias-with-sudo>
# Needs: curl, python3, smbclient on this machine.
IP=$1; SSH=$2
PASS=0; FAILS=()
CJ=$(mktemp); B="curl -s -b $CJ -c $CJ -H X-Nas:1 -H Content-Type:application/json http://$IP/api"
ok()   { PASS=$((PASS+1)); echo "  ok   $1"; }
bad()  { FAILS+=("$1"); echo "  FAIL $1 :: $2"; }
check(){ # name, command output, expected substring
  if [[ "$2" == *"$3"* ]]; then ok "$1"; else bad "$1" "${2:0:300}"; fi; }
J()    { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
job()  { # wait for the newest job and print its status
  for i in $(seq 1 120); do s=$($B/jobs | J "d[0]['status']"); [ "$s" != running ] && break; sleep 2; done
  $B/jobs | J "d[0]['status']+' '+(d[0]['log'][-1] if d[0]['log'] else '')"; }
R()    { ssh $SSH "sudo bash -c '$1'" 2>&1; }

echo "== auth"
check "setup needed"            "$($B/hello)" '"setup":true'
check "api locked before setup" "$($B/disks)" "setup required"
check "short password refused"  "$($B/setup -d '{"user":"admin","password":"short"}')" "8 characters"
check "setup"                   "$($B/setup -d '{"user":"admin","password":"testtest123","hostname":"nastest","lang":"en","timezone":"Europe/Amsterdam"}')" '"ok":true'
check "setup only once"         "$($B/setup -d '{"user":"x","password":"testtest123"}')" "already"
check "timezone set"            "$(R 'timedatectl show -p Timezone --value')" "Europe/Amsterdam"
check "hostname set"            "$(R hostname)" "nastest"
check "no header = refused"     "$(curl -s -b $CJ -H Content-Type:application/json http://$IP/api/system -d '{}')" "missing header"
$B/logout -d '{}' >/dev/null
check "logged out"              "$($B/disks)" "not logged in"
for i in 1 2 3; do $B/login -d '{"user":"admin","password":"wrongwrong"}' >/dev/null; done
check "lockout after 3"         "$($B/login -d '{"user":"admin","password":"testtest123"}')" "too many"
R 'systemctl restart nasos'; sleep 2
check "login"                   "$($B/login -d '{"user":"admin","password":"testtest123"}')" '"ok":true'
check "change pw wrong old"     "$($B/account/password -d '{"old":"nope","new":"newpass123"}')" "wrong"
check "change pw"               "$($B/account/password -d '{"old":"testtest123","new":"newpass123"}')" '"ok":true'
$B/logout -d '{}' >/dev/null
check "login new pw"            "$($B/login -d '{"user":"admin","password":"newpass123"}')" '"ok":true'
check "https works"             "$(curl -sk https://$IP/api/hello)" '"setup":false'
check "reset-admin cli"         "$(R 'nasos reset-admin')" "Admin account removed"
sleep 3
check "setup again after reset" "$($B/hello)" '"setup":true'
check "setup after reset"       "$($B/setup -d '{"user":"admin","password":"testtest123"}')" '"ok":true'

echo "== disks"
DISKS=$($B/disks | J "' '.join(x['id'] for x in d if x['usage']=='free')")
set -- $DISKS; D1=$1; D2=$2; D3=$3; D4=$4; D5=$5; D6=$6; D7=$7
check "7 free disks"            "$(echo $DISKS | wc -w)" "7"
check "system disk marked"      "$($B/disks | J "[x['usage'] for x in d]")" "system"
check "wipe system disk refused" "$($B/disks/wipe -d "{\"disk\":\"$($B/disks | J "[x['path'] for x in d if x['usage']=='system'][0]")\"}")" "in use"

echo "== pools"
check "mirror needs 2"          "$($B/pools -d "{\"name\":\"tank\",\"vdevs\":[{\"type\":\"mirror\",\"disks\":[\"$D1\"]}]}")" "at least 2"
check "bad pool name"           "$($B/pools -d "{\"name\":\"mirror\",\"vdevs\":[{\"type\":\"stripe\",\"disks\":[\"$D1\"]}]}")" "invalid"
$B/pools -d "{\"name\":\"tank\",\"vdevs\":[{\"type\":\"mirror\",\"disks\":[\"$D1\",\"$D2\"]},{\"type\":\"mirror\",\"disks\":[\"$D3\",\"$D4\"]}],\"compression\":\"zstd\"}" >/dev/null
check "create 2x mirror"        "$(job)" "done"
check "pool online"             "$($B/pools | J "d['pools'][0]['health']+' '+d['pools'][0]['layout']")" "ONLINE 2 x mirror"
check "compression zstd"        "$(R 'zfs get -H -o value compression tank')" "zstd"
check "disk in use refused"     "$($B/pools -d "{\"name\":\"x\",\"vdevs\":[{\"type\":\"stripe\",\"disks\":[\"$D1\"]}]}")" "in use"
check "add cache"               "$($B/pools/vdev -d "{\"pool\":\"tank\",\"kind\":\"cache\",\"vdev\":{\"disks\":[\"$D5\"]}}")" '"ok":true'
check "add spare"               "$($B/pools/vdev -d "{\"pool\":\"tank\",\"kind\":\"spare\",\"vdev\":{\"disks\":[\"$D6\"]}}")" '"ok":true'
check "cache+spare in tree"     "$($B/pools | J "[v['name'] for v in d['pools'][0]['tree']]")" "spares"
check "remove cache"            "$($B/pools/replace -d "{\"pool\":\"tank\",\"old\":\"$D5\",\"action\":\"remove\"}")" '"ok":true'
check "remove spare"            "$($B/pools/replace -d "{\"pool\":\"tank\",\"old\":\"$D6\",\"action\":\"remove\"}")" '"ok":true'
check "offline disk"            "$($B/pools/replace -d "{\"pool\":\"tank\",\"old\":\"$D2\",\"action\":\"offline\"}")" '"ok":true'
check "pool degraded"           "$($B/pools | J "d['pools'][0]['health']")" "DEGRADED"
check "overview alert"          "$($B/overview | J "d['alerts']")" "DEGRADED"
check "online disk"             "$($B/pools/replace -d "{\"pool\":\"tank\",\"old\":\"$D2\",\"action\":\"online\"}")" '"ok":true'
check "replace disk"            "$($B/pools/replace -d "{\"pool\":\"tank\",\"old\":\"$D2\",\"new\":\"$D5\",\"action\":\"replace\"}")" '"ok":true'
sleep 5
check "replaced disk gone"      "$(R 'zpool status -P tank')" "${D5##*/}"
check "scrub"                   "$($B/pools/action -d '{"pool":"tank","action":"scrub"}')" '"ok":true'
sleep 3
check "scrub reported"          "$($B/pools | J "d['pools'][0]['scan']")" "scrub"
check "clear"                   "$($B/pools/action -d '{"pool":"tank","action":"clear"}')" '"ok":true'
check "export needs confirm"    "$($B/pools/action -d '{"pool":"tank","action":"export"}')" "confirm"
check "export"                  "$($B/pools/action -d '{"pool":"tank","action":"export","confirm":"tank"}')" '"ok":true'
check "importable"              "$($B/pools/importable)" '"name":"tank"'
PID=$($B/pools/importable | J "d[0]['id']")
$B/pools/import -d "{\"id\":\"$PID\"}" >/dev/null
check "import"                  "$(job)" "done"
check "pool back"               "$($B/pools | J "d['pools'][0]['name']")" "tank"
# single disk pool -> attach mirror -> detach
$B/pools -d "{\"name\":\"single\",\"vdevs\":[{\"type\":\"stripe\",\"disks\":[\"$D2\"]}]}" >/dev/null
check "single disk pool"        "$(job)" "done"
check "layout single"           "$($B/pools | J "[p['layout'] for p in d['pools'] if p['name']=='single'][0]")" "single disk"
check "attach mirror"           "$($B/pools/replace -d "{\"pool\":\"single\",\"old\":\"$D2\",\"new\":\"$D6\",\"action\":\"attach\"}")" '"ok":true'
sleep 3
check "now mirror"              "$($B/pools | J "[p['layout'] for p in d['pools'] if p['name']=='single'][0]")" "mirror"
check "detach"                  "$($B/pools/replace -d "{\"pool\":\"single\",\"old\":\"$D6\",\"action\":\"detach\"}")" '"ok":true'
check "destroy needs name"      "$($B/pools/action -d '{"pool":"single","action":"destroy","confirm":"nope"}')" "confirm"
check "destroy"                 "$($B/pools/action -d '{"pool":"single","action":"destroy","confirm":"single"}')" '"ok":true'

echo "== single disk file systems"
for fs in ext4 xfs btrfs; do
  DEV=$($B/disks | J "[x['path'] for x in d if x['usage']=='free'][0]")
  $B/disks/format -d "{\"disk\":\"$DEV\",\"fs\":\"$fs\",\"label\":\"d$fs\"}" >/dev/null
  check "format $fs"            "$(job)" "done"
  check "$fs mounted"           "$(R "findmnt -n -o FSTYPE /mnt/d$fs")" "$fs"
  check "$fs in fstab"          "$(R 'cat /etc/fstab')" "/mnt/d$fs"
  check "unmount $fs"           "$($B/disks/unmount -d "{\"path\":\"/mnt/d$fs\"}")" '"ok":true'
  check "wipe after $fs"        "$($B/disks/wipe -d "{\"disk\":\"$DEV\"}")" '"ok":true'
done

echo "== datasets"
check "create dataset"          "$($B/datasets -d '{"name":"tank/files","preset":"smb","quota":2000000000}')" '"ok":true'
check "case insensitive"        "$(R 'zfs get -H -o value casesensitivity tank/files')" "insensitive"
check "quota"                   "$(R 'zfs get -Hp -o value quota tank/files')" "2000000000"
check "media preset 1M"         "$($B/datasets -d '{"name":"tank/media","preset":"media"}' && R 'zfs get -H -o value recordsize tank/media')" "1M"
check "edit quota off"          "$($B/datasets/edit -d '{"name":"tank/files","quota":0,"compression":"lz4"}' && R 'zfs get -H -o value quota,compression tank/files')" "lz4"
R 'mkdir -p /mnt/tank/busy && touch /mnt/tank/busy/x'
check "no dataset over files"   "$($B/datasets -d '{"name":"tank/busy"}')" "already has files"
check "bad dataset name"        "$($B/datasets -d '{"name":"tank/a b"}')" "invalid"
check "delete needs name"       "$($B/datasets/delete -d '{"name":"tank/media","confirm":"x"}')" "confirm"
check "delete dataset"          "$($B/datasets/delete -d '{"name":"tank/media","confirm":"tank/media"}')" '"ok":true'

echo "== snapshots"
R 'echo one > /mnt/tank/files/a.txt'
check "snapshot"                "$($B/snapshots -d '{"dataset":"tank/files","name":"before"}')" '"ok":true'
R 'echo two > /mnt/tank/files/a.txt; rm -f /mnt/tank/files/x'
check "rollback"                "$($B/snapshots/action -d '{"name":"tank/files@before","action":"rollback"}')" '"ok":true'
check "file restored"           "$(R 'cat /mnt/tank/files/a.txt')" "one"
check "destroy snapshot"        "$($B/snapshots/action -d '{"name":"tank/files@before","action":"destroy"}')" '"ok":true'
check "task save"               "$($B/snaptasks -d '{"dataset":"tank","every":"hourly","keep":2,"recursive":true,"enabled":true}')" '"ok":true'
echo "  (waiting up to 70 s for the scheduler)"; sleep 70
check "auto snapshot made"      "$($B/snapshots?dataset=tank)" "auto-hourly"
TID=$($B/snaptasks | J "d[0]['id']")
check "task delete"             "$($B/snaptasks/delete -d "{\"id\":\"$TID\"}")" '"ok":true'

echo "== users and shares"
check "user add"                "$($B/users -d '{"name":"anna","fullName":"Anna","password":"annapass1","new":true}')" '"ok":true'
check "user add 2"              "$($B/users -d '{"name":"bob","password":"bobpass12","new":true}')" '"ok":true'
check "dup user"                "$($B/users -d '{"name":"anna","password":"annapass1","new":true}')" "taken"
check "bad path refused"        "$($B/shares -d '{"name":"x","path":"/etc","smb":true}')" "/mnt"
check "newline refused"         "$($B/shares -d '{"name":"x","path":"/mnt/tank/files\n[evil]","smb":true}')" "special"
check "share files"             "$($B/shares -d '{"name":"Files","path":"/mnt/tank/files","smb":true,"nfs":true,"writeUsers":["anna"],"readUsers":["bob"],"recycleBin":true,"nfsNetwork":"*"}')" '"ok":true'
check "share public"            "$($B/shares -d '{"name":"Public","path":"/mnt/tank/public","smb":true,"guest":true,"guestWrite":true}')" '"ok":true'
check "share tm hidden"         "$($B/shares -d '{"name":"TimeMachine","path":"/mnt/tank/tm","smb":true,"writeUsers":["anna"],"timeMachine":true,"hidden":true}')" '"ok":true'
check "testparm ok"             "$(R 'testparm -s >/dev/null 2>&1 && echo valid')" "valid"
echo hello > /tmp/nas-t.txt
check "anna writes"             "$(smbclient //$IP/Files -U anna%annapass1 -c 'put /tmp/nas-t.txt t.txt; ls' 2>&1)" "t.txt"
check "bob reads"               "$(smbclient //$IP/Files -U bob%bobpass12 -c 'ls' 2>&1)" "t.txt"
check "bob cannot write"        "$(smbclient //$IP/Files -U bob%bobpass12 -c 'put /tmp/nas-t.txt b.txt' 2>&1)" "DENIED"
check "guest cannot Files"      "$(smbclient //$IP/Files -N -c 'ls' 2>&1)" "DENIED"
check "guest writes Public"     "$(smbclient //$IP/Public -N -c 'put /tmp/nas-t.txt g.txt; ls' 2>&1)" "g.txt"
check "recycle bin"             "$(smbclient //$IP/Files -U anna%annapass1 -c 'del t.txt' >/dev/null 2>&1; R 'ls -R /mnt/tank/files/.recycle')" "t.txt"
check "hidden not listed"       "$(smbclient -L $IP -N 2>&1)" "Public"
check "hidden really hidden"    "$(smbclient -L $IP -N 2>&1 | grep -c TimeMachine)" "0"
check "time machine conf"       "$(R 'testparm -s 2>/dev/null' | grep -i 'time machine')" "time machine"
check "nfs export"              "$(R 'exportfs -v')" "/mnt/tank/files"
check "nfs mount+write"         "$(R 'mkdir -p /tmp/nf && mount -t nfs 127.0.0.1:/mnt/tank/files /tmp/nf && touch /tmp/nf/nfs.txt && ls /tmp/nf; umount /tmp/nf')" "nfs.txt"
check "nfs read only"           "$($B/shares -d '{"old":"Files","name":"Files","path":"/mnt/tank/files","smb":true,"nfs":true,"writeUsers":["anna"],"nfsReadOnly":true,"nfsNetwork":"*"}' >/dev/null; R 'mount -t nfs 127.0.0.1:/mnt/tank/files /tmp/nf && touch /tmp/nf/ro.txt; umount /tmp/nf')" "Read-only"
check "user pw change"          "$($B/users -d '{"name":"anna","fullName":"Anna B","password":"annapass2"}')" '"ok":true'
check "new pw works"            "$(smbclient //$IP/Files -U anna%annapass2 -c 'ls' 2>&1)" "blocks"
check "smb off"                 "$($B/shares/settings -d '{"workgroup":"HOME","smbEnabled":false,"nfsEnabled":true,"discovery":true}' && R 'systemctl is-active smbd')" "inactive"
check "smb on + workgroup"      "$($B/shares/settings -d '{"workgroup":"HOME","smbEnabled":true,"nfsEnabled":true,"discovery":true}' && R 'testparm -s 2>/dev/null | grep -i workgroup')" "HOME"
check "share delete"            "$($B/shares/delete -d '{"name":"TimeMachine"}')" '"ok":true'
check "user delete"             "$($B/users/delete -d '{"name":"bob"}')" '"ok":true'
check "bob removed from share"  "$($B/shares | J "[s['readUsers'] for s in d['shares'] if s['name']=='Files'][0]")" "[]"
check "pool export blocked"     "$($B/pools/action -d '{"pool":"tank","action":"export","confirm":"tank"}')" "remove it first"

echo "== apps"
check "apps folder"             "$($B/docker/settings -d '{"appsPath":"/mnt/tank"}')" "/mnt/tank/apps"
$B/apps/install -d '{"template":"uptimekuma","name":"kuma","vars":{"PORT":"3002"}}' >/dev/null
check "install template"        "$(job)" "done"
sleep 8
check "app web answers"         "$(curl -s -o /dev/null -w '%{http_code}' http://$IP:3002)" "302"
check "port in use refused"     "$($B/apps/install -d '{"template":"uptimekuma","name":"kuma2","vars":{"PORT":"3002"}}')" "in use"
check "app listed running"      "$($B/apps | J "[a['state'] for a in d if a['name']=='kuma'][0]")" "running"
$B/apps/action -d '{"name":"kuma","action":"stop"}' >/dev/null; job >/dev/null
check "app stop"                "$($B/apps | J "[a['state'] for a in d if a['name']=='kuma'][0]")" "stopped"
$B/apps/action -d '{"name":"kuma","action":"start"}' >/dev/null; job >/dev/null
check "app start"               "$($B/apps | J "[a['state'] for a in d if a['name']=='kuma'][0]")" "running"
$B/apps/action -d '{"name":"kuma","action":"restart"}' >/dev/null
check "app restart"             "$(job)" "done"
$B/apps/action -d '{"name":"kuma","action":"update"}' >/dev/null
check "app update"              "$(job)" "done"
check "app logs"                "$($B/apps/action -d '{"name":"kuma","action":"logs"}')" "log"
check "compose read"            "$($B/apps/compose?name=kuma)" "uptime-kuma"
check "bad compose refused"     "$($B/apps/compose -d '{"name":"kuma","compose":"services: [oops"}')" "not valid"
check "app still running"       "$($B/apps | J "[a['state'] for a in d if a['name']=='kuma'][0]")" "running"
$B/apps/install -d '{"template":"custom","name":"web","webPort":8090,"compose":"services:\n  web:\n    image: nginx:alpine\n    ports:\n      - 8090:80\n    restart: unless-stopped\n"}' >/dev/null
check "custom app"              "$(job)" "done"
sleep 3
check "custom app answers"      "$(curl -s http://$IP:8090)" "nginx"
CID=$($B/containers | J "[c['id'] for c in d if c['name'].startswith('web')][0]")
check "container logs"          "$($B/containers/logs?id=$CID)" "log"
check "container stop"          "$($B/containers/action -d "{\"id\":\"$CID\",\"action\":\"stop\"}")" '"ok":true'
check "container start"         "$($B/containers/action -d "{\"id\":\"$CID\",\"action\":\"start\"}")" '"ok":true'
$B/apps/action -d '{"name":"web","action":"remove","deleteData":true}' >/dev/null
check "remove app + data"       "$(job)" "done"
check "app folder gone"         "$(R 'ls /mnt/tank/apps')" "kuma"
$B/apps/action -d '{"name":"kuma","action":"remove"}' >/dev/null; job >/dev/null
check "remove keeps data"       "$(R 'ls /mnt/tank/apps/kuma')" "data"

echo "== system"
check "overview"                "$($B/overview | J "d['hostname']")" "nastest"
check "stats"                   "$($B/stats | J "len(d)>0")" "True"
check "system info"             "$($B/system | J "d['timezone']")" "Europe"
check "rename host"             "$($B/system -d '{"hostname":"nastest2"}' && R hostname)" "nastest2"
check "bad hostname"            "$($B/system -d '{"hostname":"bad name!"}')" "invalid"
check "services"                "$($B/services | J "[s['unit'] for s in d]")" "smbd"
check "service stop"            "$($B/services -d '{"id":"avahi","action":"stop"}' && R 'systemctl is-active avahi-daemon')" "inactive"
check "service start"           "$($B/services -d '{"id":"avahi","action":"start"}' && R 'systemctl is-active avahi-daemon')" "active"
check "logs"                    "$($B/logs?unit=smbd | J "len(d)>0")" "True"
check "updates check"           "$($B/system/updates)" "packages"
check "force https on"          "$($B/system -d '{"forceHttps":true}' && curl -s -o /dev/null -w '%{http_code} %{redirect_url}' http://$IP/)" "301 https://"
curl -sk -b $CJ -H X-Nas:1 -H Content-Type:application/json https://$IP/api/system -d '{"forceHttps":false}' >/dev/null
check "force https off"         "$(curl -s -o /dev/null -w '%{http_code}' http://$IP/)" "200"
IF=$($B/network | J "d['ifs'][0]['name']")
check "network apply (same)"    "$($B/network -d "{\"action\":\"apply\",\"iface\":\"$IF\",\"dhcp\":true}")" "deadline"
sleep 6
check "still reachable"         "$($B/hello)" "version"
check "network confirm"         "$($B/network -d '{"action":"confirm"}')" '"ok":true'
check "netplan moved"           "$(R 'ls /etc/systemd/network/')" "10-nasos"

echo
echo "PASSED: $PASS   FAILED: ${#FAILS[@]}"
for f in "${FAILS[@]}"; do echo "  - $f"; done
rm -f $CJ /tmp/nas-t.txt
