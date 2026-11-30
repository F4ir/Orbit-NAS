package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Undo for app updates: before an update Orbit keeps the old images (as extra
// tags) and, on a ZFS pool, takes a snapshot of the app folder. "Undo last
// update" puts both back.

type appUndo struct {
	Time     int64             `json:"time"`
	Snapshot string            `json:"snapshot,omitempty"` // dataset@name
	Mount    string            `json:"mount,omitempty"`    // where the dataset is mounted
	Images   map[string]string `json:"images"`             // image name -> tag that keeps the old image
}

// datasetContaining finds the ZFS dataset a folder is in, and where it is mounted.
func datasetContaining(dir string) (string, string) {
	o, err := run(15*time.Second, "zfs", "list", "-H", "-o", "name,mountpoint", "-t", "filesystem")
	if err != nil {
		return "", ""
	}
	best, mnt := "", ""
	for _, l := range strings.Split(o, "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 2 || !strings.HasPrefix(f[1], "/") {
			continue
		}
		if (dir == f[1] || strings.HasPrefix(dir, f[1]+"/")) && len(f[1]) > len(mnt) {
			best, mnt = f[0], f[1]
		}
	}
	return best, mnt
}

func writeAppMeta(name string, m appMeta) {
	b, _ := json.MarshalIndent(m, "", "  ")
	os.WriteFile(appMetaPath(name), b, 0644)
}

// dropUndo removes the kept images and snapshot of an earlier update.
func dropUndo(u *appUndo) {
	if u == nil {
		return
	}
	for _, tag := range u.Images {
		run(time.Minute, "docker", "rmi", tag)
	}
	if u.Snapshot != "" && strings.Contains(u.Snapshot, "@orbit-update-") {
		run(time.Minute, "zfs", "destroy", u.Snapshot)
	}
}

// prepareUndo runs before an update: keep the old images and snapshot the app folder.
func prepareUndo(j *Job, name, dir string) {
	m := readAppMeta(name)
	dropUndo(m.Undo)
	u := &appUndo{Time: time.Now().Unix(), Images: map[string]string{}}
	ids, _ := run(30*time.Second, "docker", "ps", "-a", "--filter", "label=com.docker.compose.project="+name, "--format", "{{.ID}}")
	n := 0
	for _, id := range strings.Fields(ids) {
		o, err := run(30*time.Second, "docker", "inspect", "--format", "{{.Config.Image}}|{{.Image}}", id)
		ref, img, okCut := strings.Cut(strings.TrimSpace(o), "|")
		if err != nil || !okCut || u.Images[ref] != "" {
			continue
		}
		tag := "orbit-undo/" + name + ":" + strconv.Itoa(n)
		if _, err := run(30*time.Second, "docker", "tag", img, tag); err == nil {
			u.Images[ref] = tag
			n++
		}
	}
	if ds, mnt := datasetContaining(dir); ds != "" {
		snap := fmt.Sprintf("%s@orbit-update-%s-%d", ds, name, u.Time)
		if _, err := run(time.Minute, "zfs", "snapshot", snap); err == nil {
			u.Snapshot, u.Mount = snap, mnt
			j.line("snapshot " + snap)
		}
	}
	m = readAppMeta(name)
	m.Undo = u
	writeAppMeta(name, m)
}

// undoApp puts the app back as it was before its last update.
func undoApp(name string) *Job {
	dir, err := appDir(name)
	if err != nil {
		return nil
	}
	cc := composeCmd()
	return startJobFunc("Undo update of "+name, func(j *Job) error {
		m := readAppMeta(name)
		u := m.Undo
		if u == nil {
			return fmt.Errorf("there is no update to undo")
		}
		base := append(append([]string{}, cc[1:]...), "-p", name, "-f", filepath.Join(dir, "compose.yml"))
		j.execEnv(nil, dir, cc[0], append(append([]string{}, base...), "stop")...)
		if u.Snapshot != "" {
			rel, err := filepath.Rel(u.Mount, dir)
			if err != nil || strings.HasPrefix(rel, "..") {
				return fmt.Errorf("app folder moved, cannot put the data back")
			}
			src := filepath.Join(u.Mount, ".zfs", "snapshot", strings.SplitN(u.Snapshot, "@", 2)[1], rel)
			if !exists(src) {
				return fmt.Errorf("the snapshot is gone")
			}
			keep := fmt.Sprintf("%s.before-undo-%d", dir, time.Now().Unix())
			if err := os.Rename(dir, keep); err != nil {
				return err
			}
			if err := j.exec("cp", "-a", src, dir); err != nil {
				os.RemoveAll(dir)
				os.Rename(keep, dir)
				return err
			}
			os.RemoveAll(keep)
			j.line("app folder is back from " + time.Unix(u.Time, 0).Format("2006-01-02 15:04"))
		}
		for ref, tag := range u.Images {
			if err := j.exec("docker", "tag", tag, ref); err != nil {
				return err
			}
		}
		if err := j.execEnv(nil, dir, cc[0], append(append([]string{}, base...), "up", "-d", "--remove-orphans")...); err != nil {
			return err
		}
		dropUndo(u)
		m = readAppMeta(name) // from the snapshot, or the current one
		m.Undo = nil
		writeAppMeta(name, m)
		updMu.Lock()
		updApps[name] = true // the newer version is still out there
		updMu.Unlock()
		return nil
	})
}
