package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Settings that only make sense on a real computer, server or VM.

const (
	ntpConf = "/etc/systemd/timesyncd.conf.d/nasos.conf"
	sshConf = "/etc/ssh/sshd_config.d/nasos.conf"
)

type MachineSettings struct {
	NTP         string         `json:"ntp"` // space separated, empty = Debian default
	TimeSynced  bool           `json:"timeSynced"`
	SSHActive   bool           `json:"sshActive"`
	SSHPort     int            `json:"sshPort"`
	SSHPassword bool           `json:"sshPassword"`
	HTTPPort    int            `json:"httpPort"`
	HTTPSPort   int            `json:"httpsPort"`
	Spindown    map[string]int `json:"spindown"` // disk id -> minutes (0 = never)
	HasHdparm   bool           `json:"hasHdparm"`
}

func readKey(file, key string) string {
	b, _ := os.ReadFile(file)
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(strings.ToLower(l), strings.ToLower(key)) {
			v := strings.TrimSpace(strings.TrimLeft(l[len(key):], " ="))
			return v
		}
	}
	return ""
}

func apiMachine(w http.ResponseWriter, r *http.Request) {
	s := readState().Settings
	m := MachineSettings{NTP: readKey(ntpConf, "NTP"), SSHPort: 22, SSHPassword: true,
		HTTPPort: s.HTTPPort, HTTPSPort: s.HTTPSPort, Spindown: s.Spindown}
	if m.HTTPPort == 0 {
		m.HTTPPort = 80
	}
	if m.HTTPSPort == 0 {
		m.HTTPSPort = 443
	}
	if m.Spindown == nil {
		m.Spindown = map[string]int{}
	}
	if v, _ := run(5*time.Second, "timedatectl", "show", "-p", "NTPSynchronized", "--value"); v == "yes" {
		m.TimeSynced = true
	}
	if a, _ := run(5*time.Second, "systemctl", "is-active", "ssh"); a == "active" {
		m.SSHActive = true
	}
	if p := readKey(sshConf, "Port"); p != "" {
		m.SSHPort, _ = strconv.Atoi(p)
	}
	if v := readKey(sshConf, "PasswordAuthentication"); v == "no" {
		m.SSHPassword = false
	}
	if _, err := os.Stat("/usr/sbin/hdparm"); err == nil {
		m.HasHdparm = true
	}
	ok(w, m)
}

var reHostList = regexp.MustCompile(`^[a-zA-Z0-9.:\- ]*$`)

func validPort(p int) bool { return p > 0 && p < 65536 }

func apiMachineSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NTP         *string        `json:"ntp"`
		SyncNow     bool           `json:"syncNow"`
		SSH         *bool          `json:"ssh"`
		SSHPort     *int           `json:"sshPort"`
		SSHPassword *bool          `json:"sshPassword"`
		HTTPPort    *int           `json:"httpPort"`
		HTTPSPort   *int           `json:"httpsPort"`
		Spindown    map[string]int `json:"spindown"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !features().Network {
		fail(w, 400, "in a container this is set on the host")
		return
	}
	if req.NTP != nil {
		v := strings.Join(strings.Fields(*req.NTP), " ")
		if !reHostList.MatchString(v) {
			fail(w, 400, "time server: use names like pool.ntp.org")
			return
		}
		if v == "" {
			os.Remove(ntpConf)
		} else {
			os.MkdirAll("/etc/systemd/timesyncd.conf.d", 0755)
			os.WriteFile(ntpConf, []byte("# Managed by the NAS web interface\n[Time]\nNTP="+v+"\n"), 0644)
		}
		run(30*time.Second, "systemctl", "restart", "systemd-timesyncd")
	}
	if req.SyncNow {
		run(10*time.Second, "timedatectl", "set-ntp", "true")
		run(30*time.Second, "systemctl", "restart", "systemd-timesyncd")
	}
	if req.SSHPort != nil || req.SSHPassword != nil {
		port := 22
		if p := readKey(sshConf, "Port"); p != "" {
			port, _ = strconv.Atoi(p)
		}
		pw := readKey(sshConf, "PasswordAuthentication") != "no"
		if req.SSHPort != nil {
			if !validPort(*req.SSHPort) {
				fail(w, 400, "port must be 1-65535")
				return
			}
			if *req.SSHPort != port {
				if err := portFree(*req.SSHPort); err != nil {
					fail(w, 400, err.Error())
					return
				}
			}
			port = *req.SSHPort
		}
		if req.SSHPassword != nil {
			pw = *req.SSHPassword
		}
		yn := map[bool]string{true: "yes", false: "no"}[pw]
		os.MkdirAll("/etc/ssh/sshd_config.d", 0755)
		conf := fmt.Sprintf("# Managed by the NAS web interface\nPort %d\nPasswordAuthentication %s\n", port, yn)
		old, _ := os.ReadFile(sshConf)
		os.WriteFile(sshConf, []byte(conf), 0644)
		if o, err := run(10*time.Second, "sshd", "-t"); err != nil {
			os.WriteFile(sshConf, old, 0644)
			fail(w, 400, "ssh settings not valid: "+o)
			return
		}
		if _, err := run(10*time.Second, "systemctl", "is-active", "--quiet", "ssh"); err == nil { // not when SSH is off
			run(30*time.Second, "systemctl", "restart", "ssh")
		}
	}
	if req.SSH != nil {
		setService("ssh", *req.SSH)
	}
	restart := false
	if req.HTTPPort != nil || req.HTTPSPort != nil {
		st := readState().Settings
		for _, x := range []struct {
			new      *int
			now, def int
		}{{req.HTTPPort, st.HTTPPort, 80}, {req.HTTPSPort, st.HTTPSPort, 443}} {
			if x.now == 0 {
				x.now = x.def
			}
			if x.new == nil || *x.new == x.now || !validPort(*x.new) {
				continue
			}
			if err := portFree(*x.new); err != nil {
				fail(w, 400, err.Error())
				return
			}
		}
		err := withState(func(s *State) error {
			if req.HTTPPort != nil {
				if !validPort(*req.HTTPPort) {
					return fmt.Errorf("port must be 1-65535")
				}
				s.Settings.HTTPPort = *req.HTTPPort
			}
			if req.HTTPSPort != nil {
				if !validPort(*req.HTTPSPort) {
					return fmt.Errorf("port must be 1-65535")
				}
				s.Settings.HTTPSPort = *req.HTTPSPort
			}
			h, t := s.Settings.HTTPPort, s.Settings.HTTPSPort
			if h == 0 {
				h = 80
			}
			if t == 0 {
				t = 443
			}
			if h == t {
				return fmt.Errorf("http and https need different ports")
			}
			return nil
		})
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		restart = true
	}
	if req.Spindown != nil {
		withState(func(s *State) error {
			if s.Settings.Spindown == nil {
				s.Settings.Spindown = map[string]int{}
			}
			for id, min := range req.Spindown {
				if strings.HasPrefix(id, "/dev/") && min >= 0 && min <= 330 {
					s.Settings.Spindown[id] = min
				}
			}
			return nil
		})
		applySpindown()
	}
	ok(w, map[string]bool{"restart": restart})
	if restart {
		go func() {
			time.Sleep(time.Second)
			run(10*time.Second, "systemd-run", "--on-active=1", "--unit=nasos-restart-"+randHex(3), "systemctl", "restart", "nasos")
		}()
	}
}

// browsers refuse to open a page on these ports
var browserPorts = []int{1, 7, 9, 11, 13, 15, 17, 19, 20, 21, 22, 23, 25, 37, 42, 43, 53, 69, 77, 79, 87, 95, 101, 102, 103, 104, 109, 110, 111, 113, 115, 117, 119, 123, 135, 137, 139, 143, 161, 179, 389, 427, 445, 465, 512, 513, 514, 515, 526, 530, 531, 532, 540, 548, 554, 556, 563, 587, 601, 636, 989, 990, 993, 995, 1719, 1720, 1723, 2049, 3659, 4045, 5060, 5061, 6000, 6566, 6665, 6666, 6667, 6668, 6669, 6697, 10080}

// portFree tells why a port cannot be used: a wrong port makes the NAS unreachable.
func portFree(p int) error {
	if slices.Contains(browserPorts, p) {
		return fmt.Errorf("this port cannot be used, choose another")
	}
	l, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
	if err != nil {
		return fmt.Errorf("this port is already in use, choose another")
	}
	l.Close()
	return nil
}

// listenWeb opens the port of the web page. When that fails (another program took it) it
// tries the normal ports, so the page always stays reachable.
func listenWeb(addr string, others ...string) (net.Listener, string, error) {
	var first error
	for _, a := range append([]string{addr}, others...) {
		for try := 0; try < 3; try++ {
			l, err := net.Listen("tcp", a)
			if err == nil {
				return l, a, nil
			}
			if first == nil {
				first = err
			}
			if a != addr {
				break
			}
			time.Sleep(2 * time.Second) // the old Orbit may still be closing
		}
		log.Printf("cannot use %s: %v", a, first)
	}
	return nil, "", first
}

// hdparm -S value for minutes of idle time before a disk spins down.
func spindownValue(min int) string {
	switch {
	case min <= 0:
		return "0"
	case min <= 20:
		return strconv.Itoa(min * 12) // units of 5 seconds
	default:
		v := 240 + (min+29)/30 // units of 30 minutes
		if v > 251 {
			v = 251
		}
		return strconv.Itoa(v)
	}
}

func applySpindown() {
	if _, err := os.Stat("/usr/sbin/hdparm"); err != nil {
		return
	}
	for id, min := range readState().Settings.Spindown {
		if _, err := os.Stat(id); err == nil {
			run(15*time.Second, "hdparm", "-S", spindownValue(min), id)
		}
	}
}
