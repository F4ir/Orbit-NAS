package main

import (
	"fmt"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const nasGroup = "nasusers"

var reShare = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _.-]{0,39}$`)
var reNet = regexp.MustCompile(`^(\*|[0-9.]+(/\d{1,2})?|[0-9a-fA-F:]+(/\d{1,3})?)$`)

var applyMu sync.Mutex

func apiShares(w http.ResponseWriter, r *http.Request) {
	s := readState()
	sh := s.Shares
	if sh == nil {
		sh = []Share{}
	}
	type out struct {
		Share
		Exists bool  `json:"exists"`
		Rights bool  `json:"rights"`
		Used   int64 `json:"used"`
	}
	var res []out
	ds := listDatasets()
	for _, x := range sh {
		_, err := os.Stat(x.Path)
		if x.ReadUsers == nil {
			x.ReadUsers = []string{}
		}
		if x.WriteUsers == nil {
			x.WriteUsers = []string{}
		}
		o := out{Share: x, Exists: err == nil && !mountGone(x.Path), Rights: rightsOK(sh, x)}
		for _, d := range ds {
			if d.Mount == x.Path {
				o.Used = d.Used
			}
		}
		res = append(res, o)
	}
	if res == nil {
		res = []out{}
	}
	ok(w, map[string]any{"shares": res, "settings": s.Settings, "hostname": hostname(), "ips": ipAddrs()})
}

func apiShareSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Share
		Old string `json:"old"`
	}
	if !decode(w, r, &req) {
		return
	}
	sh := req.Share
	sh.Name = strings.TrimSpace(sh.Name)
	if !reShare.MatchString(sh.Name) {
		fail(w, 400, "share name: letters, numbers, space, . _ - (max 40)")
		return
	}
	low := strings.ToLower(sh.Name)
	if low == "global" || low == "homes" || low == "printers" || low == "ipc$" {
		fail(w, 400, "this name is reserved")
		return
	}
	if hasCtl(sh.Path) || hasCtl(sh.Comment) || hasCtl(sh.Name) {
		fail(w, 400, "name, folder and description may not contain special characters")
		return
	}
	sh.Path = filepath.Clean(strings.TrimSpace(sh.Path))
	sh.Comment = strings.TrimRight(strings.TrimSpace(sh.Comment), "\\")
	if !strings.HasPrefix(sh.Path, "/mnt/") {
		fail(w, 400, "the folder must be on a pool or disk (under /mnt)")
		return
	}
	// Samba reads % as a variable and \\ as "goes on at the next line"
	if strings.ContainsAny(sh.Path, "%\\") {
		fail(w, 400, "the path of a shared folder may not contain % or a backslash")
		return
	}
	// a link may not lead out of the storage: the rights would be set on that folder
	if !insideMnt(sh.Path) {
		fail(w, 400, "the folder must be on a pool or disk (under /mnt)")
		return
	}
	newDir := false
	if st, err := os.Stat(sh.Path); err != nil {
		if !onDataDisk(sh.Path) {
			fail(w, 400, "this folder would be on the system disk, is the pool connected?")
			return
		}
		newDir = true
	} else if !st.IsDir() {
		fail(w, 400, "path is not a folder")
		return
	}
	if !sh.SMB && !sh.NFS {
		fail(w, 400, "turn on SMB or NFS")
		return
	}
	if sh.NFSNetwork == "" {
		sh.NFSNetwork = "*"
	}
	for _, n := range strings.Fields(strings.ReplaceAll(sh.NFSNetwork, ",", " ")) {
		if !reNet.MatchString(n) {
			fail(w, 400, "NFS network: use * or an address like 192.168.1.0/24")
			return
		}
	}
	users := nasUsers()
	clean := func(in []string) []string {
		var o []string
		seen := map[string]bool{}
		for _, u := range in {
			for _, x := range users {
				if x.Name == u && !seen[u] {
					o = append(o, u)
					seen[u] = true
				}
			}
		}
		return o
	}
	sh.WriteUsers = clean(sh.WriteUsers)
	sh.ReadUsers = clean(sh.ReadUsers)
	var rd []string
	for _, u := range sh.ReadUsers {
		dup := false
		for _, x := range sh.WriteUsers {
			if x == u {
				dup = true
			}
		}
		if !dup {
			rd = append(rd, u)
		}
	}
	sh.ReadUsers = rd
	if !sh.Guest {
		sh.GuestWrite = false
	}
	var before *Share
	for _, x := range readState().Shares {
		if x.Name == req.Old {
			b := x
			before = &b
		} else if strings.EqualFold(x.Name, sh.Name) {
			fail(w, 400, "a share with this name exists")
			return
		}
	}
	if newDir {
		if err := makeDirs(sh.Path); err != nil {
			fail(w, 400, plainErr(err))
			return
		}
	}
	err := withState(func(s *State) error {
		for i, x := range s.Shares {
			if strings.EqualFold(x.Name, sh.Name) && !strings.EqualFold(x.Name, req.Old) {
				return fmt.Errorf("a share with this name exists")
			}
			_ = i
		}
		if req.Old != "" {
			for i, x := range s.Shares {
				if x.Name == req.Old {
					s.Shares[i] = sh
					return nil
				}
			}
		}
		s.Shares = append(s.Shares, sh)
		sort.Slice(s.Shares, func(i, j int) bool { return strings.ToLower(s.Shares[i].Name) < strings.ToLower(s.Shares[j].Name) })
		return nil
	})
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := applyShares(); err != nil {
		fail(w, 500, err.Error())
		return
	}
	if newDir {
		giveToShares(sh.Path, true)
	}
	// the rights on the disk only change with the folder or the kind of access
	if before == nil || before.Path != sh.Path || strings.Join(shareACL([]Share{*before}, before.Path), ",") != strings.Join(shareACL([]Share{sh}, sh.Path), ",") || !rightsOK(readState().Shares, sh) {
		j, err := rightsFor(sh)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		ok(w, map[string]any{"job": j})
		return
	}
	ok(w, nil)
}

func apiShareDelete(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name string }
	if !decode(w, r, &req) {
		return
	}
	withState(func(s *State) error {
		var keep []Share
		for _, x := range s.Shares {
			if x.Name != req.Name {
				keep = append(keep, x)
			}
		}
		s.Shares = keep
		return nil
	})
	applyShares()
	ok(w, nil)
}

func apiShareSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Workgroup  string `json:"workgroup"`
		SMBEnabled bool   `json:"smbEnabled"`
		NFSEnabled bool   `json:"nfsEnabled"`
		Discovery  bool   `json:"discovery"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !regexp.MustCompile(`^[A-Za-z0-9-]{1,15}$`).MatchString(req.Workgroup) {
		fail(w, 400, "workgroup: letters, numbers and - (max 15)")
		return
	}
	withState(func(s *State) error {
		s.Settings.Workgroup = strings.ToUpper(req.Workgroup)
		s.Settings.SMBEnabled = req.SMBEnabled
		s.Settings.NFSEnabled = req.NFSEnabled
		s.Settings.Discovery = req.Discovery
		return nil
	})
	if err := applyShares(); err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, nil)
}

func smbConf(s State) string {
	admins := []string{}
	for _, a := range s.Admins {
		if a.SMB != "" && a.SMB != smbOff {
			admins = append(admins, a.User)
		}
	}
	host := strings.ToUpper(hostname())
	if len(host) > 15 {
		host = host[:15]
	}
	var b strings.Builder
	fmt.Fprintf(&b, `# Managed by the NAS web interface. Changes here are overwritten.
# Own settings can go in /etc/samba/smb.extra.conf
[global]
   workgroup = %s
   netbios name = %s
   server string = %%h
   server role = standalone server
   security = user
   map to guest = Bad User
   guest account = nobody
   server min protocol = SMB2_10
   multicast dns register = yes
   load printers = no
   printing = bsd
   printcap name = /dev/null
   disable spoolss = yes
   log file = /var/log/samba/log.%%m
   max log size = 1000
   log level = 1
   ea support = yes
   # Windows keeps a folder list while it has a directory lease. Samba does not end that lease
   # for changes made on the NAS itself (web page, apps), so Explorer showed them minutes late.
   smb3 directory leases = no
   vfs objects = catia fruit streams_xattr
   fruit:metadata = stream
   fruit:model = MacSamba
   fruit:posix_rename = yes
   fruit:veto_appledouble = no
   fruit:nfs_aces = no
   fruit:wipe_intentionally_left_blank_rfork = yes
   fruit:delete_empty_adfiles = yes
   fruit:zero_file_id = yes
   include = /etc/samba/smb.extra.conf

`, s.Settings.Workgroup, host)
	for _, sh := range s.Shares {
		if !sh.SMB || !insideMnt(sh.Path) {
			continue
		}
		fmt.Fprintf(&b, "[%s]\n   path = %s\n", sh.Name, sh.Path)
		if sh.Comment != "" {
			fmt.Fprintf(&b, "   comment = %s\n", strings.ReplaceAll(sh.Comment, "\n", " "))
		}
		if sh.Hidden {
			b.WriteString("   browseable = no\n")
		}
		vfs := "catia fruit streams_xattr"
		if sh.RecycleBin {
			vfs += " recycle"
		}
		fmt.Fprintf(&b, "   vfs objects = %s\n", vfs)
		if sh.RecycleBin {
			// 0770: the first person who deletes something makes the bin. With Samba's 0700 only
			// that person could use it, and files of everybody else were deleted for good.
			b.WriteString("   recycle:repository = .recycle/%U\n   recycle:keeptree = yes\n   recycle:versions = yes\n   recycle:touch = yes\n   recycle:directory_mode = 0770\n   recycle:subdir_mode = 0770\n   veto files = /.recycle/.orbit/\n")
		}
		if !sh.RecycleBin {
			b.WriteString("   veto files = /.orbit/\n") // the settings copies of Orbit
		}
		if sh.TimeMachine {
			b.WriteString("   fruit:time machine = yes\n")
		}
		switch {
		case sh.Guest && sh.GuestWrite:
			b.WriteString("   guest ok = yes\n   read only = no\n   force user = nobody\n   force group = " + nasGroup + "\n   create mask = 0666\n   force create mode = 0666\n   directory mask = 2777\n   force directory mode = 2777\n")
		default:
			b.WriteString("   read only = yes\n")
			if sh.Guest {
				b.WriteString("   guest ok = yes\n")
			} else {
				all := append(append(append([]string{}, sh.WriteUsers...), sh.ReadUsers...), admins...)
				if len(all) == 0 {
					b.WriteString("   available = no\n") // nobody has access
				} else {
					fmt.Fprintf(&b, "   valid users = %s\n", strings.Join(all, " "))
				}
			}
			if w := append(append([]string{}, sh.WriteUsers...), admins...); len(w) > 0 {
				fmt.Fprintf(&b, "   write list = %s\n", strings.Join(w, " "))
			}
			b.WriteString("   force group = " + nasGroup + "\n   create mask = 0664\n   force create mode = 0664\n   directory mask = 2775\n   force directory mode = 2775\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// insideMnt: the folder, or what its links lead to, is below /mnt.
func insideMnt(p string) bool {
	for q := p; ; q = filepath.Dir(q) {
		if real, err := filepath.EvalSymlinks(q); err == nil {
			return strings.HasPrefix(real+"/", "/mnt/") && (q != p || real != "/mnt")
		}
		if q == "/" {
			return false
		}
	}
}

// exportPath: odd characters as octal, or a # would start a comment.
func exportPath(p string) string {
	var b strings.Builder
	for _, c := range []byte(p) {
		if c == ' ' || c == '#' || c == '"' || c == '\'' || c == '\\' || c == '(' || c == ')' {
			fmt.Fprintf(&b, "\\%03o", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func nfsExports(s State) string {
	var b strings.Builder
	b.WriteString("# Managed by the NAS web interface\n")
	for _, sh := range s.Shares {
		if !sh.NFS || !insideMnt(sh.Path) {
			continue
		}
		mode := "rw"
		if sh.NFSReadOnly {
			mode = "ro"
		}
		path := exportPath(sh.Path)
		var parts []string
		for _, n := range strings.Fields(strings.ReplaceAll(sh.NFSNetwork, ",", " ")) {
			parts = append(parts, fmt.Sprintf("%s(%s,sync,no_subtree_check,crossmnt,insecure,all_squash,anonuid=65534,anongid=65534)", n, mode))
		}
		fmt.Fprintf(&b, "%s %s\n", path, strings.Join(parts, " "))
	}
	return b.String()
}

func setService(unit string, on bool) {
	if !unitExists(unit + ".service") {
		return
	}
	// systemctl enable is slow (seconds), so only act when something changes
	a, _ := run(5*time.Second, "systemctl", "is-active", unit)
	e, _ := run(5*time.Second, "systemctl", "is-enabled", unit)
	if on == (a == "active") && on == (e == "enabled") {
		return
	}
	if on {
		run(30*time.Second, "systemctl", "enable", "--now", unit)
	} else {
		run(30*time.Second, "systemctl", "disable", "--now", unit)
	}
}

// applyShares writes smb.conf and NFS exports from the state and reloads services.
func applyShares() error {
	applyMu.Lock()
	defer applyMu.Unlock()
	s := readState()
	ensureGroup()

	if _, err := os.Stat("/etc/samba/smb.conf.bak-nasos"); err != nil {
		if b, err := os.ReadFile("/etc/samba/smb.conf"); err == nil {
			os.WriteFile("/etc/samba/smb.conf.bak-nasos", b, 0644)
		}
	}
	if _, err := os.Stat("/etc/samba/smb.extra.conf"); err != nil {
		os.WriteFile("/etc/samba/smb.extra.conf", []byte("# Extra Samba settings (kept on updates)\n"), 0644)
	}
	conf := smbConf(s)
	tmp := "/etc/samba/smb.conf.new"
	os.MkdirAll("/etc/samba", 0755)
	if err := os.WriteFile(tmp, []byte(conf), 0644); err != nil {
		return err
	}
	if o, err := run(20*time.Second, "testparm", "-s", tmp); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("samba config invalid: %s", lastLines(o, 3))
	}
	os.Rename(tmp, "/etc/samba/smb.conf")

	os.MkdirAll("/etc/exports.d", 0755)
	os.WriteFile("/etc/exports.d/nasos.exports", []byte(nfsExports(s)), 0644)

	fixBins()
	smb := s.Settings.SMBEnabled
	nfs := s.Settings.NFSEnabled
	setService("smbd", smb)
	setService("nmbd", smb)
	if smb {
		run(20*time.Second, "smbcontrol", "smbd", "reload-config")
		now := accessLevels(s)
		dropSMB(lostAccess(lastAccess, now))
		lastAccess = now
	}
	setService("nfs-server", nfs)
	if nfs {
		run(30*time.Second, "exportfs", "-ra")
	}
	setService("wsdd2", s.Settings.Discovery && smb)
	setService("avahi-daemon", s.Settings.Discovery)
	return nil
}

// ---------- users ----------

type NasUser struct {
	Name     string `json:"name"`
	UID      string `json:"uid"`
	FullName string `json:"fullName"`
	SMB      bool   `json:"smb"`
	Admin    bool   `json:"admin"` // the account of this web page
}

func ensureGroup() {
	if _, err := user.LookupGroup(nasGroup); err != nil {
		run(10*time.Second, "groupadd", "--system", nasGroup)
	}
}

func nasUsers() []NasUser {
	out := []NasUser{}
	g, err := user.LookupGroup(nasGroup)
	if err != nil {
		return out
	}
	smbList, _ := run(10*time.Second, "pdbedit", "-L")
	smb := map[string]bool{}
	for _, l := range strings.Split(smbList, "\n") {
		if i := strings.Index(l, ":"); i > 0 {
			smb[l[:i]] = true
		}
	}
	b, _ := os.ReadFile("/etc/passwd")
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, ":")
		if len(f) < 7 {
			continue
		}
		if f[3] == g.Gid || inGroup(f[0], g.Name) {
			if f[0] == "nobody" {
				continue
			}
			full := strings.SplitN(f[4], ",", 2)[0]
			out = append(out, NasUser{Name: f[0], UID: f[2], FullName: full, SMB: smb[f[0]], Admin: isAdminName(f[0])})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func inGroup(u, group string) bool {
	b, _ := os.ReadFile("/etc/group")
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, ":")
		if len(f) == 4 && f[0] == group {
			for _, m := range strings.Split(f[3], ",") {
				if m == u {
					return true
				}
			}
		}
	}
	return false
}

func apiUsers(w http.ResponseWriter, r *http.Request) {
	ok(w, nasUsers())
}

func apiUserSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		FullName string `json:"fullName"`
		Password string `json:"password"`
		New      bool   `json:"new"`
		// access per share: write, read or none (only the shares that change)
		Access map[string]string `json:"access"`
		Limit  *int64            `json:"limit"` // most space in bytes, 0 = no limit
	}
	if !decode(w, r, &req) {
		return
	}
	if req.New {
		req.Name = cleanUser(req.Name)
	}
	if !reUser.MatchString(req.Name) {
		fail(w, 400, "username: lowercase letters, numbers, - and _")
		return
	}
	req.FullName = strings.Map(func(r rune) rune {
		if r == ':' || r == ',' || r < 32 || r == 127 {
			return -1
		}
		return r
	}, req.FullName)
	if req.Name == nasGroup {
		fail(w, 400, "this name is reserved")
		return
	}
	if isAdminName(req.Name) {
		fail(w, 400, "this is the name of the admin account")
		return
	}
	ensureGroup()
	exists := false
	if _, err := user.Lookup(req.Name); err == nil {
		exists = true
	}
	if req.New {
		if exists {
			fail(w, 400, "this name is already taken")
			return
		}
		if err := validPassword(req.Password); err != nil {
			fail(w, 400, err.Error())
			return
		}
		if o, err := run(20*time.Second, "useradd", "-M", "-N", "-g", nasGroup, "-s", "/usr/sbin/nologin", "-c", req.FullName, req.Name); err != nil {
			fail(w, 400, o)
			return
		}
	} else {
		if !exists || !inNas(req.Name) {
			fail(w, 400, "unknown user")
			return
		}
		run(10*time.Second, "usermod", "-c", req.FullName, req.Name)
	}
	if req.Password != "" {
		if err := validPassword(req.Password); err != nil {
			fail(w, 400, err.Error())
			return
		}
		if err := setSMBPassword(req.Name, req.Password); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	if len(req.Access) > 0 {
		withState(func(s *State) error {
			for i := range s.Shares {
				x := &s.Shares[i]
				mode, set := req.Access[x.Name]
				if !set {
					continue
				}
				x.ReadUsers, x.WriteUsers = without(x.ReadUsers, req.Name), without(x.WriteUsers, req.Name)
				switch mode {
				case "write":
					x.WriteUsers = append(x.WriteUsers, req.Name)
				case "read":
					x.ReadUsers = append(x.ReadUsers, req.Name)
				}
			}
			return nil
		})
		if err := applyShares(); err != nil {
			fail(w, 500, err.Error())
			return
		}
	}
	if req.Limit != nil && *req.Limit >= 0 && *req.Limit != readState().Quotas[req.Name] {
		if err := setQuota(req.Name, *req.Limit); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	ok(w, nil)
}

func inNas(name string) bool {
	for _, u := range nasUsers() {
		if u.Name == name {
			return true
		}
	}
	return false
}

func apiUserDelete(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name string }
	if !decode(w, r, &req) {
		return
	}
	if !inNas(req.Name) || isAdminName(req.Name) {
		fail(w, 400, "unknown user")
		return
	}
	if readState().Quotas[req.Name] > 0 {
		setQuota(req.Name, 0) // a next person may get the same number
	}
	run(10*time.Second, "smbpasswd", "-x", req.Name)
	dropSMB(map[string]bool{req.Name: true})
	o, err := run(20*time.Second, "userdel", req.Name)
	if err != nil { // still connected somewhere: the account goes anyway
		o, err = run(20*time.Second, "userdel", "-f", req.Name)
	}
	if _, left := user.Lookup(req.Name); err != nil && left == nil {
		fail(w, 400, o)
		return
	}
	withState(func(s *State) error {
		for i := range s.Shares {
			s.Shares[i].ReadUsers = without(s.Shares[i].ReadUsers, req.Name)
			s.Shares[i].WriteUsers = without(s.Shares[i].WriteUsers, req.Name)
		}
		return nil
	})
	applyShares()
	ok(w, nil)
}

func without(l []string, x string) []string {
	var o []string
	for _, v := range l {
		if v != x {
			o = append(o, v)
		}
	}
	return o
}
