package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Settings backup: every night Orbit keeps a copy of all its settings on every pool
// (<pool>/.orbit/settings, the last 7, a few KB each). After a new install the setup page
// finds it on the disks and puts everything back. A copy can also be downloaded,
// locked with a password. Files, app data and VM disks are not in it: they are on the pools.

type SettingsBackup struct {
	Format   int               `json:"format"`
	Version  string            `json:"version"`
	Created  int64             `json:"created"`
	Hostname string            `json:"hostname"`
	Timezone string            `json:"timezone"`
	State    State             `json:"state"`
	Users    []NasUser         `json:"users"`  // people of the shares (not the admin)
	SMB      []string          `json:"smb"`    // their Samba passwords (pdbedit -w lines)
	Shadow   map[string]string `json:"shadow"` // Linux password of root and the SSH account
	Files    map[string]string `json:"files"`  // SSH and time server settings
	Pools    []string          `json:"pools"`
	VMs      map[string]string `json:"vms"`     // name -> libvirt XML
	Running  []string          `json:"running"` // apps that were on
}

const backupFormat = 1
const backupKeep = 7

// makeBackup collects the settings of this NAS.
func makeBackup() SettingsBackup {
	b := SettingsBackup{Format: backupFormat, Version: Version, Created: time.Now().Unix(), Hostname: hostname(),
		State: readState(), Shadow: map[string]string{}, Files: map[string]string{}, VMs: map[string]string{}}
	b.Timezone, _ = run(5*time.Second, "timedatectl", "show", "-p", "Timezone", "--value")
	names := map[string]bool{}
	for _, u := range nasUsers() {
		if !u.Admin {
			b.Users = append(b.Users, u)
		}
		names[u.Name] = true
	}
	for _, a := range b.State.Admins {
		names[a.User] = true
	}
	if o, err := run(20*time.Second, "pdbedit", "-L", "-w"); err == nil {
		for _, l := range strings.Split(o, "\n") {
			if f := strings.SplitN(l, ":", 2); len(f) == 2 && names[f[0]] {
				b.SMB = append(b.SMB, l)
			}
		}
	}
	if sh, err := os.ReadFile("/etc/shadow"); err == nil {
		acc := map[string]bool{}
		for _, a := range linuxAccounts() {
			acc[a] = true
		}
		for _, l := range strings.Split(string(sh), "\n") {
			if f := strings.Split(l, ":"); len(f) > 1 && acc[f[0]] && strings.HasPrefix(f[1], "$") {
				b.Shadow[f[0]] = f[1]
			}
		}
	}
	for _, f := range []string{sshConf, ntpConf, rcloneConf()} {
		if c, err := os.ReadFile(f); err == nil {
			b.Files[f] = string(c)
		}
	}
	for _, p := range listPools() {
		b.Pools = append(b.Pools, p.Name)
	}
	if cs, err := dockerContainers(); err == nil {
		seen := map[string]bool{}
		for _, c := range cs {
			if c.State == "running" && c.Project != "" && !seen[c.Project] {
				seen[c.Project] = true
				b.Running = append(b.Running, c.Project)
			}
		}
	}
	if virtInstalled() {
		for _, v := range listVMs() {
			if x, err := virsh("dumpxml", "--inactive", "--security-info", v.Name); err == nil {
				b.VMs[v.Name] = x
			}
		}
	}
	return b
}

// backupDirs are the places of the automatic copies: one on every pool.
func backupDirs() []string {
	var out []string
	for _, p := range listPools() {
		if p.Mount != "" && strings.HasPrefix(p.Mount, "/mnt/") && exists(p.Mount) && !mountGone(p.Mount) {
			out = append(out, filepath.Join(p.Mount, ".orbit", "settings"))
		}
	}
	return out
}

// autoBackup writes today's copy (and keeps the last 7).
func autoBackup() {
	if needsSetup() {
		return
	}
	b, err := json.MarshalIndent(makeBackup(), "", " ")
	if err != nil {
		return
	}
	name := "orbit-settings-" + time.Now().Format("2006-01-02") + ".json"
	for _, d := range backupDirs() {
		os.MkdirAll(filepath.Dir(d), 0700)
		os.MkdirAll(d, 0700)
		os.Chmod(filepath.Dir(d), 0700) // passwords are in it: only root
		os.Chmod(d, 0700)
		run(10*time.Second, "setfacl", "-R", "-b", filepath.Dir(d)) // no rights from the share above
		writeFileAtomic(filepath.Join(d, name), b, 0600)
		old, _ := filepath.Glob(filepath.Join(d, "orbit-settings-*.json"))
		sort.Strings(old)
		for len(old) > backupKeep {
			os.Remove(old[0])
			old = old[1:]
		}
	}
}

func backupLoop() {
	time.Sleep(3 * time.Minute)
	last := ""
	for {
		if day := time.Now().Format("2006-01-02"); day != last && (time.Now().Hour() >= 3 || last == "") {
			autoBackup()
			last = day
		}
		time.Sleep(30 * time.Minute)
	}
}

type backupCopy struct {
	Pool     string `json:"pool"`
	File     string `json:"file"`
	Created  int64  `json:"created"`
	Hostname string `json:"hostname"`
	Version  string `json:"version"`
}

func listBackups() []backupCopy {
	out := []backupCopy{}
	for _, d := range backupDirs() {
		files, _ := filepath.Glob(filepath.Join(d, "orbit-settings-*.json"))
		for _, f := range files {
			b, err := readBackupFile(f)
			if err != nil {
				continue
			}
			out = append(out, backupCopy{Pool: filepath.Base(filepath.Dir(filepath.Dir(d))), File: f, Created: b.Created, Hostname: b.Hostname, Version: b.Version})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out
}

func readBackupFile(f string) (SettingsBackup, error) {
	var b SettingsBackup
	raw, err := os.ReadFile(f)
	if err != nil {
		return b, err
	}
	if err := json.Unmarshal(raw, &b); err != nil || b.Format < 1 {
		return b, fmt.Errorf("this is not a settings file of Orbit")
	}
	if b.Format > backupFormat {
		return b, fmt.Errorf("this file is from a newer Orbit, update first")
	}
	return b, nil
}

// ---- the downloaded file: locked with a password ----

const lockMagic = "ORBITSETTINGS1\n"

func lockKey(pw string, salt []byte) []byte {
	k, _ := pbkdf2.Key(sha256.New, pw, salt, 600000, 32)
	return k
}

func lockBackup(plain []byte, pw string) ([]byte, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	block, err := aes.NewCipher(lockKey(pw, salt))
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	rand.Read(nonce)
	out := append([]byte(lockMagic), salt...)
	out = append(out, nonce...)
	return g.Seal(out, nonce, plain, []byte(lockMagic)), nil
}

func unlockBackup(data []byte, pw string) ([]byte, error) {
	if !bytes.HasPrefix(data, []byte(lockMagic)) {
		return nil, fmt.Errorf("this is not a settings file of Orbit")
	}
	data = data[len(lockMagic):]
	if len(data) < 16+12+16 {
		return nil, fmt.Errorf("this is not a settings file of Orbit")
	}
	block, _ := aes.NewCipher(lockKey(pw, data[:16]))
	g, _ := cipher.NewGCM(block)
	plain, err := g.Open(nil, data[16:16+12], data[16+12:], []byte(lockMagic))
	if err != nil {
		return nil, fmt.Errorf("wrong password, or the file is damaged")
	}
	return plain, nil
}

// ---- API ----

// setupOrAuth: on a new install (before the first setup) without login, after it only logged in.
func setupOrAuth(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request) {
		if !needsSetup() && currentUser(r) == "" {
			fail(w, 401, "not logged in")
			return
		}
		needHeader(h)(w, r)
	}
}

func apiBackups(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{"copies": listBackups(), "keep": backupKeep})
}

// apiBackupsFind looks on the disks for copies: on a new install the pools are not imported yet.
func apiBackupsFind(w http.ResponseWriter, r *http.Request) {
	if needsSetup() && zfsAvailable() {
		o, _ := run(time.Minute, "zpool", "import", "-d", "/dev/disk/by-id")
		for _, l := range strings.Split(o, "\n") {
			if t := strings.TrimSpace(l); strings.HasPrefix(t, "id:") {
				run(2*time.Minute, "zpool", "import", "-d", "/dev/disk/by-id", "-f", strings.TrimSpace(t[3:]))
			}
		}
	}
	ok(w, map[string]any{"copies": listBackups()})
}

func apiBackupDownload(w http.ResponseWriter, r *http.Request) {
	var req struct{ Password string }
	if !decode(w, r, &req) {
		return
	}
	if len(req.Password) < 8 {
		fail(w, 400, "password must be at least 8 characters")
		return
	}
	plain, _ := json.Marshal(makeBackup())
	locked, err := lockBackup(plain, req.Password)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="orbit-settings-%s-%s.orbit"`, hostname(), time.Now().Format("2006-01-02")))
	w.Write(locked)
}

var restoring bool

func apiBackupRestore(w http.ResponseWriter, r *http.Request) {
	var b SettingsBackup
	var err error
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		// an uploaded file with its password
		r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
		f, _, ferr := r.FormFile("file")
		if ferr != nil {
			fail(w, 400, "choose a settings file")
			return
		}
		data, _ := io.ReadAll(f)
		plain, perr := unlockBackup(data, r.FormValue("password"))
		if perr != nil {
			fail(w, 400, perr.Error())
			return
		}
		if err = json.Unmarshal(plain, &b); err != nil || b.Format < 1 {
			fail(w, 400, "this is not a settings file of Orbit")
			return
		}
	} else {
		var req struct{ File string }
		if !decode(w, r, &req) {
			return
		}
		known := false
		for _, c := range listBackups() {
			known = known || c.File == req.File
		}
		if !known {
			fail(w, 400, "this copy was not found")
			return
		}
		if b, err = readBackupFile(req.File); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	if restoring {
		fail(w, 400, "the settings are being put back already")
		return
	}
	restoring = true
	j := startJob("Restore settings", func(j *Job) error {
		defer func() { restoring = false }()
		return restoreBackup(j, b)
	})
	ok(w, j)
}

// restoreBackup puts the settings back. Each part that fails is told and the rest goes on.
func restoreBackup(j *Job, b SettingsBackup) error {
	j.line(fmt.Sprintf("settings of %s from %s (Orbit %s)", b.Hostname, time.Unix(b.Created, 0).Format("2006-01-02 15:04"), b.Version))
	// 1. the pools
	if zfsAvailable() {
		have := map[string]bool{}
		for _, p := range listPools() {
			have[p.Name] = true
		}
		for _, p := range b.Pools {
			if !have[p] {
				if err := j.exec("zpool", "import", "-d", "/dev/disk/by-id", "-f", p); err != nil {
					j.line("pool " + p + " is not here, connect its disks and import it on the Storage page")
				}
			}
		}
	}
	// 2. the people, with their own passwords
	ensureGroup()
	uids := map[string]string{}
	for _, u := range b.Users {
		if !reUser.MatchString(u.Name) {
			continue
		}
		if _, err := user.Lookup(u.Name); err != nil {
			args := []string{"-M", "-N", "-g", nasGroup, "-s", "/usr/sbin/nologin", "-c", u.FullName}
			if _, err := user.LookupId(u.UID); err != nil && u.UID != "" {
				args = append(args, "-u", u.UID) // the same number: the rights on the files stay right
			}
			if err := j.exec("useradd", append(args, u.Name)...); err != nil {
				continue
			}
		} else {
			run(10*time.Second, "usermod", "-aG", nasGroup, u.Name)
		}
	}
	for _, a := range b.State.Admins {
		if a.SMB != smbCreated && a.SMB != smbAdopted {
			continue
		}
		if _, err := user.Lookup(a.User); err != nil && reUser.MatchString(a.User) {
			j.exec("useradd", "-M", "-N", "-g", nasGroup, "-s", "/usr/sbin/nologin", "-c", "Orbit admin", a.User)
		}
	}
	if len(b.SMB) > 0 {
		var lines []string
		for _, l := range b.SMB {
			f := strings.Split(l, ":")
			if len(f) < 4 {
				continue
			}
			if u, err := user.Lookup(f[0]); err == nil {
				f[1] = u.Uid
				uids[f[0]] = u.Uid
				lines = append(lines, strings.Join(f, ":"))
			}
		}
		tmp, _ := os.CreateTemp("", "orbit-smb-*")
		tmp.WriteString(strings.Join(lines, "\n") + "\n")
		tmp.Close()
		j.exec("pdbedit", "-i", "smbpasswd:"+tmp.Name())
		os.Remove(tmp.Name())
	}
	// 3. Linux (SSH) gets the password it had
	for name, hash := range b.Shadow {
		if _, err := user.Lookup(name); err == nil && !strings.ContainsAny(hash, ":\n") {
			if _, err := run(10*time.Second, "usermod", "-p", hash, name); err == nil {
				j.line("Linux password of " + name + " put back")
			}
		}
	}
	defaultPassword()
	// 4. everything of Orbit itself
	if err := withState(func(s *State) error {
		keep := s.Settings.LinuxSync
		*s = b.State
		if s.Settings.LinuxSync == "" {
			s.Settings.LinuxSync = keep
		}
		return nil
	}); err != nil {
		return err
	}
	j.line("shares, people, apps folder, snapshots, schedule and look put back")
	for f, c := range b.Files {
		if f == sshConf || f == ntpConf {
			os.MkdirAll(filepath.Dir(f), 0755)
			os.WriteFile(f, []byte(c), 0644)
		}
		if filepath.Base(f) == "rclone.conf" { // the places of the backups, with their passwords
			writeFileAtomic(rcloneConf(), []byte(c), 0600)
		}
	}
	if _, ok := b.Files[sshConf]; ok {
		run(30*time.Second, "systemctl", "try-restart", "ssh")
	}
	if _, ok := b.Files[ntpConf]; ok {
		run(30*time.Second, "systemctl", "try-restart", "systemd-timesyncd")
	}
	if b.Timezone != "" {
		run(10*time.Second, "timedatectl", "set-timezone", b.Timezone)
	}
	if b.Hostname != "" && b.Hostname != hostname() {
		if err := setHostname(b.Hostname); err == nil {
			j.line("name of the NAS: " + b.Hostname)
		}
	}
	// 5. single disks
	for _, m := range b.State.Mounts {
		os.MkdirAll(m.Path, 0755)
		addFstab(m.UUID, m.Path, m.FS)
		run(30*time.Second, "mount", m.Path)
	}
	// 6. shares
	if err := applyShares(); err != nil {
		j.line("shares: " + err.Error())
	} else {
		j.line(fmt.Sprintf("%d shared folders are shared again", len(b.State.Shares)))
	}
	// 7. disks over the network
	if len(b.State.ISCSI) > 0 {
		if !iscsiInstalled() {
			env := append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
			j.execEnv(env, "", "apt-get", "update")
			j.execEnv(env, "", "apt-get", "install", "-y", "--no-install-recommends", "targetcli-fb")
			os.MkdirAll("/etc/systemd/system/rtslib-fb-targetctl.service.d", 0755)
			os.WriteFile("/etc/systemd/system/rtslib-fb-targetctl.service.d/orbit.conf", []byte("[Unit]\nAfter=zfs-volumes.target zfs-mount.service\nWants=zfs-volumes.target\n"), 0644)
			run(10*time.Second, "systemctl", "daemon-reload")
			run(30*time.Second, "systemctl", "enable", "--now", "rtslib-fb-targetctl")
		}
		applyISCSI()
		j.line(fmt.Sprintf("%d iSCSI disks are shared again", len(b.State.ISCSI)))
	}
	// 8. virtual machines (their disks are on the pools)
	if len(b.VMs) > 0 {
		if !virtInstalled() {
			j.line("turn on virtual machines on their page, then restore again: the VMs come back then")
		} else {
			for name, x := range b.VMs {
				if vmState(name) != "" {
					continue
				}
				f, _ := os.CreateTemp("", "orbit-vm-*.xml")
				f.WriteString(x)
				f.Close()
				if _, err := virsh("define", f.Name()); err == nil {
					j.line("VM " + name + " is back")
				} else {
					j.line("VM " + name + " could not come back")
				}
				os.Remove(f.Name())
			}
		}
	}
	// 9. apps: their files are on the pool, start them again
	if _, err := os.Stat("/usr/bin/docker"); err == nil {
		for _, base := range appBases() {
			ents, _ := os.ReadDir(base)
			for _, e := range ents {
				dir := filepath.Join(base, e.Name())
				on := b.Running == nil // an older copy did not know: start all
				for _, n := range b.Running {
					on = on || n == e.Name()
				}
				if on && exists(filepath.Join(dir, "compose.yml")) && reApp.MatchString(e.Name()) {
					if err := j.compose(e.Name(), dir, "up", "-d"); err == nil {
						j.line("app " + e.Name() + " started")
					}
				}
			}
		}
	}
	if c := b.State.UPS; c.Mode == "usb" || c.Mode == "net" {
		j.line("UPS: open Updates & power and save its settings once more")
	}
	applyQuotas()
	protectMounts()
	fixBins()
	j.line("done: log in with the name and password of before")
	return nil
}
