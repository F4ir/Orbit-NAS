package main

import (
	"errors"
	"net"
	"os"
	"syscall"
	"testing"
)

func TestReservedPool(t *testing.T) {
	for _, n := range []string{"mirror", "mirrortank", "raidz-x", "sparepool", "log", "logs", "cache", "c0", "draid1"} {
		if !reservedPool(n) {
			t.Errorf("%s must be refused", n)
		}
	}
	for _, n := range []string{"tank", "data", "media", "catalog", "logbook"} {
		if reservedPool(n) {
			t.Errorf("%s is fine", n)
		}
	}
}

func TestExportPath(t *testing.T) {
	if g := exportPath(`/mnt/tank/N(x) #1`); g != `/mnt/tank/N\050x\051\040\0431` {
		t.Error(g)
	}
}

func TestInsideMnt(t *testing.T) {
	for p, want := range map[string]bool{"/mnt/not-there/x": true, "/etc": false, "/": false, "/mnt": false} {
		if insideMnt(p) != want {
			t.Error(p)
		}
	}
}

func TestHostAddr(t *testing.T) {
	for s, want := range map[string]bool{"192.168.1.10/24": true, "192.168.1.0/24": false, "192.168.1.255/24": false, "10.0.0.255/16": true, "10.0.0.1/31": true} {
		ip, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		if hostAddr(ip, n) != want {
			t.Error(s)
		}
	}
}

func TestMayBreak(t *testing.T) {
	p := Pool{Tree: []*VDev{{Name: "mirror-0", Children: make([]*VDev, 3)}, {Name: "logs"}}}
	if p.mayBreak() != 1 {
		t.Error(p.mayBreak())
	}
	if mayBreak("stripe", 2) != 0 || mayBreak("mirror", 2) != 1 || mayBreak("raidz2", 5) != 2 {
		t.Error("layouts")
	}
}

func TestPlainErr(t *testing.T) {
	if s := plainErr(&os.PathError{Op: "mkdir", Path: "/mnt/a", Err: syscall.ENOSPC}); s != "there is not enough free space for this" {
		t.Error(s)
	}
	if s := plainErr(errors.New("own text")); s != "own text" {
		t.Error(s)
	}
	if s := plainZFS("cannot offline sda: no valid replicas"); s != "the pool cannot do without this disk" {
		t.Error(s)
	}
}

func TestPortFree(t *testing.T) {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	if portFree(l.Addr().(*net.TCPAddr).Port) == nil || portFree(22) == nil {
		t.Error("a used port was accepted")
	}
}

func TestCleanUser(t *testing.T) {
	if cleanUser("  Admin ") != "admin" {
		t.Error("login with a capital")
	}
}
