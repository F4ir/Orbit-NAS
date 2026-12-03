package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Two-step login (TOTP, RFC 6238): a 6 digit code from an app like Google
// Authenticator, Microsoft Authenticator, Bitwarden or 2FAS. Optional per admin.

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func totpCode(secret string, step int64) string {
	key, err := b32.DecodeString(strings.ToUpper(strings.ReplaceAll(secret, " ", "")))
	if err != nil {
		return ""
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	h := m.Sum(nil)
	o := h[len(h)-1] & 0x0f
	v := binary.BigEndian.Uint32(h[o:o+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}

var (
	totpMu   sync.Mutex
	totpUsed = map[string]int64{}  // user -> last step used (a code works only once)
	totpNew  = map[string]string{} // user -> secret waiting for the first code
)

// totpCheck accepts the code of now, 30 s before or after, each code only once.
func totpCheck(user, secret, code string) bool {
	code = strings.TrimSpace(strings.ReplaceAll(code, " ", ""))
	if len(code) != 6 {
		return false
	}
	now := time.Now().Unix() / 30
	totpMu.Lock()
	defer totpMu.Unlock()
	for _, s := range []int64{now, now - 1, now + 1} {
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, s)), []byte(code)) == 1 {
			if s <= totpUsed[user] {
				return false
			}
			totpUsed[user] = s
			return true
		}
	}
	return false
}

func hashRecovery(c string) string {
	c = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(c), "-", ""), " ", ""))
	h := sha256.Sum256([]byte("orbit-recovery:" + c))
	return hex.EncodeToString(h[:])
}

// useRecovery accepts a one-time recovery code and removes it.
func useRecovery(user, code string) bool {
	h := hashRecovery(code)
	found := false
	withState(func(s *State) error {
		for i := range s.Admins {
			if s.Admins[i].User != user {
				continue
			}
			keep := s.Admins[i].Recovery[:0]
			for _, r := range s.Admins[i].Recovery {
				if !found && subtle.ConstantTimeCompare([]byte(r), []byte(h)) == 1 {
					found = true
					continue
				}
				keep = append(keep, r)
			}
			s.Admins[i].Recovery = keep
		}
		if !found {
			return errors.New("no such code") // nothing to save
		}
		return nil
	})
	return found
}

func adminOf(user string) (Admin, bool) {
	for _, a := range readState().Admins {
		if a.User == user {
			return a, true
		}
	}
	return Admin{}, false
}

func apiTwoFAStatus(w http.ResponseWriter, r *http.Request) {
	a, _ := adminOf(currentUser(r))
	ok(w, map[string]any{"on": a.TOTP != "", "recoveryLeft": len(a.Recovery)})
}

// apiTwoFAStart makes a new secret; it is only saved after a correct first code.
func apiTwoFAStart(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	b := make([]byte, 20)
	rand.Read(b)
	secret := b32.EncodeToString(b)
	totpMu.Lock()
	totpNew[user] = secret
	totpMu.Unlock()
	host := hostname()
	uri := "otpauth://totp/" + url.PathEscape("Orbit ("+host+"):"+user) + "?secret=" + secret + "&issuer=" + url.QueryEscape("Orbit NAS") + "&digits=6&period=30"
	ok(w, map[string]string{"secret": secret, "uri": uri})
}

func apiTwoFAEnable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &req) {
		return
	}
	user := currentUser(r)
	totpMu.Lock()
	secret := totpNew[user]
	totpMu.Unlock()
	if secret == "" {
		fail(w, 400, "start again")
		return
	}
	if !totpCheck(user, secret, req.Code) {
		fail(w, 400, "wrong code, check the time on your phone")
		return
	}
	var codes, hashes []string
	for i := 0; i < 8; i++ {
		c := randHex(5)
		codes = append(codes, c[:5]+"-"+c[5:])
		hashes = append(hashes, hashRecovery(c))
	}
	withState(func(s *State) error {
		for i := range s.Admins {
			if s.Admins[i].User == user {
				s.Admins[i].TOTP, s.Admins[i].Recovery = secret, hashes
			}
		}
		return nil
	})
	totpMu.Lock()
	delete(totpNew, user)
	totpMu.Unlock()
	ok(w, map[string]any{"recovery": codes})
}

func apiTwoFADisable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	user := currentUser(r)
	if !adminSure(w, r, req.Password) {
		return
	}
	withState(func(s *State) error {
		for i := range s.Admins {
			if s.Admins[i].User == user {
				s.Admins[i].TOTP, s.Admins[i].Recovery = "", nil
			}
		}
		return nil
	})
	ok(w, nil)
}
