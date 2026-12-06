package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// The folder a pool or disk is mounted on is an empty folder on the system disk. When the
// pool is not there (cable loose, disk broken), everything that writes to a share would
// fill the system disk, and the files would be hidden again once the pool is back. That
// folder therefore gets the "immutable" flag: nobody can put anything in it, only a mount
// on top of it works.

const (
	fsGetFlags  = 0x80086601
	fsSetFlags  = 0x40086602
	fsImmutable = 0x10
)

var errPoolGone = fmt.Errorf("the pool or disk of this folder is not connected")

func folderFlags(p string, change func(int32) int32) (int32, error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var v int32
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), fsGetFlags, uintptr(unsafe.Pointer(&v))); e != 0 {
		return 0, e
	}
	if change != nil {
		n := change(v)
		if n != v {
			if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), fsSetFlags, uintptr(unsafe.Pointer(&n))); e != 0 {
				return v, e
			}
		}
		v = n
	}
	return v, nil
}

func sameDev(a, b string) bool {
	var x, y syscall.Stat_t
	return syscall.Stat(a, &x) == nil && syscall.Stat(b, &y) == nil && x.Dev == y.Dev
}

// mountGone tells that p is below the folder of a pool or disk that is not mounted now.
func mountGone(p string) bool {
	if !features().Disks || !strings.HasPrefix(p, "/mnt/") {
		return false
	}
	top := "/mnt/" + strings.SplitN(p[len("/mnt/"):], "/", 2)[0]
	if !sameDev(top, "/") {
		return false
	}
	v, err := folderFlags(top, nil)
	return err == nil && v&fsImmutable != 0
}

// noWrite tells why nothing may be made in this folder: it would end up on the system disk.
func noWrite(dir string) error {
	if mountGone(dir) {
		return errPoolGone
	}
	if dir == "/mnt" && features().Disks {
		return fmt.Errorf("open a pool or disk first")
	}
	return nil
}

// protectMounts sets the flag on the folders below the pools and the disks that Orbit mounts.
func protectMounts() {
	if !features().Disks {
		return
	}
	var dirs []string
	for _, p := range listPools() {
		if m, err := run(10*time.Second, "zfs", "get", "-H", "-o", "value", "mountpoint", p.Name); err == nil {
			dirs = append(dirs, m)
		}
	}
	for _, m := range readState().Mounts {
		dirs = append(dirs, m.Path)
	}
	// a second look at the system disk, without what is mounted on top of it
	root, err := os.MkdirTemp("/run", "orbit-root-")
	if err != nil {
		return
	}
	defer os.Remove(root) // only the empty folder
	if _, err := run(10*time.Second, "mount", "--bind", "/", root); err != nil {
		return
	}
	defer run(10*time.Second, "umount", "-l", root)
	run(10*time.Second, "mount", "--make-private", root)
	for _, d := range dirs {
		if filepath.Dir(d) != "/mnt" {
			continue
		}
		low := root + d
		ents, err := os.ReadDir(low)
		if err != nil || len(ents) > 0 || !sameDev(low, root) {
			continue // not a folder on the system disk, or there is something in it
		}
		folderFlags(low, func(v int32) int32 { return v | fsImmutable })
	}
}

// removeMountFolder removes the folder that a pool or disk was mounted on, when it is empty.
func removeMountFolder(d string) {
	if filepath.Dir(d) != "/mnt" || !sameDev(d, "/") {
		return
	}
	folderFlags(d, func(v int32) int32 { return v &^ fsImmutable })
	os.Remove(d)
}
