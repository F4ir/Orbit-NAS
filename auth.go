package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type session struct {
	User    string `json:"user"`
	Expires int64  `json:"expires"`
}

var (
	sessMu   sync.Mutex
	sessions = map[string]session{}

	failMu sync.Mutex
	fails  = map[string][]time.Time{}
)

var reUser = regexp.MustCompile(`^[a-z_][a-z0-9_-]{1,30}$`)

func hashPassword(pw, saltHex string) string {
	salt, _ := hex.DecodeString(saltHex)
	k, _ := pbkdf2.Key(sha256.New, pw, salt, 210000, 32)
	return hex.EncodeToString(k)
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func sessPath() string { return filepath.Join(dataDir, "sessions.json") }

func loadSessions() {
	b, err := os.ReadFile(sessPath())
	if err == nil {
		json.Unmarshal(b, &sessions)
	}
}

func saveSessionsLocked() {
	now := time.Now().Unix()
	for k, s := range sessions {
		if s.Expires < now {
			delete(sessions, k)
		}
	}
	b, _ := json.Marshal(sessions)
	writeFileAtomic(sessPath(), b, 0600)
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// 3 wrong passwords = locked for 5 minutes (per IP).
func lockedOut(ip string) time.Duration {
	failMu.Lock()
	defer failMu.Unlock()
	var keep []time.Time
	for _, t := range fails[ip] {
		if time.Since(t) < 5*time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(fails, ip)
	} else {
		fails[ip] = keep
	}
	if len(keep) >= 3 {
		return 5*time.Minute - time.Since(keep[len(keep)-3])
	}
	return 0
}

func addFail(ip string) {
	failMu.Lock()
	fails[ip] = append(fails[ip], time.Now())
	failMu.Unlock()
}

func currentUser(r *http.Request) string {
	c, err := r.Cookie("nas_session")
	if err != nil {
		return ""
	}
	sessMu.Lock()
	s, ok := sessions[c.Value]
	sessMu.Unlock()
	if !ok || s.Expires < time.Now().Unix() {
		return ""
	}
	// the account must still exist (after "nasos reset-admin" old logins stop working)
	for _, a := range readState().Admins {
		if a.User == s.User {
			return s.User
		}
	}
	return ""
}

// dropSessions logs an admin out everywhere, except the browser that asks for it.
func dropSessions(user string, r *http.Request) {
	own := ""
	if c, err := r.Cookie("nas_session"); err == nil {
		own = c.Value
	}
	sessMu.Lock()
	for k, s := range sessions {
		if s.User == user && k != own {
			delete(sessions, k)
		}
	}
	saveSessionsLocked()
	sessMu.Unlock()
}

func newSession(w http.ResponseWriter, r *http.Request, user string) {
	days := readState().Settings.SessionDays
	if days == -1 {
		days = 36500 // "always": 100 years
	} else if days <= 0 {
		days = 30
	}
	tok := randHex(32)
	exp := time.Now().Add(time.Duration(days) * 24 * time.Hour)
	sessMu.Lock()
	sessions[tok] = session{User: user, Expires: exp.Unix()}
	saveSessionsLocked()
	sessMu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "nas_session", Value: tok, Path: "/", Expires: exp, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
}

func needsSetup() bool {
	s := readState()
	return len(s.Admins) == 0
}

func checkPassword(user, pw string) bool {
	for _, a := range readState().Admins {
		if a.User == user {
			h := hashPassword(pw, a.Salt)
			return subtle.ConstantTimeCompare([]byte(h), []byte(a.Hash)) == 1
		}
	}
	// spend the same time when the user does not exist
	hashPassword(pw, "00")
	return false
}

func validPassword(pw string) error {
	if len(pw) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	return nil
}

type setupReq struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Hostname string `json:"hostname"`
	Lang     string `json:"lang"`
	Timezone string `json:"timezone"`
}

func apiSetup(w http.ResponseWriter, r *http.Request) {
	var req setupReq
	if !decode(w, r, &req) {
		return
	}
	if !needsSetup() {
		fail(w, 400, "setup already done")
		return
	}
	req.User = cleanUser(req.User)
	if !reUser.MatchString(req.User) {
		fail(w, 400, "username: lowercase letters, numbers, - and _ only")
		return
	}
	if err := validPassword(req.Password); err != nil {
		fail(w, 400, err.Error())
		return
	}
	salt := randHex(16)
	err := withState(func(s *State) error {
		if len(s.Admins) > 0 {
			return errors.New("setup already done")
		}
		s.Admins = []Admin{{User: req.User, Salt: salt, Hash: hashPassword(req.Password, salt)}}
		if req.Lang != "" {
			s.Settings.Lang = req.Lang
		}
		return nil
	})
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if req.Timezone != "" {
		run(10*time.Second, "timedatectl", "set-timezone", req.Timezone)
	}
	if req.Hostname != "" && req.Hostname != hostname() {
		setHostname(req.Hostname) // also writes the share config in the background
	} else {
		go applyShares()
	}
	syncLinux(req.Password)
	go adminSMBOn(req.User, req.Password)
	newSession(w, r, req.User)
	ok(w, nil)
}

// cleanUser: a phone types a capital or a space by itself.
func cleanUser(u string) string { return strings.ToLower(strings.TrimSpace(u)) }

func apiLogin(w http.ResponseWriter, r *http.Request) {
	var req struct{ User, Password, Code string }
	if !decode(w, r, &req) {
		return
	}
	req.User = cleanUser(req.User)
	ip := clientIP(r)
	if d := lockedOut(ip); d > 0 {
		fail(w, 429, "too many attempts, try again in "+d.Round(time.Second).String())
		return
	}
	if !checkPassword(req.User, req.Password) {
		addFail(ip)
		logActivity("", ip, "login-failed", req.User)
		tellLockout(ip)
		fail(w, 401, "wrong username or password")
		return
	}
	// two-step login: the password was right, now the code from the app (or a recovery code)
	if a, _ := adminOf(req.User); a.TOTP != "" {
		if strings.TrimSpace(req.Code) == "" {
			ok(w, map[string]bool{"need2fa": true})
			return
		}
		if !totpCheck(req.User, a.TOTP, req.Code) && !useRecovery(req.User, req.Code) {
			addFail(ip)
			logActivity("", ip, "login-failed", req.User)
			tellLockout(ip)
			fail(w, 401, "wrong code")
			return
		}
	}
	adminSMBLogin(req.User, req.Password)
	logActivity(req.User, ip, "login", "")
	newSession(w, r, req.User)
	ok(w, nil)
}

func apiLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("nas_session"); err == nil {
		sessMu.Lock()
		delete(sessions, c.Value)
		saveSessionsLocked()
		sessMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "nas_session", Value: "", Path: "/", MaxAge: -1})
	ok(w, nil)
}

func apiChangeAdminPassword(w http.ResponseWriter, r *http.Request) {
	var req struct{ Old, New string }
	if !decode(w, r, &req) {
		return
	}
	user := currentUser(r)
	if !checkPassword(user, req.Old) {
		fail(w, 400, "current password is wrong")
		return
	}
	if err := setAdminPassword(user, req.New); err != nil {
		fail(w, 400, err.Error())
		return
	}
	dropSessions(user, r)
	ok(w, nil)
}
