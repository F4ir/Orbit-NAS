package main

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Recycle bin: Samba moves deleted files of a share to <share>/.recycle/<user>/...
// This lists them, puts them back, empties the bin and cleans old files by itself.

type RecycleItem struct {
	Share   string `json:"share"`
	Path    string `json:"path"` // inside .recycle: user/folder/file
	Name    string `json:"name"`
	Folder  string `json:"folder"` // where it was, inside the share
	User    string `json:"user"`
	Size    int64  `json:"size"`
	Deleted int64  `json:"deleted"`
}

func recycleShares() []Share {
	var out []Share
	for _, s := range readState().Shares {
		if s.RecycleBin && s.Path != "" {
			out = append(out, s)
		}
	}
	return out
}

// fixBins repairs bins made with Samba's own rights (0700): then only one person could use it.
func fixBins() {
	for _, s := range recycleShares() {
		bin := filepath.Join(s.Path, ".recycle")
		if !realBin(bin) {
			continue
		}
		dirs := []string{bin}
		ents, _ := os.ReadDir(bin)
		for _, e := range ents {
			if e.IsDir() && e.Type()&os.ModeSymlink == 0 {
				dirs = append(dirs, filepath.Join(bin, e.Name()))
			}
		}
		for _, d := range dirs {
			if st, err := os.Lstat(d); err == nil && st.IsDir() && st.Mode().Perm()&0070 != 0070 {
				os.Chmod(d, st.Mode().Perm()|0770|os.ModeSetgid) // with ACLs this also opens the mask
			}
			if gid := nasGid(); gid >= 0 {
				os.Lchown(d, -1, gid)
			}
		}
	}
}

// binFor is the share whose recycle bin gets what is deleted at p (the deepest share).
func binFor(p string) (Share, bool) {
	var best Share
	found := false
	for _, s := range recycleShares() {
		if (p == s.Path || strings.HasPrefix(p, s.Path+"/")) && len(s.Path) > len(best.Path) {
			best, found = s, true
		}
	}
	if !found || p == best.Path {
		return best, false
	}
	bin := filepath.Join(best.Path, ".recycle")
	if p == bin || strings.HasPrefix(p, bin+"/") {
		return best, false // deleting inside the bin itself is for good
	}
	return best, true
}

// toBin moves something that is deleted on the web page to the recycle bin of its share,
// like Samba does for a computer: <share>/.recycle/<user>/<where it was>.
func toBin(p, user string) (bool, error) {
	s, ok := binFor(p)
	if !ok {
		return false, nil
	}
	bin := filepath.Join(s.Path, ".recycle")
	if exists(bin) && !realBin(bin) {
		return false, nil
	}
	rel, _ := filepath.Rel(s.Path, p)
	dst := filepath.Join(bin, user, rel)
	// the same name again: "Copy #1 of name", like Samba
	for i := 1; exists(dst) && i < 1000; i++ {
		dst = filepath.Join(filepath.Dir(dst), fmt.Sprintf("Copy #%d of %s", i, filepath.Base(p)))
	}
	if err := makeDirs(filepath.Dir(dst)); err != nil {
		return false, err
	}
	fixBins()
	if err := os.Rename(p, dst); err != nil {
		// another dataset inside the share: copy, then remove
		if err := copyTree(p, dst); err != nil {
			os.RemoveAll(dst)
			return false, err
		}
		if err := os.RemoveAll(p); err != nil {
			return false, err
		}
	}
	// the bin shows the time of deleting (Samba sets the access time too)
	now := time.Now()
	filepath.WalkDir(dst, func(q string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				os.Chtimes(q, now, info.ModTime())
			}
		}
		return nil
	})
	return true, nil
}

func recycleDays() int {
	d := readState().Settings.RecycleDays
	if d == 0 {
		return 30
	}
	return d // -1 = never
}

// deletedAt: Samba touches the access time when it moves a file to the bin.
func deletedAt(info fs.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Atim.Sec
	}
	return info.ModTime().Unix()
}

// realBin: the bin must be a real folder. An app that can write in the share could make
// it a link, and then emptying it would delete files somewhere else.
func realBin(bin string) bool {
	st, err := os.Lstat(bin)
	return err == nil && st.IsDir()
}

// recyclePath checks that rel stays inside the bin of the share.
func recyclePath(shareName, rel string) (Share, string, error) {
	for _, s := range recycleShares() {
		if s.Name != shareName {
			continue
		}
		bin := filepath.Join(s.Path, ".recycle")
		p := filepath.Join(bin, filepath.Clean("/"+rel))
		if p == bin || !strings.HasPrefix(p, bin+"/") || hasCtl(rel) || !realBin(bin) {
			break
		}
		if _, err := safePath(filepath.Dir(p)); err != nil { // a link inside the bin
			break
		}
		return s, p, nil
	}
	return Share{}, "", fmt.Errorf("item not found")
}

func apiRecycle(w http.ResponseWriter, r *http.Request) {
	items := []RecycleItem{}
	sizes := map[string]int64{}
	shares := []map[string]any{}
	for _, s := range recycleShares() {
		bin := filepath.Join(s.Path, ".recycle")
		filepath.WalkDir(bin, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || len(items) >= 5000 {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(bin, p)
			parts := strings.SplitN(rel, "/", 2)
			if len(parts) < 2 {
				return nil
			}
			sizes[s.Name] += info.Size()
			items = append(items, RecycleItem{Share: s.Name, Path: rel, Name: d.Name(), User: parts[0],
				Folder: filepath.Dir(parts[1]), Size: info.Size(), Deleted: deletedAt(info)})
			return nil
		})
		shares = append(shares, map[string]any{"name": s.Name, "path": s.Path, "size": sizes[s.Name]})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Deleted > items[j].Deleted })
	ok(w, map[string]any{"items": items, "shares": shares, "days": recycleDays()})
}

type recycleReq struct {
	Items []struct {
		Share string `json:"share"`
		Path  string `json:"path"`
	} `json:"items"`
	Share string `json:"share"` // with empty: the whole bin of this share
}

func apiRecycleRestore(w http.ResponseWriter, r *http.Request) {
	var req recycleReq
	if !decode(w, r, &req) {
		return
	}
	n := 0
	for _, it := range req.Items {
		s, src, err := recyclePath(it.Share, it.Path)
		if err == nil && !exists(src) {
			err = fmt.Errorf("item not found")
		}
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		// .recycle/<user>/<where it was>
		rel, _ := filepath.Rel(filepath.Join(s.Path, ".recycle"), src)
		parts := strings.SplitN(rel, "/", 2)
		if len(parts) < 2 {
			fail(w, 400, "item not found")
			return
		}
		dst := filepath.Join(s.Path, parts[1])
		// never overwrite: "name (restored).ext", "name (restored 2).ext"
		if exists(dst) {
			ext := filepath.Ext(dst)
			base := strings.TrimSuffix(dst, ext)
			for i := 1; ; i++ {
				suffix := " (restored)"
				if i > 1 {
					suffix = fmt.Sprintf(" (restored %d)", i)
				}
				if !exists(base + suffix + ext) {
					dst = base + suffix + ext
					break
				}
			}
		}
		if err := makeDirs(filepath.Dir(dst)); err != nil {
			fail(w, 400, err.Error())
			return
		}
		if err := os.Rename(src, dst); err != nil {
			fail(w, 400, err.Error())
			return
		}
		n++
	}
	ok(w, map[string]int{"restored": n})
}

func apiRecycleDelete(w http.ResponseWriter, r *http.Request) {
	var req recycleReq
	if !decode(w, r, &req) {
		return
	}
	if req.Share != "" {
		for _, s := range recycleShares() {
			if bin := filepath.Join(s.Path, ".recycle"); s.Name == req.Share && realBin(bin) {
				ents, _ := os.ReadDir(bin)
				for _, e := range ents {
					os.RemoveAll(filepath.Join(bin, e.Name()))
				}
			}
		}
		ok(w, nil)
		return
	}
	for _, it := range req.Items {
		_, p, err := recyclePath(it.Share, it.Path)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		if err := os.Remove(p); err != nil && exists(p) {
			fail(w, 400, err.Error())
			return
		}
	}
	ok(w, nil)
}

func apiRecycleSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Days int `json:"days"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Days < -1 || req.Days > 3650 || req.Days == 0 {
		fail(w, 400, "choose a number of days")
		return
	}
	withState(func(s *State) error { s.Settings.RecycleDays = req.Days; return nil })
	ok(w, nil)
}

// cleanRecycle removes files that are longer in the bin than the chosen days, and empty folders.
func cleanRecycle() {
	days := recycleDays()
	if days < 0 {
		return
	}
	limit := time.Now().AddDate(0, 0, -days).Unix()
	for _, s := range recycleShares() {
		bin := filepath.Join(s.Path, ".recycle")
		var dirs []string
		filepath.WalkDir(bin, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != bin {
					dirs = append(dirs, p)
				}
				return nil
			}
			if info, err := d.Info(); err == nil && deletedAt(info) < limit {
				os.Remove(p)
			}
			return nil
		})
		for i := len(dirs) - 1; i >= 0; i-- {
			os.Remove(dirs[i]) // only works when empty
		}
	}
}

func recycleLoop() {
	time.Sleep(5 * time.Minute)
	for {
		cleanRecycle()
		time.Sleep(6 * time.Hour)
	}
}
