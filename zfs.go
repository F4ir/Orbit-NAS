package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type VDev struct {
	Name     string  `json:"name"`
	Path     string  `json:"path"`
	Disk     string  `json:"disk"` // sdb etc
	State    string  `json:"state"`
	Read     string  `json:"read"`
	Write    string  `json:"write"`
	Cksum    string  `json:"cksum"`
	Note     string  `json:"note"`
	Children []*VDev `json:"children"`
	level    int
}

type Pool struct {
	Name     string  `json:"name"`
	Size     int64   `json:"size"`
	Alloc    int64   `json:"alloc"`
	Free     int64   `json:"free"`
	Frag     int     `json:"frag"`
	Health   string  `json:"health"`
	Used     int64   `json:"used"`  // dataset level used
	Avail    int64   `json:"avail"` // dataset level available (after redundancy)
	Mount    string  `json:"mount"`
	Scan     string  `json:"scan"`
	Errors   string  `json:"errors"`
	Status   string  `json:"status"`
	Action   string  `json:"action"`
	Layout   string  `json:"layout"`
	Tree     []*VDev `json:"tree"`
	Compress string  `json:"compress"`
	Ratio    string  `json:"ratio"`
}

var rePool = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,30}$`)
var reDataset = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,30}(/[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,60})*$`)
var reSnapName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,60}$`)

var rePart = regexp.MustCompile(`-part\d+$`)
var rePartP = regexp.MustCompile(`p\d+$`)
var reZpoolLine = regexp.MustCompile(`^\s*(pool|state|status|action|scan|config|errors|see|remove):\s?(.*)$`)
var reDockerDS = regexp.MustCompile(`/[0-9a-f]{64}`)
var reDigits = regexp.MustCompile(`^\d+$`)

// reservedPool: names that zpool uses itself, or that look like a part of a pool.
func reservedPool(n string) bool {
	for _, x := range []string{"mirror", "raidz", "draid", "spare", "replacing", "indirect"} {
		if strings.HasPrefix(n, x) {
			return true
		}
	}
	switch n {
	case "log", "logs", "cache", "special", "dedup", "stripe":
		return true
	}
	return rePoolC.MatchString(n)
}

var rePoolC = regexp.MustCompile(`^c\d`) // zpool does not allow c0, c1...

func zfsAvailable() bool {
	_, err := os.Stat("/dev/zfs")
	return err == nil
}

func atoi64(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }

func listPools() []Pool {
	if !zfsAvailable() {
		return []Pool{}
	}
	o, err := run(15*time.Second, "zpool", "list", "-Hp", "-o", "name,size,alloc,free,frag,health")
	if err != nil {
		return []Pool{}
	}
	pools := []Pool{}
	for _, l := range strings.Split(o, "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 6 {
			continue
		}
		frag, _ := strconv.Atoi(strings.TrimSuffix(f[4], "%"))
		p := Pool{Name: f[0], Size: atoi64(f[1]), Alloc: atoi64(f[2]), Free: atoi64(f[3]), Frag: frag, Health: f[5]}
		if d, err := run(10*time.Second, "zfs", "get", "-Hp", "-o", "value", "used,available,mountpoint,compression,compressratio", p.Name); err == nil {
			v := strings.Split(d, "\n")
			if len(v) >= 5 {
				p.Used, p.Avail, p.Mount, p.Compress, p.Ratio = atoi64(v[0]), atoi64(v[1]), v[2], v[3], v[4]
			}
		}
		poolStatus(&p)
		pools = append(pools, p)
	}
	return pools
}

func poolStatus(p *Pool) {
	o, _ := run(15*time.Second, "zpool", "status", "-P", p.Name)
	section := ""
	var stack []*VDev
	var cur strings.Builder
	flush := func() {
		v := strings.TrimSpace(cur.String())
		switch section {
		case "scan":
			p.Scan = v
		case "errors":
			p.Errors = v
		case "status":
			p.Status = v
		case "action":
			p.Action = v
		}
		cur.Reset()
	}
	for _, l := range strings.Split(o, "\n") {
		trim := strings.TrimSpace(l)
		if m := reZpoolLine.FindStringSubmatch(l); m != nil && !strings.HasPrefix(l, "\t") {
			flush()
			section = m[1]
			cur.WriteString(m[2])
			continue
		}
		if section == "config" {
			if trim == "" || strings.HasPrefix(trim, "NAME") {
				continue
			}
			// zpool uses a tab then 2 spaces per level
			row := strings.TrimLeft(l, "\t")
			lvl := (len(row) - len(strings.TrimLeft(row, " "))) / 2
			f := strings.Fields(trim)
			v := &VDev{Name: f[0], level: lvl}
			if len(f) >= 5 {
				v.State, v.Read, v.Write, v.Cksum = f[1], f[2], f[3], f[4]
				v.Note = strings.Join(f[5:], " ")
			} else if len(f) >= 2 {
				v.State = f[1]
				v.Note = strings.Join(f[2:], " ")
			}
			if strings.HasPrefix(v.Name, "/dev/") {
				v.Path = v.Name
				if t, err := filepath.EvalSymlinks(v.Name); err == nil {
					v.Disk = wholeDisk(filepath.Base(t))
				}
				v.Name = prettyDev(v.Name)
			}
			for len(stack) > 0 && stack[len(stack)-1].level >= lvl {
				stack = stack[:len(stack)-1]
			}
			if lvl == 0 {
				// the pool itself, or "logs"/"cache"/"spares"
				if v.Name == p.Name {
					stack = []*VDev{v}
					continue
				}
				p.Tree = append(p.Tree, v)
				stack = []*VDev{v}
				continue
			}
			if len(stack) == 0 || (len(stack) == 1 && stack[0].Name == p.Name) {
				p.Tree = append(p.Tree, v)
			} else {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, v)
			}
			stack = append(stack, v)
			continue
		}
		cur.WriteString(" " + trim)
	}
	flush()
	// layout summary like "2 x mirror" or "raidz1 (4 disks)"
	var parts []string
	for _, v := range p.Tree {
		kind := strings.SplitN(v.Name, "-", 2)[0]
		switch kind {
		case "mirror", "raidz1", "raidz2", "raidz3", "draid1", "draid2", "draid3":
			parts = append(parts, fmt.Sprintf("%s (%d)", kind, len(v.Children)))
		case "logs", "cache", "spares", "special", "dedup":
		default:
			parts = append(parts, "disk")
		}
	}
	p.Layout = summarizeLayout(parts)
}

func summarizeLayout(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	cnt := map[string]int{}
	var order []string
	for _, p := range parts {
		if cnt[p] == 0 {
			order = append(order, p)
		}
		cnt[p]++
	}
	var out []string
	for _, p := range order {
		if p == "disk" {
			if cnt[p] == 1 {
				out = append(out, "single disk")
			} else {
				out = append(out, fmt.Sprintf("stripe (%d)", cnt[p]))
			}
			continue
		}
		if cnt[p] > 1 {
			out = append(out, fmt.Sprintf("%d x %s", cnt[p], p))
		} else {
			out = append(out, p)
		}
	}
	return strings.Join(out, " + ")
}

func prettyDev(p string) string {
	return rePart.ReplaceAllString(filepath.Base(p), "")
}

// wholeDisk gives the disk of a partition: sda1 -> sda, nvme0n1p2 -> nvme0n1.
func wholeDisk(dev string) string {
	if strings.HasPrefix(dev, "nvme") || strings.HasPrefix(dev, "mmcblk") {
		return rePartP.ReplaceAllString(dev, "")
	}
	return strings.TrimRight(dev, "0123456789")
}

// poolMembers maps kernel names (sdb, sdb1) to the pool that uses them.
func poolMembers() map[string]string {
	out := map[string]string{}
	if !zfsAvailable() {
		return out
	}
	o, err := run(15*time.Second, "zpool", "status", "-P")
	if err != nil {
		return out
	}
	pool := ""
	for _, l := range strings.Split(o, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "pool:") {
			pool = strings.TrimSpace(t[5:])
		}
		if strings.HasPrefix(t, "/dev/") {
			dev := strings.Fields(t)[0]
			if real, err := filepath.EvalSymlinks(dev); err == nil {
				b := filepath.Base(real)
				out[b] = pool
				out[wholeDisk(b)] = pool
			}
		}
	}
	return out
}

func apiPools(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{"zfs": zfsAvailable(), "pools": listPools()})
}

type vdevReq struct {
	Type  string   `json:"type"` // stripe, mirror, raidz1, raidz2, raidz3
	Disks []string `json:"disks"`
}

type poolReq struct {
	Name        string    `json:"name"`
	VDevs       []vdevReq `json:"vdevs"`
	Cache       []string  `json:"cache"`
	Log         []string  `json:"log"`
	Spare       []string  `json:"spare"`
	Compression string    `json:"compression"`
	Ashift      int       `json:"ashift"`
	Atime       bool      `json:"atime"`
	Force       bool      `json:"force"`
	Password    string    `json:"password"` // encrypt the whole pool
	KeepKey     bool      `json:"keepKey"`  // open by itself after a restart
}

var minDisks = map[string]int{"stripe": 1, "mirror": 2, "raidz1": 3, "raidz2": 4, "raidz3": 5}

// checkFreeDisks returns the stable ids of disks that may be used for a new pool.
func checkFreeDisks(ids []string, used map[string]bool) ([]string, error) {
	disks := listDisks()
	var out []string
	for _, id := range ids {
		found := false
		for _, d := range disks {
			if d.ID == id || d.Path == id {
				found = true
				if d.Usage != "free" {
					return nil, fmt.Errorf("%s is in use (%s)", d.Name, d.Usage)
				}
				if used[d.ID] {
					return nil, fmt.Errorf("%s is selected twice", d.Name)
				}
				used[d.ID] = true
				out = append(out, d.ID)
			}
		}
		if !found {
			return nil, fmt.Errorf("disk %s not found", id)
		}
	}
	return out, nil
}

func vdevArgs(vs []vdevReq, used map[string]bool) ([]string, error) {
	var args []string
	for _, v := range vs {
		min, okT := minDisks[v.Type]
		if !okT {
			return nil, fmt.Errorf("unknown layout %q", v.Type)
		}
		if len(v.Disks) < min {
			return nil, fmt.Errorf("%s needs at least %d disks", v.Type, min)
		}
		ids, err := checkFreeDisks(v.Disks, used)
		if err != nil {
			return nil, err
		}
		if v.Type != "stripe" {
			args = append(args, v.Type)
		}
		args = append(args, ids...)
	}
	return args, nil
}

func apiPoolCreate(w http.ResponseWriter, r *http.Request) {
	var req poolReq
	if !decode(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if !rePool.MatchString(req.Name) {
		fail(w, 400, "invalid pool name")
		return
	}
	if reservedPool(req.Name) {
		fail(w, 400, "this name is reserved")
		return
	}
	if len(req.VDevs) == 0 {
		fail(w, 400, "choose at least one disk")
		return
	}
	if poolExists(req.Name) {
		fail(w, 400, "a pool with this name exists")
		return
	}
	used := map[string]bool{}
	vargs, err := vdevArgs(req.VDevs, used)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	extra := func(kind string, ids []string) error {
		if len(ids) == 0 {
			return nil
		}
		x, err := checkFreeDisks(ids, used)
		if err != nil {
			return err
		}
		vargs = append(vargs, kind)
		vargs = append(vargs, x...)
		return nil
	}
	if err := extra("cache", req.Cache); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if len(req.Log) >= 2 {
		x, err := checkFreeDisks(req.Log, used)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		vargs = append(vargs, "log", "mirror")
		vargs = append(vargs, x...)
	} else if err := extra("log", req.Log); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := extra("spare", req.Spare); err != nil {
		fail(w, 400, err.Error())
		return
	}
	comp := req.Compression
	switch comp {
	case "", "lz4":
		comp = "lz4"
	case "zstd", "off", "gzip", "zstd-fast":
	default:
		fail(w, 400, "unknown compression")
		return
	}
	ashift := req.Ashift
	if ashift == 0 {
		ashift = 12
	}
	if ashift < 9 || ashift > 16 {
		fail(w, 400, "ashift must be 9-16")
		return
	}
	atime := "off"
	if req.Atime {
		atime = "on"
	}
	args := []string{"create", "-o", fmt.Sprintf("ashift=%d", ashift), "-o", "autotrim=on",
		"-O", "compression=" + comp, "-O", "atime=" + atime, "-O", "xattr=sa", "-O", "acltype=posixacl",
		"-O", "aclinherit=passthrough", "-O", "dnodesize=auto", "-m", "/mnt/" + req.Name}
	if req.Password != "" {
		if err := validPassphrase(req.Password); err != nil {
			fail(w, 400, err.Error())
			return
		}
		args = append(args, cryptArgs("-O")...)
	}
	if req.Force {
		args = append(args, "-f")
	}
	args = append(args, req.Name)
	args = append(args, vargs...)
	j := startJob("Create pool "+req.Name, func(j *Job) error {
		if req.Password == "" {
			if err := j.exec("zpool", args...); err != nil {
				return err
			}
		} else {
			j.line("$ zpool " + strings.Join(args, " "))
			if o, err := runIn(5*time.Minute, req.Password+"\n", "zpool", args...); err != nil {
				j.line(o)
				return errPlain(plainZFS(o))
			}
			if req.KeepKey {
				if err := keepKey(req.Name, req.Password, true); err != nil {
					j.line("the pool is made, but it does not open by itself after a restart: " + err.Error())
				}
			}
		}
		os.Chmod("/mnt/"+req.Name, 0777)
		protectMounts()
		return nil
	})
	ok(w, j)
}

func apiPoolAddVdev(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Pool string  `json:"pool"`
		Kind string  `json:"kind"` // data, cache, log, spare
		VDev vdevReq `json:"vdev"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !poolExists(req.Pool) {
		fail(w, 400, "unknown pool")
		return
	}
	used := map[string]bool{}
	var args []string
	switch req.Kind {
	case "data", "":
		a, err := vdevArgs([]vdevReq{req.VDev}, used)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		// one weak group makes the whole pool weak
		p := Pool{Name: req.Pool}
		poolStatus(&p)
		if mayBreak(req.VDev.Type, len(req.VDev.Disks)) < p.mayBreak() {
			fail(w, 400, "use the same protection as the rest of the pool")
			return
		}
		args = append([]string{"-f"}, a...) // also another number of disks than the other groups
	case "cache", "log", "spare":
		ids, err := checkFreeDisks(req.VDev.Disks, used)
		if err != nil || len(ids) == 0 {
			fail(w, 400, "choose disks")
			return
		}
		args = append([]string{req.Kind}, ids...)
		if req.Kind == "log" && len(ids) >= 2 {
			args = append([]string{"log", "mirror"}, ids...)
		}
	default:
		fail(w, 400, "unknown kind")
		return
	}
	cmd := []string{"add", req.Pool}
	if args[0] == "-f" {
		cmd, args = []string{"add", "-f", req.Pool}, args[1:]
	}
	o, err := run(2*time.Minute, "zpool", append(cmd, args...)...)
	if err != nil {
		fail(w, 400, plainZFS(o))
		return
	}
	ok(w, nil)
}

// mayBreak: how many disks of a group may break.
func mayBreak(kind string, disks int) int {
	switch kind {
	case "mirror":
		return disks - 1
	case "raidz1", "draid1":
		return 1
	case "raidz2", "draid2":
		return 2
	case "raidz3", "draid3":
		return 3
	}
	return 0
}

// mayBreak of a pool: that of its weakest group, at most 1 for mirrors.
func (p *Pool) mayBreak() int {
	min := -1
	for _, v := range p.Tree {
		kind := strings.SplitN(v.Name, "-", 2)[0]
		switch kind {
		case "logs", "cache", "spares", "special", "dedup":
			continue
		}
		n := mayBreak(kind, len(v.Children))
		if kind == "mirror" && n > 1 {
			n = 1
		}
		if min < 0 || n < min {
			min = n
		}
	}
	if min < 0 {
		return 0
	}
	return min
}

func apiPoolReplace(w http.ResponseWriter, r *http.Request) {
	var req struct{ Pool, Old, New, Action string }
	if !decode(w, r, &req) {
		return
	}
	if !poolExists(req.Pool) {
		fail(w, 400, "unknown pool")
		return
	}
	if !strings.HasPrefix(req.Old, "/dev/") && !reDigits.MatchString(req.Old) {
		fail(w, 400, "bad device")
		return
	}
	var o string
	var err error
	switch req.Action {
	case "replace":
		ids, e := checkFreeDisks([]string{req.New}, map[string]bool{})
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		o, err = run(time.Minute, "zpool", "replace", "-f", req.Pool, req.Old, ids[0])
	case "offline":
		o, err = run(time.Minute, "zpool", "offline", req.Pool, req.Old)
	case "online":
		o, err = run(time.Minute, "zpool", "online", req.Pool, req.Old)
	case "detach":
		o, err = run(time.Minute, "zpool", "detach", req.Pool, req.Old)
	case "remove":
		o, err = run(time.Minute, "zpool", "remove", req.Pool, req.Old)
	case "attach": // make a single disk into a mirror
		ids, e := checkFreeDisks([]string{req.New}, map[string]bool{})
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		o, err = run(time.Minute, "zpool", "attach", "-f", req.Pool, req.Old, ids[0])
	default:
		fail(w, 400, "unknown action")
		return
	}
	if err != nil {
		fail(w, 400, plainZFS(o))
		return
	}
	if req.Action == "remove" || req.Action == "detach" {
		run(30*time.Second, "zpool", "labelclear", "-f", req.Old)
		run(30*time.Second, "zpool", "labelclear", "-f", req.Old+"-part1")
	}
	ok(w, nil)
}

func poolExists(name string) bool {
	if !zfsAvailable() || !rePool.MatchString(name) {
		return false
	}
	_, err := run(15*time.Second, "zpool", "list", "-H", "-o", "name", name)
	return err == nil
}

func apiPoolAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ Pool, Action, Confirm string }
	if !decode(w, r, &req) {
		return
	}
	if !poolExists(req.Pool) {
		fail(w, 400, "unknown pool")
		return
	}
	var args []string
	switch req.Action {
	case "scrub":
		args = []string{"scrub", req.Pool}
	case "scrub-stop":
		args = []string{"scrub", "-s", req.Pool}
	case "scrub-pause":
		args = []string{"scrub", "-p", req.Pool}
	case "clear":
		args = []string{"clear", req.Pool}
	case "trim":
		args = []string{"trim", req.Pool}
	case "upgrade":
		args = []string{"upgrade", req.Pool}
	case "export", "destroy":
		if req.Confirm != req.Pool {
			fail(w, 400, "type the pool name to confirm")
			return
		}
		for _, s := range readState().Shares {
			if strings.HasPrefix(s.Path, "/mnt/"+req.Pool+"/") || s.Path == "/mnt/"+req.Pool {
				fail(w, 400, "share "+s.Name+" is on this pool, remove it first")
				return
			}
		}
		if n := iscsiOnPool(req.Pool); n != "" {
			fail(w, 400, "iSCSI disk "+n+" is on this pool, remove it first")
			return
		}
		stopAppsOn("/mnt/" + req.Pool)
		if req.Action == "export" {
			args = []string{"export", req.Pool}
		} else {
			args = []string{"destroy", "-f", req.Pool}
		}
	default:
		fail(w, 400, "unknown action")
		return
	}
	mnt := ""
	if req.Action == "export" || req.Action == "destroy" {
		mnt, _ = run(10*time.Second, "zfs", "get", "-H", "-o", "value", "mountpoint", req.Pool)
	}
	o, err := run(5*time.Minute, "zpool", args...)
	if err != nil {
		fail(w, 400, plainZFS(o))
		return
	}
	// the empty mount folder stays behind on the system disk: remove it (only when empty)
	removeMountFolder(mnt)
	forgetDestroyed()
	if req.Action == "destroy" {
		dropSnapTasks(req.Pool)
		forgetKeys(req.Pool)
	}
	ok(w, nil)
}

type importable struct {
	Name  string `json:"name"`
	ID    string `json:"id"`
	State string `json:"state"`
	Info  string `json:"info"`
}

func apiPoolsImportable(w http.ResponseWriter, r *http.Request) {
	o, _ := run(time.Minute, "zpool", "import", "-d", "/dev/disk/by-id")
	var out []importable
	var cur *importable
	for _, l := range strings.Split(o, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "pool:"):
			if cur != nil {
				out = append(out, *cur)
			}
			cur = &importable{Name: strings.TrimSpace(t[5:])}
		case cur != nil && strings.HasPrefix(t, "id:"):
			cur.ID = strings.TrimSpace(t[3:])
		case cur != nil && strings.HasPrefix(t, "state:"):
			cur.State = strings.TrimSpace(t[6:])
		case cur != nil && strings.HasPrefix(t, "status:"):
			cur.Info = strings.TrimSpace(t[7:])
		}
	}
	if cur != nil {
		out = append(out, *cur)
	}
	if out == nil {
		out = []importable{}
	}
	ok(w, out)
}

func apiPoolImport(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, NewName string }
	if !decode(w, r, &req) {
		return
	}
	if !reDigits.MatchString(req.ID) {
		fail(w, 400, "bad id")
		return
	}
	args := []string{"import", "-d", "/dev/disk/by-id", "-f", req.ID}
	if req.NewName != "" {
		if !rePool.MatchString(req.NewName) || reservedPool(req.NewName) {
			fail(w, 400, "invalid pool name")
			return
		}
		if poolExists(req.NewName) {
			fail(w, 400, "a pool with this name exists")
			return
		}
		args = append(args, req.NewName)
	}
	j := startJob("Import pool", func(j *Job) error {
		if err := j.exec("zpool", args...); err != nil {
			return err
		}
		o, _ := run(10*time.Second, "zpool", "list", "-H", "-o", "guid,name")
		for _, l := range strings.Split(o, "\n") {
			f := strings.Fields(l)
			if len(f) != 2 || f[0] != req.ID {
				continue
			}
			// a pool of another system is often mounted on /name: only /mnt can be used here.
			// A pool that got a new name gets a folder with that name too.
			m, _ := run(10*time.Second, "zfs", "get", "-H", "-o", "value", "mountpoint", f[1])
			if up := filepath.Dir(m); m == "/"+f[1] || (req.NewName != "" && m != "/mnt/"+f[1] && (up == "/" || up == "/mnt")) {
				if err := j.exec("zfs", "set", "mountpoint=/mnt/"+f[1], f[1]); err != nil {
					return err
				}
				removeMountFolder(m)
				os.Remove(m) // only when it is empty
			}
		}
		protectMounts()
		return nil
	})
	ok(w, j)
}

// ---------- datasets ----------

type Dataset struct {
	Name        string `json:"name"`
	Pool        string `json:"pool"`
	Used        int64  `json:"used"`
	Avail       int64  `json:"avail"`
	Refer       int64  `json:"refer"`
	Mount       string `json:"mount"`
	Compression string `json:"compression"`
	Ratio       string `json:"ratio"`
	Quota       int64  `json:"quota"`
	Reserv      int64  `json:"reservation"`
	Recordsize  int64  `json:"recordsize"`
	Atime       string `json:"atime"`
	Sync        string `json:"sync"`
	Snapshots   int    `json:"snapshots"`
	Encrypted   bool   `json:"encrypted"`
}

func listDatasets() []Dataset {
	out := []Dataset{}
	if !zfsAvailable() {
		return out
	}
	o, err := run(20*time.Second, "zfs", "list", "-Hp", "-t", "filesystem", "-o", "name,used,avail,refer,mountpoint,compression,compressratio,quota,reservation,recordsize,atime,sync,encryption")
	if err != nil {
		return out
	}
	counts := map[string]int{}
	if s, err := run(20*time.Second, "zfs", "list", "-H", "-t", "snapshot", "-o", "name"); err == nil {
		for _, l := range strings.Split(s, "\n") {
			if i := strings.Index(l, "@"); i > 0 {
				counts[l[:i]]++
			}
		}
	}
	for _, l := range strings.Split(o, "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 13 {
			continue
		}
		d := Dataset{Name: f[0], Pool: strings.SplitN(f[0], "/", 2)[0], Used: atoi64(f[1]), Avail: atoi64(f[2]), Refer: atoi64(f[3]),
			Mount: f[4], Compression: f[5], Ratio: f[6], Quota: atoi64(f[7]), Reserv: atoi64(f[8]), Recordsize: atoi64(f[9]),
			Atime: f[10], Sync: f[11], Encrypted: f[12] != "off" && f[12] != "-", Snapshots: counts[f[0]]}
		// hide docker's internal datasets
		if strings.Contains(d.Name, "/docker/") && reDockerDS.MatchString(d.Name) {
			continue
		}
		out = append(out, d)
	}
	return out
}

func apiDatasets(w http.ResponseWriter, r *http.Request) { ok(w, listDatasets()) }

type dsReq struct {
	Name        string `json:"name"`
	Compression string `json:"compression"`
	Quota       int64  `json:"quota"` // bytes, 0 = none
	Reservation int64  `json:"reservation"`
	Recordsize  string `json:"recordsize"`
	Atime       string `json:"atime"`
	Sync        string `json:"sync"`
	Preset      string `json:"preset"`   // generic, smb, apps, media
	Password    string `json:"password"` // encrypt it
	KeepKey     bool   `json:"keepKey"`
}

func dsProps(req dsReq, create bool) ([]string, error) {
	var p []string
	add := func(k, v string) { p = append(p, k+"="+v) }
	if req.Compression != "" && req.Compression != "inherit" {
		switch req.Compression {
		case "lz4", "zstd", "off", "gzip", "zstd-fast":
			add("compression", req.Compression)
		default:
			return nil, fmt.Errorf("unknown compression")
		}
	}
	if req.Quota > 0 {
		add("quota", strconv.FormatInt(req.Quota, 10))
	} else if !create {
		add("quota", "none")
	}
	if req.Reservation > 0 {
		add("reservation", strconv.FormatInt(req.Reservation, 10))
	} else if !create {
		add("reservation", "none")
	}
	if req.Recordsize != "" && req.Recordsize != "inherit" {
		switch req.Recordsize {
		case "16K", "64K", "128K", "512K", "1M":
			add("recordsize", req.Recordsize)
		default:
			return nil, fmt.Errorf("bad record size")
		}
	}
	if req.Atime == "on" || req.Atime == "off" {
		add("atime", req.Atime)
	}
	if req.Sync == "standard" || req.Sync == "always" || req.Sync == "disabled" {
		add("sync", req.Sync)
	}
	if create {
		switch req.Preset {
		case "smb":
			add("casesensitivity", "insensitive")
		case "media":
			if req.Recordsize == "" || req.Recordsize == "inherit" {
				add("recordsize", "1M")
			}
		}
	}
	return p, nil
}

func apiDatasetCreate(w http.ResponseWriter, r *http.Request) {
	var req dsReq
	if !decode(w, r, &req) {
		return
	}
	if !reDataset.MatchString(req.Name) || !strings.Contains(req.Name, "/") {
		fail(w, 400, "invalid name")
		return
	}
	if !poolExists(strings.SplitN(req.Name, "/", 2)[0]) {
		fail(w, 400, "unknown pool")
		return
	}
	if datasetExists(req.Name) {
		fail(w, 400, "this name is already taken")
		return
	}
	props, err := dsProps(req, true)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	// never hide existing files under a new dataset
	parentMp, _ := run(5*time.Second, "zfs", "get", "-H", "-o", "value", "mountpoint", req.Name[:strings.LastIndex(req.Name, "/")])
	if strings.HasPrefix(parentMp, "/") {
		target := filepath.Join(parentMp, req.Name[strings.LastIndex(req.Name, "/")+1:])
		if ents, err := os.ReadDir(target); err == nil && len(ents) > 0 {
			fail(w, 400, "a folder with this name already has files in it")
			return
		}
	}
	args := []string{"create", "-p"}
	for _, p := range props {
		args = append(args, "-o", p)
	}
	stdin := ""
	if req.Password != "" {
		if err := validPassphrase(req.Password); err != nil {
			fail(w, 400, err.Error())
			return
		}
		args, stdin = append(args, cryptArgs("-o")...), req.Password+"\n"
	}
	args = append(args, req.Name)
	if o, err := runIn(time.Minute, stdin, "zfs", args...); err != nil {
		fail(w, 400, plainZFS(o))
		return
	}
	if req.KeepKey && req.Password != "" {
		if err := keepKey(req.Name, req.Password, true); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	if mp, err := run(5*time.Second, "zfs", "get", "-H", "-o", "value", "mountpoint", req.Name); err == nil && strings.HasPrefix(mp, "/") {
		os.Chmod(mp, 0777)
	}
	ok(w, nil)
}

func apiDatasetEdit(w http.ResponseWriter, r *http.Request) {
	var req dsReq
	if !decode(w, r, &req) {
		return
	}
	if !datasetExists(req.Name) {
		fail(w, 400, "unknown dataset")
		return
	}
	props, err := dsProps(req, false)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if req.Compression == "inherit" {
		run(10*time.Second, "zfs", "inherit", "compression", req.Name)
	}
	if req.Recordsize == "inherit" {
		run(10*time.Second, "zfs", "inherit", "recordsize", req.Name)
	}
	if len(props) > 0 {
		if o, err := run(time.Minute, "zfs", append([]string{"set"}, append(props, req.Name)...)...); err != nil {
			fail(w, 400, plainZFS(o))
			return
		}
	}
	ok(w, nil)
}

func datasetExists(name string) bool {
	if !reDataset.MatchString(name) {
		return false
	}
	_, err := run(10*time.Second, "zfs", "list", "-H", "-o", "name", name)
	return err == nil
}

func apiDatasetDelete(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name, Confirm string }
	if !decode(w, r, &req) {
		return
	}
	if !strings.Contains(req.Name, "/") || !datasetExists(req.Name) {
		fail(w, 400, "unknown dataset")
		return
	}
	if req.Confirm != req.Name {
		fail(w, 400, "type the name to confirm")
		return
	}
	mp, _ := run(5*time.Second, "zfs", "get", "-H", "-o", "value", "mountpoint", req.Name)
	for _, s := range readState().Shares {
		if s.Path == mp || strings.HasPrefix(s.Path, mp+"/") {
			fail(w, 400, "share "+s.Name+" uses this dataset, remove it first")
			return
		}
	}
	if strings.HasPrefix(mp, "/mnt/") {
		for d, name := range vmDisks() {
			if strings.HasPrefix(d, mp+"/") {
				fail(w, 400, "VM "+name+" uses this, remove it first")
				return
			}
		}
		for _, a := range appBases() {
			if (a == mp || strings.HasPrefix(a, mp+"/")) && exists(a) && hasApps(a) {
				fail(w, 400, "the apps are in this folder")
				return
			}
		}
	}
	if o, err := run(5*time.Minute, "zfs", "destroy", "-r", req.Name); err != nil {
		fail(w, 400, plainZFS(o))
		return
	}
	dropSnapTasks(req.Name)
	forgetKeys(req.Name)
	removeEmptyFolder(mp)
	cryptList()
	ok(w, nil)
}

// ---------- snapshots ----------

type Snapshot struct {
	Name    string `json:"name"`
	Dataset string `json:"dataset"`
	Snap    string `json:"snap"`
	Used    int64  `json:"used"`
	Refer   int64  `json:"refer"`
	Created int64  `json:"created"`
}

func listSnapshots(ds string) []Snapshot {
	out := []Snapshot{}
	args := []string{"list", "-Hp", "-t", "snapshot", "-o", "name,used,refer,creation", "-s", "creation"}
	if ds != "" {
		args = append(args, "-d", "1", ds)
	}
	o, err := run(30*time.Second, "zfs", args...)
	if err != nil {
		return out
	}
	for _, l := range strings.Split(o, "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 4 {
			continue
		}
		p := strings.SplitN(f[0], "@", 2)
		if len(p) != 2 {
			continue
		}
		out = append(out, Snapshot{Name: f[0], Dataset: p[0], Snap: p[1], Used: atoi64(f[1]), Refer: atoi64(f[2]), Created: atoi64(f[3])})
	}
	return out
}

func apiSnapshots(w http.ResponseWriter, r *http.Request) {
	ok(w, listSnapshots(r.URL.Query().Get("dataset")))
}

func apiSnapshotCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dataset   string
		Name      string
		Recursive bool
	}
	if !decode(w, r, &req) {
		return
	}
	if !datasetExists(req.Dataset) {
		fail(w, 400, "unknown dataset")
		return
	}
	if req.Name == "" {
		req.Name = "manual-" + time.Now().Format("2006-01-02_15-04")
	}
	if !reSnapName.MatchString(req.Name) {
		fail(w, 400, "invalid snapshot name")
		return
	}
	args := []string{"snapshot"}
	if req.Recursive {
		args = append(args, "-r")
	}
	args = append(args, req.Dataset+"@"+req.Name)
	if o, err := run(time.Minute, "zfs", args...); err != nil {
		fail(w, 400, plainZFS(o))
		return
	}
	ok(w, nil)
}

func apiSnapshotAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name, Action string }
	if !decode(w, r, &req) {
		return
	}
	p := strings.SplitN(req.Name, "@", 2)
	if len(p) != 2 || !datasetExists(p[0]) || !reSnapName.MatchString(p[1]) {
		fail(w, 400, "unknown snapshot")
		return
	}
	var o string
	var err error
	switch req.Action {
	case "destroy":
		o, err = run(2*time.Minute, "zfs", "destroy", req.Name)
	case "rollback":
		o, err = run(5*time.Minute, "zfs", "rollback", "-r", req.Name)
	default:
		fail(w, 400, "unknown action")
		return
	}
	if err != nil {
		fail(w, 400, plainZFS(o))
		return
	}
	ok(w, nil)
}

// ---------- scheduled snapshots ----------

func apiSnapTasks(w http.ResponseWriter, r *http.Request) {
	t := readState().SnapTasks
	if t == nil {
		t = []SnapTask{}
	}
	ok(w, t)
}

func apiSnapTaskSave(w http.ResponseWriter, r *http.Request) {
	var t SnapTask
	if !decode(w, r, &t) {
		return
	}
	if !datasetExists(t.Dataset) {
		fail(w, 400, "unknown dataset")
		return
	}
	if t.Every != "hourly" && t.Every != "daily" && t.Every != "weekly" {
		fail(w, 400, "bad schedule")
		return
	}
	if t.Keep < 1 || t.Keep > 1000 {
		fail(w, 400, "keep must be 1-1000")
		return
	}
	if t.Hour < 0 || t.Hour > 23 {
		t.Hour = 0
	}
	withState(func(s *State) error {
		if t.ID == "" {
			t.ID = randHex(4)
			s.SnapTasks = append(s.SnapTasks, t)
			return nil
		}
		for i := range s.SnapTasks {
			if s.SnapTasks[i].ID == t.ID {
				t.LastRun = s.SnapTasks[i].LastRun
				s.SnapTasks[i] = t
			}
		}
		return nil
	})
	ok(w, nil)
}

// dropSnapTasks removes the automatic snapshots of something that does not exist anymore.
func dropSnapTasks(dataset string) {
	withState(func(s *State) error {
		keep := []SnapTask{}
		for _, t := range s.SnapTasks {
			if t.Dataset != dataset && !strings.HasPrefix(t.Dataset, dataset+"/") {
				keep = append(keep, t)
			}
		}
		s.SnapTasks = keep
		return nil
	})
}

func apiSnapTaskDelete(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID string }
	if !decode(w, r, &req) {
		return
	}
	withState(func(s *State) error {
		var keep []SnapTask
		for _, t := range s.SnapTasks {
			if t.ID != req.ID {
				keep = append(keep, t)
			}
		}
		s.SnapTasks = keep
		return nil
	})
	ok(w, nil)
}

func taskDue(t SnapTask, now time.Time) bool {
	last := time.Unix(t.LastRun, 0)
	switch t.Every {
	case "hourly":
		return now.Truncate(time.Hour).After(last)
	case "daily":
		slot := time.Date(now.Year(), now.Month(), now.Day(), t.Hour, 0, 0, 0, now.Location())
		return !now.Before(slot) && last.Before(slot)
	case "weekly":
		// Sunday at Hour
		d := int(now.Weekday())
		slot := time.Date(now.Year(), now.Month(), now.Day()-d, t.Hour, 0, 0, 0, now.Location())
		return !now.Before(slot) && last.Before(slot)
	}
	return false
}

func snapshotLoop() {
	for {
		time.Sleep(time.Minute)
		if !zfsAvailable() {
			continue
		}
		now := time.Now()
		for _, t := range readState().SnapTasks {
			if !t.Enabled || !taskDue(t, now) {
				continue
			}
			name := fmt.Sprintf("auto-%s-%s", t.Every, now.Format("2006-01-02_15-04"))
			args := []string{"snapshot"}
			if t.Recursive {
				args = append(args, "-r")
			}
			run(time.Minute, "zfs", append(args, t.Dataset+"@"+name)...)
			// prune
			var mine []Snapshot
			for _, s := range listSnapshots(t.Dataset) {
				if strings.HasPrefix(s.Snap, "auto-"+t.Every+"-") {
					mine = append(mine, s)
				}
			}
			sort.Slice(mine, func(i, j int) bool { return mine[i].Created < mine[j].Created })
			for len(mine) > t.Keep {
				a := []string{"destroy"}
				if t.Recursive {
					a = append(a, "-r")
				}
				run(time.Minute, "zfs", append(a, mine[0].Name)...)
				mine = mine[1:]
			}
			id := t.ID
			withState(func(s *State) error {
				for i := range s.SnapTasks {
					if s.SnapTasks[i].ID == id {
						s.SnapTasks[i].LastRun = now.Unix()
					}
				}
				return nil
			})
		}
	}
}

// ---------- folder browser (for picking share paths) ----------

func apiBrowse(w http.ResponseWriter, r *http.Request) {
	p := filepath.Clean("/" + r.URL.Query().Get("path"))
	if p == "/" {
		p = "/mnt"
	}
	p, err := safePath(p)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	dirs := []string{}
	files := []string{}
	ext := strings.ToLower(r.URL.Query().Get("ext"))
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		} else if ext != "" && strings.HasSuffix(strings.ToLower(e.Name()), ext) {
			files = append(files, e.Name())
		}
	}
	sort.Strings(dirs)
	sort.Strings(files)
	ok(w, map[string]any{"path": p, "dirs": dirs, "files": files})
}
