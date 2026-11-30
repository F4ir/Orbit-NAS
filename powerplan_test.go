package main

import (
	"bytes"
	"testing"
	"time"
)

func TestPowerPlan(t *testing.T) {
	loc := time.Local
	from := time.Date(2026, 11, 30, 23, 30, 0, 0, loc)
	if w := nextAt(from, "07:00"); !w.Equal(time.Date(2026, 12, 1, 7, 0, 0, 0, loc)) {
		t.Errorf("wake next morning: %v", w)
	}
	if w := nextAt(time.Date(2026, 11, 30, 6, 0, 0, 0, loc), "07:00"); !w.Equal(time.Date(2026, 11, 30, 7, 0, 0, 0, loc)) {
		t.Errorf("wake same day: %v", w)
	}
	p, err := magicBytes("AA:bb:cc:00:11:22")
	if err != nil || len(p) != 102 || !bytes.Equal(p[:6], []byte{255, 255, 255, 255, 255, 255}) || !bytes.Equal(p[96:], []byte{0xaa, 0xbb, 0xcc, 0, 0x11, 0x22}) {
		t.Fatalf("magic packet wrong")
	}
	if _, err := magicBytes("nope"); err == nil {
		t.Error("bad mac accepted")
	}
	oldData := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = oldData }()
	loadState()
	if c, _ := call(t, apiPowerPlan, "POST", "/", map[string]any{"on": true, "off": "25:00", "days": []int{1}}); c == 200 {
		t.Error("bad time accepted")
	}
	if c, _ := call(t, apiPowerPlan, "POST", "/", map[string]any{"on": true, "off": "23:30", "wake": "07:00", "days": []int{}}); c == 200 {
		t.Error("no days accepted")
	}
	if c, b := call(t, apiPowerPlan, "POST", "/", map[string]any{"on": true, "off": "23:30", "wake": "07:00", "days": []int{1, 2}}); c != 200 {
		t.Fatalf("save %d %s", c, b)
	}
	if pp := readState().PowerPlan; pp == nil || !pp.On || pp.Off != "23:30" || len(pp.Days) != 2 {
		t.Errorf("not saved: %+v", pp)
	}
	if c, _ := call(t, apiWol, "POST", "/", map[string]any{"action": "add", "name": "Gaming pc", "mac": "aa-bb-cc-00-11-22"}); c != 200 {
		t.Error("add failed")
	}
	if d := readState().WakeDevices; len(d) != 1 || d[0].MAC != "aa:bb:cc:00:11:22" {
		t.Errorf("device not saved: %+v", d)
	}
	if c, _ := call(t, apiWol, "POST", "/", map[string]any{"action": "wake", "mac": "aa:bb:cc:00:11:22"}); c != 200 {
		t.Error("wake failed")
	}
	call(t, apiWol, "POST", "/", map[string]any{"action": "delete", "mac": "aa:bb:cc:00:11:22"})
	if len(readState().WakeDevices) != 0 {
		t.Error("delete failed")
	}
}
