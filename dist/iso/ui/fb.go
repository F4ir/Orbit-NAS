package main

// Linux framebuffer output and the text console switch (graphics mode hides the
// Debian installer that runs on the same screen).

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"syscall"
	"time"
	"unsafe"
)

const (
	fbioGetVScreenInfo = 0x4600
	fbioGetFScreenInfo = 0x4602
	kdSetMode          = 0x4B3A
	kdText             = 0
	kdGraphics         = 1
	kdGetMode          = 0x4B3B
	vtActivate         = 0x5606
	vtGetState         = 0x5603
)

type bitfield struct{ off, length uint32 }

type FB struct {
	f       *os.File
	mem     []byte
	w, h    int
	stride  int
	bpp     int
	r, g, b bitfield
	tty     *os.File
	vt      int  // the console Orbit draws on (0 = 1)
	shown   bool // Orbit is on the screen, not the text console
}

func ioctl(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg)); e != 0 {
		return e
	}
	return nil
}

func openFB(path string) (*FB, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	var v [160]byte
	if err := ioctl(f.Fd(), fbioGetVScreenInfo, unsafe.Pointer(&v[0])); err != nil {
		f.Close()
		return nil, fmt.Errorf("vscreeninfo: %w", err)
	}
	var fx [80]byte
	if err := ioctl(f.Fd(), fbioGetFScreenInfo, unsafe.Pointer(&fx[0])); err != nil {
		f.Close()
		return nil, fmt.Errorf("fscreeninfo: %w", err)
	}
	le := binary.LittleEndian
	fb := &FB{f: f}
	fb.w = int(le.Uint32(v[0:]))
	fb.h = int(le.Uint32(v[4:]))
	fb.bpp = int(le.Uint32(v[24:]))
	fb.r = bitfield{le.Uint32(v[32:]), le.Uint32(v[36:])}
	fb.g = bitfield{le.Uint32(v[44:]), le.Uint32(v[48:])}
	fb.b = bitfield{le.Uint32(v[56:]), le.Uint32(v[60:])}
	smem := int(le.Uint32(fx[24:]))
	fb.stride = int(le.Uint32(fx[48:]))
	if fb.w == 0 || fb.h == 0 || fb.stride == 0 || (fb.bpp != 16 && fb.bpp != 24 && fb.bpp != 32) {
		f.Close()
		return nil, fmt.Errorf("unsupported framebuffer %dx%d %dbpp", fb.w, fb.h, fb.bpp)
	}
	if smem < fb.stride*fb.h {
		smem = fb.stride * fb.h
	}
	mem, err := syscall.Mmap(int(f.Fd()), 0, smem, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("mmap: %w", err)
	}
	fb.mem = mem
	return fb, nil
}

// activeVT returns the number of the console on the screen.
func (fb *FB) activeVT() int {
	var st [3]uint16
	if err := ioctl(fb.tty.Fd(), vtGetState, unsafe.Pointer(&st[0])); err != nil {
		return 0
	}
	return int(st[0])
}

// switchVT shows console n and waits (shortly) until it is on the screen.
func (fb *FB) switchVT(n int) {
	for i := 0; i < 40; i++ {
		if fb.activeVT() == n {
			return
		}
		if i%10 == 0 {
			syscall.Syscall(syscall.SYS_IOCTL, fb.tty.Fd(), vtActivate, uintptr(n))
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// Keep puts Orbit back on the screen when something else switched the console.
func (fb *FB) Keep() {
	if fb.tty == nil || !fb.shown {
		return
	}
	if v := fb.activeVT(); v != fb.vt {
		fmt.Println(time.Now().Format("15:04:05.000"), "console", v, "is on the screen, back to", fb.vt)
		fb.switchVT(fb.vt)
	}
	var mode int32
	ioctl(fb.tty.Fd(), kdGetMode, unsafe.Pointer(&mode))
	if mode != kdGraphics {
		fmt.Println(time.Now().Format("15:04:05.000"), "text mode was turned on again")
		syscall.Syscall(syscall.SYS_IOCTL, fb.tty.Fd(), kdSetMode, kdGraphics)
	}
}

// Graphics turns the text console off (true) or back on (false).
func (fb *FB) Graphics(on bool) {
	if fb.vt == 0 {
		fb.vt = 1
	}
	if fb.tty == nil {
		for _, p := range []string{fmt.Sprintf("/dev/tty%d", fb.vt), "/dev/tty0", "/dev/console"} {
			if t, err := os.OpenFile(p, os.O_RDWR, 0); err == nil {
				fb.tty = t
				break
			}
		}
	}
	if fb.tty == nil {
		return
	}
	fb.shown = on
	if on {
		fb.switchVT(fb.vt)
		fmt.Println("orbit draws on console", fb.vt, "now on screen:", fb.activeVT(), "tty", fb.tty.Name())
		syscall.Syscall(syscall.SYS_IOCTL, fb.tty.Fd(), kdSetMode, kdGraphics)
		return
	}
	syscall.Syscall(syscall.SYS_IOCTL, fb.tty.Fd(), kdSetMode, kdText)
	if fb.vt != 1 {
		fb.switchVT(1) // the Debian installer
		return
	}
	// switch to another console and back: the kernel then draws the text of the
	// Debian installer again (it is kept, just not shown, while Orbit draws)
	fb.switchVT(2)
	fb.switchVT(1)
}

func scale8(v uint8, bits uint32) uint32 {
	if bits >= 8 {
		return uint32(v) << (bits - 8)
	}
	return uint32(v) >> (8 - bits)
}

// Show copies the picture to the screen.
func (fb *FB) Show(img *image.RGBA) {
	bp := fb.bpp / 8
	w, h := fb.w, fb.h
	if img.Rect.Dx() < w {
		w = img.Rect.Dx()
	}
	if img.Rect.Dy() < h {
		h = img.Rect.Dy()
	}
	row := make([]byte, w*bp)
	for y := 0; y < h; y++ {
		src := img.Pix[y*img.Stride:]
		if bp == 4 && fb.r.off == 16 && fb.g.off == 8 && fb.b.off == 0 {
			for x := 0; x < w; x++ {
				s := src[x*4:]
				d := row[x*4:]
				d[0], d[1], d[2], d[3] = s[2], s[1], s[0], 0xff
			}
		} else {
			for x := 0; x < w; x++ {
				s := src[x*4:]
				p := scale8(s[0], fb.r.length)<<fb.r.off | scale8(s[1], fb.g.length)<<fb.g.off | scale8(s[2], fb.b.length)<<fb.b.off
				d := row[x*bp:]
				for i := 0; i < bp; i++ {
					d[i] = byte(p >> (8 * i))
				}
			}
		}
		o := y * fb.stride
		if o+len(row) <= len(fb.mem) {
			copy(fb.mem[o:], row)
		}
	}
}
