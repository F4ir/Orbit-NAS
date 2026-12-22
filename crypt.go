package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// Encrypted pools and datasets (ZFS native encryption with a password).
//
// The password can be kept on the system disk: then everything opens by itself after a
// restart, and the data is only safe on disks that leave the NAS (sold, broken, stolen without
// the system disk). Without it, somebody has to type the password after every restart.

type LockInfo struct {
	Name   string `json:"name"`   // the dataset that has the password
	Locked bool   `json:"locked"` // the password was not given yet
	Auto   bool   `json:"auto"`   // opens by itself
	Mount  string `json:"mount"`
}

const keyUnit = "/etc/systemd/system/orbit-unlock.service"

func keyDir() string { return filepath.Join(dataDir, "keys") }

func keyFile(ds string) string {
	return filepath.Join(keyDir(), strings.ReplaceAll(ds, "/", "@")+".key") // @ is never in a dataset name
}

// cryptList gives every dataset that has its own password.
func cryptList() []LockInfo {
	out := []LockInfo{}
	if !zfsAvailable() {
		return out
	}
	o, err := run(15*time.Second, "zfs", "get", "-Hp", "-t", "filesystem,volume", "-o", "name,property,value", "encryptionroot,keystatus,keylocation,mountpoint")
	if err != nil {
		return out
	}
	val := map[string]map[string]string{}
	var order []string
	for _, l := range strings.Split(o, "\n") {
		f := strings.SplitN(l, "\t", 3)
		if len(f) != 3 {
			continue
		}
		if val[f[0]] == nil {
			val[f[0]] = map[string]string{}
			order = append(order, f[0])
		}
		val[f[0]][f[1]] = f[2]
	}
	for _, n := range order {
		v := val[n]
		if v["encryptionroot"] != n {
			continue
		}
		out = append(out, LockInfo{Name: n, Locked: v["keystatus"] != "available", Auto: v["keylocation"] == "file://"+keyFile(n), Mount: v["mountpoint"]})
	}
	var closed []string
	for _, l := range out {
		if l.Locked && strings.HasPrefix(l.Mount, "/mnt/") {
			closed = append(closed, l.Mount)
		}
	}
	lockedNow.Store(&closed)
	return out
}

var lockedNow atomic.Pointer[[]string] // the folders of what is locked, as cryptList saw it last

// lockedMount tells that a folder belongs to something that is locked now.
func lockedMount(p string) bool {
	l := lockedNow.Load()
	if l == nil {
		return false
	}
	for _, m := range *l {
		if p == m || strings.HasPrefix(p, m+"/") {
			return true
		}
	}
	return false
}

func lockedList() []LockInfo {
	var out []LockInfo
	for _, l := range cryptList() {
		if l.Locked {
			out = append(out, l)
		}
	}
	return out
}

func validPassphrase(pw string) error {
	if len(pw) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	if len(pw) > 512 || strings.ContainsAny(pw, "\r\n\x00") {
		return errors.New("this password cannot be used")
	}
	return nil
}

// cryptArgs are the options for a new encrypted pool (-O) or dataset (-o). The password goes to stdin.
func cryptArgs(flag string) []string {
	return []string{flag, "encryption=aes-256-gcm", flag, "keyformat=passphrase", flag, "keylocation=prompt"}
}

// keepKey stores the password for the next start, or forgets it. The dataset must be open.
func keepKey(ds, pw string, keep bool) error {
	if !keep {
		if o, err := run(30*time.Second, "zfs", "set", "keylocation=prompt", ds); err != nil {
			return errors.New(plainZFS(o))
		}
		os.Remove(keyFile(ds))
		return nil
	}
	if err := os.MkdirAll(keyDir(), 0700); err != nil {
		return err
	}
	if err := writeFileAtomic(keyFile(ds), []byte(pw+"\n"), 0600); err != nil {
		return err
	}
	if err := writeKeyUnit(); err != nil {
		return err
	}
	if o, err := run(30*time.Second, "zfs", "set", "keylocation=file://"+keyFile(ds), ds); err != nil {
		os.Remove(keyFile(ds))
		return errors.New(plainZFS(o))
	}
	return nil
}

// writeKeyUnit opens everything with a stored password before ZFS mounts the folders,
// so shares and apps find their files right away.
func writeKeyUnit() error {
	const unit = `[Unit]
Description=Open encrypted storage (Orbit)
DefaultDependencies=no
After=zfs-import.target
Before=zfs-mount.service zfs-volume-wait.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=-/usr/sbin/zfs load-key -a
StandardInput=null

[Install]
WantedBy=zfs-mount.service
`
	if b, err := os.ReadFile(keyUnit); err == nil && string(b) == unit {
		return nil
	}
	if err := writeFileAtomic(keyUnit, []byte(unit), 0644); err != nil {
		return err
	}
	run(20*time.Second, "systemctl", "daemon-reload")
	_, err := run(20*time.Second, "systemctl", "enable", "orbit-unlock.service")
	return err
}

func findCrypt(name string) (LockInfo, bool) {
	for _, l := range cryptList() {
		if l.Name == name {
			return l, true
		}
	}
	return LockInfo{}, false
}

func apiCrypt(w http.ResponseWriter, r *http.Request) { ok(w, cryptList()) }

func apiCryptUnlock(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Password string `json:"password"`
		Keep     bool   `json:"keep"`
	}
	if !decode(w, r, &req) {
		return
	}
	l, is := findCrypt(req.Name)
	if !is {
		fail(w, 400, "this is not encrypted")
		return
	}
	if l.Locked {
		if o, err := runIn(time.Minute, req.Password+"\n", "zfs", "load-key", "-L", "prompt", l.Name); err != nil {
			if strings.Contains(o, "Incorrect key") {
				fail(w, 400, "this password is wrong")
			} else {
				fail(w, 400, plainZFS(o))
			}
			return
		}
	} else if req.Keep {
		if _, err := runIn(time.Minute, req.Password+"\n", "zfs", "load-key", "-n", "-L", "prompt", l.Name); err != nil {
			fail(w, 400, "this password is wrong")
			return
		}
	}
	if req.Keep != l.Auto || req.Keep {
		if err := keepKey(l.Name, req.Password, req.Keep); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	if !l.Locked {
		ok(w, nil)
		return
	}
	ok(w, startJob("Open "+l.Name, func(j *Job) error { return openStorage(j, l) }))
}

// openStorage mounts what was locked and starts everything that lives on it.
func openStorage(j *Job, l LockInfo) error {
	pool := strings.SplitN(l.Name, "/", 2)[0]
	o, _ := run(20*time.Second, "zfs", "list", "-H", "-r", "-t", "filesystem", "-o", "name,mounted,canmount,mountpoint,keystatus", l.Name)
	for _, line := range strings.Split(o, "\n") {
		f := strings.Split(line, "\t")
		if len(f) == 5 && f[1] == "no" && f[2] == "on" && strings.HasPrefix(f[3], "/") && f[4] == "available" {
			if err := j.exec("zfs", "mount", f[0]); err != nil {
				return err
			}
		}
	}
	j.line("the folders are open")
	cryptList()
	run(30*time.Second, "udevadm", "settle") // the volumes for iSCSI
	applyShares()
	if iscsiOnPool(pool) != "" {
		applyISCSI()
	}
	// the apps that were on before the NAS restarted
	running := lastRunning()
	for _, base := range appBases() {
		if !strings.HasPrefix(base+"/", l.Mount+"/") {
			continue
		}
		for _, name := range running.Apps {
			dir := filepath.Join(base, name)
			if exists(filepath.Join(dir, "compose.yml")) {
				if err := j.compose(name, dir, "up", "-d"); err == nil {
					j.line("app " + name + " started")
				}
			}
		}
	}
	// apps from elsewhere that use a folder in it: they have to look at the folder again
	for _, c := range containersOn(l.Mount) {
		if has(running.Containers, c) {
			if _, err := run(2*time.Minute, "docker", "restart", c); err == nil {
				j.line("container " + c + " started")
			}
		}
	}
	for disk, vm := range vmDisks() {
		if strings.HasPrefix(disk, l.Mount+"/") && has(running.VMs, vm) && vmState(vm) == "shut off" {
			if _, err := virsh("start", vm); err == nil {
				j.line("VM " + vm + " started")
			}
		}
	}
	return nil
}

// containersOn gives the containers that use a folder below dir.
func containersOn(dir string) []string {
	o, err := run(20*time.Second, "docker", "ps", "-a", "--no-trunc", "--format", "{{.Names}}\t{{.Mounts}}")
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(o, "\n") {
		name, mounts, _ := strings.Cut(l, "\t")
		for _, m := range strings.Split(mounts, ",") {
			if m == dir || strings.HasPrefix(m, dir+"/") {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func apiCryptLock(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name string }
	if !decode(w, r, &req) {
		return
	}
	l, is := findCrypt(req.Name)
	if !is || l.Locked {
		fail(w, 400, "this is not open")
		return
	}
	for disk, vm := range vmDisks() {
		if strings.HasPrefix(disk, l.Mount+"/") && vmState(vm) != "shut off" {
			fail(w, 400, "VM "+vm+" uses this, turn it off first")
			return
		}
	}
	if n := iscsiOnPool(l.Name); n != "" {
		fail(w, 400, "iSCSI disk "+n+" is on this pool, remove it first")
		return
	}
	saveRunning()
	ok(w, startJob("Lock "+l.Name, func(j *Job) error {
		stopAppsOn(l.Mount)
		for _, c := range containersOn(l.Mount) {
			run(2*time.Minute, "docker", "stop", c)
		}
		// people who have a file open keep the folder busy
		for _, s := range readState().Shares {
			if s.SMB && (s.Path == l.Mount || strings.HasPrefix(s.Path, l.Mount+"/")) {
				run(20*time.Second, "smbcontrol", "smbd", "close-share", s.Name)
			}
		}
		o, _ := run(20*time.Second, "zfs", "list", "-H", "-r", "-t", "filesystem", "-o", "name,mounted", l.Name)
		lines := strings.Split(o, "\n")
		for i := len(lines) - 1; i >= 0; i-- { // the deepest folders first
			if f := strings.Split(lines[i], "\t"); len(f) == 2 && f[1] == "yes" {
				if o, err := run(time.Minute, "zfs", "unmount", f[0]); err != nil {
					run(time.Minute, "zfs", "mount", "-a")
					j.line(o)
					return errors.New("something still uses this folder, close it first")
				}
			}
		}
		if err := j.exec("zfs", "unload-key", "-r", l.Name); err != nil {
			run(time.Minute, "zfs", "mount", "-a")
			return err
		}
		protectLocked()
		return nil
	}))
}

func apiCryptPassword(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name, Old, New string }
	if !decode(w, r, &req) {
		return
	}
	l, is := findCrypt(req.Name)
	if !is || l.Locked {
		fail(w, 400, "open it first")
		return
	}
	if err := validPassphrase(req.New); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if _, err := runIn(time.Minute, req.Old+"\n", "zfs", "load-key", "-n", "-L", "prompt", l.Name); err != nil {
		fail(w, 400, "current password is wrong")
		return
	}
	if o, err := runIn(time.Minute, req.New+"\n", "zfs", "change-key", "-o", "keyformat=passphrase", "-o", "keylocation=prompt", l.Name); err != nil {
		fail(w, 400, plainZFS(o))
		return
	}
	if l.Auto {
		if err := keepKey(l.Name, req.New, true); err != nil {
			fail(w, 500, err.Error())
			return
		}
	}
	ok(w, nil)
}

// ---------- what was on, for after a restart with locked storage ----------

type runningNow struct {
	Apps       []string `json:"apps"`
	Containers []string `json:"containers"`
	VMs        []string `json:"vms"`
}

func runningPath() string { return filepath.Join(dataDir, "running.json") }

func lastRunning() runningNow {
	var r runningNow
	b, _ := os.ReadFile(runningPath())
	json.Unmarshal(b, &r)
	return r
}

func saveRunning() {
	if len(lockedList()) > 0 {
		return // after a restart: the list of before has to stay
	}
	var r runningNow
	cs, err := dockerContainers()
	if err != nil {
		return
	}
	for _, c := range cs {
		if c.State != "running" {
			continue
		}
		r.Containers = append(r.Containers, c.Name)
		if c.Project != "" && !has(r.Apps, c.Project) {
			r.Apps = append(r.Apps, c.Project)
		}
	}
	if virtInstalled() {
		for _, v := range listVMs() {
			if v.State == "running" {
				r.VMs = append(r.VMs, v.Name)
			}
		}
	}
	b, _ := json.Marshal(r)
	if old, _ := os.ReadFile(runningPath()); string(old) != string(b) {
		writeFileAtomic(runningPath(), b, 0600)
	}
}

// runningLoop is only needed when something is encrypted.
func runningLoop() {
	for {
		time.Sleep(2 * time.Minute)
		if len(cryptList()) > 0 {
			saveRunning()
		}
	}
}

// forgetKeys removes the stored passwords of a pool or dataset that is gone.
func forgetKeys(name string) {
	files, _ := filepath.Glob(filepath.Join(keyDir(), "*.key"))
	for _, f := range files {
		ds := strings.ReplaceAll(strings.TrimSuffix(filepath.Base(f), ".key"), "@", "/")
		if ds == name || strings.HasPrefix(ds, name+"/") {
			os.Remove(f)
		}
	}
}

func itoa(n int) string { return fmt.Sprint(n) }
