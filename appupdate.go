package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Finds out if an app has a newer image online, by comparing the image digest
// in the registry with the digest of the image on this NAS (no download needed).

var (
	updMu      sync.Mutex
	updApps    = map[string]bool{}
	updChecked int64
	updRunning bool
)

type imageRef struct{ registry, repo, tag string }

func parseRef(ref string) (imageRef, bool) {
	if strings.Contains(ref, "@") {
		return imageRef{}, false // pinned to a digest: never "outdated"
	}
	r := imageRef{registry: "registry-1.docker.io", tag: "latest"}
	name := ref
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		r.tag, name = name[i+1:], name[:i]
	}
	parts := strings.SplitN(name, "/", 2)
	if len(parts) == 2 && (strings.ContainsAny(parts[0], ".:") || parts[0] == "localhost") {
		r.registry, name = parts[0], parts[1]
	}
	switch r.registry {
	case "docker.io", "index.docker.io":
		r.registry = "registry-1.docker.io"
	case "lscr.io": // LinuxServer images are the same as on ghcr.io
		r.registry = "ghcr.io"
	}
	if r.registry == "registry-1.docker.io" && !strings.Contains(name, "/") {
		name = "library/" + name
	}
	r.repo = name
	return r, true
}

var reAuth = regexp.MustCompile(`(\w+)="([^"]*)"`)

// remoteDigest asks the registry for the digest of image:tag.
func remoteDigest(ref imageRef) (string, error) {
	c := &http.Client{Timeout: 20 * time.Second}
	u := fmt.Sprintf("https://%s/v2/%s/manifests/%s", ref.registry, ref.repo, ref.tag)
	accept := "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json, application/vnd.oci.image.manifest.v1+json"
	do := func(token string) (*http.Response, error) {
		req, _ := http.NewRequest("HEAD", u, nil)
		req.Header.Set("Accept", accept)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return c.Do(req)
	}
	resp, err := do("")
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode == 401 {
		// get an anonymous token as the registry says
		p := map[string]string{}
		for _, m := range reAuth.FindAllStringSubmatch(resp.Header.Get("Www-Authenticate"), -1) {
			p[m[1]] = m[2]
		}
		if p["realm"] == "" {
			return "", fmt.Errorf("registry wants a login")
		}
		q := url.Values{}
		if p["service"] != "" {
			q.Set("service", p["service"])
		}
		q.Set("scope", "repository:"+ref.repo+":pull")
		tr, err := c.Get(p["realm"] + "?" + q.Encode())
		if err != nil {
			return "", err
		}
		var tok struct {
			Token       string `json:"token"`
			AccessToken string `json:"access_token"`
		}
		json.NewDecoder(tr.Body).Decode(&tok)
		tr.Body.Close()
		t := tok.Token
		if t == "" {
			t = tok.AccessToken
		}
		if resp, err = do(t); err != nil {
			return "", err
		}
		resp.Body.Close()
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("registry answered %d", resp.StatusCode)
	}
	d := resp.Header.Get("Docker-Content-Digest")
	if d == "" {
		return "", fmt.Errorf("no digest")
	}
	return d, nil
}

// imageOutdated: true when the registry has a different digest than any digest we have locally.
func imageOutdated(image string) (bool, error) {
	ref, okRef := parseRef(image)
	if !okRef {
		return false, nil
	}
	var info struct{ RepoDigests []string }
	if err := dockerGet("/images/"+url.PathEscape(image)+"/json", &info); err != nil {
		return false, err
	}
	if len(info.RepoDigests) == 0 {
		return false, nil // built locally
	}
	d, err := remoteDigest(ref)
	if err != nil {
		return false, err
	}
	for _, rd := range info.RepoDigests {
		if strings.HasSuffix(rd, "@"+d) {
			return false, nil
		}
	}
	return true, nil
}

// checkAppUpdates looks at every image used by Orbit apps.
func checkAppUpdates() {
	updMu.Lock()
	if updRunning {
		updMu.Unlock()
		return
	}
	updRunning = true
	updMu.Unlock()
	defer func() { updMu.Lock(); updRunning = false; updMu.Unlock() }()

	cs, err := dockerContainers()
	if err != nil {
		return
	}
	found := map[string]bool{}
	cache := map[string]bool{}
	for _, c := range cs {
		if c.Project == "" || !isOrbitApp(c.Project) {
			continue
		}
		out, seen := cache[c.Image]
		if !seen {
			out, _ = imageOutdated(c.Image)
			cache[c.Image] = out
		}
		if out {
			found[c.Project] = true
		}
	}
	updMu.Lock()
	updApps, updChecked = found, time.Now().Unix()
	updMu.Unlock()
}

func isOrbitApp(name string) bool {
	base := readState().Settings.AppsPath
	return base != "" && exists(filepath.Join(base, name, "compose.yml"))
}

func appMetaPath(name string) string {
	return filepath.Join(readState().Settings.AppsPath, name, ".app.json")
}

func readAppMeta(name string) appMeta {
	var m appMeta
	if b, err := os.ReadFile(appMetaPath(name)); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

// appUpdateLoop checks twice a day and updates apps with auto update at night.
func appUpdateLoop() {
	time.Sleep(3 * time.Minute)
	lastAuto := ""
	for {
		if dockerRunning() {
			updMu.Lock()
			due := time.Since(time.Unix(updChecked, 0)) > 12*time.Hour
			updMu.Unlock()
			if due {
				checkAppUpdates()
			}
			now := time.Now()
			if now.Hour() == 4 && lastAuto != now.Format("2006-01-02") {
				lastAuto = now.Format("2006-01-02")
				checkAppUpdates()
				updMu.Lock()
				list := []string{}
				for a := range updApps {
					list = append(list, a)
				}
				updMu.Unlock()
				for _, a := range list {
					if readAppMeta(a).AutoUpdate {
						updateApp(a)
					}
				}
			}
		}
		time.Sleep(10 * time.Minute)
	}
}

// updateApp pulls new images and restarts the app (as a job).
func updateApp(name string) *Job {
	dir, err := appDir(name)
	if err != nil {
		return nil
	}
	cc := composeCmd()
	return startJobFunc("Update "+name, func(j *Job) error {
		prepareUndo(j, name, dir)
		base := append(append([]string{}, cc[1:]...), "-p", name, "-f", filepath.Join(dir, "compose.yml"))
		if err := j.execEnv(nil, dir, cc[0], append(append([]string{}, base...), "pull")...); err != nil {
			return err
		}
		if err := j.execEnv(nil, dir, cc[0], append(append([]string{}, base...), "up", "-d", "--remove-orphans")...); err != nil {
			return err
		}
		j.exec("docker", "image", "prune", "-f")
		updMu.Lock()
		delete(updApps, name)
		updMu.Unlock()
		return nil
	})
}

func apiAppUpdates(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("check") == "1" {
		checkAppUpdates()
	}
	updMu.Lock()
	defer updMu.Unlock()
	list := []string{}
	for a := range updApps {
		if isOrbitApp(a) {
			list = append(list, a)
		}
	}
	ok(w, map[string]any{"apps": list, "checked": updChecked})
}

func apiAppUpdateAll(w http.ResponseWriter, r *http.Request) {
	updMu.Lock()
	list := []string{}
	for a := range updApps {
		list = append(list, a)
	}
	updMu.Unlock()
	if len(list) == 0 {
		fail(w, 400, "all apps are up to date")
		return
	}
	jobs := []*Job{}
	for _, a := range list {
		if j := updateApp(a); j != nil {
			jobs = append(jobs, j)
		}
	}
	ok(w, jobs)
}

func apiAppAutoUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		On   bool   `json:"on"`
	}
	if !decode(w, r, &req) {
		return
	}
	if _, err := appDir(req.Name); err != nil {
		fail(w, 400, err.Error())
		return
	}
	m := readAppMeta(req.Name)
	m.AutoUpdate = req.On
	b, _ := json.MarshalIndent(m, "", "  ")
	os.WriteFile(appMetaPath(req.Name), b, 0644)
	ok(w, nil)
}

func appUpdateCount() int {
	updMu.Lock()
	defer updMu.Unlock()
	return len(updApps)
}
