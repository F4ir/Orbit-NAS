package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
)

type Admin struct {
	User     string   `json:"user"`
	Salt     string   `json:"salt"`
	Hash     string   `json:"hash"`
	TOTP     string   `json:"totp,omitempty"`     // two-step login secret, empty = off
	Recovery []string `json:"recovery,omitempty"` // hashes of one-time recovery codes
	SMB      string   `json:"smb,omitempty"`      // access to the shared folders, see adminsmb.go
}

type Share struct {
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Comment     string   `json:"comment"`
	SMB         bool     `json:"smb"`
	NFS         bool     `json:"nfs"`
	Guest       bool     `json:"guest"`       // anyone on the network may read
	GuestWrite  bool     `json:"guestWrite"`  // anyone may also write
	ReadUsers   []string `json:"readUsers"`   // read only
	WriteUsers  []string `json:"writeUsers"`  // read + write
	TimeMachine bool     `json:"timeMachine"` // macOS backups
	RecycleBin  bool     `json:"recycleBin"`
	Hidden      bool     `json:"hidden"`
	NFSNetwork  string   `json:"nfsNetwork"` // e.g. 192.168.1.0/24, empty = everyone
	NFSReadOnly bool     `json:"nfsReadOnly"`
}

type Mount struct {
	UUID   string `json:"uuid"`
	FS     string `json:"fs"`
	Label  string `json:"label"`
	Path   string `json:"path"`
	Device string `json:"device"`
}

type SnapTask struct {
	ID        string `json:"id"`
	Dataset   string `json:"dataset"`
	Recursive bool   `json:"recursive"`
	Every     string `json:"every"` // hourly, daily, weekly
	Keep      int    `json:"keep"`
	Hour      int    `json:"hour"` // for daily/weekly
	Enabled   bool   `json:"enabled"`
	LastRun   int64  `json:"lastRun"`
}

type Settings struct {
	Lang        string         `json:"lang"`
	AppsPath    string         `json:"appsPath"`
	Theme       string         `json:"theme"`
	Accent      string         `json:"accent"`
	Workgroup   string         `json:"workgroup"`
	SMBEnabled  bool           `json:"smbEnabled"`
	NFSEnabled  bool           `json:"nfsEnabled"`
	Discovery   bool           `json:"discovery"` // wsdd + avahi
	SessionDays int            `json:"sessionDays"`
	ForceHTTPS  bool           `json:"forceHttps"`
	HTTPPort    int            `json:"httpPort"`
	HTTPSPort   int            `json:"httpsPort"`
	Spindown    map[string]int `json:"spindown"`
	TourDone    bool           `json:"tourDone"`    // the "Get started" list was closed
	RecycleDays int            `json:"recycleDays"` // 0 = 30 days, -1 = never empty by itself
	ShareOnline bool           `json:"shareOnline"` // share links work from the internet
	ShareToken  string         `json:"shareToken"`  // own Cloudflare tunnel (empty = quick tunnel)
	ShareHost   string         `json:"shareHost"`
	LinuxSync   string         `json:"linuxSync,omitempty"` // on, off, empty = as the installer chose
}

type State struct {
	Admins      []Admin      `json:"admins"`
	Shares      []Share      `json:"shares"`
	Mounts      []Mount      `json:"mounts"`
	SnapTasks   []SnapTask   `json:"snapTasks"`
	Links       []ShareLink  `json:"links"`
	PowerPlan   *PowerPlan   `json:"powerPlan,omitempty"`
	WakeDevices []WakeDevice `json:"wakeDevices,omitempty"`
	Settings    Settings     `json:"settings"`
	ShareRights int          `json:"shareRights,omitempty"` // see migrateShares
}

var (
	stMu  sync.Mutex
	state State
)

func statePath() string { return filepath.Join(dataDir, "state.json") }

func loadState() {
	stMu.Lock()
	defer stMu.Unlock()
	state = State{Settings: Settings{Workgroup: "WORKGROUP", SMBEnabled: true, NFSEnabled: true, Discovery: true, SessionDays: 30, Accent: "violet"}}
	b, err := os.ReadFile(statePath())
	if err == nil {
		if err := json.Unmarshal(b, &state); err != nil {
			log.Printf("state.json unreadable: %v", err)
		}
	}
}

// saveState must be called with stMu held.
func saveState() error {
	b, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(statePath(), b, 0600)
}

func writeFileAtomic(path string, b []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// withState runs f with the lock held and saves afterwards if f returns nil.
func withState(f func(s *State) error) error {
	stMu.Lock()
	defer stMu.Unlock()
	if err := f(&state); err != nil {
		return err
	}
	return saveState()
}

func readState() State {
	stMu.Lock()
	defer stMu.Unlock()
	b, _ := json.Marshal(state)
	var c State
	json.Unmarshal(b, &c)
	return c
}
