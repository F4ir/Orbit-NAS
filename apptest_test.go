package main

// Real test of every app in the store. Only runs with ORBIT_APPTEST=all (or a
// comma list of app ids), as root on a machine with Docker. Each app is
// installed like the web page does it, checked, and removed again.
//   go test -c -o apptest && sudo ORBIT_APPTEST=all ./apptest -test.run TestAppStore -test.v -test.timeout 10h

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func freePort(def string) string {
	if l, err := net.Listen("tcp", ":"+def); err == nil {
		l.Close()
		return def
	}
	l, _ := net.Listen("tcp", ":0")
	defer l.Close()
	return fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
}

func TestAppStore(t *testing.T) {
	sel := os.Getenv("ORBIT_APPTEST")
	if sel == "" {
		t.Skip("set ORBIT_APPTEST=all or a list of app ids")
	}
	base := "/mnt/data/.apptest"
	os.MkdirAll(base, 0775)
	dataDir = t.TempDir()
	loadState()
	withState(func(s *State) error { s.Settings.AppsPath = base; return nil })
	out, _ := os.OpenFile("/tmp/apptest-results.txt", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	defer out.Close()
	report := func(f string, a ...any) { s := fmt.Sprintf(f, a...); t.Log(s); fmt.Fprintln(out, s) }
	cc := composeCmd()
	hc := &http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	for _, tpl := range catalog {
		if sel != "all" && !strings.Contains(","+sel+",", ","+tpl.ID+",") {
			continue
		}
		name := "at-" + tpl.ID
		vars := map[string]string{}
		for _, v := range tpl.Vars {
			switch v.Type {
			case "port":
				vars[v.Key] = freePort(v.Default)
			case "path":
				vars[v.Key] = filepath.Join(base, name+"-"+strings.ToLower(v.Key))
			case "text":
				if v.Default == "" && !v.Optional {
					vars[v.Key] = "nas.example.com" // e.g. the public address WireGuard asks for
				}
			}
		}
		body, _ := json.Marshal(map[string]any{"template": tpl.ID, "name": name, "vars": vars})
		rec := httptest.NewRecorder()
		apiAppInstall(rec, httptest.NewRequest("POST", "/", bytes.NewReader(body)))
		start := time.Now()
		result, detail := "OK", ""
		if rec.Code != 200 {
			result, detail = "FAIL install", rec.Body.String()
		} else {
			jobMu.Lock()
			j := jobs[len(jobs)-1]
			jobMu.Unlock()
			for {
				jobMu.Lock()
				st := j.Status
				jobMu.Unlock()
				if st != "running" || time.Since(start) > 25*time.Minute {
					break
				}
				time.Sleep(3 * time.Second)
			}
			jobMu.Lock()
			st, lg := j.Status, j.Log
			jobMu.Unlock()
			if st != "done" {
				if len(lg) > 8 {
					lg = lg[len(lg)-8:]
				}
				result, detail = "FAIL start", strings.Join(lg, " | ")
			}
		}
		web := ""
		if result == "OK" {
			// containers must keep running, and the web page must answer
			port := vars[tpl.WebVar]
			url := ""
			if port != "" {
				sch := tpl.Scheme
				if sch == "" {
					sch = "http"
				}
				url = sch + "://127.0.0.1:" + port + tpl.WebPath
			}
			deadline := time.Now().Add(10 * time.Minute) // first start of big apps is slow on a small machine
			for time.Now().Before(deadline) {
				time.Sleep(5 * time.Second)
				psOut, _ := exec.Command(cc[0], append(append([]string{}, cc[1:]...), "-p", name, "ps", "-a", "--format", "{{.Name}} {{.State}} {{.Status}}")...).Output()
				ps := strings.TrimSpace(string(psOut))
				if strings.Contains(ps, "restarting") || strings.Contains(ps, "exited") {
					result, detail = "FAIL crash", ps
					if !strings.Contains(ps, "restarting") && time.Since(start) < 30*time.Second {
						continue
					}
					break
				}
				result, detail = "FAIL", "no answer on "+url
				if url == "" {
					result, detail = "OK", "no web page ("+ps+")"
					break
				}
				resp, err := hc.Get(url)
				if err != nil {
					detail = "no answer on " + url + ": " + err.Error()
					continue
				}
				resp.Body.Close()
				web = fmt.Sprintf("%s -> %d", url, resp.StatusCode)
				if resp.StatusCode < 500 {
					result, detail = "OK", web
					break
				}
				detail = web
			}
			if result != "OK" {
				logs, _ := exec.Command("docker", "logs", "--tail", "15", name).CombinedOutput()
				if len(logs) == 0 {
					lo, _ := exec.Command(cc[0], append(append([]string{}, cc[1:]...), "-p", name, "logs", "--tail", "15")...).CombinedOutput()
					logs = lo
				}
				detail += "\n    " + strings.ReplaceAll(strings.TrimSpace(string(logs)), "\n", "\n    ")
			}
		}
		report("%-14s %-12s %3ds  %s", tpl.ID, result, int(time.Since(start).Seconds()), detail)
		// clean up everything of this app
		dir := filepath.Join(base, name)
		exec.Command(cc[0], append(append([]string{}, cc[1:]...), "-p", name, "-f", filepath.Join(dir, "compose.yml"), "down", "-v", "--rmi", "all", "--remove-orphans")...).Run()
		os.RemoveAll(dir)
		for _, v := range tpl.Vars {
			if v.Type == "path" {
				os.RemoveAll(vars[v.Key])
			}
		}
		exec.Command("docker", "image", "prune", "-f").Run() // only leftovers, never other apps
	}
}

// Custom app: install with a .env file, change compose and .env, refuse a broken file.
func TestCustomApp(t *testing.T) {
	if !strings.Contains(os.Getenv("ORBIT_APPTEST"), "custom") {
		t.Skip("set ORBIT_APPTEST=custom")
	}
	base := "/mnt/data/.apptest-custom"
	os.MkdirAll(base, 0775)
	dataDir = t.TempDir()
	loadState()
	withState(func(s *State) error { s.Settings.AppsPath = base; return nil })
	name, p1, p2 := "at-custom", freePort("18081"), freePort("18082")
	dir := filepath.Join(base, name)
	cc := composeCmd()
	defer func() {
		exec.Command(cc[0], append(append([]string{}, cc[1:]...), "-p", name, "-f", filepath.Join(dir, "compose.yml"), "down", "-v")...).Run()
		os.RemoveAll(base)
	}()
	waitJob := func(body []byte) string {
		var j Job
		json.Unmarshal(body, &j)
		for i := 0; i < 200; i++ {
			jobMu.Lock()
			for _, x := range jobs {
				if x.ID == j.ID && x.Status != "running" {
					st := x.Status
					jobMu.Unlock()
					return st
				}
			}
			jobMu.Unlock()
			time.Sleep(time.Second)
		}
		return "timeout"
	}
	get := func(port string) string {
		for i := 0; i < 20; i++ {
			r, err := http.Get("http://127.0.0.1:" + port + "/")
			if err == nil {
				b := new(bytes.Buffer)
				b.ReadFrom(r.Body)
				r.Body.Close()
				return b.String()
			}
			time.Sleep(time.Second)
		}
		return "no answer"
	}
	compose := "services:\n  web:\n    image: nginx:alpine\n    ports:\n      - ${PORT}:80\n    volumes:\n      - ./data:/usr/share/nginx/html:ro\n"

	// broken file is refused and leaves nothing behind
	c, b := call(t, apiAppInstall, "POST", "/", map[string]any{"template": "custom", "name": name, "compose": "services:\n  web:\n    image: [broken\n"})
	if c == 200 || exists(filepath.Join(dir, "compose.yml")) {
		t.Fatalf("broken compose accepted: %d %s", c, b)
	}
	// install with .env
	c, b = call(t, apiAppInstall, "POST", "/", map[string]any{"template": "custom", "name": name, "compose": compose, "env": "PORT=" + p1, "webPort": 0})
	if c != 200 || waitJob(b) != "done" {
		t.Fatalf("install %d %s", c, b)
	}
	os.WriteFile(filepath.Join(dir, "data", "index.html"), []byte("hello one"), 0644)
	if got := get(p1); !strings.Contains(got, "hello one") {
		t.Fatalf("app not reachable on %s: %s", p1, got)
	}
	// change the port in .env and the Open button
	wp := 0
	c, b = call(t, apiAppComposeSave, "POST", "/", map[string]any{"name": name, "compose": compose, "env": "PORT=" + p2, "webPort": wp})
	if c != 200 || waitJob(b) != "done" {
		t.Fatalf("env change %d %s", c, b)
	}
	if got := get(p2); !strings.Contains(got, "hello one") {
		t.Fatalf("new port %s does not work: %s", p2, got)
	}
	// change compose: an extra environment line
	c, b = call(t, apiAppComposeSave, "POST", "/", map[string]any{"name": name, "compose": strings.Replace(compose, "    ports:", "    environment:\n      - HELLO=world\n    ports:", 1)})
	if c != 200 || waitJob(b) != "done" {
		t.Fatalf("compose change %d %s", c, b)
	}
	out, _ := exec.Command("docker", "compose", "-p", name, "exec", "-T", "web", "printenv", "HELLO").Output()
	if strings.TrimSpace(string(out)) != "world" {
		t.Errorf("compose change not applied: %q", out)
	}
	// broken edit is refused and the old file stays
	c, _ = call(t, apiAppComposeSave, "POST", "/", map[string]any{"name": name, "compose": "services: [x"})
	if c == 200 {
		t.Error("broken edit accepted")
	}
	if cur, _ := os.ReadFile(filepath.Join(dir, "compose.yml")); !strings.Contains(string(cur), "HELLO=world") {
		t.Error("old compose lost after broken edit")
	}
	// only the Open button
	https := true
	c, _ = call(t, apiAppComposeSave, "POST", "/", map[string]any{"name": name, "webPort": 1234, "https": https})
	if m := readAppMeta(name); c != 200 || m.WebPort != 1234 || m.Scheme != "https" {
		t.Errorf("open button not saved: %d %+v", c, m)
	}
	t.Log("custom app: install, .env, compose edit, broken file, open button all OK")
}

// Undo of an app update: old image and old data come back. ORBIT_APPTEST=undo, on a ZFS pool.
func TestAppUndo(t *testing.T) {
	if !strings.Contains(os.Getenv("ORBIT_APPTEST"), "undo") {
		t.Skip("set ORBIT_APPTEST=undo")
	}
	base := "/mnt/data/.apptest-undo"
	os.MkdirAll(base, 0775)
	dataDir = t.TempDir()
	loadState()
	withState(func(s *State) error { s.Settings.AppsPath = base; return nil })
	name, port := "at-undo", freePort("18090")
	dir := filepath.Join(base, name)
	cc := composeCmd()
	defer func() {
		exec.Command(cc[0], append(append([]string{}, cc[1:]...), "-p", name, "-f", filepath.Join(dir, "compose.yml"), "down", "-v")...).Run()
		dropUndo(readAppMeta(name).Undo)
		os.RemoveAll(base)
		exec.Command("docker", "rmi", "nginx:alpine", "nginx:1.27-alpine").Run()
	}()
	// pretend nginx:alpine on this NAS is an old version
	if out, err := exec.Command("docker", "pull", "-q", "nginx:1.27-alpine").CombinedOutput(); err != nil {
		t.Fatalf("pull: %s", out)
	}
	exec.Command("docker", "tag", "nginx:1.27-alpine", "nginx:alpine").Run()
	imgID := func() string {
		o, _ := exec.Command("docker", "inspect", "--format", "{{.Image}}", name+"-web-1").Output()
		return strings.TrimSpace(string(o))
	}
	wait := func(j *Job) string {
		for i := 0; i < 300; i++ {
			jobMu.Lock()
			st := j.Status
			jobMu.Unlock()
			if st != "running" {
				return st
			}
			time.Sleep(time.Second)
		}
		return "timeout"
	}
	get := func() string {
		for i := 0; i < 20; i++ {
			if r, err := http.Get("http://127.0.0.1:" + port + "/"); err == nil {
				b := new(bytes.Buffer)
				b.ReadFrom(r.Body)
				r.Body.Close()
				return b.String()
			}
			time.Sleep(time.Second)
		}
		return "no answer"
	}
	compose := "services:\n  web:\n    image: nginx:alpine\n    ports:\n      - " + port + ":80\n    volumes:\n      - ./data:/usr/share/nginx/html:ro\n"
	c, b := call(t, apiAppInstall, "POST", "/", map[string]any{"template": "custom", "name": name, "compose": compose})
	var j Job
	json.Unmarshal(b, &j)
	jobMu.Lock()
	jp := jobs[len(jobs)-1]
	jobMu.Unlock()
	if c != 200 || wait(jp) != "done" {
		t.Fatalf("install %d %s", c, b)
	}
	os.WriteFile(filepath.Join(dir, "data", "index.html"), []byte("version one"), 0644)
	oldID := imgID()
	if !strings.Contains(get(), "version one") {
		t.Fatal("app does not answer")
	}
	// update: pulls the real newest nginx:alpine
	if st := wait(updateApp(name)); st != "done" {
		t.Fatalf("update %s", st)
	}
	newID := imgID()
	if newID == oldID || newID == "" {
		t.Fatalf("update did not change the image (%s)", newID)
	}
	m := readAppMeta(name)
	if m.Undo == nil || m.Undo.Snapshot == "" || len(m.Undo.Images) != 1 {
		t.Fatalf("no undo info: %+v", m.Undo)
	}
	snap := m.Undo.Snapshot
	os.WriteFile(filepath.Join(dir, "data", "index.html"), []byte("version two"), 0644)
	// undo
	if st := wait(undoApp(name)); st != "done" {
		jobMu.Lock()
		lg := jobs[len(jobs)-1].Log
		jobMu.Unlock()
		t.Fatalf("undo %s: %v", st, lg)
	}
	if got := imgID(); got != oldID {
		t.Errorf("image not back: %s want %s", got, oldID)
	}
	if got := get(); !strings.Contains(got, "version one") {
		t.Errorf("data not back: %s", got)
	}
	if readAppMeta(name).Undo != nil {
		t.Error("undo info not cleared")
	}
	if out, _ := exec.Command("zfs", "list", "-H", "-t", "snapshot", "-o", "name").Output(); strings.Contains(string(out), snap) {
		t.Error("snapshot left behind")
	}
	if out, _ := exec.Command("docker", "images", "--format", "{{.Repository}}").Output(); strings.Contains(string(out), "orbit-undo/"+name) {
		t.Error("undo image tag left behind")
	}
	t.Log("update + undo: image and data back, snapshot and tags cleaned")
}
