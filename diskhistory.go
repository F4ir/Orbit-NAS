package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// The health of every disk over time: temperature each hour for a week, and one line a day
// for two years. A disk that gets worse slowly is only visible this way.

type hourSample struct {
	T    int64 `json:"t"`
	Temp int   `json:"c"`
}

type daySample struct {
	Day   string `json:"d"` // 2026-01-31
	Min   int    `json:"min"`
	Max   int    `json:"max"`
	Bad   int    `json:"bad"`   // moved + waiting + unreadable sectors
	Wear  int    `json:"wear"`  // % used of an SSD
	Hours int    `json:"hours"` // power on hours
}

type diskHistory struct {
	Hours []hourSample `json:"hours"`
	Days  []daySample  `json:"days"`
}

var (
	histMu   sync.Mutex
	diskHist map[string]*diskHistory
)

func histPath() string { return filepath.Join(dataDir, "disk-history.json") }

func loadDiskHistory() {
	histMu.Lock()
	defer histMu.Unlock()
	diskHist = map[string]*diskHistory{}
	if b, err := os.ReadFile(histPath()); err == nil {
		json.Unmarshal(b, &diskHist)
	}
}

func histKey(d Disk) string {
	if d.Serial != "" {
		return d.Serial
	}
	return d.ID
}

// addSample adds one look at a disk. It returns the history with old lines removed.
func (h *diskHistory) addSample(s *Smart, now time.Time) {
	if s.Temp > 0 {
		h.Hours = append(h.Hours, hourSample{now.Unix(), s.Temp})
		for len(h.Hours) > 0 && h.Hours[0].T < now.Add(-7*24*time.Hour).Unix() {
			h.Hours = h.Hours[1:]
		}
	}
	day := now.Format("2006-01-02")
	if n := len(h.Days); n == 0 || h.Days[n-1].Day != day {
		h.Days = append(h.Days, daySample{Day: day, Min: s.Temp, Max: s.Temp})
		if len(h.Days) > 731 {
			h.Days = h.Days[len(h.Days)-731:]
		}
	}
	d := &h.Days[len(h.Days)-1]
	if s.Temp > 0 {
		if d.Min == 0 || s.Temp < d.Min {
			d.Min = s.Temp
		}
		d.Max = max(d.Max, s.Temp)
	}
	d.Bad, d.Wear, d.Hours = s.Realloc+s.Pending+s.Uncorrect, s.WearPct, s.Hours
}

func diskHistoryLoop() {
	loadDiskHistory()
	time.Sleep(time.Minute)
	for {
		if features().Disks {
			now := time.Now()
			disks := listDisks()
			histMu.Lock()
			for _, d := range disks {
				if d.Smart == nil || !d.Smart.Supported || d.Smart.Standby {
					continue // never wake up a sleeping disk
				}
				k := histKey(d)
				if diskHist[k] == nil {
					diskHist[k] = &diskHistory{}
				}
				diskHist[k].addSample(d.Smart, now)
			}
			// a disk that is gone for a year is forgotten
			old := now.AddDate(-1, 0, 0).Format("2006-01-02")
			for k, h := range diskHist {
				if n := len(h.Days); n == 0 || h.Days[n-1].Day < old {
					delete(diskHist, k)
				}
			}
			b, _ := json.Marshal(diskHist)
			histMu.Unlock()
			writeFileAtomic(histPath(), b, 0600)
			autoDiskTest(disks, now)
		}
		time.Sleep(time.Hour)
	}
}

// autoDiskTest starts the short health test of every disk on the first day of the month.
// It takes two minutes and the disk stays usable.
func autoDiskTest(disks []Disk, now time.Time) {
	st := readState()
	month := now.Format("2006-01")
	if st.Settings.NoDiskTest || st.DiskTested == month || now.Hour() < 2 {
		return
	}
	if st.DiskTested == "" { // just installed: start next month
		withState(func(s *State) error { s.DiskTested = month; return nil })
		return
	}
	n := 0
	for _, d := range disks {
		if d.Smart != nil && d.Smart.Supported && d.Type != "virtual" {
			if _, err := run(30*time.Second, "smartctl", "-t", "short", d.Path); err == nil {
				n++
			}
		}
	}
	withState(func(s *State) error { s.DiskTested = month; return nil })
	if n > 0 {
		logActivity("", "", "disktest", "")
	}
}

func apiDiskHistory(w http.ResponseWriter, r *http.Request) {
	d, err := findDisk(r.URL.Query().Get("disk"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	histMu.Lock()
	defer histMu.Unlock()
	h := diskHist[histKey(*d)]
	if h == nil {
		h = &diskHistory{Hours: []hourSample{}, Days: []daySample{}}
	}
	ok(w, h)
}

func apiDiskAutoTest(w http.ResponseWriter, r *http.Request) {
	var req struct{ On bool }
	if !decode(w, r, &req) {
		return
	}
	withState(func(s *State) error { s.Settings.NoDiskTest = !req.On; return nil })
	ok(w, nil)
}
