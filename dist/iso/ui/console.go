package main

// orbit-ui -console: the Orbit screen on the installed NAS itself (screen and keyboard
// on the machine). While Orbit sets itself up it shows the progress, after that the
// address to open and a few buttons: reset the admin password, change the password,
// restart, shut down and a command line.

import (
	"fmt"
	"image/png"
	"math"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	installLog  = "/var/log/orbit-install.log"
	dpkgLog     = "/var/log/dpkg.log"
	doneFile    = "/var/lib/orbit-installed"
	failedFile  = "/var/lib/orbit-install-failed"
	sshUser     = "orbit"
	minPassword = 8
)

var setupSteps = []string{"Connect to the internet", "Download Orbit", "Install the software", "Start Orbit"}

type consoleState struct {
	step      int
	p         float64
	detail    string
	slow      time.Time // since when the slow part (building ZFS) runs
	since     time.Time
	ips       []string
	host      string
	version   string
	modal     string // reset, ssh, restart, poweroff, msg
	msg       string
	pw        [2]string
	field     int
	port      string // ":8080" when the web page is not on port 80
	up        bool   // the web page answers
	sel       int    // chosen button on the ready screen, for use without a mouse
	mfocus    int    // chosen button in a window: 0 = cancel, 1 = the action
	showPw    bool
	err       string
	lastCheck time.Time
}

func runConsole() {
	var fb *FB
	var err error
	for i := 0; i < 20; i++ {
		if fb, err = openFB("/dev/fb0"); err == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if fb == nil {
		fmt.Println("no framebuffer:", err)
		os.Exit(3) // the text version of the Orbit screen takes over
	}
	defer func() {
		if r := recover(); r != nil {
			fb.Graphics(false)
			fmt.Println("orbit-ui stopped:", r)
			os.Exit(1)
		}
	}()
	fb.Graphics(true)
	a := &App{c: newCanvas(fb.w, fb.h), console: true, t0: time.Now(), cs: &consoleState{since: time.Now()}}
	a.mx, a.my = float64(fb.w)/2, float64(fb.h)/2
	in := newInput()
	a.fb, a.in = fb, in
	a.consolePoll(true)
	tick := time.NewTicker(50 * time.Millisecond)
	dirty, last := true, time.Time{}
	for {
		select {
		case e := <-in.C:
			a.consoleEvent(e)
			dirty = true
		case <-tick.C:
			if a.consolePoll(false) {
				dirty = true
			}
			anim := a.screen == "setup"
			if dirty || (anim && time.Since(last) > 70*time.Millisecond) || time.Since(last) > 5*time.Second {
				a.consoleRender()
				fb.Show(a.c.img)
				dirty, last = false, time.Now()
			}
		}
	}
}

func previewConsole(out, scr string, w, h int) {
	a := &App{c: newCanvas(w, h), console: true, t0: time.Now().Add(-time.Second), cs: &consoleState{since: time.Now()}}
	cs := a.cs
	cs.ips, cs.host, cs.version, cs.up = []string{"192.168.1.20"}, "orbit", "0.7.2", true
	switch scr {
	case "setup":
		a.screen, cs.step, cs.p, cs.detail = "setup", 2, 0.47, "Setting up zfs-dkms"
	case "failed":
		a.screen = "failed"
	case "ssh":
		a.screen, cs.modal, cs.pw[0], cs.field = "ready", "ssh", "secret12", 1
	case "reset":
		a.screen, cs.modal = "ready", "reset"
	default:
		a.screen = "ready"
	}
	a.consoleRender()
	f, err := os.Create(out)
	if err != nil {
		fmt.Println(err)
		return
	}
	png.Encode(f, a.c.img)
	f.Close()
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// consolePoll reads the state of the setup. It returns true when something changed.
func (a *App) consolePoll(force bool) bool {
	cs := a.cs
	if !force && time.Since(cs.lastCheck) < 2*time.Second {
		return false
	}
	cs.lastCheck = time.Now()
	old := a.screen + fmt.Sprint(cs.step, cs.ips, cs.port, cs.up)
	switch {
	case exists(doneFile):
		a.screen = "ready"
	case exists(failedFile):
		a.screen = "failed"
	default:
		a.screen = "setup"
	}
	cs.ips = localIPs()
	cs.host, _ = os.Hostname()
	port := "80"
	if b, err := os.ReadFile("/run/orbit-web"); err == nil && strings.TrimSpace(string(b)) != "" {
		port = strings.TrimSpace(string(b))
	}
	cs.up = false
	if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, time.Second); err == nil {
		conn.Close()
		cs.up = true
	}
	cs.port = ""
	if port != "80" {
		cs.port = ":" + port
	}
	if cs.version == "" || force {
		if o, err := exec.Command("nasos", "version").Output(); err == nil {
			cs.version = strings.TrimSpace(string(o))
		}
	}
	if a.screen == "setup" {
		b, _ := os.ReadFile(installLog)
		l := string(b)
		st := 0
		switch {
		case strings.Contains(l, "== web interface"):
			st = 3
		case strings.Contains(l, "== packages") || strings.Contains(l, "== repositories"):
			st = 2
		case strings.HasPrefix(l, "installing"):
			st = 1
		}
		if st != cs.step {
			cs.step, cs.since = st, time.Now()
		}
		share := []float64{0.04, 0.06, 0.82, 0.08}
		base := 0.0
		for i := 0; i < st; i++ {
			base += share[i]
		}
		k := 1 - math.Exp(-time.Since(cs.since).Seconds()/120)
		if st == 2 {
			// packages: count what dpkg has done
			d, _ := os.ReadFile(dpkgLog)
			n := strings.Count(string(d), " status installed ")
			k = math.Max(k*0.3, 1-math.Exp(-float64(n)/180))
			lines := strings.Split(strings.TrimSpace(string(d)), "\n")
			for i := len(lines) - 1; i >= 0 && i > len(lines)-20; i-- {
				f := strings.Fields(lines[i])
				if len(f) >= 4 && (f[2] == "install" || f[2] == "configure") {
					name := strings.SplitN(f[3], ":", 2)[0]
					if f[2] == "install" {
						cs.detail = "Installing " + name
					} else {
						cs.detail = "Setting up " + name
					}
					break
				}
			}
			if strings.Contains(cs.detail, "zfs-dkms") {
				// one long step without news: let the bar go on slowly and tell how long it runs
				if cs.slow.IsZero() {
					cs.slow = time.Now()
				}
				t := time.Since(cs.slow)
				k += (1 - k) * 0.9 * (1 - math.Exp(-t.Seconds()/900))
				cs.detail = "Building ZFS for this computer"
				if m := int(t.Minutes()); m > 0 {
					cs.detail += fmt.Sprintf(", %d min so far", m)
				}
				cs.detail += ". This is the longest part."
			}
		} else {
			cs.detail = ""
		}
		target := base + share[st]*math.Min(0.97, k)
		if target > cs.p {
			cs.p = target
		}
	}
	return old != a.screen+fmt.Sprint(cs.step, cs.ips, cs.port, cs.up)
}

func localIPs() []string {
	var out []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		n := i.Name
		if strings.HasPrefix(n, "docker") || strings.HasPrefix(n, "br-") || strings.HasPrefix(n, "veth") || strings.HasPrefix(n, "virbr") || strings.HasPrefix(n, "tailscale") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, ad := range addrs {
			if ipn, ok := ad.(*net.IPNet); ok && ipn.IP.To4() != nil {
				out = append(out, ipn.IP.String())
			}
		}
	}
	return out
}

// ---- input ----

var keyChars = map[int][2]string{
	2: {"1", "!"}, 3: {"2", "@"}, 4: {"3", "#"}, 5: {"4", "$"}, 6: {"5", "%"}, 7: {"6", "^"}, 8: {"7", "&"}, 9: {"8", "*"}, 10: {"9", "("}, 11: {"0", ")"},
	12: {"-", "_"}, 13: {"=", "+"}, 26: {"[", "{"}, 27: {"]", "}"}, 39: {";", ":"}, 40: {"'", "\""}, 41: {"`", "~"}, 43: {"\\", "|"},
	51: {",", "<"}, 52: {".", ">"}, 53: {"/", "?"}, 57: {" ", " "},
}

func init() {
	rows := []struct {
		start int
		keys  string
	}{{16, "qwertyuiop"}, {30, "asdfghjkl"}, {44, "zxcvbnm"}}
	for _, r := range rows {
		for i, ch := range r.keys {
			keyChars[r.start+i] = [2]string{string(ch), strings.ToUpper(string(ch))}
		}
	}
}

func (a *App) consoleEvent(e Ev) {
	cs := a.cs
	if e.Move {
		a.event(e) // moves the pointer and sets hover
		return
	}
	if e.Click {
		a.showMouse = true
		a.consoleAction(a.hitAt(a.mx, a.my))
		return
	}
	if e.Key == 0 {
		return
	}
	a.showMouse = false
	if cs.sel >= len(a.consoleButtons()) {
		cs.sel = 0
	}
	if e.Key == keyF3 && cs.modal == "" {
		a.consoleAction("shell")
		return
	}
	switch cs.modal {
	case "":
		ids := a.consoleButtons()
		switch e.Key {
		case keyTab, keyRight, keyDown:
			cs.sel = (cs.sel + 1) % len(ids)
		case keyLeft, keyUp:
			cs.sel = (cs.sel + len(ids) - 1) % len(ids)
		case keyEnter, keyKPEnt, keySpace:
			if cs.sel < len(ids) {
				a.consoleAction(ids[cs.sel])
			}
		}
	case "ssh":
		switch e.Key {
		case keyEsc:
			cs.modal = ""
		case keyTab, keyUp, keyDown:
			cs.field = 1 - cs.field
		case 14: // backspace
			if p := cs.pw[cs.field]; p != "" {
				cs.pw[cs.field] = p[:len(p)-1]
			}
		case keyEnter, keyKPEnt:
			if cs.field == 0 {
				cs.field = 1
			} else {
				a.consoleAction("ssh-save")
			}
		default:
			if ch, ok := keyChars[e.Key]; ok && len(cs.pw[cs.field]) < 64 {
				if e.Shift {
					cs.pw[cs.field] += ch[1]
				} else {
					cs.pw[cs.field] += ch[0]
				}
				cs.err = ""
			}
		}
	default:
		switch e.Key {
		case keyEsc:
			cs.modal = ""
		case keyLeft, keyRight, keyTab, keyUp, keyDown:
			cs.mfocus = 1 - cs.mfocus
		case keyEnter, keyKPEnt, keySpace:
			if cs.mfocus == 0 && cs.modal != "msg" {
				cs.modal = ""
			} else {
				a.consoleAction("ok")
			}
		}
	}
}

func (a *App) consoleAction(id string) {
	cs := a.cs
	switch id {
	case "reset", "restart", "poweroff":
		cs.modal, cs.mfocus = id, 0 // the safe button first
	case "ssh":
		cs.modal, cs.pw, cs.field, cs.err, cs.showPw = "ssh", [2]string{}, 0, "", false
	case "show":
		cs.showPw = !cs.showPw
	case "f0":
		cs.field = 0
	case "f1":
		cs.field = 1
	case "cancel", "close":
		cs.modal = ""
	case "retry":
		os.Remove(failedFile)
		exec.Command("systemctl", "restart", "--no-block", "orbit-firstboot.service").Run()
		a.screen = "setup"
	case "shell":
		a.shell()
	case "ssh-save":
		switch {
		case len(cs.pw[0]) < minPassword:
			cs.err = fmt.Sprintf("Use at least %d characters.", minPassword)
		case cs.pw[0] != cs.pw[1]:
			cs.err = "The two passwords are not the same."
		default:
			cmd := exec.Command("nasos", "set-password")
			cmd.Stdin = strings.NewReader(cs.pw[0] + "\n")
			out, err := cmd.CombinedOutput()
			msg := strings.TrimSpace(string(out))
			if err != nil {
				cs.err = "Could not save: " + msg
				return
			}
			cs.pw = [2]string{}
			cs.modal, cs.msg = "msg", msg
		}
	case "ok":
		switch cs.modal {
		case "reset":
			out, err := exec.Command("nasos", "reset-admin").CombinedOutput()
			if err != nil {
				cs.modal, cs.msg = "msg", "Could not reset: "+strings.TrimSpace(string(out))
			} else {
				cs.modal, cs.msg = "msg", "Done. Open the address in your browser and make a new admin account."
			}
		case "restart":
			cs.modal, cs.msg = "msg", "Restarting..."
			exec.Command("systemctl", "reboot").Start()
		case "poweroff":
			cs.modal, cs.msg = "msg", "Shutting down..."
			exec.Command("systemctl", "poweroff").Start()
		case "msg":
			cs.modal = ""
		}
	}
}

// consoleButtons are the buttons of the current screen, in order.
func (a *App) consoleButtons() []string {
	switch a.screen {
	case "ready":
		return []string{"ssh", "reset", "restart", "poweroff"}
	case "failed":
		return []string{"retry", "shell"}
	}
	return []string{""}
}

// shell opens a command line on this screen; typing exit comes back to Orbit.
func (a *App) shell() {
	a.in.mute.Store(true)
	a.fb.Graphics(false)
	a.in.Grab(false)
	tty, err := os.OpenFile("/dev/tty1", os.O_RDWR, 0)
	if err == nil {
		tty.WriteString("\033[2J\033[H\nOrbit command line. Type exit to go back to the Orbit screen.\n\n")
		cmd := exec.Command("/bin/bash", "-l")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
		cmd.Env = append(os.Environ(), "TERM=linux", "HOME=/root")
		cmd.Run()
		tty.Close()
	}
	a.in.Grab(true)
	a.fb.Graphics(true)
	time.Sleep(200 * time.Millisecond)
	a.in.mute.Store(false)
}

// ---- drawing ----

func (a *App) consoleRender() {
	c := a.c
	c.clear()
	a.hits = a.hits[:0]
	switch a.screen {
	case "setup":
		a.drawSetup()
	case "failed":
		a.drawFailed()
	default:
		a.drawReady()
	}
	if a.cs.modal != "" {
		a.hits = a.hits[:0]
		a.drawConsoleModal()
	}
	if a.showMouse {
		a.drawCursor()
	}
}

func (a *App) footer() {
	c, s := a.c, a.c.S
	cs := a.cs
	parts := []string{}
	if cs.version != "" {
		parts = append(parts, "Orbit "+cs.version)
	}
	if cs.host != "" {
		parts = append(parts, cs.host)
	}
	c.Text(strings.Join(parts, "   ·   "), float64(c.W)-36*s, 54*s, 14*s, false, cDim, alignRight)
}

func (a *App) drawSetup() {
	c, s := a.c, a.c.S
	cs := a.cs
	a.header()
	a.footer()
	colW := math.Min(float64(c.W)-120*s, 640*s)
	x0 := (float64(c.W) - colW) / 2
	total := 46*s + 60*s + 150*s + float64(len(setupSteps))*44*s + 60*s
	y := math.Max(110*s, (float64(c.H)-total)/2)
	c.Text("Setting up Orbit", x0, y+34*s, 34*s, true, cText, alignLeft)
	y = c.Para("This takes 10 to 30 minutes and needs internet. You can leave the computer alone.", x0, y+50*s, 16*s, false, cMuted, colW, alignLeft) + 24*s
	ch := 118*s + float64(len(setupSteps))*44*s + 20*s
	c.Box(x0, y, colW, ch, 20*s, 1*s, cPanel, cLine)
	px, pw := x0+28*s, colW-56*s
	c.Text(fmt.Sprintf("%d%%", int(cs.p*100+0.5)), px, y+56*s, 40*s, true, cText, alignLeft)
	c.Text(setupSteps[cs.step], px+pw, y+52*s, 15*s, false, cMuted, alignRight)
	by := y + 74*s
	c.RR(px, by, pw, 10*s, 5*s, rgb(0x22222e))
	fw := math.Max(10*s, pw*cs.p)
	c.RR(px, by, fw, 10*s, 5*s, cAcc)
	t := math.Mod(time.Since(a.t0).Seconds()/1.8, 1)
	sx, sw := px+fw*t, math.Min(80*s, fw)
	if sx+sw > px+fw {
		sw = px + fw - sx
	}
	if sw > 4*s {
		c.RR(sx, by, sw, 10*s, 5*s, rgba(0xc4b5fd, 0.35))
	}
	if cs.detail != "" {
		c.Text(cs.detail, px, by+32*s, 13*s, false, cDim, alignLeft)
	}
	sy := by + 66*s
	for i := 0; i < len(setupSteps); i++ {
		cy := sy + float64(i)*44*s
		ix := px + 11*s
		col := cDim
		switch {
		case i < cs.step:
			c.Circle(ix, cy, 11*s, rgb(0x123d30))
			c.Check(ix, cy, 12*s, 2.2*s, cGood)
			col = cMuted
		case i == cs.step:
			c.Circle(ix, cy, 11*s, rgb(0x241c3d))
			a.spinner(ix, cy, 6.5*s, 2.2*s, cAcc2)
			col = cText
		default:
			c.Ring(ix, cy, 11*s, 2*s, cLine2, cPanel)
		}
		c.Text(setupSteps[i], ix+24*s, cy+5.5*s, 16*s, i == cs.step, col, alignLeft)
	}
	if cs.step == 0 && time.Since(cs.since) > 90*time.Second {
		c.Text("Waiting for the internet. Is the network cable connected?", float64(c.W)/2, float64(c.H)-34*s, 15*s, true, rgb(0xfbbf24), alignCenter)
	}
}

func (a *App) drawFailed() {
	c, s := a.c, a.c.S
	cs := a.cs
	a.header()
	a.footer()
	cx := float64(c.W) / 2
	colW := math.Min(float64(c.W)-120*s, 560*s)
	y := float64(c.H)/2 - 170*s
	c.Circle(cx, y+44*s, 44*s, rgb(0x3a1a20))
	c.Line(cx, y+26*s, cx, y+50*s, 6*s, cBad)
	c.Circle(cx, y+64*s, 4*s, cBad)
	y += 120 * s
	c.Text("Orbit could not be set up", cx, y+30*s, 32*s, true, cText, alignCenter)
	y = c.Para("Orbit needs internet to set itself up. Check the network cable and try again.", cx, y+48*s, 16*s, false, cMuted, colW, alignCenter) + 24*s
	bw1 := c.Measure("Try again", 16*s, true) + 56*s
	bw2 := c.Measure("Command line", 16*s, true) + 48*s
	x := cx - (bw1+12*s+bw2)/2
	a.button(x, y, bw1, 50*s, "Try again", "retry", cAcc, !a.showMouse && cs.sel == 0)
	a.button(x+bw1+12*s, y, bw2, 50*s, "Command line", "shell", rgb(0x262633), !a.showMouse && cs.sel == 1)
}

func (a *App) drawReady() {
	c, s := a.c, a.c.S
	cs := a.cs
	a.header()
	a.footer()
	cx := float64(c.W) / 2
	colW := math.Min(float64(c.W)-120*s, 720*s)
	x0 := cx - colW/2
	nip := len(cs.ips)
	if nip == 0 {
		nip = 1
	}
	total := 36*s + 56*s + 34*s + float64(nip)*86*s + 40*s + 112*s
	y := math.Max(100*s, (float64(c.H)-total)/2)
	// status pill
	pt, pcol, pbg := "Orbit is ready", cGood, rgb(0x10261f)
	if !cs.up {
		pt, pcol, pbg = "Orbit is starting", rgb(0xfbbf24), rgb(0x2a2312)
	}
	pw := c.Measure(pt, 14*s, true) + 46*s
	c.RR(cx-pw/2, y, pw, 32*s, 16*s, pbg)
	c.Circle(cx-pw/2+18*s, y+16*s, 4.5*s, pcol)
	c.Text(pt, cx-pw/2+30*s, y+21*s, 14*s, true, pcol, alignLeft)
	y += 56 * s
	c.Text("Open Orbit in your browser", cx, y+30*s, 34*s, true, cText, alignCenter)
	y += 54 * s
	c.Text("On any computer, tablet or phone in the same network, go to:", cx, y+16*s, 16*s, false, cMuted, alignCenter)
	y += 34 * s
	if len(cs.ips) == 0 {
		c.Box(x0, y, colW, 74*s, 18*s, 1*s, cPanel, cLine)
		c.Text("No network yet. Is the cable connected?", cx, y+44*s, 18*s, true, rgb(0xfbbf24), alignCenter)
		y += 86 * s
	}
	for _, ip := range cs.ips {
		c.Box(x0, y, colW, 74*s, 18*s, 1*s, rgb(0x181428), rgb(0x3b2d66))
		c.Text("http://"+ip+cs.port, cx, y+49*s, 34*s, true, cAcc2, alignCenter)
		y += 86 * s
	}
	y += 30 * s
	// buttons
	labels := [][2]string{{"Change password", "ssh"}, {"Reset admin", "reset"}, {"Restart", "restart"}, {"Shut down", "poweroff"}}
	gap := 12 * s
	widths := make([]float64, len(labels))
	rowW := gap * float64(len(labels)-1)
	for i, l := range labels {
		widths[i] = c.Measure(l[0], 16*s, true) + 44*s
		rowW += widths[i]
	}
	bx := cx - rowW/2
	for i, l := range labels {
		a.button(bx, y, widths[i], 50*s, l[0], l[1], rgb(0x1f1f2b), !a.showMouse && cs.sel == i)
		bx += widths[i] + gap
	}
	c.Text("Choose with the arrow keys and Enter. Command line: F3", cx, y+86*s, 13*s, false, cDim, alignCenter)
}

func (a *App) drawConsoleModal() {
	c, s := a.c, a.c.S
	cs := a.cs
	c.Dim(0.62)
	w := math.Min(540*s, float64(c.W)-40*s)
	pad := 32 * s
	var title, text, okLabel string
	okCol := cAcc
	switch cs.modal {
	case "reset":
		title, okLabel = "Reset the admin account?", "Reset"
		text = "The admin account is removed. Your files, shares and apps stay. The next visit to the web page asks you to make a new admin account."
	case "restart":
		title, okLabel, text = "Restart the NAS?", "Restart", "Shares and apps are gone for a minute or two."
	case "poweroff":
		title, okLabel, text, okCol = "Shut down the NAS?", "Shut down", "Shares and apps stop until you turn the NAS on again.", cRed
	case "ssh":
		title, okLabel = "Change password", "Save"
		text = "One password for the web page, the network drives and Linux (ssh " + sshUser + "@" + firstOr(cs.ips, "this-nas") + ")."
	case "msg":
		title, okLabel, text = "Orbit", "OK", cs.msg
	}
	lines := c.Wrap(text, 16*s, false, w-2*pad)
	h := pad + 34*s + float64(len(lines))*24*s + 30*s + 50*s + pad
	if cs.modal == "ssh" {
		h += 2*78*s + 10*s
		if cs.err != "" {
			h += 28 * s
		}
	}
	x, y := (float64(c.W)-w)/2, (float64(c.H)-h)/2
	c.RR(x-1*s, y-1*s, w+2*s, h+2*s, 21*s, cLine2)
	c.RR(x, y, w, h, 20*s, cPanel)
	ty := y + pad
	c.Text(title, x+pad, ty+24*s, 24*s, true, cText, alignLeft)
	ty = c.Para(text, x+pad, ty+36*s, 16*s, false, cMuted, w-2*pad, alignLeft) + 8*s
	if cs.modal == "ssh" {
		for i, lab := range []string{"New password", "Again"} {
			c.Text(lab, x+pad, ty+18*s, 14*s, true, cMuted, alignLeft)
			fy := ty + 28*s
			border := cLine2
			if cs.field == i {
				border = cAcc
			}
			c.Box(x+pad, fy, w-2*pad, 44*s, 11*s, 1.5*s, rgb(0x101016), border)
			a.hits = append(a.hits, hit{x + pad, fy, w - 2*pad, 44 * s, fmt.Sprintf("f%d", i)})
			v := cs.pw[i]
			if !cs.showPw {
				v = strings.Repeat("•", len(v))
			}
			tw := c.Text(v, x+pad+14*s, fy+28*s, 16*s, false, cText, alignLeft)
			if cs.field == i {
				c.RR(x+pad+15*s+tw, fy+12*s, 2*s, 20*s, 1*s, cAcc2)
			}
			ty = fy + 50*s
		}
		st := "Show"
		if cs.showPw {
			st = "Hide"
		}
		sw := c.Measure(st, 13*s, true) + 20*s
		c.Text(st, x+w-pad-sw+10*s, ty+12*s, 13*s, true, cAcc2, alignLeft)
		a.hits = append(a.hits, hit{x + w - pad - sw, ty - 4*s, sw, 24 * s, "show"})
		if cs.err != "" {
			c.Text(cs.err, x+pad, ty+12*s, 14*s, true, cBad, alignLeft)
			ty += 28 * s
		}
		ty += 22 * s
	}
	ty += 22 * s
	ow := c.Measure(okLabel, 16*s, true) + 48*s
	ox := x + w - pad - ow
	if cs.modal == "msg" {
		if !strings.HasSuffix(cs.msg, "...") {
			a.button(ox, ty, ow, 50*s, okLabel, "ok", cAcc, true)
		}
		return
	}
	saveID := "ok"
	if cs.modal == "ssh" {
		saveID = "ssh-save"
	}
	a.button(ox, ty, ow, 50*s, okLabel, saveID, okCol, cs.modal != "ssh" && !a.showMouse && cs.mfocus == 1)
	cw := c.Measure("Cancel", 16*s, true) + 48*s
	a.button(ox-cw-12*s, ty, cw, 50*s, "Cancel", "cancel", rgb(0x262633), cs.modal != "ssh" && !a.showMouse && cs.mfocus == 0)
}

func firstOr(l []string, d string) string {
	if len(l) > 0 {
		return l[0]
	}
	return d
}
