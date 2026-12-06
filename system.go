package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- live stats ----------

type Sample struct {
	T    int64   `json:"t"`
	CPU  float64 `json:"cpu"`
	Mem  float64 `json:"mem"`
	RxBs float64 `json:"rx"`
	TxBs float64 `json:"tx"`
	RdBs float64 `json:"rd"`
	WrBs float64 `json:"wr"`
}

var (
	statMu  sync.Mutex
	history []Sample
)

func readCPU() (idle, total uint64) {
	b, _ := os.ReadFile("/proc/stat")
	line := strings.SplitN(string(b), "\n", 2)[0]
	f := strings.Fields(line)
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i == 3 || i == 4 {
			idle += n
		}
	}
	return
}

func readMem() (total, avail uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Fields(sc.Text())
		if len(p) < 2 {
			continue
		}
		n, _ := strconv.ParseUint(p[1], 10, 64)
		switch p[0] {
		case "MemTotal:":
			total = n * 1024
		case "MemAvailable:":
			avail = n * 1024
		}
	}
	return
}

// virtualIf: network ports that Docker and virtual machines make for themselves.
func virtualIf(n string) bool {
	if n == "lo" {
		return true
	}
	for _, p := range []string{"docker", "br-", "veth", "virbr", "vnet", "macvtap"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

func readNet() (rx, tx uint64) {
	b, _ := os.ReadFile("/proc/net/dev")
	for _, l := range strings.Split(string(b), "\n")[2:] {
		p := strings.Fields(strings.Replace(l, ":", " ", 1))
		if len(p) < 10 {
			continue
		}
		n := p[0]
		if virtualIf(n) {
			continue
		}
		r, _ := strconv.ParseUint(p[1], 10, 64)
		t, _ := strconv.ParseUint(p[9], 10, 64)
		rx += r
		tx += t
	}
	return
}

var reWholeDisk = regexp.MustCompile(`^(sd[a-z]+|vd[a-z]+|xvd[a-z]+|nvme\d+n\d+|mmcblk\d+)$`)

func readDiskIO() (rd, wr uint64) {
	b, _ := os.ReadFile("/proc/diskstats")
	for _, l := range strings.Split(string(b), "\n") {
		p := strings.Fields(l)
		if len(p) < 10 || !reWholeDisk.MatchString(p[2]) {
			continue
		}
		r, _ := strconv.ParseUint(p[5], 10, 64)
		w, _ := strconv.ParseUint(p[9], 10, 64)
		rd += r * 512
		wr += w * 512
	}
	return
}

func statsLoop() {
	pi, pt := readCPU()
	prx, ptx := readNet()
	prd, pwr := readDiskIO()
	pts := time.Now()
	for {
		time.Sleep(2 * time.Second)
		i, t := readCPU()
		rx, tx := readNet()
		rd, wr := readDiskIO()
		now := time.Now()
		dt := now.Sub(pts).Seconds()
		cpu := 0.0
		if t > pt {
			cpu = 100 * (1 - float64(i-pi)/float64(t-pt))
		}
		mt, ma := readMem()
		mem := 0.0
		if mt > 0 {
			mem = 100 * float64(mt-ma) / float64(mt)
		}
		s := Sample{T: now.Unix(), CPU: round1(cpu), Mem: round1(mem),
			RxBs: float64(rx-prx) / dt, TxBs: float64(tx-ptx) / dt,
			RdBs: float64(rd-prd) / dt, WrBs: float64(wr-pwr) / dt}
		statMu.Lock()
		history = append(history, s)
		if len(history) > 900 { // 30 minutes
			history = history[len(history)-900:]
		}
		statMu.Unlock()
		pi, pt, prx, ptx, prd, pwr, pts = i, t, rx, tx, rd, wr, now
	}
}

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }

func apiStats(w http.ResponseWriter, r *http.Request) {
	statMu.Lock()
	defer statMu.Unlock()
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	out := []Sample{}
	for _, s := range history {
		if s.T > since {
			out = append(out, s)
		}
	}
	ok(w, out)
}

// ---------- system info ----------

func hostname() string {
	h, _ := os.Hostname()
	return h
}

var reHost = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func setHostname(h string) error {
	if !reHost.MatchString(h) {
		return fmt.Errorf("invalid name: letters, numbers and - only")
	}
	if _, err := run(10*time.Second, "hostnamectl", "set-hostname", h); err != nil {
		return err
	}
	// keep /etc/hosts in line so sudo and samba don't complain
	b, err := os.ReadFile("/etc/hosts")
	if err != nil {
		return nil // never replace a file that could not be read
	}
	lines := strings.Split(string(b), "\n")
	found := false
	for i, l := range lines {
		if strings.HasPrefix(l, "127.0.1.1") {
			lines[i] = "127.0.1.1\t" + h
			found = true
		}
	}
	if !found {
		lines = append([]string{"127.0.1.1\t" + h}, lines...)
	}
	writeFileAtomic("/etc/hosts", []byte(strings.Join(lines, "\n")), 0644)
	go applyShares()
	return nil
}

func cpuModel() (string, int) {
	b, _ := os.ReadFile("/proc/cpuinfo")
	model := ""
	n := 0
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "model name") && model == "" {
			model = strings.TrimSpace(strings.SplitN(l, ":", 2)[1])
		}
		if strings.HasPrefix(l, "processor") {
			n++
		}
	}
	model = strings.Join(strings.Fields(model), " ")
	return model, n
}

func uptime() int64 {
	b, _ := os.ReadFile("/proc/uptime")
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return int64(v)
}

func osName() string {
	b, _ := os.ReadFile("/etc/os-release")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "PRETTY_NAME=") {
			return strings.Trim(l[12:], `"`)
		}
	}
	return "Linux"
}

func kernel() string {
	b, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return strings.TrimSpace(string(b))
}

type Temp struct {
	Name string  `json:"name"`
	C    float64 `json:"c"`
}

func temps() []Temp {
	var out []Temp
	dirs, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	for _, d := range dirs {
		nb, _ := os.ReadFile(d + "/name")
		name := strings.TrimSpace(string(nb))
		if name != "coretemp" && name != "k10temp" && name != "zenpower" && name != "cpu_thermal" && name != "acpitz" {
			continue
		}
		files, _ := filepath.Glob(d + "/temp*_input")
		best := 0.0
		for _, f := range files {
			b, _ := os.ReadFile(f)
			v, _ := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
			if v/1000 > best {
				best = v / 1000
			}
		}
		if best > 0 {
			out = append(out, Temp{Name: "CPU", C: round1(best)})
			break
		}
	}
	return out
}

func ipAddrs() []string {
	var out []string
	o, _ := run(5*time.Second, "ip", "-j", "-4", "addr")
	var ifs []struct {
		Ifname   string `json:"ifname"`
		AddrInfo []struct {
			Local string `json:"local"`
		} `json:"addr_info"`
	}
	json.Unmarshal([]byte(o), &ifs)
	for _, i := range ifs {
		if virtualIf(i.Ifname) {
			continue
		}
		for _, a := range i.AddrInfo {
			out = append(out, a.Local)
		}
	}
	return out
}

func apiOverview(w http.ResponseWriter, r *http.Request) {
	model, cores := cpuModel()
	mt, ma := readMem()
	l, _ := os.ReadFile("/proc/loadavg")
	pools := listPools()
	disks := listDisks()
	shares := readState().Shares
	nApps, nRunning := 0, 0
	if cs, err := dockerContainers(); err == nil {
		nApps = len(cs)
		for _, c := range cs {
			if c.State == "running" {
				nRunning++
			}
		}
	}
	alerts := []map[string]string{}
	for _, p := range pools {
		if p.Health != "ONLINE" {
			alerts = append(alerts, map[string]string{"level": "bad", "text": "Pool " + p.Name + " is " + p.Health})
		}
		if p.Size > 0 && float64(p.Alloc)/float64(p.Size) > 0.85 {
			alerts = append(alerts, map[string]string{"level": "warn", "text": "Pool " + p.Name + " is almost full"})
		}
	}
	for _, s := range shares {
		if st, err := os.Stat(s.Path); err != nil || !st.IsDir() || mountGone(s.Path) {
			alerts = append(alerts, map[string]string{"level": "bad", "text": "The folder of share " + s.Name + " is missing", "link": "#shares"})
		}
	}
	for _, d := range disks {
		if d.Smart != nil && !d.Smart.Passed {
			alerts = append(alerts, map[string]string{"level": "bad", "text": "Disk " + d.Name + " reports SMART errors"})
		}
	}
	ok(w, map[string]any{
		"hostname": hostname(), "os": osName(), "kernel": kernel(), "version": Version,
		"cpu": model, "cores": cores, "memTotal": mt, "memUsed": mt - ma,
		"uptime": uptime(), "load": append(strings.Fields(string(l)), "0", "0", "0")[:3], "temps": temps(),
		"ips": ipAddrs(), "pools": pools, "disks": len(disks), "shares": len(shares),
		"containers": nApps, "running": nRunning, "alerts": alerts,
		"features": features(), "volumes": listVolumesIfCT(),
	})
}

var (
	zonesOnce sync.Once
	zonesList string
)

func apiSystem(w http.ResponseWriter, r *http.Request) {
	tz, _ := run(5*time.Second, "timedatectl", "show", "-p", "Timezone", "--value")
	zonesOnce.Do(func() { zonesList, _ = run(5*time.Second, "timedatectl", "list-timezones") })
	zones := zonesList
	s := readState().Settings
	if s.ShareToken != "" {
		s.ShareToken = "set" // never send the secret to the browser
	}
	ok(w, map[string]any{
		"hostname": hostname(), "timezone": tz, "timezones": strings.Split(zones, "\n"),
		"settings": s, "version": Version, "os": osName(), "kernel": kernel(),
	})
}

var reWord = regexp.MustCompile(`^[a-z]{2,12}$`)

func apiSystemSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Hostname    *string `json:"hostname"`
		Timezone    *string `json:"timezone"`
		Lang        *string `json:"lang"`
		Accent      *string `json:"accent"`
		Theme       *string `json:"theme"`
		SessionDays *int    `json:"sessionDays"`
		ForceHTTPS  *bool   `json:"forceHttps"`
		TourDone    *bool   `json:"tourDone"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Hostname != nil && *req.Hostname != hostname() {
		if err := setHostname(*req.Hostname); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	if req.Timezone != nil {
		if _, err := run(10*time.Second, "timedatectl", "set-timezone", *req.Timezone); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	if req.Accent != nil && !reWord.MatchString(*req.Accent) {
		req.Accent = nil
	}
	if req.Lang != nil && !reWord.MatchString(*req.Lang) {
		req.Lang = nil
	}
	withState(func(s *State) error {
		if req.Lang != nil {
			s.Settings.Lang = *req.Lang
		}
		if req.Accent != nil {
			s.Settings.Accent = *req.Accent
		}
		if req.Theme != nil && (*req.Theme == "dark" || *req.Theme == "light" || *req.Theme == "auto") {
			s.Settings.Theme = *req.Theme
		}
		if req.TourDone != nil {
			s.Settings.TourDone = *req.TourDone
		}
		if req.ForceHTTPS != nil {
			s.Settings.ForceHTTPS = *req.ForceHTTPS
		}
		if req.SessionDays != nil && (*req.SessionDays == -1 || (*req.SessionDays > 0 && *req.SessionDays <= 400)) {
			s.Settings.SessionDays = *req.SessionDays
		}
		return nil
	})
	ok(w, nil)
}

func apiPower(w http.ResponseWriter, r *http.Request) {
	var req struct{ Action string }
	if !decode(w, r, &req) {
		return
	}
	var arg string
	switch req.Action {
	case "reboot":
		arg = "reboot"
	case "shutdown":
		arg = "poweroff"
	default:
		fail(w, 400, "unknown action")
		return
	}
	log.Printf("power: %s asked from %s", arg, r.RemoteAddr)
	ok(w, nil)
	go func() {
		time.Sleep(time.Second)
		run(30*time.Second, "systemctl", arg)
	}()
}

// ---------- updates ----------

var reUpgradable = regexp.MustCompile(`^([^/]+)/\S+ (\S+) \S+ \[upgradable from: (\S+)\]`)

func apiUpdatesCheck(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("refresh") == "1" {
		run(5*time.Minute, "apt-get", "update", "-qq")
	}
	o, _ := run(time.Minute, "apt", "list", "--upgradable")
	type pkg struct{ Name, From, To string }
	var out []pkg
	for _, l := range strings.Split(o, "\n") {
		if m := reUpgradable.FindStringSubmatch(l); m != nil {
			out = append(out, pkg{m[1], m[3], m[2]})
		}
	}
	reboot := false
	if _, err := os.Stat("/var/run/reboot-required"); err == nil {
		reboot = true
	}
	ok(w, map[string]any{"packages": out, "reboot": reboot})
}

func apiUpdatesRun(w http.ResponseWriter, r *http.Request) {
	j := startJob("System update", func(j *Job) error {
		env := append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
		if err := j.execEnv(env, "", "apt-get", "update"); err != nil {
			return err
		}
		return j.execEnv(env, "", "apt-get", "-y", "-o", "Dpkg::Options::=--force-confold", "full-upgrade")
	})
	ok(w, j)
}

// ---------- services ----------

var services = []struct{ ID, Name, Unit string }{
	{"smb", "SMB (Windows, macOS)", "smbd"},
	{"nmb", "NetBIOS names", "nmbd"},
	{"nfs", "NFS (Linux, macOS)", "nfs-server"},
	{"wsdd", "Windows network discovery", "wsdd2"},
	{"avahi", "macOS / Linux discovery (Bonjour)", "avahi-daemon"},
	{"docker", "Docker", "docker"},
	{"ssh", "SSH", "ssh"},
	{"zed", "ZFS event daemon", "zfs-zed"},
	{"smartd", "Disk health monitor", "smartmontools"},
}

func apiServices(w http.ResponseWriter, r *http.Request) {
	type svc struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Unit    string `json:"unit"`
		Active  bool   `json:"active"`
		Enabled bool   `json:"enabled"`
	}
	out := []svc{}
	// one call for all services
	args := []string{"show", "-p", "Id,LoadState,ActiveState,UnitFileState"}
	for _, s := range services {
		args = append(args, s.Unit+".service")
	}
	o, _ := run(10*time.Second, "systemctl", args...)
	state := map[string]map[string]string{}
	for _, block := range strings.Split(o, "\n\n") {
		kv := map[string]string{}
		for _, l := range strings.Split(block, "\n") {
			if k, v, found := strings.Cut(l, "="); found {
				kv[k] = v
			}
		}
		state[strings.TrimSuffix(kv["Id"], ".service")] = kv
	}
	for _, s := range services {
		kv := state[s.Unit]
		if kv == nil || kv["LoadState"] != "loaded" {
			continue
		}
		out = append(out, svc{s.ID, s.Name, s.Unit, kv["ActiveState"] == "active", kv["UnitFileState"] == "enabled"})
	}
	ok(w, out)
}

func apiServiceAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Action string }
	if !decode(w, r, &req) {
		return
	}
	unit := ""
	for _, s := range services {
		if s.ID == req.ID {
			unit = s.Unit
		}
	}
	if unit == "" {
		fail(w, 400, "unknown service")
		return
	}
	var args []string
	switch req.Action {
	case "start":
		args = []string{"enable", "--now", unit}
	case "stop":
		args = []string{"disable", "--now", unit}
	case "restart":
		args = []string{"restart", unit}
	default:
		fail(w, 400, "unknown action")
		return
	}
	if o, err := run(60*time.Second, "systemctl", args...); err != nil {
		fail(w, 500, o)
		return
	}
	// the Sharing page shows the same switch
	if req.Action != "restart" {
		on := req.Action == "start"
		withState(func(s *State) error {
			switch req.ID {
			case "smb":
				s.Settings.SMBEnabled = on
			case "nfs":
				s.Settings.NFSEnabled = on
			}
			return nil
		})
	}
	// Windows discovery stops together with SMB, but does not come back by itself
	if st := readState().Settings; req.ID == "smb" && req.Action != "stop" && st.Discovery {
		setService("wsdd2", true)
	}
	ok(w, nil)
}

// ---------- logs ----------

func apiLogs(w http.ResponseWriter, r *http.Request) {
	unit := r.URL.Query().Get("unit")
	args := []string{"-n", "300", "--no-pager", "-o", "short-iso"}
	if unit != "" {
		valid := unit == "nasos"
		for _, s := range services {
			if s.Unit == unit {
				valid = true
			}
		}
		if !valid {
			fail(w, 400, "unknown unit")
			return
		}
		args = append(args, "-u", unit)
	} else {
		args = append(args, "-p", "warning")
	}
	o, _ := run(10*time.Second, "journalctl", args...)
	ok(w, strings.Split(o, "\n"))
}
