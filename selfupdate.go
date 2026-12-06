package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Where new versions are published (GitHub release asset).
// Can be changed for testing with the NASOS_UPDATE_URL environment variable.
const defaultUpdateURL = "https://github.com/F4ir/Orbit-NAS/releases/latest/download/latest.json"

const binPath = "/usr/local/bin/nasos"

type Release struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Notes   string `json:"notes"`
	NotesNL string `json:"notesNL"`
}

var (
	relMu      sync.Mutex
	relLatest  *Release
	relErr     string
	relChecked time.Time
)

func updateURL() string {
	if u := os.Getenv("NASOS_UPDATE_URL"); u != "" {
		return u
	}
	return defaultUpdateURL
}

// newerVersion reports whether a is newer than b (1.2.10 > 1.2.9).
func newerVersion(a, b string) bool {
	pa := strings.Split(strings.TrimPrefix(a, "v"), ".")
	pb := strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func checkRelease() (*Release, error) {
	c := &http.Client{Timeout: 20 * time.Second}
	// right after a new release GitHub sometimes still serves the old file from its cache
	u := updateURL()
	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}
	req, _ := http.NewRequest("GET", u+sep+"t="+strconv.FormatInt(time.Now().Unix(), 10), nil)
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("no connection to the update server")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("no release found (%d)", resp.StatusCode)
	}
	var r Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil || r.Version == "" || r.URL == "" || len(r.SHA256) != 64 {
		return nil, fmt.Errorf("the update information is not valid")
	}
	return &r, nil
}

func releaseInfo(force bool) (*Release, string, time.Time) {
	relMu.Lock()
	defer relMu.Unlock()
	if force || time.Since(relChecked) > 6*time.Hour {
		r, err := checkRelease()
		relChecked = time.Now()
		relLatest, relErr = r, ""
		if err != nil {
			relErr = err.Error()
		}
	}
	return relLatest, relErr, relChecked
}

func updateLoop() {
	time.Sleep(time.Minute)
	for {
		releaseInfo(false)
		time.Sleep(time.Hour)
	}
}

func updateAvailable() bool {
	relMu.Lock()
	defer relMu.Unlock()
	return relLatest != nil && newerVersion(relLatest.Version, Version)
}

func apiSelfUpdateInfo(w http.ResponseWriter, r *http.Request) {
	rel, errMsg, checked := releaseInfo(r.URL.Query().Get("check") == "1")
	out := map[string]any{"current": Version, "error": errMsg, "checked": checked.Unix(), "newer": false}
	if rel != nil {
		out["latest"] = rel.Version
		out["notes"] = rel.Notes
		out["notesNL"] = rel.NotesNL
		out["newer"] = newerVersion(rel.Version, Version)
	}
	ok(w, out)
}

func apiSelfUpdateRun(w http.ResponseWriter, r *http.Request) {
	rel, _, _ := releaseInfo(false)
	if rel == nil || !newerVersion(rel.Version, Version) {
		fail(w, 400, "no new version available")
		return
	}
	j := startJob("Update Orbit to "+rel.Version, func(j *Job) error {
		j.line("downloading " + rel.URL)
		c := &http.Client{Timeout: 10 * time.Minute}
		resp, err := c.Get(rel.URL)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("download failed (%d)", resp.StatusCode)
		}
		tmp := binPath + ".new"
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 200<<20))
		if err == nil {
			err = f.Sync() // on the disk before it replaces the old one: a power cut may not leave half a program
		}
		f.Close()
		if err != nil {
			os.Remove(tmp)
			return err
		}
		sum := hex.EncodeToString(h.Sum(nil))
		if !strings.EqualFold(sum, rel.SHA256) {
			os.Remove(tmp)
			return fmt.Errorf("the download is damaged (checksum does not match), nothing was changed")
		}
		j.line(fmt.Sprintf("downloaded %d bytes, checksum ok", n))
		// test that the new program starts
		if out, err := run(15*time.Second, tmp, "version"); err != nil || strings.TrimSpace(out) != strings.TrimPrefix(rel.Version, "v") {
			os.Remove(tmp)
			return fmt.Errorf("the new version does not start correctly, nothing was changed")
		}
		// keep the old version for "nasos rollback"
		if old, err := os.ReadFile(binPath); err == nil {
			writeFileAtomic(binPath+".old", old, 0755)
		}
		if err := os.Rename(tmp, binPath); err != nil {
			return err
		}
		syncDir(filepath.Dir(binPath))
		j.line("installed, restarting the web interface")
		// restart a moment later so this answer can still reach the browser
		run(10*time.Second, "systemd-run", "--on-active=2", "--unit=nasos-restart-"+randHex(3), "systemctl", "restart", "nasos")
		return nil
	})
	ok(w, j)
}

// rollback puts the previous version back (CLI: nasos rollback).
func rollback() error {
	old, err := os.ReadFile(binPath + ".old")
	if err != nil {
		return fmt.Errorf("there is no previous version")
	}
	return writeFileAtomic(binPath, old, 0755)
}

// syncDir makes a rename in the folder stay after a power cut.
func syncDir(d string) {
	if f, err := os.Open(d); err == nil {
		f.Sync()
		f.Close()
	}
}
