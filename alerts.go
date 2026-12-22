package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Everything that needs attention on this NAS: shown on the overview, and sent to the
// phone or mail of the admin when it starts and when it is solved (see notify.go).

type Alert struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`  // storage, disks, shares, backup, apps, ups, updates, login
	Level string `json:"level"` // bad, warn, info
	Text  string `json:"text"`  // in the language of the NAS
	Link  string `json:"link,omitempty"`
}

const (
	hotHDD = 58
	hotSSD = 72
)

func usedPct(used, avail int64) int {
	if used+avail <= 0 {
		return 0
	}
	return int(float64(used) * 100 / float64(used+avail))
}

// collectAlerts looks at the whole NAS. pools and disks are passed in, because the overview has them already.
func collectAlerts(pools []Pool, disks []Disk) []Alert {
	out := []Alert{}
	add := func(id, kind, level, link, key string, args ...any) {
		out = append(out, Alert{ID: id, Kind: kind, Level: level, Text: msg(key, args...), Link: link})
	}
	for _, l := range lockedList() {
		add("locked:"+l.Name, "storage", "warn", "#storage", "locked", l.Name)
	}
	for _, p := range pools {
		if p.Health != "ONLINE" {
			add("pool:"+p.Name, "storage", "bad", "#storage", "pool-"+map[bool]string{true: "degraded", false: "bad"}[p.Health == "DEGRADED"], p.Name)
		}
		if p.Errors != "" && !strings.HasPrefix(p.Errors, "No known data errors") {
			add("poolerr:"+p.Name, "storage", "bad", "#storage", "pool-errors", p.Name)
		}
		if pct := usedPct(p.Used, p.Avail); pct >= 95 {
			add("full:"+p.Name, "storage", "bad", "#cleanup", "pool-full", p.Name, pct)
		} else if pct >= 85 {
			add("almost:"+p.Name, "storage", "warn", "#cleanup", "pool-almost", p.Name, pct)
		}
	}
	if size, _, free := statVol("/"); size > 0 && free < size/20 {
		add("sysfull", "storage", "bad", "", "system-full", fmtSize(free))
	}
	for _, d := range disks {
		s := d.Smart
		if s == nil {
			continue
		}
		name := d.Name
		if d.Model != "" {
			name += " (" + d.Model + ")"
		}
		key := d.Serial
		if key == "" {
			key = d.Name
		}
		switch {
		case !s.Passed:
			add("smart:"+key, "disks", "bad", "#disks", "smart-bad", name)
		case strings.Contains(strings.ToLower(s.TestStatus), "failure"):
			add("test:"+key, "disks", "bad", "#disks", "smart-test", name)
		case s.Pending > 0 || s.Uncorrect > 0:
			add("sectors:"+key, "disks", "warn", "#disks", "sectors", name, s.Pending+s.Uncorrect)
		}
		if s.WearPct >= 90 {
			add("wear:"+key, "disks", "warn", "#disks", "wear", name, s.WearPct)
		}
		hot := hotSSD
		if d.Type == "hdd" {
			hot = hotHDD
		}
		if tracker.told("hot:" + key) {
			hot -= 4 // a disk around the limit does not send a message every hour
		}
		if s.Temp >= hot {
			add("hot:"+key, "disks", "warn", "#disks", "hot", name, s.Temp)
		}
	}
	for _, s := range readState().Shares {
		if st, err := os.Stat(s.Path); err != nil || !st.IsDir() || mountGone(s.Path) {
			if !lockedMount(s.Path) { // otherwise the locked pool is the real message
				add("share:"+s.Name, "shares", "bad", "#shares", "share-gone", s.Name)
			}
		}
	}
	out = append(out, backupAlerts()...)
	out = append(out, upsAlerts()...)
	return out
}

func fmtSize(b int64) string {
	f, u := float64(b), []string{"B", "KB", "MB", "GB", "TB", "PB"}
	i := 0
	for f >= 1000 && i < len(u)-1 {
		f /= 1000
		i++
	}
	if i < 2 {
		return fmt.Sprintf("%.0f %s", f, u[i])
	}
	return fmt.Sprintf("%.1f %s", f, u[i])
}

// ---------- the loop that sends messages ----------

type sentAlert struct {
	Text  string `json:"text"`
	Kind  string `json:"kind"`
	Since int64  `json:"since"`
}

// alertTracker remembers what was told. Something has to be wrong (or right again) two looks
// in a row: a pool that is still starting sends nothing.
type alertTracker struct {
	mu      sync.Mutex
	active  map[string]sentAlert
	seen    map[string]int
	missing map[string]int
}

func newTracker() *alertTracker {
	return &alertTracker{active: map[string]sentAlert{}, seen: map[string]int{}, missing: map[string]int{}}
}

var tracker = newTracker()

func (t *alertTracker) told(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, is := t.active[id]
	return is
}

func (t *alertTracker) step(now []Alert, at time.Time) (start []Alert, solved []sentAlert) {
	t.mu.Lock()
	defer t.mu.Unlock()
	here := map[string]bool{}
	for _, a := range now {
		here[a.ID] = true
		delete(t.missing, a.ID)
		t.seen[a.ID]++
		if _, told := t.active[a.ID]; told || t.seen[a.ID] < 2 {
			continue
		}
		t.active[a.ID] = sentAlert{Text: a.Text, Kind: a.Kind, Since: at.Unix()}
		start = append(start, a)
	}
	for id := range t.seen {
		if !here[id] {
			delete(t.seen, id)
		}
	}
	for id, s := range t.active {
		if here[id] {
			continue
		}
		if t.missing[id]++; t.missing[id] < 2 {
			continue
		}
		delete(t.missing, id)
		delete(t.active, id)
		solved = append(solved, s)
	}
	return start, solved
}

func alertsPath() string { return filepath.Join(dataDir, "alerts.json") }

func alertLoop() {
	if b, err := os.ReadFile(alertsPath()); err == nil {
		tracker.mu.Lock()
		json.Unmarshal(b, &tracker.active)
		tracker.mu.Unlock()
	}
	toldFile := filepath.Join(dataDir, "told-version")
	b, _ := os.ReadFile(toldFile)
	toldVersion := strings.TrimSpace(string(b))
	time.Sleep(2 * time.Minute) // everything has to be up first
	for {
		if !needsSetup() && !restoring {
			start, solved := tracker.step(collectAlerts(listPools(), listDisks()), time.Now())
			if len(start)+len(solved) > 0 {
				tracker.mu.Lock()
				b, _ := json.MarshalIndent(tracker.active, "", " ")
				tracker.mu.Unlock()
				writeFileAtomic(alertsPath(), b, 0600)
			}
			for _, a := range start {
				logActivity("", "", "alert", a.Text)
				notify(a.Kind, a.Level, a.Text)
			}
			for _, s := range solved {
				logActivity("", "", "solved", s.Text)
				notify(s.Kind, "good", msg("solved", s.Text))
			}
			if rel, _, _ := releaseInfo(false); rel != nil && updateAvailable() && rel.Version != toldVersion {
				toldVersion = rel.Version
				writeFileAtomic(toldFile, []byte(toldVersion+"\n"), 0600)
				notify("updates", "info", msg("update", strings.TrimPrefix(rel.Version, "v")))
			}
		}
		time.Sleep(time.Minute)
	}
}
