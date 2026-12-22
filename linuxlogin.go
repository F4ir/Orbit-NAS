package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The Linux system under Orbit: its login (SSH and the console) and the screen of the NAS.

const (
	// New installs have a known password until the first setup (it is in the README).
	// The installer keeps its hash here, so Orbit can see whether it was changed.
	defaultPwFile = "/var/lib/orbit-default-password"
	// made by the installers: the Linux accounts get the password of the admin
	linuxSyncFile = "/var/lib/orbit-linux-sync"
	noLoginConf   = "orbit-autologin.conf"
)

func shadowHash(name string) string {
	b, _ := os.ReadFile("/etc/shadow")
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Split(l, ":"); len(f) > 1 && f[0] == name {
			return f[1]
		}
	}
	return ""
}

// defaultPassword tells whether the Linux login still has the password from the README.
func defaultPassword() bool {
	b, err := os.ReadFile(defaultPwFile)
	if err != nil {
		return false
	}
	if h := strings.TrimSpace(string(b)); h != "" && h == shadowHash("orbit") {
		return true
	}
	os.Remove(defaultPwFile) // changed, in whatever way
	return false
}

// ---- one password: the admin of the web page and Linux ----

func linuxSync() bool {
	switch readState().Settings.LinuxSync {
	case "on":
		return true
	case "off":
		return false
	}
	return exists(linuxSyncFile)
}

// linuxAccounts get the password of the admin: root and the account for SSH. That is orbit,
// or on an own Debian the only user that may use sudo.
func linuxAccounts() []string {
	out := []string{}
	var sudo []string
	for _, u := range linuxLogins() {
		if u == "orbit" {
			return []string{"orbit", "root"}
		}
		if u != "root" && inGroup(u, "sudo") {
			sudo = append(sudo, u)
		}
	}
	if len(sudo) == 1 {
		out = append(out, sudo[0])
	}
	return append(out, "root")
}

func setLinuxPassword(accounts []string, pw string) error {
	if strings.ContainsAny(pw, "\r\n\x00") {
		return errors.New("this password cannot be used")
	}
	in := ""
	for _, a := range accounts {
		in += a + ":" + pw + "\n"
	}
	if o, err := runIn(30*time.Second, in, "chpasswd"); err != nil {
		return errors.New(o)
	}
	defaultPassword()
	return nil
}

func syncLinux(pw string) error {
	if !linuxSync() {
		return nil
	}
	return setLinuxPassword(linuxAccounts(), pw)
}

// setAdminPassword changes the password of an admin everywhere: the web page, the shared
// folders and Linux.
func setAdminPassword(name, pw string) error {
	if err := validPassword(pw); err != nil {
		return err
	}
	if strings.ContainsAny(pw, "\r\n\x00") {
		return errors.New("this password cannot be used")
	}
	if name == owner() { // more admins can exist, Linux follows the first one
		if err := syncLinux(pw); err != nil {
			return err
		}
	}
	salt := randHex(16)
	if err := withState(func(s *State) error {
		for i := range s.Admins {
			if s.Admins[i].User == name {
				s.Admins[i].Salt = salt
				s.Admins[i].Hash = hashPassword(pw, salt)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if a, _ := adminOf(name); a.SMB != smbOff {
		if err := adminSMBOn(name, pw); err != nil && a.SMB != "" {
			return err
		}
	}
	return nil
}

// setPasswordCLI is "nasos set-password" (from the screen of the NAS): no old password needed.
func setPasswordCLI(pw string) (string, error) {
	ad := readState().Admins
	if len(ad) == 0 {
		if err := validPassword(pw); err != nil {
			return "", err
		}
		return "Saved for Linux. Make your admin account on the web page next.", setLinuxPassword(linuxAccounts(), pw)
	}
	if err := setAdminPassword(ad[0].User, pw); err != nil {
		return "", err
	}
	os.Remove(sessPath())
	if linuxSync() {
		return "Saved. It is now the password of the web page (" + ad[0].User + "), the network drives and Linux (" + strings.Join(linuxAccounts(), ", ") + ").", nil
	}
	return "Saved for the web page (" + ad[0].User + ") and the network drives.", nil
}

// linuxLogins are the accounts that can log in on Linux: people with a shell, and root.
func linuxLogins() []string {
	var out []string
	b, _ := os.ReadFile("/etc/passwd")
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, ":")
		if len(f) < 7 {
			continue
		}
		id, _ := strconv.Atoi(f[2])
		if id < 1000 || id >= 60000 || strings.HasSuffix(f[6], "nologin") || strings.HasSuffix(f[6], "false") {
			continue
		}
		if f[0] == "orbit" {
			out = append([]string{"orbit"}, out...)
		} else {
			out = append(out, f[0])
		}
	}
	return append(out, "root")
}

// ---- the screen of the NAS ----

// consoleUnits are the login prompts on the screen, and how they are started.
func consoleUnits() map[string]string {
	tty := "-/sbin/agetty --autologin root --noclear %I $TERM"
	all := map[string]string{
		"getty@tty1.service":         tty,
		"serial-getty@ttyS0.service": "-/sbin/agetty --autologin root --keep-baud 115200,57600,38400,9600 - $TERM",
		"container-getty@1.service":  "-/sbin/agetty --autologin root --noclear --keep-baud pts/%I 115200,38400,9600 $TERM",
		"console-getty.service":      "-/sbin/agetty --autologin root --noclear --keep-baud console 115200,38400,9600 $TERM",
	}
	out := map[string]string{"getty@tty1.service": tty}
	for u, c := range all {
		if a, _ := run(5*time.Second, "systemctl", "is-active", u); a == "active" {
			out[u] = c
		}
	}
	return out
}

func hasOrbitScreen() bool { return unitExists("orbit-console.service") }

func noLogin() bool {
	if hasOrbitScreen() {
		e, _ := run(5*time.Second, "systemctl", "is-enabled", "orbit-console.service")
		return e == "enabled"
	}
	m, _ := filepath.Glob("/etc/systemd/system/*.service.d/" + noLoginConf)
	return len(m) > 0
}

func setNoLogin(on bool) error {
	if hasOrbitScreen() {
		if on {
			run(20*time.Second, "systemctl", "disable", "--now", "getty@tty1.service")
			run(20*time.Second, "systemctl", "mask", "getty@tty1.service")
			_, err := run(20*time.Second, "systemctl", "enable", "--now", "orbit-console.service")
			return err
		}
		run(20*time.Second, "systemctl", "disable", "--now", "orbit-console.service")
		run(20*time.Second, "systemctl", "unmask", "getty@tty1.service")
		_, err := run(20*time.Second, "systemctl", "enable", "--now", "getty@tty1.service")
		return err
	}
	var units []string
	if on {
		for u, cmd := range consoleUnits() {
			d := "/etc/systemd/system/" + u + ".d"
			if err := os.MkdirAll(d, 0755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(d, noLoginConf), []byte("# Managed by the NAS web interface\n[Service]\nExecStart=\nExecStart="+cmd+"\n"), 0644); err != nil {
				return err
			}
			units = append(units, u)
		}
	} else {
		m, _ := filepath.Glob("/etc/systemd/system/*.service.d/" + noLoginConf)
		for _, f := range m {
			os.Remove(f)
			os.Remove(filepath.Dir(f))
			units = append(units, strings.TrimSuffix(filepath.Base(filepath.Dir(f)), ".d"))
		}
	}
	run(20*time.Second, "systemctl", "daemon-reload")
	for _, u := range units {
		run(20*time.Second, "systemctl", "try-restart", u)
	}
	return nil
}

func apiLinux(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{"users": linuxLogins(), "default": defaultPassword(), "noLogin": noLogin(), "orbitScreen": hasOrbitScreen(),
		"sync": linuxSync(), "accounts": linuxAccounts(), "owner": owner()})
}

func apiLinuxSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On       bool   `json:"on"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	v := "off"
	if req.On && currentUser(r) != owner() {
		fail(w, 400, "only the first account can turn this on, Linux gets its password")
		return
	}
	if req.On {
		if !adminSure(w, r, req.Password) {
			return
		}
		if err := setLinuxPassword(linuxAccounts(), req.Password); err != nil {
			fail(w, 400, err.Error())
			return
		}
		v = "on"
	}
	withState(func(s *State) error { s.Settings.LinuxSync = v; return nil })
	ok(w, nil)
}

// adminSure checks the password of the admin for changes that open the system.
func adminSure(w http.ResponseWriter, r *http.Request, pw string) bool {
	ip := clientIP(r)
	if d := lockedOut(ip); d > 0 {
		fail(w, 429, "too many attempts, try again in "+d.Round(time.Second).String())
		return false
	}
	if !checkPassword(currentUser(r), pw) {
		addFail(ip)
		fail(w, 400, "current password is wrong")
		return false
	}
	return true
}

func apiLinuxPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		User     string `json:"user"`
		New      string `json:"new"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	known := false
	for _, u := range linuxLogins() {
		known = known || u == req.User
	}
	if !known {
		fail(w, 400, "unknown user")
		return
	}
	if err := validPassword(req.New); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if linuxSync() {
		for _, a := range linuxAccounts() {
			if a == req.User {
				fail(w, 400, "this password is the same as the admin password, change that one")
				return
			}
		}
	}
	if !adminSure(w, r, req.Password) {
		return
	}
	if err := setLinuxPassword([]string{req.User}, req.New); err != nil {
		fail(w, 400, err.Error())
		return
	}
	ok(w, nil)
}

func apiLinuxScreen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On       bool   `json:"on"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.On && !adminSure(w, r, req.Password) {
		return
	}
	if err := setNoLogin(req.On); err != nil {
		fail(w, 500, err.Error())
		return
	}
	ok(w, nil)
}
