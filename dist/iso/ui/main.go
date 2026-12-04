// orbit-ui: the Orbit installer screen. It draws straight on the framebuffer while
// the Debian installer does the work out of sight. The two talk through files in
// /tmp/orbit: "disks" (written by orbit-disk.sh), "choice" (the disk to erase),
// "done" (written at the end of the install) and "reboot" (restart now).
//
// Preview without a framebuffer: orbit-ui -png out.png -screen disk|confirm|install|done|prep
package main

import (
	"flag"
	"fmt"
	"image/color"
	"image/png"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Disk struct {
	Dev, Model, Kind string
	Bytes            int64
	Rec              bool
}

type hit struct {
	x, y, w, h float64
	id         string
}

type App struct {
	c         *Canvas
	dir       string
	screen    string
	disks     []Disk
	sel       int
	hover     string
	focus     int // confirm window: 0 = cancel, 1 = erase
	opened    time.Time
	mx, my    float64
	showMouse bool
	feed      *Feed
	doneAt    time.Time
	rebooting bool
	hits      []hit
	details   bool // the Debian installer screen is shown
	console   bool // running on the installed NAS (orbit-ui -console)
	cs        *consoleState
	logView   bool // the Orbit details screen is shown
	fb        *FB
	in        *Input
	t0        time.Time
}

func main() {
	pngOut := flag.String("png", "", "write one screen to this PNG and exit")
	scr := flag.String("screen", "disk", "screen for -png")
	w := flag.Int("w", 1280, "width for -png")
	h := flag.Int("h", 800, "height for -png")
	cons := flag.Bool("console", false, "the Orbit screen on the installed NAS")
	flag.Parse()
	if *cons {
		if *pngOut != "" {
			previewConsole(*pngOut, *scr, *w, *h)
			return
		}
		runConsole()
		return
	}
	if *pngOut != "" {
		preview(*pngOut, *scr, *w, *h)
		return
	}
	run()
}

func preview(out, scr string, w, h int) {
	a := &App{c: newCanvas(w, h), screen: scr, t0: time.Now().Add(-1500 * time.Millisecond), opened: time.Now().Add(-time.Hour)}
	a.disks = []Disk{
		{Dev: "/dev/nvme0n1", Model: "Samsung SSD 980 500GB", Kind: "NVMe", Bytes: 500107862016},
		{Dev: "/dev/sda", Model: "WDC WD80EFZZ", Kind: "HDD", Bytes: 8001563222016},
		{Dev: "/dev/sdb", Model: "WDC WD80EFZZ", Kind: "HDD", Bytes: 8001563222016},
		{Dev: "/dev/sdc", Model: "SanDisk Ultra", Kind: "USB", Bytes: 32017047552},
	}
	a.markRec()
	a.feed = &Feed{step: 2, shown: 0.42, detail: "Unpacking libc6", since: time.Now(), last: time.Now()}
	a.doneAt = time.Now().Add(-5 * time.Second)
	if scr == "confirm" {
		a.screen = "disk"
		a.openConfirm()
		a.opened = time.Now().Add(-time.Hour)
	}
	if scr == "log" {
		a.screen, a.logView = "install", true
		for i := 0; i < 40; i++ {
			a.feed.log = append(a.feed.log, fmt.Sprintf("in-target: Unpacking libpackage%d (1.2.%d-1) ...", i, i), "in-target: Setting up something-long-name-here (2.0) ... with a very long line that does not fit on the screen at all, so it is cut off at the end")
		}
	}
	if scr == "hover" {
		a.screen, a.hover, a.showMouse, a.mx, a.my = "disk", "disk1", true, float64(w)*0.55, float64(h)*0.52
	}
	a.render()
	f, err := os.Create(out)
	if err != nil {
		fmt.Println(err)
		return
	}
	png.Encode(f, a.c.img)
	f.Close()
}

func run() {
	dir := os.Getenv("ORBIT_DIR")
	if dir == "" {
		dir = "/tmp/orbit"
	}
	os.MkdirAll(dir, 0755)
	var fb *FB
	var err error
	for i := 0; i < 120; i++ {
		if fb, err = openFB("/dev/fb0"); err == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if fb == nil {
		fmt.Println("no framebuffer:", err)
		return
	}
	defer func() {
		if r := recover(); r != nil {
			os.Remove(dir + "/ui-ok")
			fb.Graphics(false)
			fmt.Println("orbit-ui stopped:", r)
		}
	}()
	// an own console: the Debian installer on console 1 cannot draw through Orbit
	fb.vt = 6
	fb.Graphics(true)
	os.WriteFile(dir+"/ui-ok", []byte(strconv.Itoa(os.Getpid())), 0644)
	a := &App{c: newCanvas(fb.w, fb.h), dir: dir, screen: "prep", feed: newFeed(), t0: time.Now()}
	a.mx, a.my = float64(fb.w)/2, float64(fb.h)/2
	in := newInput()
	a.fb, a.in = fb, in
	tick := time.NewTicker(40 * time.Millisecond)
	dirty := true
	last := time.Time{}
	for {
		select {
		case e := <-in.C:
			switch {
			case e.Key == keyF3 || (a.details && e.Key == keyF2):
				a.debianScreen(!a.details)
			case a.details:
			case e.Key == keyF2 || (a.logView && e.Key == keyEsc):
				a.logView = !a.logView
			default:
				a.event(e)
			}
			dirty = true
		case <-tick.C:
			if a.details {
				continue
			}
			fb.Keep() // two cheap checks, every frame
			if a.poll() {
				dirty = true
			}
			anim := a.logView || a.screen == "prep" || a.screen == "install" || a.screen == "done"
			if dirty || (anim && time.Since(last) > 60*time.Millisecond) {
				a.render()
				fb.Show(a.c.img)
				dirty, last = false, time.Now()
			}
		}
	}
}

// poll looks at the files from the installer. It returns true when the screen changes.
func (a *App) poll() bool {
	switch a.screen {
	case "prep":
		if b, err := os.ReadFile(a.dir + "/disks"); err == nil && len(b) > 0 {
			a.disks = parseDisks(string(b))
			a.markRec()
			a.screen = "disk"
			return true
		}
	case "install":
		if _, err := os.Stat(a.dir + "/done"); err == nil {
			a.screen, a.doneAt = "done", time.Now()
			return true
		}
	case "done":
		if !a.rebooting && time.Since(a.doneAt) > 30*time.Second {
			a.reboot()
			return true
		}
	}
	return false
}

func parseDisks(s string) []Disk {
	var out []Disk
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 4 {
			continue
		}
		n, _ := strconv.ParseInt(f[1], 10, 64)
		m := strings.TrimSpace(f[2])
		if m == "" {
			m = "Disk"
		}
		out = append(out, Disk{Dev: f[0], Bytes: n, Model: m, Kind: f[3]})
	}
	return out
}

// markRec marks the best disk for the system: the smallest fast internal disk.
func (a *App) markRec() {
	best := -1
	score := func(d Disk) (int, int64) {
		switch d.Kind {
		case "NVMe", "SSD":
			return 0, d.Bytes
		case "Virtual":
			return 1, d.Bytes
		case "HDD":
			return 2, d.Bytes
		}
		return 3, d.Bytes
	}
	for i, d := range a.disks {
		if d.Kind == "USB" || d.Bytes < 16e9 {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		s1, b1 := score(d)
		s2, b2 := score(a.disks[best])
		if s1 < s2 || (s1 == s2 && b1 < b2) {
			best = i
		}
	}
	if best >= 0 {
		a.disks[best].Rec = true
		a.sel = best
	}
	// recommended disk first, the rest by size
	sort.SliceStable(a.disks, func(i, j int) bool {
		if a.disks[i].Rec != a.disks[j].Rec {
			return a.disks[i].Rec
		}
		if (a.disks[i].Kind == "USB") != (a.disks[j].Kind == "USB") {
			return a.disks[j].Kind == "USB"
		}
		return a.disks[i].Bytes < a.disks[j].Bytes
	})
	a.sel = 0
}

func size(b int64) string {
	g := float64(b) / 1e9
	if g >= 1000 {
		t := g / 1000
		if t >= 10 {
			return fmt.Sprintf("%.0f TB", t)
		}
		return strings.Replace(fmt.Sprintf("%.1f TB", t), ".0 ", " ", 1)
	}
	return fmt.Sprintf("%.0f GB", g)
}

// ---- input ----

func (a *App) event(e Ev) {
	if e.Move {
		if e.AX >= 0 {
			a.mx, a.my = e.AX*float64(a.c.W), e.AY*float64(a.c.H)
		} else {
			a.mx = math.Max(0, math.Min(float64(a.c.W-1), a.mx+e.DX))
			a.my = math.Max(0, math.Min(float64(a.c.H-1), a.my+e.DY))
		}
		a.showMouse = true
		a.hover = a.hitAt(a.mx, a.my)
		return
	}
	if e.Click {
		a.showMouse = true
		id := a.hitAt(a.mx, a.my)
		if a.logView {
			switch id {
			case "back":
				a.logView = false
			case "debian":
				a.debianScreen(true)
			}
			return
		}
		a.click(id)
		return
	}
	if a.logView {
		return
	}
	if e.Key != 0 {
		a.showMouse = false
		a.key(e.Key)
	}
}

func (a *App) hitAt(x, y float64) string {
	for i := len(a.hits) - 1; i >= 0; i-- {
		h := a.hits[i]
		if x >= h.x && x < h.x+h.w && y >= h.y && y < h.y+h.h {
			return h.id
		}
	}
	return ""
}

func (a *App) key(k int) {
	switch a.screen {
	case "disk":
		switch k {
		case keyUp, keyLeft:
			if a.sel > 0 {
				a.sel--
			}
		case keyDown, keyRight, keyTab:
			if a.sel < len(a.disks)-1 {
				a.sel++
			} else if k == keyTab {
				a.sel = 0
			}
		case keyEnter, keyKPEnt, keySpace:
			a.openConfirm()
		}
	case "confirm":
		switch k {
		case keyLeft, keyRight, keyTab, keyUp, keyDown:
			a.focus = 1 - a.focus
		case keyEsc:
			a.screen = "disk"
		case keyEnter, keyKPEnt, keySpace:
			if time.Since(a.opened) < 700*time.Millisecond {
				return // a second Enter right after the first does not erase anything
			}
			if a.focus == 1 {
				a.install()
			} else {
				a.screen = "disk"
			}
		}
	case "done":
		if k == keyEnter || k == keyKPEnt || k == keySpace {
			a.reboot()
		}
	}
}

func (a *App) click(id string) {
	switch {
	case strings.HasPrefix(id, "disk") && a.screen == "disk":
		n, _ := strconv.Atoi(id[4:])
		if n == a.sel {
			a.openConfirm()
		}
		a.sel = n
	case id == "install" && a.screen == "disk":
		a.openConfirm()
	case id == "cancel" && a.screen == "confirm":
		a.screen = "disk"
	case id == "erase" && a.screen == "confirm":
		a.install()
	case id == "reboot" && a.screen == "done":
		a.reboot()
	}
}

func (a *App) openConfirm() {
	if len(a.disks) == 0 {
		return
	}
	a.screen, a.focus, a.opened = "confirm", 1, time.Now()
}

func (a *App) install() {
	d := a.disks[a.sel]
	os.WriteFile(a.dir+"/choice.tmp", []byte(d.Dev+"\n"), 0644)
	os.Rename(a.dir+"/choice.tmp", a.dir+"/choice")
	a.feed.mu.Lock()
	if a.feed.step < 1 {
		a.feed.step, a.feed.lines, a.feed.since = 1, 0, time.Now()
	}
	a.feed.mu.Unlock()
	a.screen = "install"
}

func (a *App) reboot() {
	if a.rebooting {
		return
	}
	a.rebooting = true
	os.WriteFile(a.dir+"/reboot", []byte("1"), 0644)
}

// ---- drawing ----

func (a *App) render() {
	c := a.c
	c.clear()
	a.hits = a.hits[:0]
	if a.logView {
		a.drawLog()
		if a.showMouse {
			a.drawCursor()
		}
		return
	}
	switch a.screen {
	case "prep":
		a.drawPrep()
	case "disk":
		a.drawDisk()
	case "confirm":
		a.drawDisk()
		a.drawConfirm()
	case "install":
		a.drawInstall()
	case "done":
		a.drawDone()
	}
	if a.showMouse && a.screen != "install" && a.screen != "prep" {
		a.drawCursor()
	}
}

func (a *App) gapColor(x, y float64) color.RGBA {
	xi, yi := int(x), int(y)
	if xi < 0 || yi < 0 || xi >= a.c.W || yi >= a.c.H {
		return cBg
	}
	o := yi*a.c.base.Stride + xi*4
	p := a.c.base.Pix
	return color.RGBA{p[o], p[o+1], p[o+2], 255}
}

func (a *App) header() {
	c, s := a.c, a.c.S
	x, y := 36*s, 30*s
	c.Logo(x, y, 38*s, a.gapColor(x+19*s, y+19*s))
	c.Text("Orbit", x+48*s, y+26*s, 21*s, true, cText, alignLeft)
	w := c.Measure("Orbit", 21*s, true)
	sub := "NAS installer"
	if a.console {
		sub = "NAS"
	}
	c.Text(sub, x+48*s+w+10*s, y+26*s, 15*s, false, cDim, alignLeft)
}

func (a *App) spinner(cx, cy, r, w float64, col color.Color) {
	t := time.Since(a.t0).Seconds()
	a0 := t * 5
	l := 1.6 + math.Sin(t*2.2)*0.9
	a.c.Arc(cx, cy, r, w, a0, a0+l, col)
}

func (a *App) drawPrep() {
	c, s := a.c, a.c.S
	cx, cy := float64(c.W)/2, float64(c.H)/2
	ls := 120 * s
	c.Logo(cx-ls/2, cy-ls-40*s, ls, a.gapColor(cx, cy-ls/2-40*s))
	c.Text("Orbit", cx, cy+28*s, 46*s, true, cText, alignCenter)
	c.Text("NAS installer", cx, cy+60*s, 17*s, false, cMuted, alignCenter)
	msg := "Getting ready"
	w := c.Measure(msg, 16*s, false)
	sx := cx - (w+30*s)/2
	a.spinner(sx+9*s, cy+122*s, 9*s, 2.6*s, cAcc2)
	c.Text(msg, sx+30*s, cy+128*s, 16*s, false, cMuted, alignLeft)
}

func kindLabel(k string) string {
	switch k {
	case "Virtual":
		return "Virtual disk"
	case "USB":
		return "USB disk"
	}
	return k
}

func (a *App) drawDisk() {
	c, s := a.c, a.c.S
	a.header()
	colW := math.Min(float64(c.W)-120*s, 760*s)
	x0 := (float64(c.W) - colW) / 2
	cardH, gapH := 84*s, 12*s
	sub := "Orbit puts its system on this disk. A small SSD is perfect. Your other disks stay as they are, you turn them into storage later in Orbit."
	subLines := c.Wrap(sub, 16*s, false, colW)
	n := len(a.disks)
	maxVis := int((float64(c.H) - 330*s - float64(len(subLines))*24*s) / (cardH + gapH))
	if maxVis < 2 {
		maxVis = 2
	}
	vis := n
	if vis > maxVis {
		vis = maxVis
	}
	if vis == 0 {
		vis = 1
	}
	total := 46*s + float64(len(subLines))*24*s + 30*s + float64(vis)*(cardH+gapH) + 26*s + 52*s
	y := math.Max(110*s, (float64(c.H)-total)/2)

	c.Text("Choose a disk for Orbit", x0, y+34*s, 34*s, true, cText, alignLeft)
	y += 50 * s
	y = c.Para(sub, x0, y, 16*s, false, cMuted, colW, alignLeft) + 22*s

	if n == 0 {
		c.Box(x0, y, colW, cardH, 16*s, 1*s, cPanel, cLine)
		c.Text("No disk found. Connect a disk and start the installer again.", x0+24*s, y+cardH/2+6*s, 16*s, false, cMuted, alignLeft)
		return
	}
	first := 0
	if a.sel >= vis {
		first = a.sel - vis + 1
	}
	for i := first; i < first+vis && i < n; i++ {
		d := a.disks[i]
		id := "disk" + strconv.Itoa(i)
		sel := i == a.sel
		fill, border, bw := cPanel, cLine, 1*s
		if sel {
			fill, border, bw = rgb(0x1c1630), cAcc, 2*s
		} else if a.hover == id {
			fill, border = rgb(0x191922), cLine2
		}
		c.Box(x0, y, colW, cardH, 16*s, bw, fill, border)
		a.hits = append(a.hits, hit{x0, y, colW, cardH, id})
		// icon
		ix, iy, is := x0+20*s, y+(cardH-48*s)/2, 48*s
		ibg := rgb(0x221c38)
		if !sel {
			ibg = rgb(0x1e1e2a)
		}
		c.RR(ix, iy, is, is, 13*s, ibg)
		icol := cAcc2
		if !sel {
			icol = cMuted
		}
		c.Box(ix+12*s, iy+14*s, 24*s, 20*s, 4*s, 2*s, ibg, icol)
		c.Line(ix+17*s, iy+28*s, ix+22*s, iy+28*s, 2*s, icol)
		c.Circle(ix+30*s, iy+28*s, 1.6*s, icol)
		// text
		tx := ix + is + 18*s
		c.Text(d.Model, tx, y+cardH/2-4*s, 17*s, true, cText, alignLeft)
		info := []string{size(d.Bytes)}
		if kindLabel(d.Kind) != d.Model {
			info = append(info, kindLabel(d.Kind))
		}
		info = append(info, strings.TrimPrefix(d.Dev, "/dev/"))
		c.Text(strings.Join(info, "   ·   "), tx, y+cardH/2+20*s, 14*s, false, cMuted, alignLeft)
		// radio
		rx, ry := x0+colW-34*s, y+cardH/2
		if sel {
			c.Circle(rx, ry, 11*s, cAcc)
			c.Circle(rx, ry, 4.5*s, cWhite)
		} else {
			c.Ring(rx, ry, 11*s, 2*s, cLine2, fill)
		}
		if d.Rec {
			t := "Recommended"
			tw := c.Measure(t, 13*s, true)
			bx := rx - 24*s - tw - 24*s
			c.RR(bx, ry-14*s, tw+24*s, 28*s, 14*s, rgb(0x2a2045))
			c.Text(t, bx+12*s, ry+4.5*s, 13*s, true, cAcc2, alignLeft)
		}
		y += cardH + gapH
	}
	if n > vis {
		c.Text(fmt.Sprintf("%d of %d disks shown, use the arrow keys to see the others", vis, n), x0, y+8*s, 13*s, false, cDim, alignLeft)
		y += 16 * s
	}
	y += 14 * s
	// button
	bt := "Install Orbit"
	bw2 := c.Measure(bt, 16*s, true) + 60*s
	bx := x0 + colW - bw2
	col := cAcc
	if a.hover == "install" {
		col = rgb(0x9b74f8)
	}
	c.RR(bx, y, bw2, 52*s, 13*s, col)
	c.Text(bt, bx+bw2/2, y+32*s, 16*s, true, cWhite, alignCenter)
	a.hits = append(a.hits, hit{bx, y, bw2, 52 * s, "install"})
	c.Text("Choose with the arrow keys or the mouse, then press Enter", x0, y+32*s, 14*s, false, cDim, alignLeft)
}

func (a *App) button(x, y, w, h float64, label, id string, fill color.RGBA, focus bool) {
	c, s := a.c, a.c.S
	if focus {
		c.RR(x-4*s, y-4*s, w+8*s, h+8*s, 16*s, rgba(0xa78bfa, 0.55))
		c.RR(x-2*s, y-2*s, w+4*s, h+4*s, 14*s, rgb(0x15151e))
	}
	if a.hover == id {
		fill = color.RGBA{clamp8(float64(fill.R) * 1.12), clamp8(float64(fill.G) * 1.12), clamp8(float64(fill.B) * 1.12), 255}
	}
	c.RR(x, y, w, h, 12*s, fill)
	c.Text(label, x+w/2, y+h/2+5.5*s, 16*s, true, cWhite, alignCenter)
	a.hits = append(a.hits, hit{x, y, w, h, id})
}

func (a *App) drawConfirm() {
	c, s := a.c, a.c.S
	a.hits = a.hits[:0] // only the window can be clicked
	c.Dim(0.62)
	d := a.disks[a.sel]
	w := math.Min(540*s, float64(c.W)-40*s)
	pad := 32 * s
	text := fmt.Sprintf("Everything on %s (%s) is erased. This cannot be undone. Orbit is then installed on it.", d.Model, size(d.Bytes))
	lines := c.Wrap(text, 16*s, false, w-2*pad)
	h := pad + 56*s + 20*s + 34*s + float64(len(lines))*24*s + 30*s + 50*s + pad
	x, y := (float64(c.W)-w)/2, (float64(c.H)-h)/2
	c.RR(x-1*s, y-1*s, w+2*s, h+2*s, 21*s, cLine2)
	c.RR(x, y, w, h, 20*s, cPanel)
	// warning icon
	c.Circle(x+pad+28*s, y+pad+28*s, 28*s, rgb(0x3a1a20))
	c.Line(x+pad+28*s, y+pad+16*s, x+pad+28*s, y+pad+31*s, 4*s, cBad)
	c.Circle(x+pad+28*s, y+pad+40*s, 2.6*s, cBad)
	ty := y + pad + 56*s + 20*s
	c.Text("Erase this disk?", x+pad, ty+24*s, 25*s, true, cText, alignLeft)
	ty = c.Para(text, x+pad, ty+36*s, 16*s, false, cMuted, w-2*pad, alignLeft) + 26*s
	ew := c.Measure("Erase and install", 16*s, true) + 48*s
	cw := c.Measure("Cancel", 16*s, true) + 48*s
	ex := x + w - pad - ew
	a.button(ex, ty, ew, 50*s, "Erase and install", "erase", cRed, a.focus == 1)
	a.button(ex-cw-12*s, ty, cw, 50*s, "Cancel", "cancel", rgb(0x262633), a.focus == 0)
}

func (a *App) drawInstall() {
	c, s := a.c, a.c.S
	a.header()
	step, p, detail, failed, quiet := a.feed.State(false)
	colW := math.Min(float64(c.W)-120*s, 640*s)
	x0 := (float64(c.W) - colW) / 2
	total := 46*s + 60*s + 150*s + float64(len(stepNames)-1)*44*s + 60*s
	y := math.Max(110*s, (float64(c.H)-total)/2)
	c.Text("Installing Orbit", x0, y+34*s, 34*s, true, cText, alignLeft)
	y = c.Para("This takes about 10 to 20 minutes. You can leave the computer alone.", x0, y+50*s, 16*s, false, cMuted, colW, alignLeft) + 24*s

	// progress card
	ch := 118*s + float64(len(stepNames)-1)*44*s + 20*s
	c.Box(x0, y, colW, ch, 20*s, 1*s, cPanel, cLine)
	px := x0 + 28*s
	pw := colW - 56*s
	pct := fmt.Sprintf("%d%%", int(p*100+0.5))
	c.Text(pct, px, y+56*s, 40*s, true, cText, alignLeft)
	if step < len(stepNames) {
		c.Text(stepNames[step], px+pw, y+52*s, 15*s, false, cMuted, alignRight)
	}
	by := y + 74*s
	c.RR(px, by, pw, 10*s, 5*s, rgb(0x22222e))
	fw := math.Max(10*s, pw*p)
	c.RR(px, by, fw, 10*s, 5*s, cAcc)
	// a soft light moving along the bar
	t := math.Mod(time.Since(a.t0).Seconds()/1.8, 1)
	sx := px + fw*t
	sw := math.Min(80*s, fw)
	if sx+sw > px+fw {
		sw = px + fw - sx
	}
	if sw > 4*s {
		c.RR(sx, by, sw, 10*s, 5*s, rgba(0xc4b5fd, 0.35))
	}
	if detail != "" {
		c.Text(detail, px, by+32*s, 13*s, false, cDim, alignLeft)
	}
	// steps
	sy := by + 66*s
	for i := 1; i < len(stepNames); i++ {
		cy := sy + float64(i-1)*44*s
		ix := px + 11*s
		col := cDim
		switch {
		case i < step:
			c.Circle(ix, cy, 11*s, rgb(0x123d30))
			c.Check(ix, cy, 12*s, 2.2*s, cGood)
			col = cMuted
		case i == step:
			c.Circle(ix, cy, 11*s, rgb(0x241c3d))
			a.spinner(ix, cy, 6.5*s, 2.2*s, cAcc2)
			col = cText
		default:
			c.Ring(ix, cy, 11*s, 2*s, cLine2, cPanel)
		}
		c.Text(stepNames[i], ix+24*s, cy+5.5*s, 16*s, i == step, col, alignLeft)
	}
	fy := float64(c.H) - 34*s
	switch {
	case failed != "":
		c.Text("Something went wrong ("+failed+"). Press F2 to see what the installer says.", float64(c.W)/2, fy, 15*s, true, cBad, alignCenter)
	case quiet > 5*time.Minute:
		c.Text("This takes longer than usual. Press F2 to see if the installer needs something.", float64(c.W)/2, fy, 14*s, false, cMuted, alignCenter)
	default:
		c.Text("Press F2 to see what the installer is doing", float64(c.W)/2, fy, 13*s, false, cDim, alignCenter)
	}
}

func (a *App) drawDone() {
	c, s := a.c, a.c.S
	a.header()
	a.feed.State(true)
	cx := float64(c.W) / 2
	colW := math.Min(float64(c.W)-120*s, 560*s)
	text := "Take out the USB stick. The computer restarts and sets up Orbit by itself, this takes 10 to 30 minutes. Then this screen shows the address to open in your browser."
	lines := c.Wrap(text, 16*s, false, colW)
	total := 96*s + 30*s + 44*s + float64(len(lines))*24*s + 34*s + 52*s + 40*s
	y := (float64(c.H) - total) / 2
	c.Circle(cx, y+48*s, 48*s, rgb(0x123d30))
	c.Circle(cx, y+48*s, 36*s, rgb(0x17553f))
	c.Check(cx, y+48*s, 34*s, 5*s, cGood)
	y += 96*s + 30*s
	c.Text("Orbit is installed", cx, y+34*s, 36*s, true, cText, alignCenter)
	y = c.Para(text, cx, y+52*s, 16*s, false, cMuted, colW, alignCenter) + 26*s
	if a.rebooting {
		a.spinner(cx-60*s, y+26*s, 9*s, 2.6*s, cAcc2)
		c.Text("Restarting", cx-40*s, y+32*s, 16*s, false, cMuted, alignLeft)
		return
	}
	bt := "Restart now"
	bw := c.Measure(bt, 16*s, true) + 60*s
	a.button(cx-bw/2, y, bw, 52*s, bt, "reboot", cAcc, false)
	left := 30 - int(time.Since(a.doneAt).Seconds())
	if left < 0 {
		left = 0
	}
	c.Text(fmt.Sprintf("Restarting by itself in %d seconds", left), cx, y+52*s+30*s, 14*s, false, cDim, alignCenter)
}

func (a *App) drawCursor() {
	c, s := a.c, math.Max(1, a.c.S)
	x, y := a.mx, a.my
	pts := [][2]float64{{0, 0}, {0, 17}, {4.5, 13}, {7.5, 19.5}, {10, 18.5}, {7, 12}, {12.5, 12}}
	poly := func(grow float64, col color.Color) {
		c.shape(x-4*s, y-4*s, x+18*s, y+24*s, col, func(z *vectorRasterizer, ox, oy float64) {
			for i, p := range pts {
				px, py := x+p[0]*s-ox, y+p[1]*s-oy
				if grow > 0 { // rough outline: push points away from the shape centre
					dx, dy := p[0]-5, p[1]-10
					l := math.Hypot(dx, dy)
					px += dx / l * grow * s
					py += dy / l * grow * s
				}
				if i == 0 {
					z.MoveTo(float32(px), float32(py))
				} else {
					z.LineTo(float32(px), float32(py))
				}
			}
			z.ClosePath()
		})
	}
	poly(1.6, rgb(0x000000))
	poly(0, cWhite)
}

// debianScreen shows the screen of the Debian installer behind Orbit (true) or Orbit again.
func (a *App) debianScreen(on bool) {
	a.details, a.logView = on, false
	if a.fb != nil {
		a.fb.Graphics(!on)
		a.in.Grab(!on)
	}
}

// drawLog is the details screen: what the installer is doing right now.
func (a *App) drawLog() {
	c, s := a.c, a.c.S
	a.hits = a.hits[:0]
	a.header()
	colW := math.Min(float64(c.W)-120*s, 900*s)
	x0 := (float64(c.W) - colW) / 2
	y := 110 * s
	c.Text("Details", x0, y+34*s, 34*s, true, cText, alignLeft)
	c.Text("What the installer is doing right now.", x0, y+64*s, 16*s, false, cMuted, alignLeft)
	y += 90 * s
	ph := float64(c.H) - y - 110*s
	c.Box(x0, y, colW, ph, 18*s, 1*s, rgb(0x101016), cLine)
	lh := 21 * s
	n := int((ph - 36*s) / lh)
	lines := a.feed.Lines(n)
	maxW := colW - 48*s
	for i, l := range lines {
		if c.Measure(l, 13*s, false) > maxW {
			for len(l) > 4 && c.Measure(l+"...", 13*s, false) > maxW {
				l = l[:len(l)-1]
			}
			l += "..."
		}
		col := cMuted
		if i == len(lines)-1 {
			col = cText
		}
		c.Text(l, x0+24*s, y+28*s+float64(i)*lh, 13*s, false, col, alignLeft)
	}
	// buttons
	by := float64(c.H) - 82*s
	bt := "Back"
	bw := c.Measure(bt, 16*s, true) + 56*s
	a.button(x0+colW-bw, by, bw, 50*s, bt, "back", cAcc, false)
	dt := "Debian installer screen"
	dw := c.Measure(dt, 16*s, true) + 48*s
	a.button(x0+colW-bw-12*s-dw, by, dw, 50*s, dt, "debian", rgb(0x262633), false)
	c.Text("F2 or Esc: back.   F3: Debian installer screen.", x0, by+31*s, 13*s, false, cDim, alignLeft)
}
