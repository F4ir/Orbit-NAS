package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitAll(t *testing.T) {
	for i := 0; i < 200; i++ {
		if !jobsRunning() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("task did not finish")
}

func TestCleanUp(t *testing.T) {
	oldData, oldRoot := dataDir, filesRoot
	dataDir, filesRoot = t.TempDir(), t.TempDir()
	defer func() { dataDir, filesRoot = oldData, oldRoot }()
	loadState()
	pool := filepath.Join(filesRoot, "pool")
	mk := func(rel string, b []byte) {
		p := filepath.Join(pool, rel)
		os.MkdirAll(filepath.Dir(p), 0755)
		os.WriteFile(p, b, 0644)
	}
	big := bytes.Repeat([]byte("a"), 3<<20)
	other := bytes.Repeat([]byte("b"), 3<<20)
	mk("films/movie.mkv", big)
	mk("backup/movie copy.mkv", big)
	mk("backup/old/movie.mkv", big)
	mk("films/other.mkv", other)       // same size, other content
	mk("docs/small.txt", []byte("hi")) // too small for double files
	mk(".recycle/anna/movie.mkv", big) // the recycle bin is skipped
	samestart := append(bytes.Repeat([]byte("a"), 1<<20), bytes.Repeat([]byte("c"), 2<<20)...)
	mk("films/same-start.mkv", samestart) // same size and start, other end

	// what takes space
	if c, b := call(t, apiSpaceScan, "POST", "/", map[string]string{}); c != 200 {
		t.Fatalf("space scan %d %s", c, b)
	}
	waitAll(t)
	c, b := call(t, apiSpace, "GET", "/api/space?path="+pool, nil)
	var sp struct {
		Total int64 `json:"total"`
		Items []struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
		} `json:"items"`
	}
	json.Unmarshal(b, &sp)
	if c != 200 || len(sp.Items) != 4 || sp.Items[0].Name != "films" || sp.Items[0].Size < 9<<20 || sp.Total < 18<<20 || sp.Total > 18<<20+64<<10 {
		t.Fatalf("space %d %s", c, b)
	}
	// a sparse file (like a new VM disk) counts what it really uses, not its full size
	f, _ := os.Create(filepath.Join(pool, "vm.qcow2"))
	f.Truncate(1 << 30)
	f.Close()
	call(t, apiSpaceScan, "POST", "/", map[string]string{})
	waitAll(t)
	_, b = call(t, apiSpace, "GET", "/api/space?path="+pool, nil)
	json.Unmarshal(b, &sp)
	for _, it := range sp.Items {
		if it.Name == "vm.qcow2" && it.Size > 1<<20 {
			t.Errorf("empty VM disk counted as %d bytes", it.Size)
		}
	}
	if c, _ := call(t, apiSpace, "GET", "/api/space?path=/etc", nil); c == 200 {
		t.Error("outside path accepted")
	}

	// double files
	if c, b := call(t, apiDupScan, "POST", "/", map[string]string{"path": pool}); c != 200 {
		t.Fatalf("dup scan %d %s", c, b)
	}
	waitAll(t)
	c, b = call(t, apiDups, "GET", "/", nil)
	var d struct {
		Groups []dupGroup `json:"groups"`
		Wasted int64      `json:"wasted"`
	}
	json.Unmarshal(b, &d)
	if c != 200 || len(d.Groups) != 1 || len(d.Groups[0].Files) != 3 || d.Wasted != 6<<20 {
		t.Fatalf("dups %d %s", c, b)
	}
	for _, f := range d.Groups[0].Files {
		if strings.Contains(f.Path, ".recycle") {
			t.Error("recycle bin scanned")
		}
	}
	all := []string{}
	for _, f := range d.Groups[0].Files {
		all = append(all, f.Path)
	}
	if c, _ := call(t, apiDupDelete, "POST", "/", map[string]any{"paths": all}); c == 200 {
		t.Fatal("deleting every copy was allowed")
	}
	if c, _ := call(t, apiDupDelete, "POST", "/", map[string]any{"paths": []string{"/etc/passwd"}}); c == 200 {
		t.Error("unknown file deleted")
	}
	if c, b := call(t, apiDupDelete, "POST", "/", map[string]any{"paths": all[1:]}); c != 200 {
		t.Fatalf("delete %d %s", c, b)
	}
	if !exists(all[0]) || exists(all[1]) || exists(all[2]) {
		t.Error("wrong files deleted")
	}
	if !exists(filepath.Join(pool, "films/other.mkv")) || !exists(filepath.Join(pool, "films/same-start.mkv")) {
		t.Error("different file deleted")
	}
	c, b = call(t, apiDups, "GET", "/", nil)
	json.Unmarshal(b, &d)
	if len(d.Groups) != 0 {
		t.Error("group still listed")
	}
}
