package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestShareACL(t *testing.T) {
	shares := []Share{
		{Name: "a", Path: "/mnt/p/a", SMB: true},
		{Name: "b", Path: "/mnt/p/a/b", SMB: true, NFS: true},
		{Name: "g", Path: "/mnt/p/g", SMB: true, Guest: true},
		{Name: "n", Path: "/mnt/p/n", NFS: true, NFSReadOnly: true},
	}
	for p, want := range map[string][]string{
		"/mnt/p/a":     {"g:nasusers:rwX"},
		"/mnt/p/ab":    nil,
		"/mnt/p/a/b/c": {"g:nasusers:rwX", "u:nobody:rwX"},
		"/mnt/p/g/x":   {"g:nasusers:rwX", "u:nobody:r-X"},
		"/mnt/p/n":     {"u:nobody:r-X"},
		"/mnt/p":       nil,
	} {
		if got := shareACL(shares, p); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v want %v", p, got, want)
		}
	}
}

// a share without people must not be open for everyone
func TestSMBConfAccess(t *testing.T) {
	s := State{Shares: []Share{{Name: "x", Path: "/mnt/p/x", SMB: true}}}
	if c := smbConf(s); !strings.Contains(c, "available = no") || strings.Contains(c, "valid users") {
		t.Error("empty share without admin must be closed")
	}
	s.Admins = []Admin{{User: "boss", SMB: smbCreated}, {User: "other", SMB: smbOff}}
	c := smbConf(s)
	if !strings.Contains(c, "valid users = boss\n") || !strings.Contains(c, "write list = boss\n") || strings.Contains(c, "other") {
		t.Error("only the admin may open an empty share:\n" + c)
	}
	s.Shares[0].ReadUsers = []string{"bob"}
	if c = smbConf(s); !strings.Contains(c, "valid users = bob boss\n") || !strings.Contains(c, "write list = boss\n") {
		t.Error("read user must not write:\n" + c)
	}
}
