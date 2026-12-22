package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Backup of folders to another disk, another NAS or the cloud, with rclone.
//
// On the other side a task makes <folder>/<task>/current with the files, and
// <folder>/<task>/old/<date> with what was deleted or changed since, for as long as chosen.

type BackupPlace struct {
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Kind  string            `json:"kind"`
	Path  string            `json:"path"`  // folder on the other side
	Crypt bool              `json:"crypt"` // names and content are locked with a password
	Conf  map[string]string `json:"conf"`  // what the user filled in, without the secrets
}

type BackupTask struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Place    string   `json:"place"`
	Folders  []string `json:"folders"`
	Every    string   `json:"every"` // manual, hourly, daily, weekly
	Hour     int      `json:"hour"`
	KeepOld  int      `json:"keepOld"` // days that deleted and changed files stay
	LimitMB  float64  `json:"limitMB"` // MB per second, 0 = no limit
	On       bool     `json:"on"`
	Created  int64    `json:"created"`
	LastRun  int64    `json:"lastRun"`
	LastGood int64    `json:"lastGood"`
	LastErr  string   `json:"lastErr"`
	Files    int64    `json:"files"`
	Bytes    int64    `json:"bytes"`
}

type placeField struct {
	secret bool
	must   bool
}

// the fields per kind; the names are those of rclone
var placeKinds = map[string]map[string]placeField{
	"local":    {},
	"smb":      {"host": {must: true}, "user": {must: true}, "pass": {secret: true, must: true}, "share": {must: true}},
	"sftp":     {"host": {must: true}, "port": {}, "user": {must: true}, "pass": {secret: true, must: true}},
	"webdav":   {"url": {must: true}, "user": {must: true}, "pass": {secret: true, must: true}},
	"s3":       {"endpoint": {}, "region": {}, "bucket": {must: true}, "access_key_id": {must: true}, "secret_access_key": {secret: true, must: true}},
	"b2":       {"bucket": {must: true}, "account": {must: true}, "key": {secret: true, must: true}},
	"drive":    {"token": {secret: true, must: true}},
	"onedrive": {"token": {secret: true, must: true}},
	"dropbox":  {"token": {secret: true, must: true}},
}

func rclonePath() string { return filepath.Join(dataDir, "rclone") }
func rcloneConf() string { return filepath.Join(dataDir, "rclone.conf") }

var rcloneMu sync.Mutex

// ensureRclone downloads the official rclone once and checks it.
func ensureRclone(j *Job) error {
	rcloneMu.Lock()
	defer rcloneMu.Unlock()
	if exists(rclonePath()) {
		return nil
	}
	say := func(s string) {
		if j != nil {
			j.line(s)
		}
	}
	get := func(u string, limit int64) ([]byte, error) {
		c := &http.Client{Timeout: 10 * time.Minute}
		resp, err := c.Get(u)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, errors.New(resp.Status)
		}
		return io.ReadAll(io.LimitReader(resp.Body, limit))
	}
	v, err := get("https://downloads.rclone.org/version.txt", 200)
	if err != nil {
		return fmt.Errorf("rclone cannot be downloaded: %v", err)
	}
	ver := strings.TrimPrefix(strings.TrimSpace(string(v)), "rclone ")
	if !regexp.MustCompile(`^v\d+\.\d+\.\d+$`).MatchString(ver) {
		return errors.New("rclone cannot be downloaded: strange version")
	}
	name := "rclone-" + ver + "-linux-" + runtime.GOARCH + ".zip"
	say("download " + name)
	sums, err := get("https://downloads.rclone.org/"+ver+"/SHA256SUMS", 1<<20)
	if err != nil {
		return fmt.Errorf("rclone cannot be downloaded: %v", err)
	}
	want := ""
	for _, l := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[1] == name {
			want = f[0]
		}
	}
	z, err := get("https://downloads.rclone.org/"+ver+"/"+name, 300<<20)
	if err != nil {
		return fmt.Errorf("rclone cannot be downloaded: %v", err)
	}
	if h := sha256.Sum256(z); want == "" || hex.EncodeToString(h[:]) != want {
		return errors.New("the download of rclone is damaged, try again")
	}
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		if path.Base(f.Name) != "rclone" || f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		tmp := rclonePath() + ".new"
		if err := writeFileAtomic(tmp, b, 0755); err != nil {
			return err
		}
		if _, err := run(30*time.Second, tmp, "version"); err != nil {
			os.Remove(tmp)
			return fmt.Errorf("rclone does not run here: %v", err)
		}
		return os.Rename(tmp, rclonePath())
	}
	return errors.New("the download of rclone is damaged, try again")
}

func rclone(timeout time.Duration, stdin string, args ...string) (string, error) {
	return runIn(timeout, stdin, rclonePath(), append([]string{"--config", rcloneConf()}, args...)...)
}

// ---------- the config of rclone (it holds the secrets, rclone renews cloud tokens in it) ----------

type iniSection struct {
	name string
	keys []string
	val  map[string]string
}

func parseINI(s string) []*iniSection {
	var out []*iniSection
	var cur *iniSection
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			cur = &iniSection{name: l[1 : len(l)-1], val: map[string]string{}}
			out = append(out, cur)
		} else if k, v, found := strings.Cut(l, "="); found && cur != nil {
			k = strings.TrimSpace(k)
			cur.keys = append(cur.keys, k)
			cur.val[k] = strings.TrimSpace(v)
		}
	}
	return out
}

func writeINI(list []*iniSection) string {
	var b strings.Builder
	for _, s := range list {
		fmt.Fprintf(&b, "[%s]\n", s.name)
		for _, k := range s.keys {
			fmt.Fprintf(&b, "%s = %s\n", k, s.val[k])
		}
		b.WriteString("\n")
	}
	return b.String()
}

// setRemote replaces a section; nil removes it.
func setRemote(name string, kv [][2]string) error {
	rcloneMu.Lock()
	defer rcloneMu.Unlock()
	b, err := os.ReadFile(rcloneConf())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var keep []*iniSection
	for _, s := range parseINI(string(b)) {
		if s.name != name {
			keep = append(keep, s)
		}
	}
	if kv != nil {
		s := &iniSection{name: name, val: map[string]string{}}
		for _, x := range kv {
			s.keys = append(s.keys, x[0])
			s.val[x[0]] = x[1]
		}
		keep = append(keep, s)
	}
	return writeFileAtomic(rcloneConf(), []byte(writeINI(keep)), 0600)
}

func remoteSection(name string) map[string]string {
	b, _ := os.ReadFile(rcloneConf())
	for _, s := range parseINI(string(b)) {
		if s.name == name {
			return s.val
		}
	}
	return map[string]string{}
}

func obscure(pw string) (string, error) {
	o, err := rclone(20*time.Second, pw, "obscure", "-")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(o), nil
}

// where the files of a place go, in the way rclone writes it
func placeRoot(p BackupPlace) string {
	base := strings.Trim(p.Path, "/")
	switch p.Kind {
	case "local":
		return p.Path
	case "smb":
		base = path.Join(p.Conf["share"], base)
	case "s3", "b2":
		base = path.Join(p.Conf["bucket"], base)
	}
	return p.ID + ":" + base
}

// placeURL is a folder on the place, through the lock when it has one.
func placeURL(p BackupPlace, sub ...string) string {
	s := path.Join(sub...)
	if p.Crypt {
		return p.ID + "-crypt:" + s
	}
	r := placeRoot(p)
	if s == "" {
		return r
	}
	if strings.HasSuffix(r, ":") {
		return r + s
	}
	return strings.TrimSuffix(r, "/") + "/" + s
}

// plainBackup turns what rclone says into plain words.
func plainBackup(o string) string {
	l := strings.ToLower(o)
	for _, x := range [][2]string{
		{"no such host", "This address does not exist. Check the spelling."},
		{"connection refused", "The other side refuses the connection. Is it on, and is the address right?"},
		{"i/o timeout", "The other side does not answer. Is it on, and is the address right?"},
		{"deadline exceeded", "The other side does not answer. Is it on, and is the address right?"},
		{"no route to host", "The other side does not answer. Is it on, and is the address right?"},
		{"network is unreachable", "The NAS has no network connection."},
		{"unable to authenticate", "The user name or password is wrong."},
		{"logon is invalid", "The user name or password is wrong."},
		{"bad user name or password", "The user name or password is wrong."},
		{"logon failure", "The user name or password is wrong."},
		{"401 unauthorized", "The user name or password is wrong."},
		{"invalidaccesskeyid", "The key is wrong."},
		{"signaturedoesnotmatch", "The key is wrong."},
		{"bad_auth_token", "The key is wrong."},
		{"invalid_grant", "The access of this account has ended. Make a new code and fill it in again."},
		{"token expired", "The access of this account has ended. Make a new code and fill it in again."},
		{"nosuchbucket", "This bucket does not exist."},
		{"bad network name", "This shared folder does not exist on the other side."},
		{"access denied", "This user may not write there."},
		{"accessdenied", "This user may not write there."},
		{"permission denied", "This user may not write there."},
		{"no space left", "The other side is full."},
		{"quota", "The other side is full."},
		{"insufficient storage", "The other side is full."},
	} {
		if strings.Contains(l, x[0]) {
			return x[1]
		}
	}
	// the last line without the time in front
	last := lastLines(o, 1)
	last = regexp.MustCompile(`^\S+ \S+ (ERROR|CRITICAL|NOTICE|Failed)\s*:?\s*`).ReplaceAllString(last, "")
	return last
}

// ---------- places ----------

func findPlace(id string) (BackupPlace, bool) {
	for _, p := range readState().BackupPlaces {
		if p.ID == id {
			return p, true
		}
	}
	return BackupPlace{}, false
}

type placeReq struct {
	BackupPlace
	CryptPassword string `json:"cryptPassword"`
}

var reOneLine = regexp.MustCompile(`^[^\r\n\x00]*$`)

// writePlace checks a place and puts it in the config of rclone under the given name.
func writePlace(p *placeReq, old *BackupPlace) error {
	fields, known := placeKinds[p.Kind]
	if !known {
		return errors.New("unknown kind")
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || !reOneLine.MatchString(p.Name) || len(p.Name) > 60 {
		return errors.New("give it a name")
	}
	p.Path = strings.TrimSpace(p.Path)
	if !reOneLine.MatchString(p.Path) || strings.Contains("/"+p.Path+"/", "/../") {
		return errors.New("the folder is not right")
	}
	before := map[string]string{}
	if old != nil {
		before = remoteSection(old.ID)
	}
	show := map[string]string{}
	var kv [][2]string
	add := func(k, v string) { kv = append(kv, [2]string{k, v}) }
	if p.Kind == "local" {
		p.Path = cleanMnt(p.Path)
		if p.Path == "" || p.Path == "/mnt" || !insideMnt(p.Path) {
			return errors.New("choose a folder on a pool or disk")
		}
		if err := noWrite(p.Path); err != nil {
			return err
		}
		if err := os.MkdirAll(p.Path, 0755); err != nil {
			return err
		}
	} else {
		add("type", p.Kind)
	}
	names := make([]string, 0, len(fields))
	for f := range fields {
		names = append(names, f)
	}
	sort.Strings(names)
	for _, f := range names {
		d := fields[f]
		v := strings.TrimSpace(p.Conf[f])
		if d.secret && (v == "" || v == secretSet) && before[f] != "" {
			add(f, before[f]) // keep what was there
			continue
		}
		if !reOneLine.MatchString(v) {
			v = strings.Join(strings.Fields(v), " ") // a code that was copied over several lines
		}
		if v == "" && d.must {
			return errors.New("fill in all fields")
		}
		if v == "" {
			continue
		}
		if !d.secret {
			show[f] = v
		}
		switch {
		case f == "share" || f == "bucket": // part of the path, not of the config
			if strings.ContainsAny(v, "/\\:") {
				return errors.New("the name of the shared folder or bucket has no slashes")
			}
			continue
		case f == "pass":
			x, err := obscure(v)
			if err != nil {
				return err
			}
			v = x
		case f == "port" && !reDigits.MatchString(v):
			return errors.New("the port is a number")
		case f == "url":
			if u, err := url.Parse(v); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return errors.New("this address is not right")
			}
		case f == "host" && !reUPSHost.MatchString(v):
			return errors.New("this address is not right")
		case f == "token":
			t, err := cloudToken(v)
			if err != nil {
				return err
			}
			v = t
		}
		add(f, v)
	}
	switch p.Kind {
	case "webdav":
		vendor := "other"
		if strings.Contains(show["url"], "/remote.php/") {
			vendor = "nextcloud"
		}
		add("vendor", vendor)
	case "s3":
		prov := "Other"
		if show["endpoint"] == "" || strings.Contains(show["endpoint"], "amazonaws.com") {
			prov = "AWS"
		}
		add("provider", prov)
	case "drive":
		add("scope", "drive")
	case "onedrive":
		tok := ""
		for _, x := range kv {
			if x[0] == "token" {
				tok = x[1]
			}
		}
		if before["drive_id"] != "" && tok == before["token"] {
			add("drive_id", before["drive_id"])
			add("drive_type", before["drive_type"])
		} else {
			id, kind, err := oneDrive(tok)
			if err != nil {
				return err
			}
			add("drive_id", id)
			add("drive_type", kind)
		}
	}
	p.Conf = show
	if p.Kind != "local" {
		if err := setRemote(p.ID, kv); err != nil {
			return err
		}
	}
	// the lock on top of it
	if !p.Crypt {
		return setRemote(p.ID+"-crypt", nil)
	}
	lock := ""
	if old != nil {
		lock = remoteSection(old.ID + "-crypt")["password"]
	}
	if p.CryptPassword != "" && p.CryptPassword != secretSet {
		if err := validPassphrase(p.CryptPassword); err != nil {
			return err
		}
		x, err := obscure(p.CryptPassword)
		if err != nil {
			return err
		}
		lock = x
	}
	if lock == "" {
		return errors.New("choose a password for the lock")
	}
	return setRemote(p.ID+"-crypt", [][2]string{{"type", "crypt"}, {"remote", placeRoot(p.BackupPlace)}, {"password", lock}})
}

// cloudToken takes the code that "rclone authorize" prints, also with the lines around it.
func cloudToken(s string) (string, error) {
	i, k := strings.Index(s, "{"), strings.LastIndex(s, "}")
	if i >= 0 && k > i {
		var j map[string]any
		if json.Unmarshal([]byte(s[i:k+1]), &j) == nil && j["access_token"] != nil {
			b, _ := json.Marshal(j)
			return string(b), nil
		}
	}
	return "", errors.New("this code is not complete, copy everything between { and }")
}

// oneDrive finds the drive that belongs to an account, OneDrive needs its number.
func oneDrive(token string) (id, kind string, err error) {
	var t struct {
		AccessToken string `json:"access_token"`
	}
	json.Unmarshal([]byte(token), &t)
	req, _ := http.NewRequest("GET", "https://graph.microsoft.com/v1.0/me/drive", nil)
	req.Header.Set("Authorization", "Bearer "+t.AccessToken)
	resp, err := notifyClient.Do(req)
	if err != nil {
		return "", "", errors.New("Microsoft cannot be reached")
	}
	defer resp.Body.Close()
	var d struct {
		ID        string `json:"id"`
		DriveType string `json:"driveType"`
	}
	json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d)
	if d.ID == "" {
		return "", "", errors.New("OneDrive does not accept this code. Make a new one, it is valid for one hour")
	}
	return d.ID, d.DriveType, nil
}

// testPlace writes a small file and removes it again.
func testPlace(p BackupPlace) error {
	flags := []string{"--contimeout", "12s", "--timeout", "30s", "--retries", "1", "--low-level-retries", "2"}
	dst := placeURL(p, ".orbit-test-"+randHex(4))
	if o, err := rclone(90*time.Second, "orbit\n", append([]string{"rcat", dst}, flags...)...); err != nil {
		return errors.New(plainBackup(o))
	}
	if o, err := rclone(60*time.Second, "", append([]string{"deletefile", dst}, flags...)...); err != nil {
		return errors.New(plainBackup(o))
	}
	return nil
}

func apiBackup(w http.ResponseWriter, r *http.Request) {
	st := readState()
	places := st.BackupPlaces
	if places == nil {
		places = []BackupPlace{}
	}
	type out struct {
		BackupTask
		Running  bool   `json:"running"`
		Progress string `json:"progress"`
	}
	list := []out{}
	for _, t := range st.BackupTasks {
		o := out{BackupTask: t}
		bkMu.Lock()
		if x := bkRunning[t.ID]; x != nil {
			o.Running, o.Progress = true, x.progress
		}
		bkMu.Unlock()
		list = append(list, o)
	}
	ok(w, map[string]any{"places": places, "tasks": list, "ready": exists(rclonePath())})
}

func apiBackupPlaceSave(w http.ResponseWriter, r *http.Request) {
	var p placeReq
	if !decode(w, r, &p) {
		return
	}
	if err := ensureRclone(nil); err != nil {
		fail(w, 400, err.Error())
		return
	}
	var old *BackupPlace
	if p.ID != "" {
		o, is := findPlace(p.ID)
		if !is {
			fail(w, 400, "not found")
			return
		}
		old = &o
		if o.Kind != p.Kind || o.Crypt != p.Crypt {
			fail(w, 400, "make a new place for that, the files on the old one stay as they are")
			return
		}
	}
	// try it under another name first: a mistake never breaks a place that works
	id := p.ID
	if id == "" {
		id = "p" + randHex(4)
	}
	p.ID = id + "try"
	defer func() { setRemote(id+"try", nil); setRemote(id+"try-crypt", nil) }()
	if err := writePlace(&p, old); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := testPlace(p.BackupPlace); err != nil {
		fail(w, 400, err.Error())
		return
	}
	sec, lock := remoteSection(p.ID), remoteSection(p.ID+"-crypt")
	p.ID = id
	copyRemote := func(name string, v map[string]string) error {
		if len(v) == 0 {
			return setRemote(name, nil)
		}
		var kv [][2]string
		kv = append(kv, [2]string{"type", v["type"]})
		for k, x := range v {
			if k == "remote" {
				x = placeRoot(p.BackupPlace)
			}
			if k != "type" {
				kv = append(kv, [2]string{k, x})
			}
		}
		return setRemote(name, kv)
	}
	if err := errors.Join(copyRemote(id, sec), copyRemote(id+"-crypt", lock)); err != nil {
		fail(w, 500, err.Error())
		return
	}
	withState(func(s *State) error {
		for i := range s.BackupPlaces {
			if s.BackupPlaces[i].ID == id {
				s.BackupPlaces[i] = p.BackupPlace
				return nil
			}
		}
		s.BackupPlaces = append(s.BackupPlaces, p.BackupPlace)
		return nil
	})
	ok(w, map[string]string{"id": id})
}

func apiBackupPlaceDelete(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID string }
	if !decode(w, r, &req) {
		return
	}
	for _, t := range readState().BackupTasks {
		if t.Place == req.ID {
			fail(w, 400, "a backup still uses this place, delete that first")
			return
		}
	}
	setRemote(req.ID+"-crypt", nil)
	setRemote(req.ID, nil)
	withState(func(s *State) error {
		var keep []BackupPlace
		for _, p := range s.BackupPlaces {
			if p.ID != req.ID {
				keep = append(keep, p)
			}
		}
		s.BackupPlaces = keep
		return nil
	})
	ok(w, nil)
}

// ---------- tasks ----------

func findTask(id string) (BackupTask, bool) {
	for _, t := range readState().BackupTasks {
		if t.ID == id {
			return t, true
		}
	}
	return BackupTask{}, false
}

func below(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

func apiBackupTaskSave(w http.ResponseWriter, r *http.Request) {
	var t BackupTask
	if !decode(w, r, &t) {
		return
	}
	old, is := findTask(t.ID)
	if t.ID != "" && !is {
		fail(w, 400, "not found")
		return
	}
	t.Name = strings.TrimSpace(t.Name)
	if !regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} _.-]{0,40}$`).MatchString(t.Name) {
		fail(w, 400, "name: letters, numbers, spaces, - and _")
		return
	}
	pl, isP := findPlace(t.Place)
	if !isP {
		fail(w, 400, "choose where the backup goes")
		return
	}
	if is && (old.Name != t.Name || old.Place != t.Place) {
		fail(w, 400, "make a new backup for that, the files of this one stay where they are")
		return
	}
	for _, x := range readState().BackupTasks {
		if x.ID != t.ID && x.Place == t.Place && strings.EqualFold(x.Name, t.Name) {
			fail(w, 400, "this name is already taken")
			return
		}
	}
	if len(t.Folders) == 0 {
		fail(w, 400, "choose at least one folder")
		return
	}
	names := map[string]bool{}
	for i, f := range t.Folders {
		f = cleanMnt(f)
		if st, err := os.Stat(f); f == "" || f == "/mnt" || err != nil || !st.IsDir() || !insideMnt(f) {
			fail(w, 400, "a chosen folder does not exist")
			return
		}
		if pl.Kind == "local" && (below(pl.Path, f) || below(f, pl.Path)) {
			fail(w, 400, "the backup cannot go into a folder that is backed up itself, choose another disk")
			return
		}
		if names[strings.ToLower(filepath.Base(f))] {
			fail(w, 400, "two chosen folders have the same name, make a backup for each")
			return
		}
		names[strings.ToLower(filepath.Base(f))] = true
		t.Folders[i] = f
	}
	if !has([]string{"manual", "hourly", "daily", "weekly"}, t.Every) || t.Hour < 0 || t.Hour > 23 || t.KeepOld < 0 || t.KeepOld > 3650 || t.LimitMB < 0 || t.LimitMB > 10000 {
		fail(w, 400, "bad schedule")
		return
	}
	withState(func(s *State) error {
		if !is {
			t.ID, t.Created = "t"+randHex(4), time.Now().Unix()
			t.LastRun, t.LastGood, t.LastErr, t.Files, t.Bytes = 0, 0, "", 0, 0
			s.BackupTasks = append(s.BackupTasks, t)
			return nil
		}
		for i := range s.BackupTasks {
			if x := &s.BackupTasks[i]; x.ID == t.ID {
				x.Folders, x.Every, x.Hour, x.KeepOld, x.LimitMB, x.On = t.Folders, t.Every, t.Hour, t.KeepOld, t.LimitMB, t.On
			}
		}
		return nil
	})
	ok(w, map[string]string{"id": t.ID})
}

func apiBackupTaskAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Action, Folder, To string }
	if !decode(w, r, &req) {
		return
	}
	t, is := findTask(req.ID)
	if !is {
		fail(w, 400, "not found")
		return
	}
	bkMu.Lock()
	busy := bkRunning[t.ID]
	bkMu.Unlock()
	switch req.Action {
	case "run":
		if busy != nil {
			fail(w, 400, "this backup is busy")
			return
		}
		ok(w, startBackup(t))
	case "stop":
		if busy != nil {
			busy.stop()
		}
		ok(w, nil)
	case "delete": // the files on the other side stay
		if busy != nil {
			fail(w, 400, "this backup is busy")
			return
		}
		withState(func(s *State) error {
			var keep []BackupTask
			for _, x := range s.BackupTasks {
				if x.ID != t.ID {
					keep = append(keep, x)
				}
			}
			s.BackupTasks = keep
			return nil
		})
		ok(w, nil)
	case "restore":
		p, isP := findPlace(t.Place)
		to := cleanMnt(req.To)
		if !isP || to == "" || to == "/mnt" || !insideMnt(to) {
			fail(w, 400, "choose a folder on a pool or disk")
			return
		}
		if err := noWrite(to); err != nil {
			fail(w, 400, err.Error())
			return
		}
		if req.Folder != "" && !has(baseNames(t.Folders), req.Folder) {
			fail(w, 400, "not found")
			return
		}
		if ents, _ := os.ReadDir(to); len(ents) > 0 {
			fail(w, 400, "choose an empty or new folder, then nothing is overwritten")
			return
		}
		ok(w, startJob("Put back "+t.Name, func(j *Job) error { return restoreBackupFiles(j, t, p, req.Folder, to) }))
	default:
		fail(w, 400, "unknown action")
	}
}

func baseNames(l []string) []string {
	var out []string
	for _, f := range l {
		out = append(out, filepath.Base(f))
	}
	return out
}

type bkRun struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	stopped  bool
	progress string // with bkMu
}

func (b *bkRun) stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopped = true
	if b.cmd != nil && b.cmd.Process != nil {
		b.cmd.Process.Signal(syscall.SIGTERM)
	}
}

var (
	bkMu      sync.Mutex
	bkRunning = map[string]*bkRun{}
	bkOne     sync.Mutex // one at a time: disks and internet stay usable
)

func startBackup(t BackupTask) *Job {
	b := &bkRun{}
	bkMu.Lock()
	bkRunning[t.ID] = b
	bkMu.Unlock()
	return startJob("Backup "+t.Name, func(j *Job) error {
		defer func() {
			bkMu.Lock()
			delete(bkRunning, t.ID)
			bkMu.Unlock()
		}()
		bkOne.Lock()
		defer bkOne.Unlock()
		files, size, err := runBackup(j, t, b)
		withState(func(s *State) error {
			for i := range s.BackupTasks {
				x := &s.BackupTasks[i]
				if x.ID != t.ID {
					continue
				}
				x.LastRun = time.Now().Unix()
				switch {
				case b.stopped:
					x.LastErr = ""
				case err != nil:
					x.LastErr = err.Error()
				default:
					x.LastErr, x.LastGood, x.Files, x.Bytes = "", x.LastRun, files, size
				}
			}
			return nil
		})
		if b.stopped {
			return errors.New("stopped")
		}
		return err
	})
}

// checkSource makes sure that a folder is really there. An unplugged disk or a locked pool looks
// like an empty folder, and the backup would then lose all its files.
func checkSource(f string, before int64) error {
	st, err := os.Stat(f)
	if err != nil || !st.IsDir() || mountGone(f) {
		return errors.New(msg("source-gone", f))
	}
	ents, err := os.ReadDir(f)
	if err != nil {
		return err
	}
	if len(ents) == 0 && before > 0 {
		return errors.New(msg("source-empty", f))
	}
	return nil
}

func runBackup(j *Job, t BackupTask, b *bkRun) (files, size int64, err error) {
	p, is := findPlace(t.Place)
	if !is {
		return 0, 0, errors.New("the place of this backup is gone")
	}
	if err := ensureRclone(j); err != nil {
		return 0, 0, err
	}
	if p.Kind == "local" {
		if err := noWrite(p.Path); err != nil {
			return 0, 0, err
		}
	}
	for _, f := range t.Folders {
		if err := checkSource(f, t.Files); err != nil {
			return 0, 0, err
		}
	}
	stamp := time.Now().Format("2006-01-02_15-04-05")
	var bad error
	for _, f := range t.Folders {
		name := filepath.Base(f)
		args := []string{"sync", f, placeURL(p, t.Name, "current", name), "--exclude", "/.recycle/**", "--exclude", "/.orbit/**", "--exclude", ".zfs/**",
			"--create-empty-src-dirs", "--fast-list", "--transfers", "4", "--retries", "2", "--links"}
		if t.KeepOld > 0 {
			args = append(args, "--backup-dir", placeURL(p, t.Name, "old", stamp, name))
		}
		if t.LimitMB > 0 {
			args = append(args, "--bwlimit", strconv.FormatFloat(t.LimitMB, 'f', 2, 64)+"M")
		}
		j.line(f + " > " + p.Name)
		if err := b.rclone(j, args...); err != nil {
			if b.stopped {
				return 0, 0, err
			}
			j.line(err.Error())
			bad = err // the other folders still go
		}
	}
	if bad != nil {
		return 0, 0, bad
	}
	if t.KeepOld > 0 {
		cleanOld(j, t, p)
	}
	o, err := rclone(10*time.Minute, "", "size", "--json", "--fast-list", placeURL(p, t.Name, "current"))
	if err == nil {
		var s struct{ Count, Bytes int64 }
		if i := strings.Index(o, "{"); i >= 0 && json.Unmarshal([]byte(o[i:]), &s) == nil {
			files, size = s.Count, s.Bytes
		}
	}
	j.line(fmt.Sprintf("%d files, %s", files, fmtSize(size)))
	return files, size, nil
}

// rclone runs a transfer and shows how far it is.
func (b *bkRun) rclone(j *Job, args ...string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := exec.CommandContext(ctx, rclonePath(), append([]string{"--config", rcloneConf(), "--stats", "3s", "--stats-one-line", "--stats-log-level", "NOTICE", "--use-json-log"}, args...)...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	pr, pw := io.Pipe()
	c.Stdout, c.Stderr = pw, pw
	b.mu.Lock()
	if b.stopped {
		b.mu.Unlock()
		return errors.New("stopped")
	}
	if err := c.Start(); err != nil {
		b.mu.Unlock()
		return err
	}
	b.cmd = c
	b.mu.Unlock()
	var last string
	done := make(chan struct{})
	go func() {
		defer close(done)
		dec := json.NewDecoder(pr)
		for {
			var l struct {
				Level, Msg, Object string
				Stats              *struct {
					Bytes, TotalBytes int64
					Speed             float64
					ETA               *float64 `json:"eta"`
				}
			}
			if err := dec.Decode(&l); err != nil {
				io.Copy(io.Discard, pr)
				return
			}
			if l.Stats != nil {
				s := fmtSize(l.Stats.Bytes)
				if l.Stats.TotalBytes > 0 {
					s = fmt.Sprintf("%d%% · %s / %s · %s/s", l.Stats.Bytes*100/l.Stats.TotalBytes, fmtSize(l.Stats.Bytes), fmtSize(l.Stats.TotalBytes), fmtSize(int64(l.Stats.Speed)))
				}
				bkMu.Lock()
				b.progress = s
				bkMu.Unlock()
				continue
			}
			if l.Level == "error" || l.Level == "critical" || l.Level == "fatal" {
				if l.Object != "" {
					l.Msg = l.Object + ": " + l.Msg
				}
				last = l.Msg
				j.line(l.Msg)
			}
		}
	}()
	err := c.Wait()
	pw.Close()
	<-done
	b.mu.Lock()
	b.cmd = nil
	b.mu.Unlock()
	if err != nil && last != "" {
		return errors.New(plainBackup(last))
	}
	return err
}

// cleanOld removes the folders with old versions after the chosen number of days.
func cleanOld(j *Job, t BackupTask, p BackupPlace) {
	o, err := rclone(2*time.Minute, "", "lsf", "--dirs-only", placeURL(p, t.Name, "old"))
	if err != nil {
		return // there is none yet
	}
	for _, d := range oldFolders(strings.Split(o, "\n"), time.Now().AddDate(0, 0, -t.KeepOld)) {
		if _, err := rclone(30*time.Minute, "", "purge", placeURL(p, t.Name, "old", d)); err == nil {
			j.line("old versions of " + d + " removed")
		}
	}
}

func oldFolders(list []string, before time.Time) []string {
	var out []string
	for _, d := range list {
		d = strings.TrimSuffix(strings.TrimSpace(d), "/")
		if at, err := time.ParseInLocation("2006-01-02_15-04-05", d, time.Local); err == nil && at.Before(before) {
			out = append(out, d)
		}
	}
	return out
}

// restoreBackupFiles copies a backup to an empty folder: nothing is overwritten.
func restoreBackupFiles(j *Job, t BackupTask, p BackupPlace, folder, to string) error {
	if err := ensureRclone(j); err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0775); err != nil {
		return err
	}
	b := &bkRun{}
	if err := b.rclone(j, "copy", placeURL(p, t.Name, "current", folder), to, "--create-empty-src-dirs", "--links", "--transfers", "4"); err != nil {
		return err
	}
	// everybody with access to the shares can use the files
	run(10*time.Minute, "chgrp", "-R", nasGroup, to)
	run(10*time.Minute, "chmod", "-R", "g+rwX", to)
	j.line("the files are in " + to)
	return nil
}

func backupTaskLoop() {
	time.Sleep(3 * time.Minute)
	for {
		now := time.Now()
		for _, t := range readState().BackupTasks {
			bkMu.Lock()
			busy := bkRunning[t.ID] != nil
			bkMu.Unlock()
			last := max(t.LastRun, t.Created)
			if t.On && !busy && t.Every != "manual" && taskDue(SnapTask{Every: t.Every, Hour: t.Hour, LastRun: last}, now) {
				startBackup(t)
			}
		}
		time.Sleep(time.Minute)
	}
}

func backupAlerts() []Alert {
	var out []Alert
	for _, t := range readState().BackupTasks {
		if !t.On {
			continue
		}
		if t.LastErr != "" {
			out = append(out, Alert{ID: "backup:" + t.ID, Kind: "backup", Level: "bad", Text: msg("backup-failed", t.Name, trErr(t.LastErr)), Link: "#backup"})
			continue
		}
		days := map[string]int64{"hourly": 1, "daily": 3, "weekly": 10}[t.Every]
		if since := (time.Now().Unix() - max(t.LastGood, t.Created)) / 86400; days > 0 && since >= days {
			out = append(out, Alert{ID: "backup:" + t.ID, Kind: "backup", Level: "warn", Text: msg("backup-old", t.Name, since), Link: "#backup"})
		}
	}
	return out
}
