package main

import "testing"

func TestLostAccess(t *testing.T) {
	old := accessLevels(State{Shares: []Share{{Name: "A b", SMB: true, ReadUsers: []string{"jan"}, WriteUsers: []string{"piet", "kees"}}, {Name: "B", SMB: true, WriteUsers: []string{"anna"}}}})
	now := accessLevels(State{Shares: []Share{{Name: "A b", SMB: true, ReadUsers: []string{"jan", "piet"}, WriteUsers: []string{"kees"}}}})
	l := lostAccess(old, now)
	if len(l) != 2 || !l["piet"] || !l["anna"] {
		t.Fatal(l)
	}
	st := `{"sessions": {"1": {"username": "piet", "server_id": {"pid": "4242"}}, "2": {"username": "jan", "server_id": {"pid": "77"}}}}`
	if p := smbPids(st, l); len(p) != 1 || p[0] != 4242 {
		t.Fatal(p)
	}
	if smbPids("junk", l) != nil {
		t.Fatal("junk")
	}
}
