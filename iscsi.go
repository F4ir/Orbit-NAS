package main

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// iSCSI: a disk over the network. Windows (and other systems) see it as their own disk.
// Each one is a ZFS volume <pool>/iscsi/<name>, shared by the Linux kernel target (LIO)
// with targetcli. Orbit keeps the list in its state and puts it in LIO again at start.

type ISCSIDisk struct {
	Name    string `json:"name"`
	Pool    string `json:"pool"`
	SizeGB  int    `json:"sizeGB"`
	Thin    bool   `json:"thin"`             // takes space only when written
	User    string `json:"user,omitempty"`   // CHAP: empty = no password
	Secret  string `json:"secret,omitempty"` // CHAP password, never sent to the browser
	Comment string `json:"comment,omitempty"`
	Created int64  `json:"created"`
}

const iqnBase = "iqn.2025-01.nas.orbit"

var reISCSI = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)
var reCHAPUser = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func (d ISCSIDisk) iqn() string   { return iqnBase + ":" + d.Name }
func (d ISCSIDisk) zvol() string  { return d.Pool + "/iscsi/" + d.Name }
func (d ISCSIDisk) dev() string   { return "/dev/zvol/" + d.zvol() }
func (d ISCSIDisk) store() string { return "orbit-" + d.Name }

var iscsiMu sync.Mutex

func iscsiInstalled() bool { return exists("/usr/bin/targetcli") }

func targetcli(args ...string) (string, error) {
	return run(60*time.Second, "targetcli", args...)
}

// tpg is the path of the one portal group of a disk in targetcli.
func (d ISCSIDisk) tpg() string { return "/iscsi/" + d.iqn() + "/tpg1" }

// sessions are the computers that use the disk right now.
func (d ISCSIDisk) sessions() []string {
	b, err := os.ReadFile("/sys/kernel/config/target/iscsi/" + d.iqn() + "/tpgt_1/dynamic_sessions")
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, l := range strings.Split(string(b), "\x00") {
		for _, x := range strings.Split(l, "\n") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
	}
	return out
}

// shareISCSI puts one disk in LIO (again). It is fine to call it for a disk that is there.
func shareISCSI(d ISCSIDisk) error {
	if _, err := os.Stat(d.dev()); err != nil {
		run(30*time.Second, "udevadm", "settle")
		if _, err := os.Stat(d.dev()); err != nil {
			return fmt.Errorf("the volume of %s is not there, is the pool connected?", d.Name)
		}
	}
	if _, err := targetcli("/backstores/block/"+d.store(), "ls"); err != nil {
		if o, err := targetcli("/backstores/block", "create", "name="+d.store(), "dev="+d.dev()); err != nil {
			return fmt.Errorf("%s", lastLines(o, 2))
		}
	}
	if _, err := targetcli("/iscsi/"+d.iqn(), "ls"); err != nil {
		if o, err := targetcli("/iscsi", "create", d.iqn()); err != nil {
			return fmt.Errorf("%s", lastLines(o, 2))
		}
	}
	if o, _ := targetcli(d.tpg()+"/luns", "ls"); !strings.Contains(o, d.store()) {
		if o, err := targetcli(d.tpg()+"/luns", "create", "/backstores/block/"+d.store()); err != nil {
			return fmt.Errorf("%s", lastLines(o, 2))
		}
	}
	// every computer may connect (with the password, when there is one)
	targetcli(d.tpg(), "set", "attribute", "generate_node_acls=1", "cache_dynamic_acls=1", "demo_mode_write_protect=0")
	if d.User != "" {
		targetcli(d.tpg(), "set", "auth", "userid="+d.User, "password="+d.Secret)
		targetcli(d.tpg(), "set", "attribute", "authentication=1")
	} else {
		targetcli(d.tpg(), "set", "attribute", "authentication=0")
	}
	return nil
}

func unshareISCSI(d ISCSIDisk) {
	targetcli("/iscsi", "delete", d.iqn())
	targetcli("/backstores/block", "delete", d.store())
}

func saveISCSI() { targetcli("saveconfig") }

// applyISCSI puts all disks in LIO, at start of Orbit (the volumes may come after LIO).
func applyISCSI() {
	disks := readState().ISCSI
	if len(disks) == 0 || !iscsiInstalled() {
		return
	}
	iscsiMu.Lock()
	defer iscsiMu.Unlock()
	run(10*time.Second, "modprobe", "iscsi_target_mod")
	for _, d := range disks {
		shareISCSI(d)
	}
	saveISCSI()
}

func findISCSI(name string) (ISCSIDisk, bool) {
	for _, d := range readState().ISCSI {
		if d.Name == name {
			return d, true
		}
	}
	return ISCSIDisk{}, false
}

func apiISCSI(w http.ResponseWriter, r *http.Request) {
	type out struct {
		ISCSIDisk
		Password bool     `json:"password"`
		Sessions []string `json:"sessions"`
		Used     int64    `json:"used"`
		Shared   bool     `json:"shared"`
	}
	list := []out{}
	for _, d := range readState().ISCSI {
		o := out{ISCSIDisk: d, Password: d.Secret != "", Sessions: d.sessions()}
		o.Secret = ""
		if v, err := run(10*time.Second, "zfs", "get", "-Hp", "-o", "value", "used", d.zvol()); err == nil {
			o.Used = atoi64(v)
		}
		o.Shared = exists("/sys/kernel/config/target/iscsi/" + d.iqn())
		list = append(list, o)
	}
	ok(w, map[string]any{"installed": iscsiInstalled(), "disks": list, "ips": ipAddrs(), "available": features().Disks && zfsAvailable()})
}

func apiISCSIEnable(w http.ResponseWriter, r *http.Request) {
	if !features().Disks {
		fail(w, 400, "iSCSI does not work in a container")
		return
	}
	j := startJob("Turn on iSCSI", func(j *Job) error {
		env := append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
		if err := j.execEnv(env, "", "apt-get", "update"); err != nil {
			return err
		}
		if err := j.execEnv(env, "", "apt-get", "install", "-y", "--no-install-recommends", "targetcli-fb"); err != nil {
			return err
		}
		// at start the ZFS volumes must be there before LIO looks for them
		os.MkdirAll("/etc/systemd/system/rtslib-fb-targetctl.service.d", 0755)
		os.WriteFile("/etc/systemd/system/rtslib-fb-targetctl.service.d/orbit.conf", []byte("[Unit]\nAfter=zfs-volumes.target zfs-mount.service\nWants=zfs-volumes.target\n"), 0644)
		run(10*time.Second, "systemctl", "daemon-reload")
		j.exec("systemctl", "enable", "--now", "rtslib-fb-targetctl")
		j.exec("modprobe", "iscsi_target_mod")
		return nil
	})
	ok(w, j)
}

func apiISCSISave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string  `json:"name"`
		New      bool    `json:"new"`
		Pool     string  `json:"pool"`
		SizeGB   int     `json:"sizeGB"`
		Thin     bool    `json:"thin"`
		User     *string `json:"user"`     // nil = keep, "" = no password
		Password string  `json:"password"` // empty = keep
		Comment  string  `json:"comment"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !iscsiInstalled() {
		fail(w, 400, "turn on iSCSI first")
		return
	}
	req.Name = strings.ToLower(strings.TrimSpace(req.Name))
	if !reISCSI.MatchString(req.Name) {
		fail(w, 400, "name: lowercase letters, numbers and - (max 31)")
		return
	}
	if hasCtl(req.Comment) {
		fail(w, 400, "bad value")
		return
	}
	iscsiMu.Lock()
	defer iscsiMu.Unlock()
	old, found := findISCSI(req.Name)
	d := old
	if req.New {
		if found {
			fail(w, 400, "this name is already taken")
			return
		}
		if !poolExists(req.Pool) {
			fail(w, 400, "unknown pool")
			return
		}
		d = ISCSIDisk{Name: req.Name, Pool: req.Pool, Thin: req.Thin, Created: time.Now().Unix()}
	} else if !found {
		fail(w, 400, "unknown disk")
		return
	}
	if req.SizeGB < 1 || req.SizeGB > 1<<20 {
		fail(w, 400, "choose a size of at least 1 GB")
		return
	}
	if !req.New && req.SizeGB < d.SizeGB {
		fail(w, 400, "a disk can only get bigger, the computer would lose data")
		return
	}
	if req.User != nil {
		u := strings.TrimSpace(*req.User)
		if u == "" {
			d.User, d.Secret = "", ""
		} else {
			if !reCHAPUser.MatchString(u) {
				fail(w, 400, "user name: letters, numbers, . _ -")
				return
			}
			pw := req.Password
			if pw == "" {
				pw = d.Secret
			}
			// Windows only takes 12 to 16 characters
			if len(pw) < 12 || len(pw) > 16 || hasCtl(pw) || strings.ContainsAny(pw, " \"'") {
				fail(w, 400, "the password must have 12 to 16 characters, without spaces or quotes")
				return
			}
			d.User, d.Secret = u, pw
		}
	}
	d.Comment = strings.TrimSpace(req.Comment)
	size := fmt.Sprintf("%dG", req.SizeGB)
	if req.New {
		run(30*time.Second, "zfs", "create", "-p", "-o", "mountpoint=none", d.Pool+"/iscsi")
		args := []string{"create", "-V", size, "-o", "volblocksize=16K"}
		if d.Thin {
			args = append(args, "-s")
		}
		if o, err := run(time.Minute, "zfs", append(args, d.zvol())...); err != nil {
			fail(w, 400, plainZFS(o))
			return
		}
	} else if req.SizeGB > d.SizeGB {
		if o, err := run(time.Minute, "zfs", "set", "volsize="+size, d.zvol()); err != nil {
			fail(w, 400, plainZFS(o))
			return
		}
	}
	d.SizeGB = req.SizeGB
	if err := shareISCSI(d); err != nil {
		if req.New {
			unshareISCSI(d)
			run(time.Minute, "zfs", "destroy", d.zvol())
		}
		fail(w, 400, err.Error())
		return
	}
	saveISCSI()
	withState(func(s *State) error {
		for i := range s.ISCSI {
			if s.ISCSI[i].Name == d.Name {
				s.ISCSI[i] = d
				return nil
			}
		}
		s.ISCSI = append(s.ISCSI, d)
		return nil
	})
	ok(w, nil)
}

func apiISCSIDelete(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name, Confirm string }
	if !decode(w, r, &req) {
		return
	}
	iscsiMu.Lock()
	defer iscsiMu.Unlock()
	d, found := findISCSI(req.Name)
	if !found {
		fail(w, 400, "unknown disk")
		return
	}
	if req.Confirm != d.Name {
		fail(w, 400, "type the name to confirm")
		return
	}
	if s := d.sessions(); len(s) > 0 {
		fail(w, 400, "a computer still uses this disk, disconnect it there first")
		return
	}
	unshareISCSI(d)
	saveISCSI()
	if o, err := run(2*time.Minute, "zfs", "destroy", "-r", d.zvol()); err != nil && datasetExists(d.zvol()) {
		shareISCSI(d) // keep it as it was
		saveISCSI()
		fail(w, 400, plainZFS(o))
		return
	}
	withState(func(s *State) error {
		keep := []ISCSIDisk{}
		for _, x := range s.ISCSI {
			if x.Name != d.Name {
				keep = append(keep, x)
			}
		}
		s.ISCSI = keep
		return nil
	})
	ok(w, nil)
}

// iscsiOnPool tells which iSCSI disk is on a pool (a pool with one may not be removed).
func iscsiOnPool(pool string) string {
	for _, d := range readState().ISCSI {
		if d.Pool == pool {
			return d.Name
		}
	}
	return ""
}
