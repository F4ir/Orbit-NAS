package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var dockerHTTP = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", "/var/run/docker.sock")
		},
	},
}

func dockerGet(path string, v any) error {
	resp, err := dockerHTTP.Get("http://docker" + path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("docker: %s", strings.TrimSpace(string(b)))
	}
	if v == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func dockerDo(method, path string) error {
	req, err := http.NewRequest(method, "http://docker"+path, nil)
	if err != nil {
		return err
	}
	resp, err := dockerHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode != 304 {
		b, _ := io.ReadAll(resp.Body)
		var e struct{ Message string }
		json.Unmarshal(b, &e)
		return fmt.Errorf("%s", e.Message)
	}
	return nil
}

type Container struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Image   string            `json:"image"`
	State   string            `json:"state"`
	Status  string            `json:"status"`
	Created int64             `json:"created"`
	Ports   []string          `json:"ports"`
	WebPort int               `json:"webPort"`
	Project string            `json:"project"`
	Labels  map[string]string `json:"-"`
}

func dockerContainers() ([]Container, error) {
	var raw []struct {
		Id      string
		Names   []string
		Image   string
		State   string
		Status  string
		Created int64
		Ports   []struct {
			IP          string
			PrivatePort int
			PublicPort  int
			Type        string
		}
		Labels map[string]string
	}
	if err := dockerGet("/containers/json?all=1", &raw); err != nil {
		return nil, err
	}
	out := []Container{}
	for _, c := range raw {
		x := Container{ID: c.Id[:12], Image: c.Image, State: c.State, Status: c.Status, Created: c.Created, Labels: c.Labels, Project: c.Labels["com.docker.compose.project"]}
		if len(c.Names) > 0 {
			x.Name = strings.TrimPrefix(c.Names[0], "/")
		}
		seen := map[string]bool{}
		for _, p := range c.Ports {
			if p.PublicPort == 0 {
				continue
			}
			s := fmt.Sprintf("%d:%d/%s", p.PublicPort, p.PrivatePort, p.Type)
			if !seen[s] {
				seen[s] = true
				x.Ports = append(x.Ports, s)
			}
			if x.WebPort == 0 && p.Type == "tcp" {
				x.WebPort = p.PublicPort
			}
		}
		sort.Strings(x.Ports)
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func dockerRunning() bool {
	return dockerGet("/_ping", nil) == nil
}

func apiDockerInfo(w http.ResponseWriter, r *http.Request) {
	var info struct {
		ServerVersion string
		Containers    int
		Images        int
		DockerRootDir string
		Driver        string
	}
	running := dockerGet("/info", &info) == nil
	s := readState().Settings
	ok(w, map[string]any{"running": running, "version": info.ServerVersion, "images": info.Images,
		"root": info.DockerRootDir, "driver": info.Driver, "appsPath": s.AppsPath})
}

func apiContainers(w http.ResponseWriter, r *http.Request) {
	cs, err := dockerContainers()
	if err != nil {
		ok(w, []Container{})
		return
	}
	ok(w, cs)
}

var reCID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

func apiContainerAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Action string }
	if !decode(w, r, &req) {
		return
	}
	if !reCID.MatchString(req.ID) {
		fail(w, 400, "bad id")
		return
	}
	var err error
	switch req.Action {
	case "start", "stop", "restart", "pause", "unpause":
		err = dockerDo("POST", "/containers/"+req.ID+"/"+req.Action)
	case "remove":
		err = dockerDo("DELETE", "/containers/"+req.ID+"?force=1")
	default:
		fail(w, 400, "unknown action")
		return
	}
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ok(w, nil)
}

func apiContainerLogs(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !reCID.MatchString(id) {
		fail(w, 400, "bad id")
		return
	}
	o, _ := run(15*time.Second, "docker", "logs", "--tail", "300", "--timestamps", id)
	ok(w, map[string]string{"log": o})
}

// ---------- apps (compose projects) ----------

func composeCmd() []string {
	if _, err := run(10*time.Second, "docker", "compose", "version"); err == nil {
		return []string{"docker", "compose"}
	}
	return []string{"docker-compose"}
}

// compose is the command for one app: compose(name, dir, "up", "-d").
func compose(name, dir string, args ...string) []string {
	c := append(composeCmd(), "-p", name, "-f", filepath.Join(dir, "compose.yml"))
	return append(c, args...)
}

// compose runs such a command as part of a task.
func (j *Job) compose(name, dir string, args ...string) error {
	c := compose(name, dir, args...)
	return j.execEnv(nil, dir, c[0], c[1:]...)
}

// composeCheck tells what is wrong with a compose file, or "".
func composeCheck(name, dir string) string {
	c := compose(name, dir, "config", "-q")
	if o, err := run(30*time.Second, c[0], c[1:]...); err != nil {
		return "compose file is not valid: " + lastLines(o, 4)
	}
	return ""
}

var reApp = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,30}$`)

func appsPath() (string, error) {
	p := readState().Settings.AppsPath
	if p == "" {
		// pick one by itself: the storage under /mnt with the most free space
		best, free := "", uint64(0)
		ents, _ := os.ReadDir("/mnt")
		for _, e := range ents {
			d := "/mnt/" + e.Name()
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || !onDataDisk(d) {
				continue
			}
			var st syscall.Statfs_t
			if syscall.Statfs(d, &st) == nil && st.Bavail*uint64(st.Bsize) > free {
				best, free = d, st.Bavail*uint64(st.Bsize)
			}
		}
		if best == "" {
			return "", fmt.Errorf("make a pool or connect storage first, apps need a place for their data")
		}
		if !poolExists(strings.TrimPrefix(best, "/mnt/")) {
			best += "/apps" // a pool gets its own dataset "apps" instead
		}
		np, err := setAppsPath(best)
		if err != nil {
			return "", err
		}
		p = np
	}
	if _, err := os.Stat(p); err != nil {
		// the folder was removed (for example in Files) but its storage is still there: make it again
		if exists(filepath.Dir(p)) && onDataDisk(filepath.Dir(p)) && os.MkdirAll(p, 0775) == nil {
			giveToShares(p, true)
			return p, nil
		}
		return "", fmt.Errorf("apps folder %s is not available", p)
	}
	return p, nil
}

type App struct {
	Name       string      `json:"name"`
	Template   string      `json:"template"`
	Title      string      `json:"title"`
	Icon       string      `json:"icon"`
	Color      string      `json:"color"`
	State      string      `json:"state"` // running, partial, stopped
	Containers []Container `json:"containers"`
	WebPort    int         `json:"webPort"`
	WebPath    string      `json:"webPath"`
	Scheme     string      `json:"scheme"`
	Dir        string      `json:"dir"`
	AutoUpdate bool        `json:"autoUpdate"`
	Update     bool        `json:"update"`
	Undo       int64       `json:"undo,omitempty"`     // time of the update that can be undone
	UndoData   bool        `json:"undoData,omitempty"` // the app data comes back too (ZFS)
}

type appMeta struct {
	Template   string   `json:"template"`
	Title      string   `json:"title"`
	WebPort    int      `json:"webPort"`
	WebPath    string   `json:"webPath"`
	Scheme     string   `json:"scheme"`
	AutoUpdate bool     `json:"autoUpdate"`
	Undo       *appUndo `json:"undo,omitempty"` // to go back before the last update
}

func apiApps(w http.ResponseWriter, r *http.Request) {
	out := []App{}
	cs, _ := dockerContainers()
	for _, base := range appBases() {
		ents, _ := os.ReadDir(base)
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(base, e.Name())
			if _, err := os.Stat(filepath.Join(dir, "compose.yml")); err != nil {
				continue
			}
			a := App{Name: e.Name(), Title: e.Name(), Dir: dir}
			var m appMeta
			if b, err := os.ReadFile(filepath.Join(dir, ".app.json")); err == nil {
				json.Unmarshal(b, &m)
				a.Template, a.WebPort, a.WebPath, a.AutoUpdate, a.Scheme = m.Template, m.WebPort, m.WebPath, m.AutoUpdate, m.Scheme
				if m.Undo != nil {
					a.Undo, a.UndoData = m.Undo.Time, m.Undo.Snapshot != ""
				}
				if m.Title != "" {
					a.Title = m.Title
				}
			}
			if t := templateByID(a.Template); t != nil {
				a.Icon, a.Color = t.Icon, t.Color
				if a.Scheme == "" {
					a.Scheme = t.Scheme
				}
			}
			updMu.Lock()
			a.Update = updApps[a.Name]
			updMu.Unlock()
			run, total := 0, 0
			for _, c := range cs {
				if c.Project == a.Name {
					a.Containers = append(a.Containers, c)
					total++
					if c.State == "running" {
						run++
					}
					if a.WebPort == 0 && c.WebPort != 0 {
						a.WebPort = c.WebPort
					}
				}
			}
			_, busy := installing.Load(a.Name)
			switch {
			case busy:
				a.State = "installing" // still downloading, not stopped
			case total == 0 || run == 0:
				a.State = "stopped"
			case run < total:
				a.State = "partial"
			default:
				a.State = "running"
			}
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	ok(w, out)
}

func autoVars() map[string]string {
	gid := "100"
	if g, err := user.LookupGroup(nasGroup); err == nil {
		gid = g.Gid
	}
	tz, _ := run(5*time.Second, "timedatectl", "show", "-p", "Timezone", "--value")
	if tz == "" {
		tz = "UTC"
	}
	// the address of the NAS in the network (for apps like DNS that must not take all addresses)
	ip := "0.0.0.0"
	if o, err := run(5*time.Second, "ip", "-4", "route", "get", "1.1.1.1"); err == nil {
		if f := strings.Fields(o); len(f) > 0 {
			for i := range f[:len(f)-1] {
				if f[i] == "src" {
					ip = f[i+1]
				}
			}
		}
	}
	return map[string]string{"PUID": "65534", "PGID": gid, "TZ": tz, "HOSTIP": ip}
}

var rePort = regexp.MustCompile(`^\d{1,5}$`)
var reAppData = regexp.MustCompile(`\$\{APPDATA\}(/[A-Za-z0-9_.-]+)*`)

func apiAppInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Template string            `json:"template"`
		Name     string            `json:"name"`
		Vars     map[string]string `json:"vars"`
		Compose  string            `json:"compose"` // custom app
		Env      string            `json:"env"`     // custom app: optional .env file
		WebPort  int               `json:"webPort"`
		HTTPS    bool              `json:"https"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !reApp.MatchString(req.Name) {
		fail(w, 400, "name: lowercase letters, numbers, - and _")
		return
	}
	base, err := appsPath()
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	dir := filepath.Join(base, req.Name)
	if isOrbitApp(req.Name) {
		fail(w, 400, "an app with this name exists")
		return
	}
	// from now on the app shows "Installing", also while its files are written and checked
	if _, busy := installing.LoadOrStore(req.Name, true); busy {
		fail(w, 400, errAppBusy.Error())
		return
	}
	started := false
	defer func() {
		if !started {
			installing.Delete(req.Name)
		}
	}()
	meta := appMeta{Template: req.Template, Title: req.Name, WebPort: req.WebPort}
	var compose string
	if req.Template == "custom" || req.Template == "" {
		compose = req.Compose
		if !strings.Contains(compose, "services:") {
			fail(w, 400, "compose file needs a services: section")
			return
		}
		meta.Template = "custom"
		if req.HTTPS {
			meta.Scheme = "https"
		}
		if msg := portsInUse(compose); msg != "" {
			fail(w, 400, msg)
			return
		}
	} else {
		t := templateByID(req.Template)
		if t == nil {
			fail(w, 400, "unknown app")
			return
		}
		meta.Scheme = t.Scheme
		vars := autoVars()
		vars["APPDATA"] = filepath.Join(dir, "data")
		vars["NAME"] = req.Name
		for _, v := range t.Vars {
			val := strings.TrimSpace(req.Vars[v.Key])
			if val == "" {
				val = v.Default
			}
			if val == "" && (v.Type == "secret" || v.Type == "password") {
				val = randHex(8)
			}
			if val == "" && !v.Optional {
				fail(w, 400, v.Label+" is required")
				return
			}
			switch v.Type {
			case "port":
				if !rePort.MatchString(val) {
					fail(w, 400, v.Label+": not a port number")
					return
				}
				if l, err := net.Listen("tcp", ":"+val); err != nil {
					fail(w, 400, v.Label+" "+val+" is already in use, choose another")
					return
				} else {
					l.Close()
				}
				if v.Key == t.WebVar {
					fmt.Sscanf(val, "%d", &meta.WebPort)
				}
			case "path":
				val = filepath.Clean(val)
				if !strings.HasPrefix(val, "/mnt/") {
					fail(w, 400, v.Label+": choose a folder under /mnt")
					return
				}
				if strings.Contains(val, ":") {
					fail(w, 400, "the folder name may not contain :")
					return
				}
				if mountGone(val) {
					fail(w, 400, errPoolGone.Error())
					return
				}
				if _, err := os.Stat(val); err != nil {
					if !onDataDisk(val) {
						fail(w, 400, v.Label+": this folder would be on the system disk, is the pool connected?")
						return
					}
					os.MkdirAll(val, 0777)
					os.Chmod(val, 0777)
				}
			}
			if strings.ContainsAny(val, "\n\r") {
				fail(w, 400, "bad value")
				return
			}
			vars[v.Key] = val
		}
		compose = t.Compose
		// give the app the graphics card for video transcoding, only when there is one
		dri := ""
		if _, err := os.Stat("/dev/dri"); err == nil {
			dri = "    devices:\n      - /dev/dri:/dev/dri\n"
		}
		compose = strings.ReplaceAll(compose, "${DRI}", dri)
		// create the app data folders up front, owned by the app user
		for _, m := range reAppData.FindAllString(compose, -1) {
			sub := filepath.Join(dir, "data", strings.TrimPrefix(m, "${APPDATA}"))
			os.MkdirAll(sub, 0775)
			uid, _ := strconv.Atoi(vars["PUID"])
			gid, _ := strconv.Atoi(vars["PGID"])
			os.Chown(sub, uid, gid)
		}
		compose = fillCompose(compose, vars)
		if msg := portsInUse(compose); msg != "" {
			fail(w, 400, msg)
			return
		}
		meta.Title = t.Name
		meta.WebPath = t.WebPath
		if req.Name != t.ID {
			meta.Title = t.Name + " (" + req.Name + ")"
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0775); err != nil {
		fail(w, 500, err.Error())
		return
	}
	// apps run as nobody:nasusers, so they must be able to write their data folder
	av := autoVars()
	uid, _ := strconv.Atoi(av["PUID"])
	gid, _ := strconv.Atoi(av["PGID"])
	os.Chown(filepath.Join(dir, "data"), uid, gid)
	os.Chmod(filepath.Join(dir, "data"), 0775|os.ModeSetgid)
	os.WriteFile(filepath.Join(dir, "compose.yml"), []byte(compose), 0644)
	if strings.TrimSpace(req.Env) != "" {
		os.WriteFile(filepath.Join(dir, ".env"), []byte(strings.TrimRight(req.Env, "\n")+"\n"), 0600)
	}
	if msg := composeCheck(req.Name, dir); msg != "" {
		// nothing was started yet: take back only what was just written (old app data stays)
		os.Remove(filepath.Join(dir, "compose.yml"))
		os.Remove(filepath.Join(dir, ".env"))
		fail(w, 400, msg)
		return
	}
	writeAppMeta(req.Name, meta)
	started = true
	j := startJob("Install "+meta.Title, func(j *Job) error {
		defer installing.Delete(req.Name)
		return j.compose(req.Name, dir, "up", "-d", "--remove-orphans")
	})
	ok(w, j)
}

func appDir(name string) (string, error) {
	if !reApp.MatchString(name) {
		return "", fmt.Errorf("bad name")
	}
	if !isOrbitApp(name) {
		return "", fmt.Errorf("app not found")
	}
	return appHome(name), nil
}

// appBases are the folders with apps: the one for new apps first, then earlier ones.
func appBases() []string {
	s := readState().Settings
	var out []string
	for _, p := range append([]string{s.AppsPath}, s.AppsOld...) {
		if p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// appHome is the folder of an app (also when it is not there yet), "" without any app folder.
func appHome(name string) string {
	bases := appBases()
	for _, b := range bases {
		if exists(filepath.Join(b, name, "compose.yml")) {
			return filepath.Join(b, name)
		}
	}
	if len(bases) == 0 {
		return ""
	}
	return filepath.Join(bases[0], name)
}

func apiAppAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string `json:"name"`
		Action     string `json:"action"`
		DeleteData bool   `json:"deleteData"`
	}
	if !decode(w, r, &req) {
		return
	}
	dir, err := appDir(req.Name)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	var j *Job
	switch req.Action {
	case "start":
		j = appJob(req.Name, "Start "+req.Name, func(j *Job) error { return j.compose(req.Name, dir, "up", "-d") })
	case "stop":
		j = appJob(req.Name, "Stop "+req.Name, func(j *Job) error { return j.compose(req.Name, dir, "stop") })
	case "restart":
		j = appJob(req.Name, "Restart "+req.Name, func(j *Job) error { return j.compose(req.Name, dir, "restart") })
	case "update":
		j = updateApp(req.Name)
	case "undo":
		j = undoApp(req.Name)
	case "remove":
		j = appJob(req.Name, "Remove "+req.Name, func(j *Job) error {
			dropUndo(readAppMeta(req.Name).Undo)
			if err := j.compose(req.Name, dir, "down", "--remove-orphans"); err != nil {
				return err
			}
			if req.DeleteData {
				j.line("deleting " + dir)
				return os.RemoveAll(dir)
			}
			// keep the data, only remove the compose file so the app disappears
			return os.Rename(filepath.Join(dir, "compose.yml"), filepath.Join(dir, "compose.yml.removed"))
		})
	case "logs":
		a := compose(req.Name, dir, "logs", "--tail", "300", "--no-color")
		o, _ := run(20*time.Second, a[0], a[1:]...)
		ok(w, map[string]string{"log": o})
		return
	default:
		fail(w, 400, "unknown action")
		return
	}
	if j == nil {
		fail(w, 400, errAppBusy.Error())
		return
	}
	ok(w, j)
}

var errAppBusy = fmt.Errorf("this app is busy with another task, wait until that is done")

// appJob is a task for one app. An app does one thing at a time: nil when it is busy.
func appJob(name, title string, f func(j *Job) error) *Job {
	if _, busy := installing.Load(name); busy {
		return nil
	}
	if _, busy := appBusy.LoadOrStore(name, true); busy {
		return nil
	}
	return startJob(title, func(j *Job) error {
		defer appBusy.Delete(name)
		return f(j)
	})
}

var appBusy sync.Map

// fillCompose puts the values in the template. A value in a list line is quoted when it has
// characters that mean something in YAML, and $ is doubled: Docker reads it as a variable.
func fillCompose(tpl string, vars map[string]string) string {
	lines := strings.Split(tpl, "\n")
	for i, l := range lines {
		if !strings.Contains(l, "${") {
			continue
		}
		odd := false
		for k, v := range vars {
			if !strings.Contains(l, "${"+k+"}") {
				continue
			}
			if strings.ContainsAny(v, "#:\"'\\{}[]&*!|>%@`$,?") || v != strings.TrimSpace(v) {
				odd = true
			}
			l = strings.ReplaceAll(l, "${"+k+"}", strings.ReplaceAll(v, "$", "$$"))
		}
		if m := reListItem.FindStringSubmatch(l); odd && m != nil && !strings.HasPrefix(m[2], "\"") {
			q, _ := json.Marshal(m[2])
			l = m[1] + unescapeHTML.Replace(string(q))
		}
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}

var reListItem = regexp.MustCompile(`^(\s*- )(.*\S)\s*$`)

// json.Marshal writes < > & as codes
var unescapeHTML = strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&")

// stopAppsOn stops the apps that live below a folder.
func stopAppsOn(folder string) {
	for _, base := range appBases() {
		if !strings.HasPrefix(base, folder+"/") {
			continue
		}
		ents, _ := os.ReadDir(base)
		for _, e := range ents {
			dir := filepath.Join(base, e.Name())
			if exists(filepath.Join(dir, "compose.yml")) {
				c := compose(e.Name(), dir, "down")
				run(2*time.Minute, c[0], c[1:]...)
			}
		}
	}
}

func apiAppCompose(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	dir, err := appDir(name)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	b, _ := os.ReadFile(filepath.Join(dir, "compose.yml"))
	env, _ := os.ReadFile(filepath.Join(dir, ".env"))
	m := readAppMeta(name)
	if t := templateByID(m.Template); t != nil && m.Scheme == "" {
		m.Scheme = t.Scheme
	}
	ok(w, map[string]any{"compose": string(b), "env": string(env), "dir": dir,
		"webPort": m.WebPort, "webPath": m.WebPath, "https": m.Scheme == "https"})
}

func apiAppComposeSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string  `json:"name"`
		Compose string  `json:"compose"`
		Env     *string `json:"env"`
		WebPort *int    `json:"webPort"`
		WebPath *string `json:"webPath"`
		HTTPS   *bool   `json:"https"`
	}
	if !decode(w, r, &req) {
		return
	}
	dir, err := appDir(req.Name)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	// the Open button
	m := readAppMeta(req.Name)
	if req.WebPort != nil {
		if *req.WebPort < 0 || *req.WebPort > 65535 {
			fail(w, 400, "not a port number")
			return
		}
		m.WebPort = *req.WebPort
	}
	if req.WebPath != nil {
		p := strings.TrimSpace(*req.WebPath)
		if p != "" && !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		if hasCtl(p) || strings.ContainsAny(p, " \"'<>") {
			fail(w, 400, "bad path")
			return
		}
		m.WebPath = p
	}
	if req.HTTPS != nil {
		m.Scheme = ""
		if *req.HTTPS {
			m.Scheme = "https"
		} else if t := templateByID(m.Template); t != nil && t.Scheme == "https" {
			m.Scheme = "http"
		}
	}
	writeAppMeta(req.Name, m)
	f, ef := filepath.Join(dir, "compose.yml"), filepath.Join(dir, ".env")
	old, _ := os.ReadFile(f)
	oldEnv, hadEnv := os.ReadFile(ef)
	if req.Compose == "" || (req.Compose == string(old) && (req.Env == nil || *req.Env == string(oldEnv))) {
		ok(w, nil) // only the Open button changed
		return
	}
	os.WriteFile(f+".bak", old, 0644)
	os.WriteFile(f, []byte(req.Compose), 0644)
	if req.Env != nil {
		if hadEnv == nil {
			os.WriteFile(ef+".bak", oldEnv, 0600)
		}
		if strings.TrimSpace(*req.Env) == "" {
			os.Remove(ef)
		} else {
			os.WriteFile(ef, []byte(strings.TrimRight(*req.Env, "\n")+"\n"), 0600)
		}
	}
	undo := func() {
		os.WriteFile(f, old, 0644)
		if req.Env != nil {
			if hadEnv == nil {
				os.WriteFile(ef, oldEnv, 0600)
			} else {
				os.Remove(ef)
			}
		}
	}
	if msg := composeCheck(req.Name, dir); msg != "" {
		undo()
		fail(w, 400, msg)
		return
	}
	j := appJob(req.Name, "Apply "+req.Name, func(j *Job) error {
		return j.compose(req.Name, dir, "up", "-d", "--remove-orphans")
	})
	if j == nil {
		undo()
		fail(w, 400, errAppBusy.Error())
		return
	}
	ok(w, j)
}

func apiDockerSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AppsPath string `json:"appsPath"`
	}
	if !decode(w, r, &req) {
		return
	}
	var p string
	var err error
	if strings.TrimSpace(req.AppsPath) == "" {
		p, err = appsPath() // choose one by itself
	} else {
		p, err = setAppsPath(req.AppsPath)
	}
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ok(w, map[string]string{"appsPath": p})
}

// setAppsPath checks and saves the folder where apps keep their data.
func setAppsPath(in string) (string, error) {
	p := filepath.Clean(in)
	if !strings.HasPrefix(p, "/mnt/") {
		return "", fmt.Errorf("choose a folder on a pool (under /mnt)")
	}
	// if the path is a pool root, use a dataset "apps" so snapshots are separate
	parts := strings.Split(strings.TrimPrefix(p, "/mnt/"), "/")
	if len(parts) == 1 && poolExists(parts[0]) {
		run(30*time.Second, "zfs", "create", "-p", parts[0]+"/apps")
		p = "/mnt/" + parts[0] + "/apps"
	}
	if _, err := os.Stat(p); err != nil && !onDataDisk(p) {
		return "", fmt.Errorf("this folder would be on the system disk, is the pool connected?")
	}
	if err := os.MkdirAll(p, 0775); err != nil {
		return "", err
	}
	giveToShares(p, true)
	withState(func(s *State) error {
		old := s.Settings.AppsPath
		s.Settings.AppsPath = p
		// keep the earlier folder in view, as long as there are apps in it
		keep := []string{}
		for _, d := range append([]string{old}, s.Settings.AppsOld...) {
			if d != "" && d != p && hasApps(d) && !slices.Contains(keep, d) {
				keep = append(keep, d)
			}
		}
		s.Settings.AppsOld = keep
		return nil
	})
	return p, nil
}

func hasApps(d string) bool {
	m, _ := filepath.Glob(filepath.Join(d, "*", "compose.yml"))
	return len(m) > 0 || !exists(d) // not there now: its pool may come back
}

var rePortLine = regexp.MustCompile(`(?m)^\s*-\s*"?(?:(\d+\.\d+\.\d+\.\d+):)?(\d{1,5}):\d{1,5}(/(tcp|udp))?"?\s*$`)

// portsInUse checks the published ports of a compose file before Docker tries them.
func portsInUse(compose string) string {
	for _, m := range rePortLine.FindAllStringSubmatch(compose, -1) {
		addr := m[1] + ":" + m[2]
		if m[4] == "udp" {
			if c, err := net.ListenPacket("udp", addr); err != nil {
				return fmt.Sprintf("port %s (udp) is already in use by another program or app", m[2])
			} else {
				c.Close()
			}
			continue
		}
		if l, err := net.Listen("tcp", addr); err != nil {
			return fmt.Sprintf("port %s is already in use by another program or app", m[2])
		} else {
			l.Close()
		}
	}
	return ""
}

// apps that are being installed right now (their images may take minutes to download)
var installing sync.Map
