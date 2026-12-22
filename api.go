package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
)

func ok(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if v == nil {
		v = map[string]bool{"ok": true}
	}
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(v); err != nil {
		fail(w, 400, "bad request: "+err.Error())
		return false
	}
	return true
}

// run executes a command with a timeout and returns trimmed combined output.
func run(timeout time.Duration, name string, args ...string) (string, error) {
	return runIn(timeout, "", name, args...)
}

// runIn does the same with text for the command to read.
func runIn(timeout time.Duration, stdin string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		if s == "" {
			s = err.Error()
		}
		return s, fmt.Errorf("%s", s)
	}
	return s, nil
}

// ---- background jobs (updates, app installs, ...) ----

type Job struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"` // running, done, failed
	Log      []string `json:"log"`
	Started  int64    `json:"started"`
	Finished int64    `json:"finished"`
}

var (
	jobMu sync.Mutex
	jobs  []*Job
)

func startJob(title string, f func(j *Job) error) *Job {
	j := &Job{ID: randHex(6), Title: title, Status: "running", Started: time.Now().Unix()}
	jobMu.Lock()
	jobs = append(jobs, j)
	// keep the last 30, but never drop one that still runs
	for i := 0; len(jobs) > 30 && i < len(jobs); {
		if jobs[i].Status == "running" {
			i++
			continue
		}
		jobs = append(jobs[:i], jobs[i+1:]...)
	}
	jobMu.Unlock()
	go func() {
		if err := f(j); err != nil {
			var ex *exec.ExitError
			if errors.As(err, &ex) {
				j.line("This did not work, see the lines above.")
			} else {
				j.line("ERROR: " + plainErr(err))
			}
			j.finish("failed")
			return
		}
		j.finish("done")
	}()
	return j
}

func (j *Job) line(s string) {
	jobMu.Lock()
	j.Log = append(j.Log, s)
	if len(j.Log) > 2000 {
		j.Log = j.Log[len(j.Log)-2000:]
	}
	jobMu.Unlock()
}

func (j *Job) finish(st string) {
	jobMu.Lock()
	j.Status = st
	j.Finished = time.Now().Unix()
	jobMu.Unlock()
}

func (j *Job) exec(name string, args ...string) error {
	return j.execEnv(nil, "", name, args...)
}

func (j *Job) execEnv(env []string, dir string, name string, args ...string) error {
	j.line("$ " + name + " " + strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	if env != nil {
		cmd.Env = env
	}
	cmd.Dir = dir
	// some tools (zpool) leave a helper holding stdout; don't wait for it forever
	cmd.WaitDelay = 3 * time.Second
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			l := sc.Text()
			// docker progress uses \r; keep the last part
			if i := strings.LastIndex(l, "\r"); i >= 0 {
				l = l[i+1:]
			}
			j.line(cleanTerm(l))
		}
		close(done)
	}()
	err := cmd.Wait()
	pw.Close()
	<-done
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // the command itself succeeded
	}
	return err
}

// cleanTerm applies backspaces and drops other control characters.
func cleanTerm(s string) string {
	var out []rune
	for _, r := range s {
		switch {
		case r == '\b':
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		case r == '\t' || r >= 32:
			out = append(out, r)
		}
	}
	return strings.TrimRight(string(out), " ")
}

func apiJobs(w http.ResponseWriter, r *http.Request) {
	jobMu.Lock()
	defer jobMu.Unlock()
	type lite struct {
		Job
		Log []string `json:"log"`
	}
	out := []lite{}
	for i := len(jobs) - 1; i >= 0; i-- {
		j := *jobs[i]
		lg := j.Log
		if len(lg) > 200 {
			lg = lg[len(lg)-200:]
		}
		out = append(out, lite{Job: j, Log: append([]string{}, lg...)})
	}
	ok(w, out)
}

// ---- routing ----

func needDisks(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request) {
		if !features().Disks {
			fail(w, 400, "in a container the disks are managed by the host")
			return
		}
		h(w, r)
	}
}

// needHeader is a simple CSRF protection: another site cannot send our header.
func needHeader(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Header.Get("X-Nas") != "1" {
			fail(w, 403, "missing header")
			return
		}
		h(w, r)
	}
}

type handler func(w http.ResponseWriter, r *http.Request)

func registerAPI(mux *http.ServeMux) {
	open := func(pattern string, h handler) { mux.HandleFunc(pattern, h) }
	auth := func(pattern string, h handler) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if needsSetup() {
				fail(w, 428, "setup required")
				return
			}
			u := currentUser(r)
			if u == "" {
				fail(w, 401, "not logged in")
				return
			}
			if isViewer(u) && !viewerMay(r) {
				if r.URL.Path == "/api/jobs" { // the page asks this all the time
					ok(w, []int{})
					return
				}
				fail(w, 403, "you can look, but not change anything")
				return
			}
			needHeader(withActivity(h))(w, r)
		})
	}

	open("GET /api/hello", func(w http.ResponseWriter, r *http.Request) {
		s := readState()
		in := currentUser(r) != ""
		appUpdates := 0
		if in {
			appUpdates = appUpdateCount()
		}
		ok(w, map[string]any{
			"setup":      needsSetup(),
			"user":       currentUser(r),
			"viewer":     in && isViewer(currentUser(r)),
			"ownerName":  map[bool]string{true: owner()}[in],
			"noDiskTest": in && readState().Settings.NoDiskTest,
			"owner":      in && currentUser(r) == owner(),
			"version":    Version,
			"hostname":   hostname(),
			"lang":       s.Settings.Lang,
			"accent":     s.Settings.Accent,
			"theme":      s.Settings.Theme,
			"update":     in && updateAvailable(),
			"appUpdates": appUpdates,
			"tourDone":   s.Settings.TourDone,
			"linuxSync":  linuxSync() && (!in || currentUser(r) == owner()),
			"defaultPw":  in && !isViewer(currentUser(r)) && defaultPassword(), // only for who is logged in
			"features":   features(),
		})
	})
	open("POST /api/setup", needHeader(apiSetup))
	open("POST /api/login", needHeader(apiLogin))
	open("POST /api/logout", needHeader(apiLogout))

	auth("POST /api/account/password", apiChangeAdminPassword)
	auth("GET /api/jobs", apiJobs)
	auth("GET /api/accounts", apiAccounts)
	auth("POST /api/accounts", apiAccountSave)
	auth("POST /api/accounts/delete", apiAccountDelete)
	auth("GET /api/activity", apiActivity)
	auth("GET /api/notify", apiNotify)
	auth("POST /api/notify", apiNotifySave)
	auth("POST /api/notify/delete", apiNotifyDelete)
	auth("POST /api/notify/kinds", apiNotifyKinds)
	auth("POST /api/notify/test", apiNotifyTest)
	auth("GET /api/ups", apiUPS)
	auth("POST /api/ups", apiUPSSave)
	auth("POST /api/ups/find", apiUPSFind)
	auth("GET /api/tailscale", apiTailscale)
	auth("POST /api/tailscale", apiTailscaleAction)
	auth("GET /api/backup", apiBackup)
	auth("POST /api/backup/place", apiBackupPlaceSave)
	auth("POST /api/backup/place/delete", apiBackupPlaceDelete)
	auth("POST /api/backup/task", apiBackupTaskSave)
	auth("POST /api/backup/action", apiBackupTaskAction)

	// system
	auth("GET /api/overview", apiOverview)
	auth("GET /api/stats", apiStats)
	auth("GET /api/system", apiSystem)
	auth("POST /api/system", apiSystemSave)
	auth("POST /api/system/power", apiPower)
	auth("GET /api/self/update", apiSelfUpdateInfo)
	auth("POST /api/self/update", apiSelfUpdateRun)
	auth("GET /api/system/updates", apiUpdatesCheck)
	auth("POST /api/system/updates", apiUpdatesRun)
	auth("GET /api/services", apiServices)
	auth("POST /api/services", apiServiceAction)
	auth("GET /api/network", apiNetwork)
	auth("POST /api/network", func(w http.ResponseWriter, r *http.Request) {
		if !features().Network {
			fail(w, 400, "in a container the network is set on the host")
			return
		}
		apiNetworkSave(w, r)
	})
	auth("GET /api/logs", apiLogs)
	auth("GET /api/linux", apiLinux)
	auth("POST /api/linux/password", apiLinuxPassword)
	auth("POST /api/linux/screen", apiLinuxScreen)
	auth("POST /api/linux/sync", apiLinuxSync)
	auth("GET /api/machine", apiMachine)
	auth("POST /api/machine", apiMachineSave)

	// storage
	auth("GET /api/disks", apiDisks)
	auth("GET /api/volumes", apiVolumes)
	auth("POST /api/folders", apiFolderCreate)
	auth("POST /api/disks/wipe", needDisks(apiDiskWipe))
	auth("POST /api/disks/format", needDisks(apiDiskFormat))
	auth("POST /api/disks/unmount", apiDiskUnmount)
	auth("POST /api/disks/smarttest", apiSmartTest)
	auth("POST /api/disks/autotest", apiDiskAutoTest)
	auth("GET /api/disks/history", apiDiskHistory)
	auth("GET /api/crypt", apiCrypt)
	auth("POST /api/crypt/unlock", needDisks(apiCryptUnlock))
	auth("POST /api/crypt/lock", needDisks(apiCryptLock))
	auth("POST /api/crypt/password", needDisks(apiCryptPassword))
	auth("GET /api/pools", apiPools)
	auth("GET /api/pools/importable", apiPoolsImportable)
	auth("POST /api/pools/import", apiPoolImport)
	auth("POST /api/pools", needDisks(apiPoolCreate))
	auth("POST /api/pools/action", apiPoolAction)
	auth("POST /api/pools/vdev", apiPoolAddVdev)
	auth("POST /api/pools/replace", apiPoolReplace)
	auth("GET /api/datasets", apiDatasets)
	auth("POST /api/datasets", apiDatasetCreate)
	auth("POST /api/datasets/edit", apiDatasetEdit)
	auth("POST /api/datasets/delete", apiDatasetDelete)
	auth("GET /api/snapshots", apiSnapshots)
	auth("POST /api/snapshots", apiSnapshotCreate)
	auth("POST /api/snapshots/action", apiSnapshotAction)
	auth("GET /api/snaptasks", apiSnapTasks)
	auth("POST /api/snaptasks", apiSnapTaskSave)
	auth("POST /api/snaptasks/delete", apiSnapTaskDelete)
	auth("GET /api/browse", apiBrowse)

	// sharing
	auth("GET /api/shares", apiShares)
	auth("POST /api/shares", apiShareSave)
	auth("POST /api/shares/delete", apiShareDelete)
	auth("POST /api/shares/settings", apiShareSettings)
	auth("POST /api/shares/rights", apiShareRights)
	auth("POST /api/account/smb", apiAdminSMB)
	auth("GET /api/settings/backups", apiBackups)
	auth("POST /api/settings/backups/download", apiBackupDownload)
	open("POST /api/settings/backups/find", setupOrAuth(apiBackupsFind))
	open("POST /api/settings/restore", setupOrAuth(apiBackupRestore))
	auth("GET /api/iscsi", apiISCSI)
	auth("POST /api/iscsi", needDisks(apiISCSISave))
	auth("POST /api/iscsi/enable", needDisks(apiISCSIEnable))
	auth("POST /api/iscsi/delete", apiISCSIDelete)
	auth("GET /api/users", apiUsers)
	auth("GET /api/quota", apiQuota)
	auth("POST /api/users", apiUserSave)
	auth("POST /api/users/delete", apiUserDelete)

	// docker
	auth("GET /api/docker", apiDockerInfo)
	auth("GET /api/containers", apiContainers)
	auth("POST /api/containers/action", apiContainerAction)
	auth("GET /api/containers/logs", apiContainerLogs)
	auth("GET /api/files", apiFilesList)
	auth("GET /api/files/download", apiFilesDownload)
	auth("POST /api/files/upload", apiFilesUpload)
	auth("POST /api/files/mkdir", apiFilesMkdir)
	auth("POST /api/files/rename", apiFilesRename)
	auth("POST /api/files/move", apiFilesMove)
	auth("POST /api/files/delete", apiFilesDelete)
	auth("POST /api/files/save", apiFilesSave)
	auth("GET /api/files/thumb", apiFilesThumb)
	auth("GET /api/files/search", apiFilesSearch)
	auth("GET /api/account/2fa", apiTwoFAStatus)
	auth("POST /api/account/2fa/start", apiTwoFAStart)
	auth("POST /api/account/2fa/enable", apiTwoFAEnable)
	auth("POST /api/account/2fa/disable", apiTwoFADisable)
	auth("GET /api/recycle", apiRecycle)
	auth("GET /api/space", apiSpace)
	auth("POST /api/space/scan", apiSpaceScan)
	auth("GET /api/dups", apiDups)
	auth("POST /api/dups/scan", apiDupScan)
	auth("POST /api/dups/delete", apiDupDelete)
	auth("GET /api/power/schedule", apiPowerPlan)
	auth("POST /api/power/schedule", apiPowerPlan)
	auth("GET /api/wol", apiWol)
	auth("POST /api/wol", apiWol)
	auth("POST /api/recycle/restore", apiRecycleRestore)
	auth("POST /api/recycle/delete", apiRecycleDelete)
	auth("POST /api/recycle/settings", apiRecycleSettings)
	auth("GET /api/files/links", apiFilesLinks)
	auth("POST /api/files/links", apiFilesLinkCreate)
	auth("POST /api/files/links/delete", apiFilesLinkDelete)
	open("GET /s/", publicLink)
	auth("GET /api/files/online", apiShareOnline)
	auth("POST /api/files/online", apiShareOnline)
	auth("GET /api/vms", apiVMs)
	auth("POST /api/vms/enable", apiVMEnable)
	auth("POST /api/vms", apiVMCreate)
	auth("POST /api/vms/action", apiVMAction)
	auth("GET /api/vms/console", apiVMConsole)
	auth("GET /api/vms/snapshots", apiVMSnapshots)
	auth("POST /api/vms/snapshots", apiVMSnapshotAction)
	auth("POST /api/vms/clone", apiVMClone)
	auth("GET /api/vms/devices", apiVMDevices)
	auth("POST /api/vms/devices", apiVMDevice)
	auth("GET /api/apps/catalog", apiCatalog)
	auth("GET /api/apps", apiApps)
	auth("GET /api/apps/updates", apiAppUpdates)
	auth("POST /api/apps/updates", apiAppUpdateAll)
	auth("POST /api/apps/autoupdate", apiAppAutoUpdate)
	auth("POST /api/apps/install", apiAppInstall)
	auth("POST /api/apps/action", apiAppAction)
	auth("GET /api/apps/compose", apiAppCompose)
	auth("POST /api/apps/compose", apiAppComposeSave)
	auth("POST /api/docker/settings", apiDockerSettings)
}
