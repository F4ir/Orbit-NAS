package main

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Features tells the web UI what this system can do.
// On a computer, server or VM everything is on. In a container the host
// (for example Proxmox) owns the disks, so disk/ZFS/network pages are hidden.
type Features struct {
	Mode    string `json:"mode"` // machine, vm, container
	Virt    string `json:"virt"` // kvm, lxc, docker, none ...
	ZFS     bool   `json:"zfs"`
	Disks   bool   `json:"disks"`
	NFS     bool   `json:"nfs"`
	Network bool   `json:"network"` // may change IP settings
	Docker  bool   `json:"docker"`
	Power   bool   `json:"power"`
	VMs     bool   `json:"vms"`
}

var (
	featMu   sync.Mutex
	featVal  *Features
	featTime time.Time
)

func detectVirt() (container, vm string) {
	c, _ := run(5*time.Second, "systemd-detect-virt", "--container")
	v, _ := run(5*time.Second, "systemd-detect-virt", "--vm")
	return strings.TrimSpace(c), strings.TrimSpace(v)
}

func unitExists(u string) bool {
	for _, d := range []string{"/etc/systemd/system/", "/usr/lib/systemd/system/", "/lib/systemd/system/", "/run/systemd/system/"} {
		if _, err := os.Stat(d + u); err == nil {
			return true
		}
	}
	return false
}

func features() Features {
	featMu.Lock()
	defer featMu.Unlock()
	if featVal != nil && time.Since(featTime) < 30*time.Second {
		return *featVal
	}
	c, v := detectVirt()
	f := Features{Mode: "machine", Virt: "none", Power: true}
	if c != "" && c != "none" {
		f.Mode, f.Virt = "container", c
	} else if v != "" && v != "none" {
		f.Mode, f.Virt = "vm", v
	}
	inCT := f.Mode == "container"
	f.ZFS = zfsAvailable()
	if f.ZFS {
		if _, err := run(10*time.Second, "zpool", "list", "-H"); err != nil {
			f.ZFS = false
		}
	}
	f.Disks = !inCT
	f.Network = !inCT
	f.NFS = unitExists("nfs-server.service") && !inCT
	f.Docker = unitExists("docker.service")
	f.VMs = !inCT
	featVal, featTime = &f, time.Now()
	return f
}

// ---------- folders view (used in a container) ----------

type Volume struct {
	Path     string `json:"path"`
	Source   string `json:"source"`
	FS       string `json:"fs"`
	Size     int64  `json:"size"`
	Used     int64  `json:"used"`
	Free     int64  `json:"free"`
	Writable bool   `json:"writable"`
	Owner    string `json:"owner"`
	Root     bool   `json:"root"` // the container's own disk
}

func statVol(p string) (size, used, free int64) {
	var s syscall.Statfs_t
	if syscall.Statfs(p, &s) != nil {
		return
	}
	bs := int64(s.Bsize)
	size = int64(s.Blocks) * bs
	free = int64(s.Bavail) * bs
	used = size - int64(s.Bfree)*bs
	return
}

func writable(p string) bool {
	f, err := os.CreateTemp(p, ".nas-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

func listVolumes() []Volume {
	out := []Volume{}
	b, _ := os.ReadFile("/proc/self/mountinfo")
	seen := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) < 10 {
			continue
		}
		mp := strings.ReplaceAll(f[4], `\040`, " ")
		sep := 6
		for sep < len(f) && f[sep] != "-" {
			sep++
		}
		if sep+2 >= len(f) {
			continue
		}
		fs, src := f[sep+1], f[sep+2]
		if !(mp == "/mnt" || strings.HasPrefix(mp, "/mnt/")) || seen[mp] {
			continue
		}
		seen[mp] = true
		v := Volume{Path: mp, Source: src, FS: fs}
		v.Size, v.Used, v.Free = statVol(mp)
		v.Writable = writable(mp)
		if st, err := os.Stat(mp); err == nil {
			if sys, ok := st.Sys().(*syscall.Stat_t); ok && sys.Uid == 65534 {
				v.Owner = "nobody"
			}
		}
		out = append(out, v)
	}
	// plain folders in /mnt on the container's own disk
	ents, _ := os.ReadDir("/mnt")
	for _, e := range ents {
		p := "/mnt/" + e.Name()
		if !e.IsDir() || seen[p] {
			continue
		}
		v := Volume{Path: p, Source: "/", Root: true}
		v.Size, v.Used, v.Free = statVol(p)
		v.Writable = writable(p)
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func apiVolumes(w http.ResponseWriter, r *http.Request) {
	root := Volume{Path: "/", Root: true}
	root.Size, root.Used, root.Free = statVol("/")
	ok(w, map[string]any{"volumes": listVolumes(), "root": root, "features": features(), "hostname": hostname()})
}

// apiFolderCreate makes a folder under /mnt (on the container's own disk or a mount).
func apiFolderCreate(w http.ResponseWriter, r *http.Request) {
	var req struct{ Path string }
	if !decode(w, r, &req) {
		return
	}
	p := cleanMnt(req.Path)
	if p == "" || p == "/mnt" {
		fail(w, 400, "the folder must be on a pool or disk (under /mnt)")
		return
	}
	if err := os.MkdirAll(p, 0777); err != nil {
		fail(w, 400, err.Error())
		return
	}
	os.Chmod(p, 0777)
	ok(w, nil)
}

func cleanMnt(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || hasCtl(p) {
		return ""
	}
	c := "/" + strings.Trim(p, "/")
	c = strings.ReplaceAll(c, "//", "/")
	if strings.Contains(c, "/../") || strings.HasSuffix(c, "/..") {
		return ""
	}
	if c != "/mnt" && !strings.HasPrefix(c, "/mnt/") {
		return ""
	}
	return c
}

func listVolumesIfCT() []Volume {
	if features().Disks {
		return []Volume{}
	}
	return listVolumes()
}

// hasCtl reports control characters (newlines, tabs, ...) that could break config files.
func hasCtl(s string) bool {
	for _, r := range s {
		if r < 32 || r == 127 {
			return true
		}
	}
	return false
}

// onDataDisk is false when a NEW folder would end up on the system disk
// (for example because a pool is not mounted). In a container that is fine.
func onDataDisk(p string) bool {
	if !features().Disks {
		return true
	}
	cur := p
	for {
		if _, err := os.Stat(cur); err == nil {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		cur = parent
	}
	var a, b syscall.Stat_t
	if syscall.Stat(cur, &a) != nil || syscall.Stat("/", &b) != nil {
		return false
	}
	return a.Dev != b.Dev
}
