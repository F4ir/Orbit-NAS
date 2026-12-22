package main

import (
	"net/http"
	"os/user"
	"strings"
	"time"
)

// More accounts for the web page. An admin may do everything, a viewer may look at the state
// of the NAS but cannot change anything and does not see files or passwords.

const roleViewer = "viewer"

type Account struct {
	Name  string `json:"name"`
	Role  string `json:"role"` // admin or viewer
	Owner bool   `json:"owner"`
	TwoFA bool   `json:"twoFA"`
	Me    bool   `json:"me"`
}

// owner is the first account: Linux keeps the same password as this one.
func owner() string {
	if a := readState().Admins; len(a) > 0 {
		return a[0].User
	}
	return ""
}

func isViewer(name string) bool { a, _ := adminOf(name); return a.Role == roleViewer }

// what a viewer may open: only the state of the NAS
var viewerGet = map[string]bool{
	"overview": true, "stats": true, "system": true, "system/updates": true, "self/update": true, "services": true, "network": true,
	"disks": true, "disks/history": true, "volumes": true, "pools": true, "datasets": true, "snapshots": true, "snaptasks": true, "crypt": true,
	"shares": true, "users": true, "quota": true, "iscsi": true, "docker": true, "containers": true, "apps": true, "apps/catalog": true, "apps/updates": true,
	"vms": true, "power/schedule": true, "wol": true, "files/online": true, "files/links": false, "ups": true, "backup": true, "account/2fa": true,
}

// and what a viewer may change: only the own login
var viewerPost = map[string]bool{"account/password": true, "account/2fa/start": true, "account/2fa/enable": true, "account/2fa/disable": true}

// viewerMay tells whether a viewer may do this request.
func viewerMay(r *http.Request) bool {
	p := strings.TrimPrefix(r.URL.Path, "/api/")
	if r.Method == "GET" {
		return viewerGet[p]
	}
	return viewerPost[p]
}

func apiAccounts(w http.ResponseWriter, r *http.Request) {
	out := []Account{}
	me := currentUser(r)
	for i, a := range readState().Admins {
		role := a.Role
		if role == "" {
			role = "admin"
		}
		out = append(out, Account{Name: a.User, Role: role, Owner: i == 0, TwoFA: a.TOTP != "", Me: a.User == me})
	}
	ok(w, out)
}

func apiAccountSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Role     string `json:"role"`
		Password string `json:"password"` // of the new account, or a new one for it
		Mine     string `json:"mine"`     // the password of who does this
		New      bool   `json:"new"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Name = cleanUser(req.Name)
	if req.Role != "admin" && req.Role != roleViewer {
		fail(w, 400, "choose what this person may do")
		return
	}
	if !reUser.MatchString(req.Name) {
		fail(w, 400, "username: lowercase letters, numbers, - and _ only")
		return
	}
	if req.New || req.Password != "" {
		if err := validPassword(req.Password); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	role := ""
	if req.Role == roleViewer {
		role = roleViewer
	}
	old, is := adminOf(req.Name)
	if req.New {
		if is {
			fail(w, 400, "this name is already taken")
			return
		}
		if _, err := user.Lookup(req.Name); err == nil || req.Name == nasGroup {
			fail(w, 400, "this name is already used for a person of the shared folders or by the system, choose another")
			return
		}
	} else if !is {
		fail(w, 400, "unknown user")
		return
	}
	if req.Name == owner() && (role != "" || req.Password != "") {
		fail(w, 400, "this is the first account, it always stays an admin")
		return
	}
	if req.Name == currentUser(r) {
		fail(w, 400, "you cannot change your own account here")
		return
	}
	if !adminSure(w, r, req.Mine) {
		return
	}
	if req.New {
		salt := randHex(16)
		withState(func(s *State) error {
			s.Admins = append(s.Admins, Admin{User: req.Name, Salt: salt, Hash: hashPassword(req.Password, salt), Role: role})
			return nil
		})
		if role == "" {
			adminSMBOn(req.Name, req.Password)
		}
		ok(w, nil)
		return
	}
	if role == roleViewer && old.Role == "" { // no longer an admin: also no longer all shared folders
		adminSMBRemove(old)
	}
	withState(func(s *State) error {
		for i := range s.Admins {
			if a := &s.Admins[i]; a.User == req.Name {
				a.Role = role
				if role == roleViewer {
					a.SMB = ""
				}
				if req.Password != "" {
					a.Salt = randHex(16)
					a.Hash = hashPassword(req.Password, a.Salt)
					a.TOTP, a.Recovery = "", nil // lost phone: a new password also takes the code away
				}
			}
		}
		return nil
	})
	if role == "" && req.Password != "" {
		adminSMBOn(req.Name, req.Password)
	}
	applyShares()
	dropSessions(req.Name, r)
	ok(w, nil)
}

func apiAccountDelete(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name string }
	if !decode(w, r, &req) {
		return
	}
	a, is := adminOf(req.Name)
	switch {
	case !is:
		fail(w, 400, "unknown user")
		return
	case req.Name == owner():
		fail(w, 400, "this is the first account, it always stays an admin")
		return
	case req.Name == currentUser(r):
		fail(w, 400, "you cannot delete your own account")
		return
	}
	adminSMBRemove(a)
	withState(func(s *State) error {
		var keep []Admin
		for _, x := range s.Admins {
			if x.User != req.Name {
				keep = append(keep, x)
			}
		}
		s.Admins = keep
		return nil
	})
	applyShares()
	dropSessions(req.Name, r)
	ok(w, nil)
}

var loginTold = map[string]time.Time{} // with failMu: one message for each address in an hour

// tellLockout sends a message when somebody tried three wrong passwords.
func tellLockout(ip string) {
	if lockedOut(ip) == 0 {
		return
	}
	failMu.Lock()
	told := time.Since(loginTold[ip]) < time.Hour
	if !told {
		loginTold[ip] = time.Now()
	}
	failMu.Unlock()
	if !told {
		notify("login", "warn", msg("login-locked", ip))
	}
}
