package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A UPS (battery for when the power is out) through NUT. NUT itself turns the NAS off when the
// battery is almost empty, also when Orbit does not run. Orbit shows the state, sends
// messages and can turn the NAS off earlier.

type UPSConf struct {
	Mode     string `json:"mode"` // off, usb, net
	Driver   string `json:"driver,omitempty"`
	Port     string `json:"port,omitempty"`
	Host     string `json:"host,omitempty"` // net: another NAS or computer with the UPS
	Name     string `json:"name,omitempty"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	OffAfter int    `json:"offAfter"`        // minutes on battery, 0 = only when the battery is low
	Local    string `json:"local,omitempty"` // password between the parts of NUT
}

type UPSStatus struct {
	OK      bool   `json:"ok"`
	Model   string `json:"model"`
	Status  string `json:"status"` // OL, OB, LB, RB ...
	Charge  int    `json:"charge"`
	Runtime int    `json:"runtime"` // seconds
	Load    int    `json:"load"`
	Battery bool   `json:"battery"` // runs on the battery now
	Since   int64  `json:"since,omitempty"`
	Error   string `json:"error,omitempty"`
}

var (
	upsMu  sync.Mutex
	upsNow UPSStatus
	upsBad int // looks in a row without an answer
)

var (
	reUPSWord = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)
	reUPSPort = regexp.MustCompile(`^[a-zA-Z0-9_./:-]{1,120}$`)
	reUPSHost = regexp.MustCompile(`^[a-zA-Z0-9.:-]{1,120}$`)
)

func upsInstalled() bool { return exists("/sbin/upsmon") || exists("/usr/sbin/upsmon") }

func upsTarget(c UPSConf) string {
	if c.Mode == "net" {
		return c.Name + "@" + c.Host
	}
	return "ups@localhost"
}

func readUPS(c UPSConf) UPSStatus {
	o, err := run(8*time.Second, "upsc", upsTarget(c))
	if err != nil {
		return UPSStatus{Error: lastLines(o, 1)}
	}
	return parseUPS(o)
}

func parseUPS(o string) UPSStatus {
	v := map[string]string{}
	for _, l := range strings.Split(o, "\n") {
		if k, x, found := strings.Cut(l, ":"); found {
			v[strings.TrimSpace(k)] = strings.TrimSpace(x)
		}
	}
	num := func(k string) int { f, _ := strconv.ParseFloat(v[k], 64); return int(f) }
	s := UPSStatus{OK: v["ups.status"] != "", Status: v["ups.status"], Charge: num("battery.charge"), Runtime: num("battery.runtime"), Load: num("ups.load")}
	if v["battery.charge"] == "" {
		s.Charge = -1
	}
	mfr, model := v["ups.mfr"], v["ups.model"]
	if mfr == "" {
		mfr = v["device.mfr"]
	}
	if model == "" {
		model = v["device.model"]
	}
	if strings.HasPrefix(strings.ToLower(model), strings.ToLower(mfr)) {
		mfr = ""
	}
	s.Model = strings.TrimSpace(mfr + " " + model)
	for _, w := range strings.Fields(s.Status) {
		if w == "OB" {
			s.Battery = true
		}
	}
	return s
}

func upsLoop() {
	asked := false
	for {
		c := readState().UPS
		if c.Mode == "" || c.Mode == "off" || !upsInstalled() {
			upsMu.Lock()
			upsNow, upsBad = UPSStatus{}, 0
			upsMu.Unlock()
			time.Sleep(20 * time.Second)
			continue
		}
		s := readUPS(c)
		upsMu.Lock()
		old := upsNow
		if !s.OK {
			upsBad++
			if upsBad < 6 && old.OK { // a short hiccup: keep what we know
				s = old
			}
		} else {
			upsBad = 0
			if s.Battery {
				s.Since = old.Since
				if !old.Battery || s.Since == 0 {
					s.Since = time.Now().Unix()
				}
			}
		}
		upsNow = s
		upsMu.Unlock()
		// the power went out or came back: tell it right away, not after two looks
		if s.OK && old.OK && s.Battery != old.Battery {
			if s.Battery {
				logActivity("", "", "alert", msg("ups-battery", max(s.Charge, 0)))
				notify("ups", "bad", msg("ups-battery", max(s.Charge, 0)))
			} else {
				asked = false
				logActivity("", "", "solved", msg("ups-battery", max(old.Charge, 0)))
				notify("ups", "good", msg("ups-back"))
			}
		}
		if s.Battery && upsBad == 0 && c.OffAfter > 0 && !asked && time.Now().Unix()-s.Since >= int64(c.OffAfter)*60 {
			asked = true
			log.Printf("ups: %d minutes without power, turning off", c.OffAfter)
			logActivity("", "", "alert", msg("ups-off"))
			notify("ups", "bad", msg("ups-off"))
			time.Sleep(5 * time.Second) // let the message go out
			if c.Mode == "usb" {
				run(30*time.Second, "upsmon", "-c", "fsd") // NUT also tells the UPS to switch off at the end
			} else {
				run(30*time.Second, "systemctl", "poweroff")
			}
		}
		time.Sleep(10 * time.Second)
	}
}

// upsAlerts are for the overview and for what lasts. The power cut itself is told by upsLoop.
func upsAlerts() []Alert {
	upsMu.Lock()
	defer upsMu.Unlock()
	c := readState().UPS
	if c.Mode == "" || c.Mode == "off" {
		return nil
	}
	if upsBad >= 6 {
		return []Alert{{ID: "ups-lost", Kind: "ups", Level: "warn", Text: msg("ups-lost"), Link: "#power"}}
	}
	if upsNow.OK && has(strings.Fields(upsNow.Status), "RB") {
		return []Alert{{ID: "ups-replace", Kind: "ups", Level: "warn", Text: msg("ups-replace"), Link: "#power"}}
	}
	return nil
}

func apiUPS(w http.ResponseWriter, r *http.Request) {
	c := readState().UPS
	if c.Mode == "" {
		c.Mode = "off"
	}
	if c.Password != "" {
		c.Password = secretSet
	}
	c.Local = ""
	upsMu.Lock()
	s := upsNow
	upsMu.Unlock()
	ok(w, map[string]any{"conf": c, "status": s, "installed": upsInstalled(), "mode": features().Mode})
}

// nutFile writes a file of NUT that only NUT may read, and keeps the first one that was there.
func nutFile(name, text string) error {
	p := filepath.Join("/etc/nut", name)
	if _, err := os.Stat(p + ".bak-orbit"); err != nil {
		if b, err := os.ReadFile(p); err == nil {
			os.WriteFile(p+".bak-orbit", b, 0640)
		}
	}
	if err := writeFileAtomic(p, []byte("# Managed by Orbit\n"+text), 0640); err != nil {
		return err
	}
	if g, err := user.LookupGroup("nut"); err == nil {
		gid, _ := strconv.Atoi(g.Gid)
		os.Chown(p, 0, gid)
	}
	return nil
}

func checkUPS(c *UPSConf, old UPSConf) error {
	switch c.Mode {
	case "off":
		return nil
	case "usb":
		if c.Driver == "" {
			c.Driver = "usbhid-ups"
		}
		if c.Port == "" {
			c.Port = "auto"
		}
		if !reUPSWord.MatchString(c.Driver) || !reUPSPort.MatchString(c.Port) {
			return errors.New("the driver or port is not right")
		}
	case "net":
		if c.Name == "" {
			c.Name = "ups"
		}
		if !reUPSHost.MatchString(c.Host) || !reUPSWord.MatchString(c.Name) {
			return errors.New("fill in the address of the NAS or computer with the UPS")
		}
		if c.Password == secretSet {
			c.Password = old.Password
		}
		if !reUPSWord.MatchString(c.User) || c.Password == "" || strings.ContainsAny(c.Password, "\"\\\r\n #") {
			return errors.New("fill in the user name and password of the UPS server")
		}
	default:
		return errors.New("unknown kind")
	}
	if c.OffAfter < 0 || c.OffAfter > 600 {
		return errors.New("choose 0 to 600 minutes")
	}
	return nil
}

func apiUPSSave(w http.ResponseWriter, r *http.Request) {
	var c UPSConf
	if !decode(w, r, &c) {
		return
	}
	old := readState().UPS
	if err := checkUPS(&c, old); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if c.Mode == "usb" && features().Mode == "container" {
		fail(w, 400, "in a container only a UPS on another computer works")
		return
	}
	c.Local = old.Local
	if c.Local == "" {
		c.Local = randHex(12)
	}
	ok(w, startJob("Set up the UPS", func(j *Job) error {
		if c.Mode != "off" && !upsInstalled() {
			env := append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
			if err := j.execEnv(env, "", "apt-get", "update"); err != nil {
				return err
			}
			pk := []string{"install", "-y", "--no-install-recommends", "nut-client"}
			if c.Mode == "usb" {
				pk = append(pk, "nut-server")
			}
			if err := j.execEnv(env, "", "apt-get", pk...); err != nil {
				return err
			}
		}
		if c.Mode == "usb" && !exists("/usr/sbin/upsd") && !exists("/sbin/upsd") {
			env := append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
			if err := j.execEnv(env, "", "apt-get", "install", "-y", "--no-install-recommends", "nut-server"); err != nil {
				return err
			}
		}
		if err := applyUPS(j, c); err != nil {
			return err
		}
		if err := withState(func(s *State) error { s.UPS = c; return nil }); err != nil {
			return err
		}
		upsMu.Lock()
		upsNow, upsBad = UPSStatus{}, 0
		upsMu.Unlock()
		if c.Mode == "off" {
			return nil
		}
		for i := 0; i < 15; i++ {
			if s := readUPS(c); s.OK {
				j.line("the UPS answers: " + s.Model + " " + s.Status)
				return nil
			}
			time.Sleep(2 * time.Second)
		}
		return errors.New("the settings are saved, but the UPS does not answer yet. Check the cable, or choose another driver")
	}))
}

func applyUPS(j *Job, c UPSConf) error {
	if !upsInstalled() {
		return nil
	}
	units := []string{"nut-monitor.service", "nut-server.service"}
	if c.Mode == "off" {
		nutFile("nut.conf", "MODE=none\n")
		for _, u := range units {
			if unitExists(u) {
				run(time.Minute, "systemctl", "disable", "--now", u)
			}
		}
		run(time.Minute, "systemctl", "stop", "nut-driver@ups.service")
		return nil
	}
	mon := ""
	if c.Mode == "usb" {
		if err := errors.Join(
			nutFile("nut.conf", "MODE=standalone\n"),
			nutFile("ups.conf", fmt.Sprintf("maxretry = 3\n[ups]\n  driver = %s\n  port = %s\n  desc = \"UPS\"\n", c.Driver, c.Port)),
			nutFile("upsd.conf", "LISTEN 127.0.0.1 3493\n"),
			nutFile("upsd.users", fmt.Sprintf("[orbit]\n  password = %s\n  upsmon primary\n", c.Local)),
		); err != nil {
			return err
		}
		mon = fmt.Sprintf("MONITOR ups@localhost 1 orbit %s primary\n", c.Local)
	} else {
		if err := nutFile("nut.conf", "MODE=netclient\n"); err != nil {
			return err
		}
		mon = fmt.Sprintf("MONITOR %s@%s 1 %s %s secondary\n", c.Name, c.Host, c.User, c.Password)
	}
	if err := nutFile("upsmon.conf", mon+`MINSUPPLIES 1
SHUTDOWNCMD "/sbin/shutdown -h +0"
POLLFREQ 5
POLLFREQALERT 5
HOSTSYNC 15
DEADTIME 25
POWERDOWNFLAG "/etc/killpower"
RBWARNTIME 43200
NOCOMMWARNTIME 300
FINALDELAY 5
`); err != nil {
		return err
	}
	run(20*time.Second, "udevadm", "control", "--reload-rules")
	run(20*time.Second, "udevadm", "trigger", "--subsystem-match=usb")
	if c.Mode == "usb" {
		run(time.Minute, "systemctl", "restart", "nut-driver-enumerator.service")
		if o, err := run(90*time.Second, "systemctl", "restart", "nut-driver@ups.service"); err != nil {
			j.line(o)
		}
		if err := j.exec("systemctl", "enable", "nut-server.service"); err != nil {
			return err
		}
		if err := j.exec("systemctl", "restart", "nut-server.service"); err != nil {
			return err
		}
	} else if unitExists("nut-server.service") {
		run(time.Minute, "systemctl", "disable", "--now", "nut-server.service")
	}
	if err := j.exec("systemctl", "enable", "nut-monitor.service"); err != nil {
		return err
	}
	return j.exec("systemctl", "restart", "nut-monitor.service")
}

// apiUPSFind lists UPSes on USB that are known by their maker number, so the page can say one is there.
func apiUPSFind(w http.ResponseWriter, r *http.Request) {
	makers := map[string]string{"051d": "APC", "0463": "Eaton / MGE", "0764": "CyberPower", "09ae": "Tripp Lite", "050d": "Belkin", "0665": "Cypress (PowerWalker, Salicru)",
		"06da": "Phoenixtec / Liebert", "0001": "Fry's / Mustek", "047c": "Dell", "03f0": "HP", "10af": "Liebert", "2e51": "Ever", "2e66": "Salicru", "0d9f": "Powercom", "05b8": "Agiler", "1cb0": "Legrand", "04b4": "Cypress"}
	hidOnly := map[string]bool{"03f0": true, "0001": true, "04b4": true, "047c": true, "050d": true} // these also make other USB things
	found := []map[string]string{}
	dirs, _ := filepath.Glob("/sys/bus/usb/devices/*/idVendor")
	for _, f := range dirs {
		b, _ := os.ReadFile(f)
		id := strings.TrimSpace(string(b))
		m := makers[id]
		if m == "" {
			continue
		}
		p, _ := os.ReadFile(filepath.Join(filepath.Dir(f), "product"))
		name := strings.TrimSpace(string(p))
		if hidOnly[id] && !strings.Contains(strings.ToLower(name), "ups") {
			continue
		}
		drv := "usbhid-ups"
		if id == "0665" || id == "05b8" || id == "0001" {
			drv = "nutdrv_qx"
		}
		found = append(found, map[string]string{"name": strings.TrimSpace(m + " " + name), "driver": drv})
	}
	ok(w, found)
}
