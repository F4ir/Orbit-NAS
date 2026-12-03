package main

// Keyboard and mouse straight from /dev/input (evdev). The devices are grabbed, so
// key presses do not reach the hidden Debian installer.

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	evKey = 1
	evRel = 2
	evAbs = 3

	keyEsc   = 1
	keyTab   = 15
	keyEnter = 28
	keySpace = 57
	keyF2    = 60
	keyF3    = 61
	keyKPEnt = 96
	keyUp    = 103
	keyLeft  = 105
	keyRight = 106
	keyDown  = 108
	btnLeft  = 272

	eviocgrab = 0x40044590
)

// Ev is one input event for the app.
type Ev struct {
	Key    int     // key code on a key press, 0 otherwise
	Shift  bool    // Shift was held with the key
	Click  bool    // left mouse button pressed
	Move   bool    // the mouse moved
	DX, DY float64 // relative move
	AX, AY float64 // absolute position 0..1 (touch screens, VM tablets), -1 when not used
}

type Input struct {
	C       chan Ev
	mu      sync.Mutex
	open    map[string]*os.File
	grabbed bool
	mute    atomic.Bool // drop everything (the command line is open)
}

func newInput() *Input {
	in := &Input{C: make(chan Ev, 64), open: map[string]*os.File{}, grabbed: true}
	go func() {
		for {
			in.scan()
			time.Sleep(2 * time.Second)
		}
	}()
	return in
}

// Grab gives the keyboard to Orbit (true) or to the Debian installer (false).
func (in *Input) Grab(on bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.grabbed = on
	v := uintptr(0)
	if on {
		v = 1
	}
	for _, f := range in.open {
		syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), eviocgrab, v)
	}
}

func (in *Input) scan() {
	paths, _ := filepath.Glob("/dev/input/event*")
	for _, p := range paths {
		in.mu.Lock()
		_, ok := in.open[p]
		in.mu.Unlock()
		if ok {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		in.mu.Lock()
		in.open[p] = f
		if in.grabbed {
			syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), eviocgrab, 1)
		}
		in.mu.Unlock()
		go in.read(p, f)
	}
}

type absInfo struct{ Value, Min, Max, Fuzz, Flat, Res int32 }

func absRange(f *os.File, axis int) (int32, int32) {
	var a absInfo
	req := uintptr(0x80184540 + axis)
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, uintptr(unsafe.Pointer(&a))); e != 0 || a.Max <= a.Min {
		return 0, 0
	}
	return a.Min, a.Max
}

func (in *Input) read(p string, f *os.File) {
	defer func() {
		in.mu.Lock()
		delete(in.open, p)
		in.mu.Unlock()
		f.Close()
	}()
	xmin, xmax := absRange(f, 0)
	ymin, ymax := absRange(f, 1)
	buf := make([]byte, 24*32)
	ax, ay := -1.0, -1.0
	mods := map[int]bool{} // Alt and Ctrl held down: Alt+F1..F6 switch consoles, not for Orbit
	for {
		n, err := f.Read(buf)
		if err != nil {
			return
		}
		var dx, dy float64
		moved := false
		if in.mute.Load() {
			mods = map[int]bool{}
			continue
		}
		for i := 0; i+24 <= n; i += 24 {
			typ := binary.LittleEndian.Uint16(buf[i+16:])
			code := int(binary.LittleEndian.Uint16(buf[i+18:]))
			val := int32(binary.LittleEndian.Uint32(buf[i+20:]))
			switch typ {
			case evKey:
				if code == 56 || code == 100 || code == 29 || code == 97 || code == 42 || code == 54 {
					mods[code] = val != 0
				}
				held := mods[56] || mods[100] || mods[29] || mods[97]
				if held && code >= 59 && code <= 68 {
					continue
				}
				if val == 1 || val == 2 { // press or auto repeat
					if code == btnLeft {
						if val == 1 {
							in.C <- Ev{Click: true, AX: -1, AY: -1}
						}
					} else if code < 256 {
						in.C <- Ev{Key: code, Shift: mods[42] || mods[54], AX: -1, AY: -1}
					}
				}
			case evRel:
				if code == 0 {
					dx += float64(val)
					moved = true
				} else if code == 1 {
					dy += float64(val)
					moved = true
				}
			case evAbs:
				if code == 0 && xmax > xmin {
					ax = float64(val-xmin) / float64(xmax-xmin)
					moved = true
				} else if code == 1 && ymax > ymin {
					ay = float64(val-ymin) / float64(ymax-ymin)
					moved = true
				}
			}
		}
		if moved {
			e := Ev{Move: true, DX: dx, DY: dy, AX: -1, AY: -1}
			if ax >= 0 && ay >= 0 && xmax > xmin {
				e.AX, e.AY = ax, ay
			}
			select {
			case in.C <- e:
			default:
			}
		}
	}
}
