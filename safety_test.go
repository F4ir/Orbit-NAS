package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWholeDisk(t *testing.T) {
	for in, want := range map[string]string{"sda1": "sda", "sdb": "sdb", "nvme0n1p2": "nvme0n1", "nvme0n1": "nvme0n1", "mmcblk0p1": "mmcblk0", "vda12": "vda"} {
		if got := wholeDisk(in); got != want {
			t.Errorf("%s: got %s want %s", in, got, want)
		}
	}
}

// a root file system on LVM is three levels deep: it must still be seen
func TestWithChildren(t *testing.T) {
	var d lsblkDev
	json.Unmarshal([]byte(`{"name":"sda","type":"disk","children":[{"name":"sda3","type":"part","fstype":"LVM2_member","children":[{"name":"vg-root","type":"lvm","mountpoints":["/"]}]}]}`), &d)
	system := false
	for _, p := range withChildren(d) {
		for _, m := range mountsOf(p) {
			system = system || isSystemMount(m)
		}
	}
	if !system {
		t.Error("the system disk on LVM was not seen")
	}
}

// emptying the bin must not follow a link to somewhere else
func TestRecycleBinLink(t *testing.T) {
	oldData, oldRoot := dataDir, filesRoot
	dataDir, filesRoot = t.TempDir(), t.TempDir()
	defer func() { dataDir, filesRoot = oldData, oldRoot }()
	share, other := filepath.Join(filesRoot, "s"), t.TempDir()
	os.MkdirAll(filepath.Join(share, ".recycle", "anna"), 0775)
	keep := filepath.Join(other, "keep.txt")
	os.WriteFile(keep, []byte("x"), 0644)
	loadState()
	withState(func(s *State) error {
		s.Shares = []Share{{Name: "s", Path: share, SMB: true, RecycleBin: true}}
		return nil
	})
	os.Symlink(other, filepath.Join(share, ".recycle", "anna", "link"))
	call(t, apiRecycleDelete, "POST", "/", map[string]any{"items": []map[string]string{{"share": "s", "path": "anna/link/keep.txt"}}})
	if !exists(keep) {
		t.Fatal("deleted a file outside the share through a link in the bin")
	}
	os.RemoveAll(filepath.Join(share, ".recycle"))
	os.Symlink(other, filepath.Join(share, ".recycle"))
	call(t, apiRecycleDelete, "POST", "/", map[string]any{"share": "s"})
	if !exists(keep) {
		t.Fatal("emptied a folder outside the share")
	}
}

// the copy that stays may be gone or changed since the search
func TestDupDeleteChecksAgain(t *testing.T) {
	oldRoot := filesRoot
	filesRoot = t.TempDir()
	defer func() { filesRoot = oldRoot; dupRes = nil }()
	a, b := filepath.Join(filesRoot, "a"), filepath.Join(filesRoot, "b")
	set := func() {
		var fs []dupFile
		for _, p := range []string{a, b} {
			os.WriteFile(p, []byte("same"), 0644)
			st, _ := os.Stat(p)
			fs = append(fs, dupFile{Path: p, nano: st.ModTime().UnixNano()})
		}
		dupRes = []dupGroup{{ID: 1, Size: 4, Files: fs}}
	}
	del := func() int {
		c, _ := call(t, apiDupDelete, "POST", "/", map[string]any{"paths": []string{b}})
		return c
	}
	set()
	os.Remove(a)
	if del() == 200 || !exists(b) {
		t.Error("deleted the last copy")
	}
	set()
	os.WriteFile(a, []byte("diff"), 0644)
	os.Chtimes(a, time.Now(), time.Now().Add(time.Hour))
	if del() == 200 || !exists(b) {
		t.Error("deleted while the other copy changed")
	}
	set()
	if del() != 200 || exists(b) || !exists(a) {
		t.Error("a normal delete must work")
	}
}

// a damaged settings file must never look like a new install
func TestDamagedState(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old; loadState() }()
	loadState()
	withState(func(s *State) error { s.Admins = []Admin{{User: "boss"}}; return nil })
	withState(func(s *State) error { s.Shares = []Share{{Name: "a"}}; return nil })
	withState(func(s *State) error { s.Shares = append(s.Shares, Share{Name: "b"}); return nil })
	for _, bad := range []string{"", "{\"admins\":[{\"user\":\"bo", "\x00\x00\x00"} {
		os.WriteFile(statePath(), []byte(bad), 0600)
		loadState()
		if needsSetup() {
			t.Fatalf("damaged file %q looks like a new install", bad)
		}
		if len(readState().Shares) == 0 {
			t.Fatalf("damaged file %q: the shares are gone", bad)
		}
	}
	if !exists(statePath() + ".damaged") {
		t.Error("the damaged file must be kept")
	}
}

func TestJobsKeepRunning(t *testing.T) {
	jobs = nil
	stop := make(chan bool)
	run := startJob("long", func(j *Job) error { <-stop; return nil })
	for i := 0; i < 60; i++ {
		startJob("x", func(j *Job) error { return errors.New("x") })
		time.Sleep(time.Millisecond)
	}
	found := false
	jobMu.Lock()
	for _, j := range jobs {
		found = found || j == run
	}
	n := len(jobs)
	jobMu.Unlock()
	close(stop)
	if !found || n > 40 {
		t.Errorf("running task kept: %v, tasks: %d", found, n)
	}
}

func TestMakeDirsAndUpload(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "b", "c")
	if err := makeDirs(p); err != nil || !exists(p) {
		t.Error(err)
	}
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, nil, 0644)
	if makeDirs(filepath.Join(f, "x")) == nil {
		t.Error("a folder inside a file must fail")
	}
}
