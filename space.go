package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Clean up: what takes space (folder sizes) and double files (same content).
// Both scans run as a task in the background; the page shows the result.

var (
	spaceMu    sync.Mutex
	spaceSizes = map[string]int64{} // folder -> total size of everything in it
	spaceCount = map[string]int64{} // folder -> number of files in it
	spaceRoot  string
	spaceTime  int64
	spaceBusy  bool

	dupMu    sync.Mutex
	dupRes   []dupGroup
	dupRoot  string
	dupTime  int64
	dupBusy  bool
	dupFiles int64
)

type dupFile struct {
	Path     string `json:"path"`
	Modified int64  `json:"modified"`
	nano     int64  // exact time, to find the oldest copy
}

type dupGroup struct {
	ID    int       `json:"id"`
	Size  int64     `json:"size"`
	Files []dupFile `json:"files"`
}

// skipDir: snapshots never count. For double files also not the recycle bin,
// hidden folders and app data (apps keep their own copies on purpose).
func skipDir(p, name string, dups bool) bool {
	if name == ".zfs" {
		return true
	}
	if !dups {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	return slices.Contains(appBases(), p)
}

func cleanRoot(q string) (string, error) {
	if q == "" {
		return filesRoot, nil
	}
	p, err := safePath(q)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(p); err != nil || !st.IsDir() {
		return "", fmt.Errorf("folder not found")
	}
	return p, nil
}

func apiSpaceScan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if !decode(w, r, &req) {
		return
	}
	root, err := cleanRoot(req.Path)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	spaceMu.Lock()
	if spaceBusy {
		spaceMu.Unlock()
		fail(w, 400, "already busy")
		return
	}
	spaceBusy = true
	spaceMu.Unlock()
	j := startJob("Measure space", func(j *Job) error {
		defer func() { spaceMu.Lock(); spaceBusy = false; spaceMu.Unlock() }()
		sizes, counts := map[string]int64{}, map[string]int64{}
		n := 0
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != root && skipDir(p, d.Name(), false) {
					return filepath.SkipDir
				}
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			n++
			if n%20000 == 0 {
				j.line(fmt.Sprintf("%d files", n))
			}
			used := diskUsed(info)
			// add the size to every folder above it, up to the root
			for dir := filepath.Dir(p); ; dir = filepath.Dir(dir) {
				sizes[dir] += used
				counts[dir]++
				if dir == root || len(dir) <= len(root) {
					break
				}
			}
			return nil
		})
		j.line(fmt.Sprintf("%d files measured", n))
		spaceMu.Lock()
		spaceSizes, spaceCount, spaceRoot, spaceTime = sizes, counts, root, time.Now().Unix()
		spaceMu.Unlock()
		return nil
	})
	ok(w, j)
}

// apiSpace lists what is in a folder, biggest first, from the last measurement.
func apiSpace(w http.ResponseWriter, r *http.Request) {
	spaceMu.Lock()
	root, when, busy := spaceRoot, spaceTime, spaceBusy
	spaceMu.Unlock()
	res := map[string]any{"root": root, "time": when, "busy": busy}
	if root == "" {
		ok(w, res)
		return
	}
	p := root
	if q := r.URL.Query().Get("path"); q != "" {
		var err error
		if p, err = safePath(q); err != nil || (p != root && !strings.HasPrefix(p, root+"/")) {
			fail(w, 400, "bad path")
			return
		}
	}
	type item struct {
		Name  string `json:"name"`
		Dir   bool   `json:"dir"`
		Size  int64  `json:"size"`
		Files int64  `json:"files"`
	}
	items := []item{}
	var rest int64
	ents, _ := os.ReadDir(p)
	spaceMu.Lock()
	total := spaceSizes[p]
	for _, e := range ents {
		full := filepath.Join(p, e.Name())
		if e.IsDir() {
			if s := spaceSizes[full]; s > 0 {
				items = append(items, item{Name: e.Name(), Dir: true, Size: s, Files: spaceCount[full]})
			}
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
			items = append(items, item{Name: e.Name(), Size: diskUsed(info), Files: 1})
		}
	}
	spaceMu.Unlock()
	sort.Slice(items, func(i, j int) bool { return items[i].Size > items[j].Size })
	if len(items) > 60 {
		for _, x := range items[60:] {
			rest += x.Size
		}
		items = items[:60]
	}
	res["path"], res["total"], res["items"], res["rest"] = p, total, items, rest
	ok(w, res)
}

// ---------- double files ----------

func hashFile(p string, limit int64) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	var rd io.Reader = f
	if limit > 0 {
		rd = io.LimitReader(f, limit)
	}
	if _, err := io.Copy(h, rd); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func apiDupScan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if !decode(w, r, &req) {
		return
	}
	root, err := cleanRoot(req.Path)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	dupMu.Lock()
	if dupBusy {
		dupMu.Unlock()
		fail(w, 400, "already busy")
		return
	}
	dupBusy = true
	dupMu.Unlock()
	j := startJob("Find double files", func(j *Job) error {
		defer func() { dupMu.Lock(); dupBusy = false; dupMu.Unlock() }()
		// 1. files of the same size (only files of 1 MB and more, small ones are not worth it)
		bySize := map[int64][]dupFile{}
		n := int64(0)
		own := skipRights("/mnt") // app data and the disks of VMs: never offer those to delete
		seen := map[[2]uint64]bool{}
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if own[p] || p != root && skipDir(p, d.Name(), true) {
					return filepath.SkipDir
				}
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() || info.Size() < 1<<20 {
				return nil
			}
			// one file with two names (a hard link) is stored once: no copy
			if st, isSys := info.Sys().(*syscall.Stat_t); isSys && st.Nlink > 1 {
				k := [2]uint64{uint64(st.Dev), st.Ino}
				if seen[k] {
					return nil
				}
				seen[k] = true
			}
			n++
			bySize[info.Size()] = append(bySize[info.Size()], dupFile{Path: p, Modified: info.ModTime().Unix(), nano: info.ModTime().UnixNano()})
			return nil
		})
		j.line(fmt.Sprintf("%d files of 1 MB or more", n))
		// 2. same start, 3. same full content
		var groups []dupGroup
		checked := 0
		for size, list := range bySize {
			if len(list) < 2 {
				continue
			}
			quick := map[string][]dupFile{}
			for _, f := range list {
				if h, err := hashFile(f.Path, 64<<10); err == nil {
					quick[h] = append(quick[h], f)
				}
			}
			for _, same := range quick {
				if len(same) < 2 {
					continue
				}
				full := map[string][]dupFile{}
				for _, f := range same {
					if h, err := hashFile(f.Path, 0); err == nil {
						full[h] = append(full[h], f)
					}
					checked++
					if checked%200 == 0 {
						j.line(fmt.Sprintf("%d files compared", checked))
					}
				}
				for _, g := range full {
					if len(g) > 1 {
						sort.Slice(g, func(a, b int) bool {
							if g[a].nano != g[b].nano {
								return g[a].nano < g[b].nano
							}
							return len(g[a].Path) < len(g[b].Path)
						})
						groups = append(groups, dupGroup{Size: size, Files: g})
					}
				}
			}
		}
		sort.Slice(groups, func(a, b int) bool {
			return groups[a].Size*int64(len(groups[a].Files)-1) > groups[b].Size*int64(len(groups[b].Files)-1)
		})
		for i := range groups {
			groups[i].ID = i + 1
		}
		j.line(fmt.Sprintf("%d groups of double files", len(groups)))
		dupMu.Lock()
		dupRes, dupRoot, dupTime, dupFiles = groups, root, time.Now().Unix(), n
		dupMu.Unlock()
		return nil
	})
	ok(w, j)
}

func apiDups(w http.ResponseWriter, r *http.Request) {
	dupMu.Lock()
	defer dupMu.Unlock()
	var wasted int64
	for _, g := range dupRes {
		wasted += g.Size * int64(len(g.Files)-1)
	}
	groups := dupRes
	if groups == nil {
		groups = []dupGroup{}
	}
	if len(groups) > 300 {
		groups = groups[:300]
	}
	ok(w, map[string]any{"root": dupRoot, "time": dupTime, "busy": dupBusy, "groups": groups, "total": len(dupRes), "wasted": wasted, "files": dupFiles})
}

// apiDupDelete removes chosen copies; at least one file of each group always stays.
func apiDupDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
	}
	if !decode(w, r, &req) {
		return
	}
	del := map[string]bool{}
	for _, p := range req.Paths {
		del[p] = true
	}
	dupMu.Lock()
	defer dupMu.Unlock()
	// every path must be in a group, and every group keeps one file
	known := map[string]bool{}
	for _, g := range dupRes {
		left := 0
		for _, f := range g.Files {
			known[f.Path] = true
			if !del[f.Path] {
				left++
			}
		}
		if left == 0 {
			fail(w, 400, "keep at least one copy of each file")
			return
		}
	}
	n := 0
	var freed int64
	for p := range del {
		if !known[p] {
			fail(w, 400, "file not found")
			return
		}
	}
	// the search may be old: the copies that stay must still be there, and nothing may have changed
	for _, g := range dupRes {
		hit, left := false, 0
		for _, f := range g.Files {
			same := unchanged(f, g.Size)
			if !del[f.Path] {
				if same {
					left++
				}
				continue
			}
			hit = true
			if !same && exists(f.Path) {
				fail(w, 400, "a file has changed since the search, search again")
				return
			}
		}
		if hit && left == 0 {
			fail(w, 400, "a file has changed since the search, search again")
			return
		}
	}
	for p := range del {
		sp, err := safePath(p)
		if err != nil {
			continue
		}
		if st, err := os.Stat(sp); err == nil && os.Remove(sp) == nil {
			n++
			freed += st.Size()
		}
	}
	// take the deleted files out of the result
	var keep []dupGroup
	for _, g := range dupRes {
		var fs []dupFile
		for _, f := range g.Files {
			if !del[f.Path] {
				fs = append(fs, f)
			}
		}
		if len(fs) > 1 {
			g.Files = fs
			keep = append(keep, g)
		}
	}
	dupRes = keep
	ok(w, map[string]any{"deleted": n, "freed": freed})
}

// unchanged: the file is still the one the search found.
func unchanged(f dupFile, size int64) bool {
	st, err := os.Lstat(f.Path)
	return err == nil && st.Mode().IsRegular() && st.Size() == size && st.ModTime().UnixNano() == f.nano
}

// diskUsed is the space a file really takes on the disk (a new VM disk of 64 GB may use almost nothing)
func diskUsed(info fs.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Blocks * 512
	}
	return info.Size()
}
