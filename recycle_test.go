package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecycleBin(t *testing.T) {
	oldData := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = oldData }()
	oldRoot := filesRoot
	filesRoot = t.TempDir()
	defer func() { filesRoot = oldRoot }()
	share := filepath.Join(filesRoot, "films")
	loadState()
	withState(func(s *State) error {
		s.Shares = []Share{{Name: "films", Path: share, SMB: true, RecycleBin: true}}
		s.Settings.RecycleDays = 0
		return nil
	})
	bin := filepath.Join(share, ".recycle", "anna", "series", "s1")
	os.MkdirAll(bin, 0775)
	os.WriteFile(filepath.Join(bin, "ep1.mkv"), []byte("one"), 0644)
	os.WriteFile(filepath.Join(share, ".recycle", "anna", "old.txt"), []byte("old"), 0644)
	old := time.Now().AddDate(0, 0, -40)
	os.Chtimes(filepath.Join(share, ".recycle", "anna", "old.txt"), old, old)
	// the original file came back already: restore must not overwrite it
	os.MkdirAll(filepath.Join(share, "series", "s1"), 0775)
	os.WriteFile(filepath.Join(share, "series", "s1", "ep1.mkv"), []byte("new"), 0644)

	c, b := call(t, apiRecycle, "GET", "/", nil)
	var r struct {
		Items []RecycleItem `json:"items"`
		Days  int           `json:"days"`
	}
	json.Unmarshal(b, &r)
	if c != 200 || len(r.Items) != 2 || r.Days != 30 {
		t.Fatalf("list %d %s", c, b)
	}
	var ep RecycleItem
	for _, it := range r.Items {
		if it.Name == "ep1.mkv" {
			ep = it
		}
	}
	if ep.User != "anna" || ep.Folder != "series/s1" {
		t.Errorf("item wrong: %+v", ep)
	}
	// unsafe paths are refused
	for _, bad := range []string{"../../etc/passwd", "", "/"} {
		if c, _ := call(t, apiRecycleRestore, "POST", "/", map[string]any{"items": []map[string]string{{"share": "films", "path": bad}}}); c == 200 {
			t.Errorf("restore of %q accepted", bad)
		}
	}
	if c, _ := call(t, apiRecycleRestore, "POST", "/", map[string]any{"items": []map[string]string{{"share": "other", "path": ep.Path}}}); c == 200 {
		t.Error("unknown share accepted")
	}
	// restore next to the existing file
	if c, b := call(t, apiRecycleRestore, "POST", "/", map[string]any{"items": []map[string]string{{"share": "films", "path": ep.Path}}}); c != 200 {
		t.Fatalf("restore %d %s", c, b)
	}
	if b, _ := os.ReadFile(filepath.Join(share, "series", "s1", "ep1 (restored).mkv")); string(b) != "one" {
		t.Error("restored file missing")
	}
	if b, _ := os.ReadFile(filepath.Join(share, "series", "s1", "ep1.mkv")); string(b) != "new" {
		t.Error("existing file overwritten")
	}
	// clean: the 40 day old file goes, after that the bin is empty
	cleanRecycle()
	if exists(filepath.Join(share, ".recycle", "anna", "old.txt")) {
		t.Error("old file not cleaned")
	}
	// empty the whole bin
	os.MkdirAll(filepath.Join(share, ".recycle", "guest"), 0775)
	os.WriteFile(filepath.Join(share, ".recycle", "guest", "x"), []byte("x"), 0644)
	call(t, apiRecycleDelete, "POST", "/", map[string]any{"share": "films"})
	if ents, _ := os.ReadDir(filepath.Join(share, ".recycle")); len(ents) != 0 {
		t.Error("bin not empty")
	}
	if !exists(filepath.Join(share, "series", "s1", "ep1.mkv")) {
		t.Error("share files touched")
	}
}
