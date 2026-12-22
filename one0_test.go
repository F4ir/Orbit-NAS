package main

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAlertTracker(t *testing.T) {
	tr := newTracker()
	a := []Alert{{ID: "x", Text: "x is broken", Kind: "disks"}}
	now := time.Now()
	if s, _ := tr.step(a, now); len(s) != 0 {
		t.Fatal("one look is not enough")
	}
	if s, _ := tr.step(a, now); len(s) != 1 {
		t.Fatal("the second look has to send it")
	}
	if s, d := tr.step(a, now); len(s)+len(d) != 0 {
		t.Fatal("sent twice")
	}
	if _, d := tr.step(nil, now); len(d) != 0 {
		t.Fatal("gone for one look is not solved")
	}
	if s, _ := tr.step(a, now); len(s) != 0 || !tr.told("x") {
		t.Fatal("it was never away")
	}
	tr.step(nil, now)
	if _, d := tr.step(nil, now); len(d) != 1 || d[0].Text != "x is broken" {
		t.Fatal("solved is not told")
	}
	tr.step(a, now)
	tr.step(nil, now)
	if s, _ := tr.step(a, now); len(s) != 0 {
		t.Fatal("two looks have to be in a row")
	}
}

func TestMessagesComplete(t *testing.T) {
	for k, m := range msgs {
		for _, l := range []string{"en", "nl", "de", "fr", "es"} {
			if m[l] == "" {
				t.Errorf("%s misses %s", k, l)
			}
			if strings.Count(m[l], "%s") != strings.Count(m["en"], "%s") || strings.Count(m[l], "%d") != strings.Count(m["en"], "%d") {
				t.Errorf("%s %s: other values than English", k, l)
			}
			if strings.ContainsAny(m[l], "—–") {
				t.Errorf("%s %s: dash", k, l)
			}
		}
	}
}

func TestActivityItemHasNoSecrets(t *testing.T) {
	for _, b := range []string{`{"name":"jan","password":"geheim123","mine":"geheim123"}`, `{"id":"p1","conf":{"pass":"geheim123"},"cryptPassword":"geheim123"}`,
		`{"kind":"mail","conf":{"password":"geheim123"}}`, `{"password":"geheim123"}`} {
		if s := activityItem([]byte(b)); strings.Contains(s, "geheim") {
			t.Errorf("password in the log: %s", s)
		}
	}
	if s := activityItem([]byte(`{"paths":["/mnt/a","/mnt/b"],"action":"x"}`)); s != "/mnt/a (+1) (x)" {
		t.Error(s)
	}
}

func TestViewerMay(t *testing.T) {
	for p, want := range map[string]bool{"GET /api/overview": true, "GET /api/files": false, "GET /api/files/download": false, "GET /api/logs": false, "GET /api/apps/compose": false,
		"GET /api/accounts": false, "GET /api/notify": false, "GET /api/activity": false, "GET /api/vms/console": false, "GET /api/linux": false,
		"POST /api/shares": false, "POST /api/system": false, "POST /api/account/password": true, "POST /api/accounts": false, "POST /api/system/power": false} {
		m, u, _ := strings.Cut(p, " ")
		if viewerMay(httptest.NewRequest(m, u, nil)) != want {
			t.Error(p)
		}
	}
}

func TestParseUPS(t *testing.T) {
	s := parseUPS("battery.charge: 87.5\nbattery.runtime: 1230\nups.load: 12\nups.mfr: American Power Conversion\nups.model: Back-UPS ES 700G\nups.status: OB DISCHRG")
	if !s.OK || !s.Battery || s.Charge != 87 || s.Runtime != 1230 || s.Model != "American Power Conversion Back-UPS ES 700G" {
		t.Errorf("%+v", s)
	}
	if s := parseUPS("ups.status: OL\ndevice.mfr: EATON\ndevice.model: Eaton 3S"); s.Battery || s.Charge != -1 || s.Model != "Eaton 3S" {
		t.Errorf("%+v", s)
	}
	if parseUPS("Error: Connection failure").OK {
		t.Error("an error is not a UPS")
	}
	for _, c := range []UPSConf{{Mode: "net", Host: "a b", User: "x", Password: "y"}, {Mode: "net", Host: "nas", User: "x", Password: "a\nMONITOR"}, {Mode: "usb", Driver: "a\nb"}, {Mode: "usb", OffAfter: -1}, {Mode: "x"}} {
		if checkUPS(&c, UPSConf{}) == nil {
			t.Errorf("accepted: %+v", c)
		}
	}
}

func TestDiskHistory(t *testing.T) {
	h := &diskHistory{}
	start := time.Date(2026, 1, 1, 0, 30, 0, 0, time.Local)
	for i := 0; i < 24*800; i++ {
		h.addSample(&Smart{Temp: 30 + i%5, Realloc: i / 24, Hours: i}, start.Add(time.Duration(i)*time.Hour))
	}
	if n := len(h.Hours); n < 167 || n > 170 {
		t.Errorf("%d hours", n)
	}
	if len(h.Days) != 731 {
		t.Errorf("%d days", len(h.Days))
	}
	if d := h.Days[len(h.Days)-1]; d.Min != 30 || d.Max != 34 || d.Bad < 790 {
		t.Errorf("%+v", d)
	}
}

func TestINIAndPlaces(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = old }()
	setRemote("p1", [][2]string{{"type", "sftp"}, {"pass", "a=b = c"}})
	setRemote("p2", [][2]string{{"type", "drive"}, {"token", `{"access_token":"x=1"}`}})
	setRemote("p1", [][2]string{{"type", "sftp"}, {"pass", "new"}})
	if remoteSection("p1")["pass"] != "new" || remoteSection("p2")["token"] != `{"access_token":"x=1"}` {
		t.Error("config not kept")
	}
	if st, _ := os.Stat(rcloneConf()); st.Mode().Perm() != 0600 {
		t.Error("others can read the passwords")
	}
	setRemote("p2", nil)
	if len(remoteSection("p2")) != 0 || remoteSection("p1")["pass"] != "new" {
		t.Error("removed the wrong one")
	}
	for want, p := range map[string]BackupPlace{
		"p:nas/map/x/current":      {ID: "p", Kind: "smb", Path: "/map/", Conf: map[string]string{"share": "nas"}},
		"p:x/current":              {ID: "p", Kind: "drive"},
		"/mnt/usb/b/x/current":     {ID: "p", Kind: "local", Path: "/mnt/usb/b"},
		"p:buck/x/current":         {ID: "p", Kind: "s3", Conf: map[string]string{"bucket": "buck"}},
		"p-crypt:x/current":        {ID: "p", Kind: "s3", Crypt: true, Conf: map[string]string{"bucket": "buck"}},
		"p:back up/diep/x/current": {ID: "p", Kind: "sftp", Path: "back up/diep"},
	} {
		if got := placeURL(p, "x", "current"); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
	for _, p := range []placeReq{
		{BackupPlace: BackupPlace{ID: "x", Name: "a", Kind: "sftp", Conf: map[string]string{"host": "h\ntype = local", "user": "u", "pass": "p"}}},
		{BackupPlace: BackupPlace{ID: "x", Name: "a", Kind: "webdav", Conf: map[string]string{"url": "file:///etc", "user": "u", "pass": "p"}}},
		{BackupPlace: BackupPlace{ID: "x", Name: "a", Kind: "dropbox", Conf: map[string]string{"token": "abc"}}},
		{BackupPlace: BackupPlace{ID: "x", Name: "a", Kind: "drive", Path: "../../etc", Conf: map[string]string{}}},
		{BackupPlace: BackupPlace{ID: "x", Name: "a\n[evil]", Kind: "drive"}},
	} {
		if writePlace(&p, nil) == nil {
			t.Errorf("accepted %+v", p)
		}
	}
	if s, err := cloudToken("Paste the following into your remote machine --->\n{\"access_token\":\"a\",\n\"expiry\":\"b\"}\n<---End paste"); err != nil || s != `{"access_token":"a","expiry":"b"}` {
		t.Error(s, err)
	}
}

func TestOldFolders(t *testing.T) {
	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.Local)
	got := oldFolders([]string{"2026-05-01_10-00-00/", "2026-06-29_10-00-00/", "photos/", "", "2026-13-01_10-00-00/"}, now.AddDate(0, 0, -30))
	if len(got) != 1 || got[0] != "2026-05-01_10-00-00" {
		t.Error(got)
	}
}

func TestLockedMount(t *testing.T) {
	l := []string{"/mnt/tank/prive"}
	lockedNow.Store(&l)
	defer lockedNow.Store(nil)
	for p, want := range map[string]bool{"/mnt/tank/prive": true, "/mnt/tank/prive/a": true, "/mnt/tank/prive2": false, "/mnt/tank": false} {
		if lockedMount(p) != want {
			t.Error(p)
		}
	}
}

func TestCheckChannelKeepsSecret(t *testing.T) {
	old := &Channel{Kind: "discord", Conf: map[string]string{"url": "https://discord.com/api/webhooks/1/abc"}}
	c := &Channel{Kind: "discord", Conf: map[string]string{"url": secretSet}}
	if err := checkChannel(c, old); err != nil || c.Conf["url"] != old.Conf["url"] {
		t.Error(err, c.Conf)
	}
	for _, c := range []Channel{{Kind: "discord", Conf: map[string]string{"url": "https://evil.example/"}}, {Kind: "webhook", Conf: map[string]string{"url": "file:///etc/passwd"}}, {Kind: "telegram", Conf: map[string]string{"token": "x", "chat": "1"}},
		{Kind: "mail", Conf: map[string]string{"host": "h", "security": "tls", "from": "a@b.nl", "to": "nobody"}}, {Kind: "mail", Conf: map[string]string{"host": "h", "security": "tls", "from": "a@b.nl\r\nBcc: x@y.nl", "to": "a@b.nl"}}} {
		if checkChannel(&c, nil) == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}
