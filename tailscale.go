package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Tailscale: reach the NAS from everywhere, without opening ports on the router.

type tsState struct {
	Installed bool     `json:"installed"`
	State     string   `json:"state"` // Running, NeedsLogin, Stopped, ...
	URL       string   `json:"url"`   // page to log in, when needed
	Name      string   `json:"name"`
	IPs       []string `json:"ips"`
	Account   string   `json:"account"`
	Expires   int64    `json:"expires,omitempty"`
}

var (
	tsMu  sync.Mutex
	tsCmd *exec.Cmd // "tailscale login" that waits for the user
)

func tsInstalled() bool { return exists("/usr/bin/tailscale") }

func tsStatus() tsState {
	s := tsState{Installed: tsInstalled(), IPs: []string{}}
	if !s.Installed {
		return s
	}
	o, err := exec.Command("tailscale", "status", "--json", "--peers=false").Output()
	if err != nil {
		s.State = "NoDaemon"
		return s
	}
	var j struct {
		BackendState string
		AuthURL      string
		TailscaleIPs []string
		Self         *struct {
			DNSName   string
			UserID    int64
			KeyExpiry *time.Time
		}
		User map[string]struct{ LoginName string }
	}
	if json.Unmarshal(o, &j) != nil {
		s.State = "NoDaemon"
		return s
	}
	s.State, s.URL = j.BackendState, j.AuthURL
	if j.BackendState == "Running" {
		s.URL = ""
		s.IPs = append(s.IPs, j.TailscaleIPs...)
		if j.Self != nil {
			s.Name = strings.TrimSuffix(j.Self.DNSName, ".")
			if u, is := j.User[itoa(int(j.Self.UserID))]; is {
				s.Account = u.LoginName
			}
			if j.Self.KeyExpiry != nil {
				s.Expires = j.Self.KeyExpiry.Unix()
			}
		}
	}
	return s
}

func apiTailscale(w http.ResponseWriter, r *http.Request) { ok(w, tsStatus()) }

const tsRepo = "https://pkgs.tailscale.com/stable/debian/"

func apiTailscaleAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ Action string }
	if !decode(w, r, &req) {
		return
	}
	if req.Action != "install" && !tsInstalled() {
		fail(w, 400, "Tailscale is not installed")
		return
	}
	switch req.Action {
	case "install":
		ok(w, startJob("Install Tailscale", tsInstall))
		return
	case "login":
		tsMu.Lock()
		if tsCmd != nil && tsCmd.Process != nil {
			tsCmd.Process.Kill()
		}
		// the DNS of the NAS stays as it is; the command ends when the user has logged in
		c := exec.Command("tailscale", "up", "--accept-dns=false", "--timeout=15m")
		tsCmd = c
		err := c.Start()
		tsMu.Unlock()
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		go c.Wait()
		for i := 0; i < 30; i++ {
			time.Sleep(500 * time.Millisecond)
			if s := tsStatus(); s.URL != "" || s.State == "Running" {
				ok(w, s)
				return
			}
		}
		fail(w, 400, "Tailscale gives no login page. Does the NAS have internet?")
		return
	case "off":
		if o, err := run(30*time.Second, "tailscale", "down"); err != nil {
			fail(w, 400, o)
			return
		}
	case "logout":
		if o, err := run(30*time.Second, "tailscale", "logout"); err != nil {
			fail(w, 400, o)
			return
		}
	default:
		fail(w, 400, "unknown action")
		return
	}
	ok(w, tsStatus())
}

func tsInstall(j *Job) error {
	name := ""
	b, _ := os.ReadFile("/etc/os-release")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "VERSION_CODENAME=") {
			name = strings.Trim(l[17:], `"`)
		}
	}
	if name == "" {
		return errors.New("this system is not known to Tailscale")
	}
	const ring, list = "/usr/share/keyrings/tailscale-archive-keyring.gpg", "/etc/apt/sources.list.d/tailscale.list"
	if err := j.exec("curl", "-fsSL", "--max-time", "60", "-o", ring+".new", tsRepo+name+".noarmor.gpg"); err != nil {
		return err
	}
	os.Chmod(ring+".new", 0644)
	if err := os.Rename(ring+".new", ring); err != nil {
		return err
	}
	if err := writeFileAtomic(list, []byte("deb [signed-by="+ring+"] "+tsRepo+" "+name+" main\n"), 0644); err != nil {
		return err
	}
	env := append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	if err := j.execEnv(env, "", "apt-get", "update"); err != nil {
		return err
	}
	if err := j.execEnv(env, "", "apt-get", "install", "-y", "tailscale"); err != nil {
		return err
	}
	// a container without a network tunnel device: Tailscale can do it without
	if !exists("/dev/net/tun") {
		conf, _ := os.ReadFile("/etc/default/tailscaled")
		if !strings.Contains(string(conf), "userspace-networking") {
			lines := []string{}
			for _, l := range strings.Split(strings.TrimSpace(string(conf)), "\n") {
				if !strings.HasPrefix(l, "FLAGS=") {
					lines = append(lines, l)
				}
			}
			lines = append(lines, `FLAGS="--tun=userspace-networking"`)
			writeFileAtomic("/etc/default/tailscaled", []byte(strings.Join(lines, "\n")+"\n"), 0644)
		}
	}
	return j.exec("systemctl", "enable", "--now", "tailscaled")
}
