package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Smart struct {
	Passed     bool   `json:"passed"`
	Temp       int    `json:"temp"`
	Hours      int    `json:"hours"`
	Realloc    int    `json:"realloc"`
	Pending    int    `json:"pending"`
	Uncorrect  int    `json:"uncorrect"`
	WearPct    int    `json:"wearPct"` // NVMe/SSD used %
	Standby    bool   `json:"standby"`
	Supported  bool   `json:"supported"`
	TestStatus string `json:"testStatus"`
	Checked    int64  `json:"checked"`
}

type Part struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	FS    string `json:"fs"`
	Label string `json:"label"`
	UUID  string `json:"uuid"`
	Mount string `json:"mount"`
}

type Disk struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	ID     string `json:"id"` // stable /dev/disk/by-id path
	Size   int64  `json:"size"`
	Model  string `json:"model"`
	Serial string `json:"serial"`
	Type   string `json:"type"` // hdd, ssd, nvme, usb, virtual
	Tran   string `json:"tran"`
	Parts  []Part `json:"parts"`
	Usage  string `json:"usage"` // system, pool, mounted, free
	Pool   string `json:"pool"`
	Mount  string `json:"mount"`
	FS     string `json:"fs"`
	Smart  *Smart `json:"smart"`
}

type lsblkDev struct {
	Name        string     `json:"name"`
	Path        string     `json:"path"`
	Size        int64      `json:"size"`
	Model       string     `json:"model"`
	Serial      string     `json:"serial"`
	Type        string     `json:"type"`
	Rota        bool       `json:"rota"`
	Tran        string     `json:"tran"`
	Fstype      string     `json:"fstype"`
	Label       string     `json:"label"`
	UUID        string     `json:"uuid"`
	Mountpoint  string     `json:"mountpoint"`
	Mountpoints []string   `json:"mountpoints"`
	Children    []lsblkDev `json:"children"`
}

var (
	smartMu    sync.Mutex
	smartCache = map[string]*Smart{}
)

func byIDMap() map[string]string {
	out := map[string]string{}
	rank := map[string]int{}
	files, _ := os.ReadDir("/dev/disk/by-id")
	for _, f := range files {
		n := f.Name()
		if strings.Contains(n, "-part") {
			continue
		}
		target, err := filepath.EvalSymlinks("/dev/disk/by-id/" + n)
		if err != nil {
			continue
		}
		dev := filepath.Base(target)
		r := 5
		switch {
		case strings.HasPrefix(n, "ata-"), strings.HasPrefix(n, "nvme-") && !strings.HasPrefix(n, "nvme-eui") && !strings.HasPrefix(n, "nvme-nvme"):
			r = 1
		case strings.HasPrefix(n, "scsi-0"), strings.HasPrefix(n, "usb-"):
			r = 2
		case strings.HasPrefix(n, "scsi-"):
			r = 3
		case strings.HasPrefix(n, "wwn-"):
			r = 4
		}
		if old, ok := rank[dev]; !ok || r < old {
			rank[dev] = r
			out[dev] = "/dev/disk/by-id/" + n
		}
	}
	return out
}

func lsblk() []lsblkDev {
	o, err := run(10*time.Second, "lsblk", "-J", "-b", "-o", "NAME,PATH,SIZE,MODEL,SERIAL,TYPE,ROTA,TRAN,FSTYPE,LABEL,UUID,MOUNTPOINT,MOUNTPOINTS")
	if err != nil {
		return nil
	}
	var res struct {
		Blockdevices []lsblkDev `json:"blockdevices"`
	}
	json.Unmarshal([]byte(o), &res)
	return res.Blockdevices
}

func mountsOf(d lsblkDev) []string {
	var m []string
	for _, p := range d.Mountpoints {
		if p != "" {
			m = append(m, p)
		}
	}
	if len(m) == 0 && d.Mountpoint != "" {
		m = append(m, d.Mountpoint)
	}
	return m
}

// withChildren lists a device and everything on it, at every level.
func withChildren(d lsblkDev) []lsblkDev {
	out := []lsblkDev{d}
	for _, c := range d.Children {
		out = append(out, withChildren(c)...)
	}
	return out
}

func isSystemMount(m string) bool {
	return m == "/" || m == "/boot" || m == "/boot/efi" || m == "[SWAP]" || strings.HasPrefix(m, "/usr") || strings.HasPrefix(m, "/var")
}

func listDisks() []Disk {
	ids := byIDMap()
	members := poolMembers()
	imported := map[string]bool{}
	for _, pn := range members {
		imported[pn] = true
	}
	var out []Disk
	for _, d := range lsblk() {
		if d.Type != "disk" || strings.HasPrefix(d.Name, "zd") || d.Size == 0 {
			continue
		}
		disk := Disk{Name: d.Name, Path: d.Path, ID: ids[d.Name], Size: d.Size, Model: strings.TrimSpace(d.Model), Serial: d.Serial, Tran: d.Tran, Usage: "free"}
		if disk.ID == "" {
			disk.ID = d.Path
		}
		switch {
		case strings.HasPrefix(d.Name, "nvme"):
			disk.Type = "nvme"
		case d.Tran == "usb":
			disk.Type = "usb"
		case d.Rota:
			disk.Type = "hdd"
		default:
			disk.Type = "ssd"
		}
		if strings.Contains(strings.ToUpper(disk.Model), "QEMU") || strings.Contains(strings.ToUpper(disk.Model), "VIRTUAL") {
			disk.Type = "virtual"
		}
		// the partitions, and what is on top of them (LVM, RAID, encryption)
		all := withChildren(d)
		for _, p := range all {
			if p.Type != "disk" && p.Type != "part" && disk.Usage == "free" {
				disk.Usage, disk.FS = "mounted", p.Type // in use, also when it is not mounted itself
			}
			for _, m := range mountsOf(p) {
				if isSystemMount(m) {
					disk.Usage = "system"
				}
			}
			stale := p.Fstype == "zfs_member" && members[p.Name] == "" && members[d.Name] == "" && (p.Label == "" || imported[p.Label] || destroyedPool(p.Path))
			if stale && disk.Usage != "system" {
				disk.FS = "zfs (old)"
			} else if p.Fstype == "zfs_member" || members[p.Name] != "" {
				if disk.Usage != "system" {
					disk.Usage = "pool"
					if pn := members[p.Name]; pn != "" {
						disk.Pool = pn
					} else if p.Label != "" {
						disk.Pool = p.Label + " (not imported)"
					}
				}
			}
			if p.Type == "part" {
				mp := strings.Join(mountsOf(p), ", ")
				disk.Parts = append(disk.Parts, Part{Name: p.Name, Path: p.Path, Size: p.Size, FS: p.Fstype, Label: p.Label, UUID: p.UUID, Mount: mp})
			}
		}
		if disk.Usage == "free" || disk.Usage == "mounted" {
			for _, p := range all {
				if ms := mountsOf(p); len(ms) > 0 {
					disk.Usage = "mounted"
					disk.Mount = ms[0]
					disk.FS = p.Fstype
				} else if p.Fstype != "" && p.Fstype != "zfs_member" && disk.FS == "" {
					disk.FS = p.Fstype
				}
			}
		}
		disk.Smart = smartFor(d.Path, false)
		out = append(out, disk)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Usage == "system") != (out[j].Usage == "system") {
			return out[i].Usage == "system"
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// smartFor returns cached SMART data; refreshes in the background every 10 minutes.
// Sleeping disks are not woken up (smartctl -n standby).
func smartFor(dev string, force bool) *Smart {
	smartMu.Lock()
	s := smartCache[dev]
	smartMu.Unlock()
	if s == nil || force {
		s = readSmart(dev)
	} else if time.Since(time.Unix(s.Checked, 0)) > 10*time.Minute {
		go readSmart(dev)
	}
	return s
}

var reSelfTest = regexp.MustCompile(`"self_test":\s*\{\s*"status":\s*\{[^}]*"string":\s*"([^"]+)"`)

func readSmart(dev string) *Smart {
	o, _ := run(20*time.Second, "smartctl", "-j", "-a", "-n", "standby", dev)
	var j struct {
		SmartStatus *struct {
			Passed bool `json:"passed"`
		} `json:"smart_status"`
		Temperature struct {
			Current int `json:"current"`
		} `json:"temperature"`
		PowerOnTime struct {
			Hours int `json:"hours"`
		} `json:"power_on_time"`
		Attrs struct {
			Table []struct {
				ID  int `json:"id"`
				Raw struct {
					Value int `json:"value"`
				} `json:"raw"`
			} `json:"table"`
		} `json:"ata_smart_attributes"`
		NVMe *struct {
			PercentageUsed int `json:"percentage_used"`
		} `json:"nvme_smart_health_information_log"`
		Smartctl struct {
			ExitStatus int `json:"exit_status"`
		} `json:"smartctl"`
	}
	json.Unmarshal([]byte(o), &j)
	s := &Smart{Passed: true, Checked: time.Now().Unix()}
	if j.Smartctl.ExitStatus&2 != 0 && strings.Contains(o, "STANDBY") {
		s.Standby = true
		// keep previous values if we have them
		smartMu.Lock()
		if old := smartCache[dev]; old != nil {
			c := *old
			c.Standby = true
			c.Checked = s.Checked
			s = &c
		}
		smartCache[dev] = s
		smartMu.Unlock()
		return s
	}
	if j.SmartStatus != nil {
		s.Supported = true
		s.Passed = j.SmartStatus.Passed
	}
	s.Temp = j.Temperature.Current
	s.Hours = j.PowerOnTime.Hours
	for _, a := range j.Attrs.Table {
		switch a.ID {
		case 5:
			s.Realloc = a.Raw.Value
		case 197:
			s.Pending = a.Raw.Value
		case 198:
			s.Uncorrect = a.Raw.Value
		}
	}
	if j.NVMe != nil {
		s.WearPct = j.NVMe.PercentageUsed
	}
	if m := reSelfTest.FindStringSubmatch(o); m != nil {
		s.TestStatus = m[1]
	}
	smartMu.Lock()
	smartCache[dev] = s
	smartMu.Unlock()
	return s
}

func apiDisks(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("refresh") == "1" {
		for _, d := range lsblk() {
			if d.Type == "disk" {
				smartFor(d.Path, true)
			}
		}
	}
	ok(w, listDisks())
}

func findDisk(path string) (*Disk, error) {
	for _, d := range listDisks() {
		if d.Path == path || d.ID == path {
			dd := d
			return &dd, nil
		}
	}
	return nil, fmt.Errorf("disk not found")
}

func apiDiskWipe(w http.ResponseWriter, r *http.Request) {
	var req struct{ Disk string }
	if !decode(w, r, &req) {
		return
	}
	d, err := findDisk(req.Disk)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if d.Usage == "system" || (d.Usage == "pool" && !strings.Contains(d.Pool, "not imported")) || d.Usage == "mounted" {
		fail(w, 400, "this disk is in use ("+d.Usage+")")
		return
	}
	if err := wipeDisk(d.Path); err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, nil)
}

var (
	destroyedMu   sync.Mutex
	destroyedPart = map[string]bool{} // partition -> its pool was deleted
	destroyedAt   time.Time
)

// destroyedPool tells that the ZFS pool on this partition was deleted: the disk is free again.
func destroyedPool(part string) bool {
	destroyedMu.Lock()
	defer destroyedMu.Unlock()
	if time.Since(destroyedAt) > time.Minute {
		destroyedPart, destroyedAt = map[string]bool{}, time.Now()
	}
	v, known := destroyedPart[part]
	if !known {
		o, _ := run(10*time.Second, "zdb", "-l", part)
		v = reDestroyed.MatchString(o)
		destroyedPart[part] = v
	}
	return v
}

func forgetDestroyed() {
	destroyedMu.Lock()
	destroyedAt = time.Time{}
	destroyedMu.Unlock()
}

var reDestroyed = regexp.MustCompile(`(?m)^ {4}state: 2$`)

func wipeDisk(dev string) error {
	for _, p := range lsblk() {
		if p.Path == dev {
			for _, c := range p.Children {
				run(10*time.Second, "zpool", "labelclear", "-f", c.Path)
				run(10*time.Second, "wipefs", "-a", c.Path)
			}
		}
	}
	run(10*time.Second, "zpool", "labelclear", "-f", dev)
	if o, err := run(30*time.Second, "wipefs", "-a", dev); err != nil {
		return fmt.Errorf("wipefs: %s", o)
	}
	run(30*time.Second, "dd", "if=/dev/zero", "of="+dev, "bs=1M", "count=8", "conv=fsync")
	run(10*time.Second, "partprobe", dev)
	run(10*time.Second, "udevadm", "settle")
	return nil
}

var reLabel = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,15}$`)

// apiDiskFormat formats a single disk with ext4/xfs/btrfs and mounts it under /mnt/<label>.
func apiDiskFormat(w http.ResponseWriter, r *http.Request) {
	var req struct{ Disk, FS, Label string }
	if !decode(w, r, &req) {
		return
	}
	if !reLabel.MatchString(req.Label) {
		fail(w, 400, "name: letters, numbers, - and _ (max 16)")
		return
	}
	if req.FS != "ext4" && req.FS != "xfs" && req.FS != "btrfs" {
		fail(w, 400, "unknown file system")
		return
	}
	d, err := findDisk(req.Disk)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if d.Usage != "free" {
		fail(w, 400, "disk is in use, wipe it first")
		return
	}
	mnt := "/mnt/" + req.Label
	if _, err := os.Stat(mnt); err == nil {
		if ents, _ := os.ReadDir(mnt); len(ents) > 0 {
			fail(w, 400, "this name is already taken")
			return
		}
	}
	j := startJob("Format "+d.Name+" as "+req.FS, func(j *Job) error {
		if err := wipeDisk(d.Path); err != nil {
			return err
		}
		if err := j.exec("parted", "-s", d.Path, "mklabel", "gpt", "mkpart", req.Label, "1MiB", "100%"); err != nil {
			return err
		}
		run(10*time.Second, "udevadm", "settle")
		part := ""
		for _, p := range lsblk() {
			if p.Path == d.Path && len(p.Children) > 0 {
				part = p.Children[0].Path
			}
		}
		if part == "" {
			return fmt.Errorf("partition not found")
		}
		var mk []string
		switch req.FS {
		case "ext4":
			mk = []string{"mkfs.ext4", "-F", "-L", req.Label, "-m", "1", part}
		case "xfs":
			mk = []string{"mkfs.xfs", "-f", "-L", req.Label, part}
		case "btrfs":
			mk = []string{"mkfs.btrfs", "-f", "-L", req.Label, part}
		}
		if err := j.exec(mk[0], mk[1:]...); err != nil {
			return err
		}
		run(10*time.Second, "udevadm", "settle")
		uuid, _ := run(5*time.Second, "blkid", "-s", "UUID", "-o", "value", part)
		if uuid == "" {
			return fmt.Errorf("no UUID")
		}
		os.MkdirAll(mnt, 0755)
		if err := addFstab(uuid, mnt, req.FS); err != nil {
			return err
		}
		if err := j.exec("mount", mnt); err != nil {
			return err
		}
		os.Chmod(mnt, 0777)
		err := withState(func(s *State) error {
			s.Mounts = append(s.Mounts, Mount{UUID: uuid, FS: req.FS, Label: req.Label, Path: mnt, Device: d.ID})
			return nil
		})
		protectMounts()
		return err
	})
	ok(w, j)
}

func addFstab(uuid, mnt, fs string) error {
	b, err := os.ReadFile("/etc/fstab")
	if err != nil && !os.IsNotExist(err) {
		return err // never replace a file that could not be read
	}
	if strings.Contains(string(b), "UUID="+uuid) {
		return nil
	}
	os.WriteFile("/etc/fstab.bak-nasos", b, 0644)
	opts := "defaults,nofail,noatime"
	line := fmt.Sprintf("UUID=%s %s %s %s 0 2 # nasos\n", uuid, mnt, fs, opts)
	s := string(b)
	if !strings.HasSuffix(s, "\n") && s != "" {
		s += "\n"
	}
	err = writeFileAtomic("/etc/fstab", []byte(s+line), 0644)
	run(5*time.Second, "systemctl", "daemon-reload")
	return err
}

func removeFstab(uuid string) {
	b, err := os.ReadFile("/etc/fstab")
	if err != nil {
		return // never replace a file that could not be read
	}
	var keep []string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "UUID="+uuid+" ") {
			continue
		}
		keep = append(keep, l)
	}
	writeFileAtomic("/etc/fstab", []byte(strings.Join(keep, "\n")), 0644)
	run(5*time.Second, "systemctl", "daemon-reload")
}

// apiDiskUnmount removes a single-disk mount made by us (data stays on the disk).
func apiDiskUnmount(w http.ResponseWriter, r *http.Request) {
	var req struct{ Path string }
	if !decode(w, r, &req) {
		return
	}
	var m *Mount
	for _, x := range readState().Mounts {
		if x.Path == req.Path {
			mm := x
			m = &mm
		}
	}
	if m == nil {
		fail(w, 400, "not a disk managed here")
		return
	}
	for _, s := range readState().Shares {
		if s.Path == m.Path || strings.HasPrefix(s.Path, m.Path+"/") {
			fail(w, 400, "share "+s.Name+" uses this disk, remove it first")
			return
		}
	}
	if o, err := run(30*time.Second, "umount", m.Path); err != nil && !strings.Contains(o, "not mounted") {
		fail(w, 400, o)
		return
	}
	removeFstab(m.UUID)
	withState(func(s *State) error {
		var keep []Mount
		for _, x := range s.Mounts {
			if x.Path != m.Path {
				keep = append(keep, x)
			}
		}
		s.Mounts = keep
		return nil
	})
	removeMountFolder(m.Path)
	ok(w, nil)
}

func apiSmartTest(w http.ResponseWriter, r *http.Request) {
	var req struct{ Disk, Kind string }
	if !decode(w, r, &req) {
		return
	}
	if req.Kind != "short" && req.Kind != "long" {
		fail(w, 400, "kind must be short or long")
		return
	}
	d, err := findDisk(req.Disk)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	o, err := run(30*time.Second, "smartctl", "-t", req.Kind, d.Path)
	if err != nil && !strings.Contains(o, "Testing has begun") {
		fail(w, 400, lastLines(o, 3))
		return
	}
	ok(w, nil)
}

func lastLines(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}
