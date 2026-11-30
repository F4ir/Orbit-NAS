package main

import (
	"encoding/base32"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTOTPVector(t *testing.T) {
	// RFC 6238 test secret "12345678901234567890", time 59 s -> 94287082 (8 digits), so 287082 with 6
	sec := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	if got := totpCode(sec, 59/30); got != "287082" {
		t.Fatalf("got %s", got)
	}
	if got := totpCode(sec, 1111111109/30); got != "081804" {
		t.Fatalf("got %s", got)
	}
}

func TestTwoFALogin(t *testing.T) {
	oldData := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = oldData }()
	loadState()
	salt := randHex(16)
	withState(func(s *State) error {
		s.Admins = []Admin{{User: "admin", Salt: salt, Hash: hashPassword("goodpass123", salt)}}
		return nil
	})
	login := func(code string) (int, string) {
		failMu.Lock()
		fails = map[string][]time.Time{}
		failMu.Unlock()
		c, b := call(t, apiLogin, "POST", "/", map[string]string{"user": "admin", "password": "goodpass123", "code": code})
		return c, string(b)
	}
	sessMu.Lock()
	sessions["tok"] = session{User: "admin", Expires: time.Now().Add(time.Hour).Unix()}
	sessMu.Unlock()
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/", strings.NewReader("{}"))
	r.AddCookie(&http_cookie_nas)
	apiTwoFAStart(rec, r)
	var st struct{ Secret, URI string }
	json.Unmarshal(rec.Body.Bytes(), &st)
	if len(st.Secret) < 26 || !strings.HasPrefix(st.URI, "otpauth://totp/") {
		t.Fatalf("start: %s", rec.Body)
	}
	enable := func(code string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{"code":"`+code+`"}`))
		r.AddCookie(&http_cookie_nas)
		apiTwoFAEnable(rec, r)
		return rec
	}
	if rec := enable("000000"); rec.Code == 200 && totpCode(st.Secret, time.Now().Unix()/30) != "000000" {
		t.Fatal("wrong code accepted")
	}
	rec = enable(totpCode(st.Secret, time.Now().Unix()/30))
	var en struct{ Recovery []string }
	json.Unmarshal(rec.Body.Bytes(), &en)
	if rec.Code != 200 || len(en.Recovery) != 8 {
		t.Fatalf("enable %d %s", rec.Code, rec.Body)
	}
	// login now asks for the code
	if c, b := login(""); c != 200 || !strings.Contains(b, "need2fa") {
		t.Fatalf("no code asked: %d %s", c, b)
	}
	if c, _ := login("123456"); c == 200 && totpCode(st.Secret, time.Now().Unix()/30) != "123456" {
		t.Error("wrong code logged in")
	}
	// the code of the next 30 s step works once, then not again (no replay)
	next := totpCode(st.Secret, time.Now().Unix()/30+1)
	if c, b := login(next); c != 200 || strings.Contains(b, "need2fa") {
		t.Fatalf("good code refused: %d %s", c, b)
	}
	if c, _ := login(next); c == 200 {
		t.Error("same code worked twice")
	}
	// a recovery code works once
	if c, b := login(en.Recovery[0]); c != 200 || strings.Contains(b, "need2fa") {
		t.Fatalf("recovery refused: %d %s", c, b)
	}
	if c, _ := login(en.Recovery[0]); c == 200 {
		t.Error("recovery code worked twice")
	}
	if a, _ := adminOf("admin"); len(a.Recovery) != 7 {
		t.Errorf("recovery left %d", len(a.Recovery))
	}
	// turn off needs the password
	off := func(pw string) int {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{"password":"`+pw+`"}`))
		r.AddCookie(&http_cookie_nas)
		apiTwoFADisable(rec, r)
		return rec.Code
	}
	if off("wrong") == 200 {
		t.Error("turned off with wrong password")
	}
	if off("goodpass123") != 200 {
		t.Error("turn off failed")
	}
	if c, b := login(""); c != 200 || strings.Contains(b, "need2fa") {
		t.Errorf("still asks code after off: %s", b)
	}
}

var http_cookie_nas = http.Cookie{Name: "nas_session", Value: "tok"}

func TestSessionNeedsAccount(t *testing.T) {
	oldData := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir = oldData }()
	loadState()
	withState(func(s *State) error { s.Admins = []Admin{{User: "admin"}}; return nil })
	sessMu.Lock()
	sessions["live"] = session{User: "admin", Expires: time.Now().Add(time.Hour).Unix()}
	sessions["gone"] = session{User: "removed", Expires: time.Now().Add(time.Hour).Unix()}
	sessMu.Unlock()
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: "nas_session", Value: "live"})
	if currentUser(r) != "admin" {
		t.Error("good session refused")
	}
	r = httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: "nas_session", Value: "gone"})
	if currentUser(r) != "" {
		t.Error("session of a removed account still works")
	}
}
