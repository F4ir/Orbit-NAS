package main

// Reads what the hidden Debian installer is doing from its log and turns it into
// steps and a percentage.

import (
	"bufio"
	"io"
	"math"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// the steps shown on the install screen
var stepNames = []string{"Get ready", "Erase the disk", "Install the system", "Install the software", "Finish"}

// share of the progress bar per step (sums to 1) and lines a step writes to the log, about
var stepShare = []float64{0, 0.05, 0.47, 0.36, 0.12}
var stepLines = []float64{1, 40, 900, 900, 200}

type Feed struct {
	mu     sync.Mutex
	step   int // index in stepNames
	lines  int // log lines since the step started
	since  time.Time
	last   time.Time // last log line
	detail string
	failed string
	shown  float64 // smoothed percentage 0..1
	log    []string
}

var (
	reStamp  = regexp.MustCompile(`^[A-Z][a-z]{2} +[0-9]+ [0-9:]{8} `)
	reKern   = regexp.MustCompile(`^kernel: \[ *[0-9.]+\] `)
	reMenu   = regexp.MustCompile(`Menu item '([^']+)' selected`)
	reFailed = regexp.MustCompile(`Configuring '([^']+)' failed`)
	reDetail = regexp.MustCompile(`(Retrieving|Validating|Extracting|Unpacking|Configuring|Setting up|Installing) ([a-z0-9][a-z0-9.+-]+)`)
)

func newFeed() *Feed {
	f := &Feed{since: time.Now(), last: time.Now()}
	go f.tail("/var/log/syslog")
	return f
}

func (f *Feed) tail(path string) {
	var file *os.File
	var r *bufio.Reader
	var pos int64
	for {
		if file == nil {
			var err error
			if file, err = os.Open(path); err != nil {
				time.Sleep(time.Second)
				continue
			}
			r, pos = bufio.NewReader(file), 0
		}
		line, err := r.ReadString('\n')
		pos += int64(len(line))
		if line != "" {
			f.line(line)
		}
		if err == io.EOF {
			time.Sleep(300 * time.Millisecond)
			// the log is rotated when it gets big: then read the new file from the start
			if a, e1 := os.Stat(path); e1 == nil {
				b, e2 := file.Stat()
				if e2 != nil || !os.SameFile(a, b) || a.Size() < pos {
					file.Close()
					file = nil
				}
			}
			continue
		}
		if err != nil {
			file.Close()
			file = nil
			time.Sleep(time.Second)
		}
	}
}

func (f *Feed) line(l string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last = time.Now()
	f.lines++
	clean := strings.TrimRight(reStamp.ReplaceAllString(l, ""), "\r\n")
	clean = reKern.ReplaceAllString(clean, "")
	if clean != "" && !strings.Contains(clean, "leaked on pvs invocation") && !strings.HasPrefix(clean, "kernel:") {
		f.log = append(f.log, clean)
		if len(f.log) > 400 {
			f.log = f.log[len(f.log)-300:]
		}
	}
	if m := reMenu.FindStringSubmatch(l); m != nil {
		st := f.step
		switch {
		case strings.HasPrefix(m[1], "partman"):
			st = 1
		case m[1] == "base-installer" || m[1] == "bootstrap-base":
			st = 2
		case m[1] == "apt-setup-udeb" || m[1] == "pkgsel":
			st = 3
		case strings.HasPrefix(m[1], "grub-installer") || m[1] == "finish-install":
			st = 4
		}
		if st > f.step {
			f.step, f.lines, f.since, f.detail = st, 0, time.Now(), ""
		}
	}
	if m := reFailed.FindStringSubmatch(l); m != nil {
		f.failed = m[1]
	}
	if m := reDetail.FindStringSubmatch(l); m != nil && f.step >= 2 {
		verb := m[1]
		switch verb {
		case "Retrieving", "Validating":
			verb = "Downloading"
		case "Extracting":
			verb = "Unpacking"
		}
		f.detail = verb + " " + m[2]
	}
}

// Lines returns the last n lines of the installer log.
func (f *Feed) Lines(n int) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.log) < n {
		n = len(f.log)
	}
	return append([]string(nil), f.log[len(f.log)-n:]...)
}

// State returns the current step, the progress 0..1 and a detail line.
func (f *Feed) State(done bool) (int, float64, string, string, time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	target := 0.0
	for i := 0; i < f.step && i < len(stepShare); i++ {
		target += stepShare[i]
	}
	if f.step < len(stepShare) {
		k := 1 - math.Exp(-float64(f.lines)/stepLines[f.step])
		t := 1 - math.Exp(-time.Since(f.since).Seconds()/600)
		target += stepShare[f.step] * math.Min(0.96, math.Max(k, t*0.5))
	}
	if done {
		target = 1
	}
	if target > f.shown {
		f.shown += (target - f.shown) * 0.08
		if target-f.shown < 0.001 {
			f.shown = target
		}
	}
	return f.step, f.shown, f.detail, f.failed, time.Since(f.last)
}
