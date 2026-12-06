package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
)

// File manager in the browser: everything stays inside /mnt.

type FileEntry struct {
	Name     string `json:"name"`
	Dir      bool   `json:"dir"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Gone     bool   `json:"gone,omitempty"` // a pool or disk that is not connected
}

type ShareLink struct {
	Token   string `json:"token"`
	Path    string `json:"path"`
	Expires int64  `json:"expires"` // 0 = never
	Created int64  `json:"created"`
}

// filesRoot is where the file manager may work (tests use a temp folder).
var filesRoot = "/mnt"

func underRoot(p string) bool { return p == filesRoot || strings.HasPrefix(p, filesRoot+"/") }

// safePath cleans p and makes sure it (and where its links lead) stays under the root.
func safePath(p string) (string, error) {
	if hasCtl(p) {
		return "", fmt.Errorf("bad path")
	}
	c := filepath.Clean("/" + p)
	if !underRoot(c) {
		return "", fmt.Errorf("only /mnt can be used")
	}
	// check where links lead, also for a new name inside a linked folder
	for q := c; ; q = filepath.Dir(q) {
		if real, err := filepath.EvalSymlinks(q); err == nil {
			if !underRoot(real) {
				return "", fmt.Errorf("only /mnt can be used")
			}
			break
		}
		if q == "/" {
			break
		}
	}
	return c, nil
}

// isProtected: the root itself and pool/disk roots may not be deleted or renamed here.
func isProtected(p string) bool {
	return p == filesRoot || filepath.Dir(p) == filesRoot
}

// giveToShares makes new files usable from SMB/NFS shares and apps. In a share the
// extra rights come from the folder by themselves; call moveRights for a folder that
// was made somewhere else.
func giveToShares(p string, dir bool) {
	gid := nasGid()
	if gid < 0 {
		gid = 100
	}
	os.Lchown(p, 65534, gid)
	if dir {
		os.Chmod(p, 0775|os.ModeSetgid)
	} else {
		os.Chmod(p, 0664)
	}
}

func apiFilesList(w http.ResponseWriter, r *http.Request) {
	p, err := safePath(r.URL.Query().Get("path"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		fail(w, 400, plainErr(err))
		return
	}
	hidden := r.URL.Query().Get("hidden") == "1"
	out := []FileEntry{}
	for _, e := range ents {
		if !hidden && strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		dir := info.IsDir()
		if info.Mode()&os.ModeSymlink != 0 {
			if st, err := os.Stat(filepath.Join(p, e.Name())); err == nil {
				dir = st.IsDir()
			}
		}
		out = append(out, FileEntry{Name: e.Name(), Dir: dir, Size: info.Size(), Modified: info.ModTime().Unix(), Gone: p == "/mnt" && mountGone("/mnt/"+e.Name())})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	size, used, free := statVol(p)
	ok(w, map[string]any{"path": p, "entries": out, "size": size, "used": used, "free": free})
}

// serveFile sends one file, or a folder as a zip.
func serveFile(w http.ResponseWriter, r *http.Request, p string, inline bool) {
	st, err := os.Stat(p)
	if err != nil {
		http.Error(w, "not found", 404)
		return
	}
	name := filepath.Base(p)
	if st.IsDir() {
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name+".zip"))
		zw := zip.NewWriter(w)
		filepath.Walk(p, func(fp string, fi os.FileInfo, err error) error {
			if err != nil || fi.IsDir() || !fi.Mode().IsRegular() {
				return nil
			}
			rel, _ := filepath.Rel(filepath.Dir(p), fp)
			h, _ := zip.FileInfoHeader(fi)
			h.Name = filepath.ToSlash(rel)
			h.Method = zip.Store // fast; most big files are compressed already
			f, err := os.Open(fp)
			if err != nil {
				return nil
			}
			defer f.Close()
			if dst, err := zw.CreateHeader(h); err == nil {
				io.Copy(dst, f)
			}
			return nil
		})
		zw.Close()
		return
	}
	f, err := os.Open(p)
	if err != nil {
		http.Error(w, "cannot open", 403)
		return
	}
	defer f.Close()
	disp := "attachment"
	if inline {
		disp = "inline"
		if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		// never let an uploaded html/svg run scripts on our origin
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'")
	}
	w.Header().Set("Content-Disposition", disp+"; filename*=UTF-8''"+url.PathEscape(name))
	http.ServeContent(w, r, name, st.ModTime(), f)
}

func apiFilesDownload(w http.ResponseWriter, r *http.Request) {
	p, err := safePath(r.URL.Query().Get("path"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	serveFile(w, r, p, r.URL.Query().Get("inline") == "1")
}

// apiFilesUpload streams files to disk (no size limit, no memory buffering).
func apiFilesUpload(w http.ResponseWriter, r *http.Request) {
	dir, err := safePath(r.URL.Query().Get("path"))
	if err != nil {
		fail(w, 400, plainErr(err))
		return
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		fail(w, 400, "folder not found")
		return
	}
	if err := noWrite(dir); err != nil {
		fail(w, 400, err.Error())
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		fail(w, 400, "bad upload")
		return
	}
	n := 0
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			fail(w, 400, "upload stopped: "+plainErr(err))
			return
		}
		// the browser sends the relative path for folder uploads
		// (part.FileName() drops the folders, so read the raw name)
		_, params, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		name := params["filename"]
		rel := filepath.Clean("/" + filepath.FromSlash(name))
		if name == "" || hasCtl(rel) || strings.Contains(rel, "/../") {
			continue
		}
		dst := filepath.Join(dir, rel)
		if !strings.HasPrefix(dst, dir+"/") {
			continue
		}
		if _, err := safePath(dst); err != nil {
			continue
		}
		if err := makeDirs(filepath.Dir(dst)); err != nil {
			fail(w, 400, plainErr(err))
			return
		}
		tmp := dst + ".uploading"
		os.Remove(tmp) // left over from an upload that was stopped
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
		if err != nil {
			fail(w, 400, plainErr(err))
			return
		}
		_, err = io.Copy(f, part)
		if e := f.Close(); err == nil {
			err = e // a full disk may only show up here
		}
		if err == nil {
			giveToShares(tmp, false)
			err = os.Rename(tmp, dst)
		}
		if err != nil {
			os.Remove(tmp)
			fail(w, 400, "upload stopped: "+plainErr(err))
			return
		}
		n++
	}
	ok(w, map[string]int{"files": n})
}

// makeDirs makes a folder and the ones above it, usable from the shares.
func makeDirs(dir string) error {
	if exists(dir) {
		return nil
	}
	if err := makeDirs(filepath.Dir(dir)); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0775); err != nil && !os.IsExist(err) {
		return err
	}
	giveToShares(dir, true)
	return nil
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func apiFilesMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct{ Path, Name string }
	if !decode(w, r, &req) {
		return
	}
	dir, err := safePath(req.Path)
	if err != nil || !validName(req.Name) {
		fail(w, 400, "bad name")
		return
	}
	if err := noWrite(dir); err != nil {
		fail(w, 400, err.Error())
		return
	}
	p := filepath.Join(dir, req.Name)
	if exists(p) {
		fail(w, 400, "this name already exists")
		return
	}
	if err := os.Mkdir(p, 0775); err != nil {
		fail(w, 400, plainErr(err))
		return
	}
	giveToShares(p, true)
	ok(w, nil)
}

func validName(n string) bool {
	return strings.TrimSpace(n) != "" && n != "." && n != ".." && !strings.ContainsAny(n, "/\\") && !hasCtl(n) && len(n) <= 255
}

func apiFilesRename(w http.ResponseWriter, r *http.Request) {
	var req struct{ Path, Name string }
	if !decode(w, r, &req) {
		return
	}
	p, err := safePath(req.Path)
	if err != nil || isProtected(p) || !validName(req.Name) {
		fail(w, 400, "bad name")
		return
	}
	if err := inUse(p, vmDisks()); err != nil {
		fail(w, 400, err.Error())
		return
	}
	dst := filepath.Join(filepath.Dir(p), req.Name)
	if dst == p {
		ok(w, nil)
		return
	}
	if exists(dst) {
		// "photos" to "Photos" on a folder that does not know capitals is the same file
		a, _ := os.Lstat(p)
		b, _ := os.Lstat(dst)
		if a == nil || b == nil || !os.SameFile(a, b) || !strings.EqualFold(filepath.Base(p), req.Name) {
			fail(w, 400, "this name already exists")
			return
		}
	}
	if err := os.Rename(p, dst); err != nil {
		fail(w, 400, plainErr(err))
		return
	}
	ok(w, nil)
}

func copyTree(src, dst string) error {
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		l, _ := os.Readlink(src)
		return os.Symlink(l, dst)
	}
	if !st.IsDir() && !st.Mode().IsRegular() {
		return nil // sockets and pipes of a program: nothing to copy
	}
	if st.IsDir() {
		if err := os.MkdirAll(dst, 0775); err != nil {
			return err
		}
		giveToShares(dst, true)
		ents, _ := os.ReadDir(src)
		for _, e := range ents {
			if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	giveToShares(dst, false)
	if st.Mode()&0100 != 0 {
		os.Chmod(dst, 0775) // a program stays a program
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chtimes(dst, time.Now(), st.ModTime())
}

// apiFilesMove moves or copies items into a folder (as a job, it can take long).
func apiFilesMove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
		Dest  string   `json:"dest"`
		Copy  bool     `json:"copy"`
	}
	if !decode(w, r, &req) {
		return
	}
	dest, err := safePath(req.Dest)
	if err != nil || !exists(dest) {
		fail(w, 400, "folder not found")
		return
	}
	if err := noWrite(dest); err != nil {
		fail(w, 400, plainErr(err))
		return
	}
	var srcs []string
	disks := vmDisks()
	for _, p := range req.Paths {
		s, err := safePath(p)
		if err != nil || (!req.Copy && isProtected(s)) {
			fail(w, 400, "bad path")
			return
		}
		if dest == s || strings.HasPrefix(dest, s+"/") {
			fail(w, 400, "a folder cannot go inside itself")
			return
		}
		if !exists(s) {
			fail(w, 400, fileTexts[syscall.ENOENT])
			return
		}
		if !req.Copy {
			if err := inUse(s, disks); err != nil {
				fail(w, 400, err.Error())
				return
			}
		}
		if exists(filepath.Join(dest, filepath.Base(s))) {
			fail(w, 400, filepath.Base(s)+": this name already exists")
			return
		}
		srcs = append(srcs, s)
	}
	title := "Move files"
	if req.Copy {
		title = "Copy files"
	}
	j := startJob(title, func(j *Job) error {
		for _, s := range srcs {
			d := filepath.Join(dest, filepath.Base(s))
			j.line(s + " -> " + d)
			if exists(d) { // made in the meantime: never write over it
				return fmt.Errorf("%s: this name already exists", filepath.Base(d))
			}
			if !req.Copy && os.Rename(s, d) == nil {
				moveRights(d)
				continue
			}
			if err := copyTree(s, d); err != nil {
				os.RemoveAll(d) // half a copy is of no use
				return err
			}
			moveRights(d)
			if !req.Copy {
				if err := os.RemoveAll(s); err != nil {
					return err
				}
			}
		}
		return nil
	})
	ok(w, j)
}

// vmDisks are the disk files of all VMs, with the name of the VM.
func vmDisks() map[string]string {
	out := map[string]string{}
	if !virtInstalled() {
		return out
	}
	for _, v := range listVMs() {
		for _, d := range v.Disks {
			if d.Device == "disk" && d.Source != "" {
				out[d.Source] = v.Name
			}
		}
	}
	return out
}

// inUse tells why something may not be renamed, moved or deleted: something else needs it.
func inUse(p string, disks map[string]string) error { return inUseExcept(p, disks, false) }

// inUseExcept: with zfsOK a ZFS dataset in the way is fine (the caller deletes it on purpose).
func inUseExcept(p string, disks map[string]string, zfsOK bool) error {
	below := func(x string) bool { return x == p || strings.HasPrefix(x, p+"/") }
	for d, name := range disks {
		if below(d) {
			return fmt.Errorf("VM %s uses this, remove it first", name)
		}
	}
	st := readState()
	for _, s := range st.Shares {
		if below(s.Path) {
			return fmt.Errorf("share %s uses this folder, remove it first", s.Name)
		}
	}
	for _, a := range appBases() {
		if below(a) && hasApps(a) {
			return fmt.Errorf("the apps are in this folder")
		}
	}
	b, _ := os.ReadFile("/proc/self/mounts")
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 2 && below(unescapeMount(f[1])) && !(zfsOK && f[2] == "zfs") {
			return fmt.Errorf("this is a dataset or disk, change it on the Storage page")
		}
	}
	return nil
}

// zfsBelow are the datasets mounted at p or in it, the outermost first.
func zfsBelow(p string) []string {
	var out []string
	b, _ := os.ReadFile("/proc/self/mounts")
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) > 2 && f[2] == "zfs" {
			if m := unescapeMount(f[1]); m == p || strings.HasPrefix(m, p+"/") {
				out = append(out, unescapeMount(f[0]))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i]) < len(out[j]) })
	return out
}

func unescapeMount(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}

func apiFilesDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths    []string `json:"paths"`
		Datasets bool     `json:"datasets"` // the user agreed that datasets are deleted for good
	}
	if !decode(w, r, &req) {
		return
	}
	var del, sets []string
	disks := vmDisks()
	for _, p := range req.Paths {
		s, err := safePath(p)
		if err != nil || isProtected(s) {
			fail(w, 400, "this item cannot be deleted here")
			return
		}
		if err := inUseExcept(s, disks, true); err != nil {
			fail(w, 400, err.Error())
			return
		}
		for _, d := range zfsBelow(s) {
			if !strings.Contains(d, "/") || slices.Contains(sets, d) {
				continue
			}
			sets = append(sets, d)
		}
		del = append(del, s)
	}
	// a dataset cannot go to the recycle bin: ask first
	if len(sets) > 0 && !req.Datasets {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(409)
		json.NewEncoder(w).Encode(map[string]any{"error": "these are datasets, they are deleted for good", "datasets": sets})
		return
	}
	for _, d := range sets {
		if !datasetExists(d) {
			continue // already gone with the one above it
		}
		if o, err := run(5*time.Minute, "zfs", "destroy", "-r", d); err != nil {
			fail(w, 400, plainZFS(o))
			return
		}
		dropSnapTasks(d)
	}
	binned := 0
	for _, s := range del {
		if !exists(s) {
			continue // it was a dataset
		}
		// in a share with a recycle bin it goes there first, like from a computer
		if moved, err := toBin(s, currentUser(r)); err != nil {
			fail(w, 400, plainErr(err))
			return
		} else if moved {
			binned++
			continue
		}
		if err := os.RemoveAll(s); err != nil {
			fail(w, 400, plainErr(err))
			return
		}
	}
	ok(w, map[string]int{"recycled": binned})
}

// ---------- share links (public download without login) ----------

func apiFilesLinks(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	out := []ShareLink{}
	for _, l := range readState().Links {
		if l.Expires == 0 || l.Expires > now {
			out = append(out, l)
		}
	}
	ok(w, out)
}

func apiFilesLinkCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		Days int    `json:"days"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, err := safePath(req.Path)
	if err != nil || !exists(p) {
		fail(w, 400, "file not found")
		return
	}
	l := ShareLink{Token: randHex(16), Path: p, Created: time.Now().Unix()}
	if req.Days > 0 {
		l.Expires = time.Now().Add(time.Duration(req.Days) * 24 * time.Hour).Unix()
	}
	withState(func(s *State) error {
		now := time.Now().Unix()
		var keep []ShareLink
		for _, x := range s.Links {
			if x.Expires == 0 || x.Expires > now {
				keep = append(keep, x)
			}
		}
		s.Links = append(keep, l)
		return nil
	})
	ok(w, l)
}

func apiFilesLinkDelete(w http.ResponseWriter, r *http.Request) {
	var req struct{ Token string }
	if !decode(w, r, &req) {
		return
	}
	withState(func(s *State) error {
		var keep []ShareLink
		for _, x := range s.Links {
			if x.Token != req.Token {
				keep = append(keep, x)
			}
		}
		s.Links = keep
		return nil
	})
	ok(w, nil)
}

// publicLink serves /s/<token> without login.
func publicLink(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimPrefix(r.URL.Path, "/s/")
	for _, l := range readState().Links {
		if len(tok) == 32 && l.Token == tok && (l.Expires == 0 || l.Expires > time.Now().Unix()) {
			if p, err := safePath(l.Path); err == nil {
				serveFile(w, r, p, false)
				return
			}
		}
	}
	http.Error(w, "This link does not exist or has expired.", 404)
}

// apiFilesSave writes a text file, for example the config file of an app.
func apiFilesSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, err := safePath(req.Path)
	if err != nil || isProtected(p) {
		fail(w, 400, "bad path")
		return
	}
	if err := noWrite(p); err != nil {
		fail(w, 400, plainErr(err))
		return
	}
	if len(req.Content) > 5<<20 {
		fail(w, 400, "file is too big to edit here")
		return
	}
	st, err := os.Stat(p)
	if err == nil && st.IsDir() {
		fail(w, 400, "bad path")
		return
	}
	tmp := p + ".saving"
	if err := os.WriteFile(tmp, []byte(req.Content), 0664); err != nil {
		fail(w, 400, plainErr(err))
		return
	}
	if err == nil {
		// keep owner and rights of the old file, apps may need them
		os.Chmod(tmp, st.Mode().Perm())
		if sys, okSys := st.Sys().(*syscall.Stat_t); okSys {
			os.Lchown(tmp, int(sys.Uid), int(sys.Gid))
		}
	} else {
		giveToShares(tmp, false)
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		fail(w, 400, plainErr(err))
		return
	}
	ok(w, nil)
}

// apiFilesSearch finds files and folders by name under the storage root (max 50, max 2 seconds).
func apiFilesSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	out := []map[string]any{}
	if len([]rune(q)) < 2 {
		ok(w, out)
		return
	}
	stop := time.Now().Add(2 * time.Second)
	errDone := fmt.Errorf("done")
	filepath.WalkDir(filesRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if len(out) >= 50 || time.Now().After(stop) {
			return errDone
		}
		name := d.Name()
		if p != filesRoot && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir // .recycle, .zfs, hidden folders
			}
			return nil
		}
		if strings.Count(strings.TrimPrefix(p, filesRoot), "/") > 14 {
			return filepath.SkipDir
		}
		if p != filesRoot && strings.Contains(strings.ToLower(name), q) {
			e := map[string]any{"path": p, "name": name, "dir": d.IsDir()}
			if info, err := d.Info(); err == nil && !d.IsDir() {
				e["size"] = info.Size()
			}
			out = append(out, e)
		}
		return nil
	})
	ok(w, out)
}
