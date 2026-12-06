package main

import (
	"errors"
	"io/fs"
	"strings"
	"syscall"
)

// what ZFS says -> what a person understands
var zfsTexts = [][2]string{
	{"no valid replicas", "the pool cannot do without this disk"},
	{"device is too small", "this disk is too small"},
	{"no such device", "this disk is not in the pool anymore"},
	{"no active scrub", "no data check is running"},
	{"currently scrubbing", "a data check is already running"},
	{"currently resilvering", "a disk is being filled with data, wait until that is ready"},
	{"dataset already exists", "this name is already taken"},
	{"size is less than current used", "this is less than what is already stored in it"},
	{"size is greater than available", "there is not enough free space for this"},
	{"out of space", "there is not enough free space for this"},
	{"No space left", "there is not enough free space for this"},
	{"dependent clones", "something else was made from this snapshot, delete that first"},
	{"is busy", "this is still in use, stop the apps and programs that use it first"},
	{"trim operations are not supported", "these disks do not support TRIM"},
	{"pool I/O is currently suspended", "this pool has stopped because too many disks are gone"},
}

func plainZFS(o string) string {
	for _, t := range zfsTexts {
		if strings.Contains(o, t[0]) {
			return t[1]
		}
	}
	return o
}

// file errors in plain words, with the name of the file where that helps
var fileTexts = map[syscall.Errno]string{
	syscall.ENOSPC:       "there is not enough free space for this",
	syscall.EDQUOT:       "there is not enough free space for this",
	syscall.EROFS:        "this disk is read-only",
	syscall.ENAMETOOLONG: "this name is too long",
	syscall.ENOENT:       "this file or folder does not exist anymore",
	syscall.EEXIST:       "this name already exists",
	syscall.EIO:          "the disk could not be read or written",
	syscall.EBUSY:        "this is still in use, stop the apps and programs that use it first",
	syscall.EPERM:        "this file or folder may not be changed",
	syscall.EACCES:       "this file or folder may not be changed",
	syscall.ENOTDIR:      "a file with this name is in the way",
	syscall.EISDIR:       "a folder with this name is in the way",
}

func plainErr(err error) string {
	var no syscall.Errno
	if errors.As(err, &no) {
		var pe *fs.PathError
		_ = errors.As(err, &pe)
		if t, ok := fileTexts[no]; ok && (pe == nil || strings.HasPrefix(pe.Path, "/mnt")) {
			return t
		}
	}
	return err.Error()
}
