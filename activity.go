package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The activity log: who changed what, when and from which computer.

type Activity struct {
	T    int64  `json:"t"`
	User string `json:"user,omitempty"` // empty = Orbit itself
	IP   string `json:"ip,omitempty"`
	What string `json:"what"` // the API path, or alert / solved / login / ...
	Item string `json:"item,omitempty"`
}

const activityKeep = 2000

var (
	actMu   sync.Mutex
	actList []Activity
)

func activityPath() string { return filepath.Join(dataDir, "activity.jsonl") }

func loadActivity() {
	f, err := os.Open(activityPath())
	if err != nil {
		return
	}
	defer f.Close()
	actMu.Lock()
	defer actMu.Unlock()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var a Activity
		if json.Unmarshal(sc.Bytes(), &a) == nil && a.T > 0 {
			actList = append(actList, a)
		}
	}
	if len(actList) > activityKeep { // once per start is enough to keep the file small
		actList = actList[len(actList)-activityKeep:]
		var b bytes.Buffer
		for _, a := range actList {
			l, _ := json.Marshal(a)
			b.Write(append(l, '\n'))
		}
		writeFileAtomic(activityPath(), b.Bytes(), 0600)
	}
}

func logActivity(user, ip, what, item string) {
	if r := []rune(item); len(r) > 200 {
		item = string(r[:200]) + "..."
	}
	a := Activity{T: time.Now().Unix(), User: user, IP: ip, What: what, Item: item}
	actMu.Lock()
	defer actMu.Unlock()
	for i := len(actList) - 1; i >= 0 && a.T-actList[i].T < 60 && user != ""; i-- {
		if o := actList[i]; o.User == a.User && o.IP == a.IP && o.What == a.What && o.Item == a.Item {
			return // ten files into one folder is one line
		}
	}
	actList = append(actList, a)
	if len(actList) > activityKeep {
		actList = actList[len(actList)-activityKeep:]
	}
	b, _ := json.Marshal(a)
	f, err := os.OpenFile(activityPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	f.Write(append(b, '\n'))
	f.Close()
}

// requests that only look at something or are too small to tell
var quietPost = map[string]bool{
	"space/scan": true, "dups/scan": true, "notify/test": true, "account/2fa/start": true, "settings/backups/find": true,
	"backup/test": true, "logout": true, "ups/find": true,
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(c int)           { s.code = c; s.ResponseWriter.WriteHeader(c) }
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// withActivity writes a line for every change that worked.
func withActivity(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request) {
		what := strings.TrimPrefix(r.URL.Path, "/api/")
		if r.Method == "GET" || quietPost[what] {
			h(w, r)
			return
		}
		item := ""
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			b, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
			if err == nil {
				item = activityItem(b)
			}
			r.Body = io.NopCloser(bytes.NewReader(b))
		} else {
			item = r.URL.Query().Get("path")
		}
		if strings.HasPrefix(what, "backup/") {
			item = backupNames(item)
		}
		user, ip := currentUser(r), clientIP(r)
		sw := &statusWriter{ResponseWriter: w, code: 200}
		h(sw, r)
		if sw.code < 300 {
			logActivity(user, ip, what, item)
		}
	}
}

// activityItem finds the thing a request is about. Only known fields are used: a password never gets in.
func activityItem(body []byte) string {
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		return ""
	}
	str := func(k string) string { s, _ := m[k].(string); return s }
	var out []string
	for _, k := range []string{"title", "name", "pool", "dataset", "disk", "path", "from", "vm", "task", "user"} {
		if v := str(k); v != "" {
			out = append(out, v)
			break
		}
	}
	if l, is := m["paths"].([]any); is && len(l) > 0 {
		s, _ := l[0].(string)
		if len(l) > 1 {
			s += " (+" + itoa(len(l)-1) + ")"
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		if v := str("id"); v != "" {
			out = append(out, v)
		}
	}
	if a := str("action"); a != "" {
		out = append(out, "("+a+")")
	}
	return strings.Join(out, " ")
}

func apiActivity(w http.ResponseWriter, r *http.Request) {
	actMu.Lock()
	defer actMu.Unlock()
	out := []Activity{}
	for i := len(actList) - 1; i >= 0 && len(out) < 300; i-- {
		out = append(out, actList[i])
	}
	ok(w, out)
}

// backupNames puts the name of a backup or place where the request has only its number.
func backupNames(item string) string {
	st := readState()
	for _, t := range st.BackupTasks {
		if t.ID != "" {
			item = strings.Replace(item, t.ID, t.Name, 1)
		}
	}
	for _, p := range st.BackupPlaces {
		if p.ID != "" {
			item = strings.Replace(item, p.ID, p.Name, 1)
		}
	}
	return item
}
