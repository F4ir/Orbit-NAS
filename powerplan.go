package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

// Power schedule (turn off at night, wake up by itself in the morning) and
// Wake-on-LAN for other computers in the network.

type PowerPlan struct {
	On   bool   `json:"on"`
	Off  string `json:"off"`  // "23:30"
	Wake string `json:"wake"` // "07:00", empty = do not wake by itself
	Days []int  `json:"days"` // days to turn off, 0 = Sunday
}

type WakeDevice struct {
	Name string `json:"name"`
	MAC  string `json:"mac"`
}

var reHHMM = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
var reMAC = regexp.MustCompile(`^([0-9a-f]{2}:){5}[0-9a-f]{2}$`)

const wakeAlarm = "/sys/class/rtc/rtc0/wakealarm"

func canWake() bool { return features().Mode == "machine" && exists(wakeAlarm) }

// nextAt is the next moment (after from) with clock time hh:mm.
func nextAt(from time.Time, hhmm string) time.Time {
	var h, m int
	fmt.Sscanf(hhmm, "%d:%d", &h, &m)
	t := time.Date(from.Year(), from.Month(), from.Day(), h, m, 0, 0, from.Location())
	if !t.After(from) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

func jobsRunning() bool {
	jobMu.Lock()
	defer jobMu.Unlock()
	for _, j := range jobs {
		if j.Status == "running" {
			return true
		}
	}
	return false
}

func powerPlanLoop() {
	done := ""
	for {
		time.Sleep(20 * time.Second)
		p := readState().PowerPlan
		if p == nil || !p.On || features().Mode == "container" {
			continue
		}
		now := time.Now()
		today := now.Format("2006-01-02")
		day := false
		for _, d := range p.Days {
			if d == int(now.Weekday()) {
				day = true
			}
		}
		var h, m int
		fmt.Sscanf(p.Off, "%d:%d", &h, &m)
		offT := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
		// in the hour after the off time, as soon as no task is busy
		if !day || done == today || now.Before(offT) || now.After(offT.Add(time.Hour)) {
			continue
		}
		// somebody turned it on again after the off time: leave it on
		if now.Add(-time.Duration(uptime())*time.Second).After(offT) || jobsRunning() {
			continue
		}
		done = today
		if p.Wake != "" && canWake() {
			w := nextAt(now, p.Wake)
			os.WriteFile(wakeAlarm, []byte("0"), 0644)
			if err := os.WriteFile(wakeAlarm, []byte(fmt.Sprint(w.Unix())), 0644); err != nil {
				log.Printf("power plan: cannot set wake time: %v", err)
			} else {
				log.Printf("power plan: wakes up at %s", w.Format("Mon 15:04"))
			}
		}
		log.Printf("power plan: turning off (%s)", p.Off)
		run(30*time.Second, "systemctl", "poweroff")
	}
}

func apiPowerPlan(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var p PowerPlan
		if !decode(w, r, &p) {
			return
		}
		if !reHHMM.MatchString(p.Off) || (p.Wake != "" && !reHHMM.MatchString(p.Wake)) {
			fail(w, 400, "choose a time like 23:30")
			return
		}
		if p.On && len(p.Days) == 0 {
			fail(w, 400, "choose at least one day")
			return
		}
		if p.On && p.Wake == p.Off {
			fail(w, 400, "choose two different times")
			return
		}
		for _, d := range p.Days {
			if d < 0 || d > 6 {
				fail(w, 400, "bad day")
				return
			}
		}
		withState(func(s *State) error { s.PowerPlan = &p; return nil })
	}
	p := readState().PowerPlan
	if p == nil {
		p = &PowerPlan{Off: "23:30", Wake: "07:00", Days: []int{0, 1, 2, 3, 4, 5, 6}}
	}
	ok(w, map[string]any{"plan": p, "canWake": canWake(), "mode": features().Mode})
}

// magicPacket wakes a computer: 6 x FF and then 16 x its MAC address.
func magicPacket(mac string) error {
	pkt, err := magicBytes(mac)
	if err != nil {
		return err
	}
	c, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return err
	}
	defer c.Close()
	targets := []string{"255.255.255.255"}
	// also the broadcast address of each network the NAS is in
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLoopback() {
				b := make(net.IP, 4)
				for i := range b {
					b[i] = ipn.IP.To4()[i] | ^ipn.Mask[i]
				}
				targets = append(targets, b.String())
			}
		}
	}
	sent := false
	for _, t := range targets {
		for _, port := range []int{9, 7} {
			if _, err := c.WriteTo(pkt, &net.UDPAddr{IP: net.ParseIP(t), Port: port}); err == nil {
				sent = true
			}
		}
	}
	if !sent {
		return fmt.Errorf("could not send")
	}
	return nil
}

func apiWol(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var req struct {
			Action string `json:"action"` // add, delete, wake
			Name   string `json:"name"`
			MAC    string `json:"mac"`
		}
		if !decode(w, r, &req) {
			return
		}
		mac := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(req.MAC), "-", ":"))
		if !reMAC.MatchString(mac) {
			fail(w, 400, "not a MAC address")
			return
		}
		switch req.Action {
		case "wake":
			if err := magicPacket(mac); err != nil {
				fail(w, 400, err.Error())
				return
			}
		case "add":
			name := strings.TrimSpace(req.Name)
			if name == "" || len(name) > 40 || hasCtl(name) {
				fail(w, 400, "give the computer a name")
				return
			}
			withState(func(s *State) error {
				for _, d := range s.WakeDevices {
					if d.MAC == mac {
						return nil
					}
				}
				s.WakeDevices = append(s.WakeDevices, WakeDevice{Name: name, MAC: mac})
				return nil
			})
		case "delete":
			withState(func(s *State) error {
				var keep []WakeDevice
				for _, d := range s.WakeDevices {
					if d.MAC != mac {
						keep = append(keep, d)
					}
				}
				s.WakeDevices = keep
				return nil
			})
		default:
			fail(w, 400, "unknown action")
			return
		}
	}
	list := readState().WakeDevices
	if list == nil {
		list = []WakeDevice{}
	}
	// computers the NAS has seen recently, to pick from
	seen := []map[string]string{}
	if o, err := run(5*time.Second, "ip", "-4", "neigh"); err == nil {
		for _, l := range strings.Split(o, "\n") {
			f := strings.Fields(l)
			for i := 0; i+1 < len(f); i++ {
				if f[i] == "lladdr" && reMAC.MatchString(f[i+1]) {
					name := ""
					if n, err := net.LookupAddr(f[0]); err == nil && len(n) > 0 {
						name = strings.TrimSuffix(n[0], ".")
					}
					seen = append(seen, map[string]string{"ip": f[0], "mac": f[i+1], "name": name})
				}
			}
		}
	}
	ok(w, map[string]any{"devices": list, "seen": seen})
}

func magicBytes(mac string) ([]byte, error) {
	hw, err := net.ParseMAC(mac)
	if err != nil || len(hw) != 6 {
		return nil, fmt.Errorf("not a MAC address")
	}
	pkt := []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	for i := 0; i < 16; i++ {
		pkt = append(pkt, hw...)
	}
	return pkt, nil
}
