package main

import (
	"encoding/json"
	"strconv"
	"syscall"
	"time"
)

// Samba only looks at who may open a share when a computer connects. Somebody who loses access while connected
// would keep it until the next restart of that computer, so their connection is closed.

var lastAccess map[string]int // "share\x00user" -> 1 read, 2 write (guarded by applyMu)

func accessLevels(s State) map[string]int {
	m := map[string]int{}
	for _, sh := range s.Shares {
		if !sh.SMB {
			continue
		}
		for _, u := range sh.ReadUsers {
			m[sh.Name+"\x00"+u] = 1
		}
		for _, u := range sh.WriteUsers {
			m[sh.Name+"\x00"+u] = 2
		}
	}
	return m
}

// lostAccess gives the people who may do less now than before.
func lostAccess(old, now map[string]int) map[string]bool {
	out := map[string]bool{}
	for k, v := range old {
		if now[k] < v {
			for i := range k {
				if k[i] == 0 {
					out[k[i+1:]] = true
				}
			}
		}
	}
	return out
}

// smbPids reads the connections of these people from smbstatus.
func smbPids(status string, who map[string]bool) []int {
	var st struct {
		Sessions map[string]struct {
			Username string `json:"username"`
			ServerID struct {
				PID string `json:"pid"`
			} `json:"server_id"`
		} `json:"sessions"`
	}
	if json.Unmarshal([]byte(status), &st) != nil {
		return nil
	}
	var out []int
	for _, x := range st.Sessions {
		if pid, err := strconv.Atoi(x.ServerID.PID); err == nil && pid > 1 && who[x.Username] {
			out = append(out, pid)
		}
	}
	return out
}

func dropSMB(who map[string]bool) {
	if len(who) == 0 {
		return
	}
	o, err := run(15*time.Second, "smbstatus", "-p", "-j")
	if err != nil {
		return
	}
	for _, pid := range smbPids(o, who) {
		syscall.Kill(pid, syscall.SIGTERM)
	}
}
