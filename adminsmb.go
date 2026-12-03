package main

import (
	"errors"
	"fmt"
	"net/http"
	"os/user"
	"strconv"
	"time"
)

// The admin of the web page can also open the shared folders, with the same name and
// password. Samba needs its own copy of the password, so it is set at the moments Orbit
// sees it: the first setup, a login, and a change of the password.

// how the Samba account of an admin came to be (Admin.SMB)
const (
	smbCreated = "created" // Orbit made the Linux account
	smbAdopted = "adopted" // a Linux account with this name already existed
	smbUser    = "user"    // it already was a user of the shares
	smbOff     = "off"     // turned off by the admin
)

func smbAdmins() []string {
	var out []string
	for _, a := range readState().Admins {
		if a.SMB != "" && a.SMB != smbOff {
			out = append(out, a.User)
		}
	}
	return out
}

func isAdminName(name string) bool { _, is := adminOf(name); return is }

func setSMBPassword(name, pw string) error {
	if o, err := runIn(20*time.Second, pw+"\n"+pw+"\n", "smbpasswd", "-a", "-s", name); err != nil {
		return fmt.Errorf("smbpasswd: %s", o)
	}
	run(10*time.Second, "smbpasswd", "-e", name)
	return nil
}

// adminSMBOn makes or updates the Samba account of an admin.
func adminSMBOn(name, pw string) error {
	a, is := adminOf(name)
	if !is {
		return errors.New("unknown user")
	}
	ensureGroup()
	how := a.SMB
	if how == "" || how == smbOff {
		u, err := user.Lookup(name)
		switch {
		case err != nil:
			if o, err := run(20*time.Second, "useradd", "-M", "-N", "-g", nasGroup, "-s", "/usr/sbin/nologin", "-c", "Orbit admin", name); err != nil {
				return errors.New(o)
			}
			how = smbCreated
		case u.Name == name && inNas(name):
			how = smbUser
		default:
			// never touch root and the accounts of services
			if id, _ := strconv.Atoi(u.Uid); id < 1000 || id >= 60000 {
				return errors.New("this name belongs to the system and cannot be used for network drives")
			}
			if o, err := run(20*time.Second, "usermod", "-aG", nasGroup, name); err != nil {
				return errors.New(o)
			}
			how = smbAdopted
		}
	}
	if err := setSMBPassword(name, pw); err != nil {
		return err
	}
	if how == a.SMB {
		return nil // only a new password, the shares stay the same
	}
	withState(func(s *State) error {
		for i := range s.Admins {
			if s.Admins[i].User == name {
				s.Admins[i].SMB = how
			}
		}
		return nil
	})
	return applyShares()
}

// adminSMBRemove takes the Samba account of an admin away again.
func adminSMBRemove(a Admin) {
	switch a.SMB {
	case smbCreated:
		run(10*time.Second, "smbpasswd", "-x", a.User)
		run(20*time.Second, "userdel", a.User)
	case smbAdopted:
		run(10*time.Second, "smbpasswd", "-x", a.User)
		run(10*time.Second, "gpasswd", "-d", a.User, nasGroup)
	}
}

// adminSMBLogin runs after a good login: an admin from before this feature gets access too.
func adminSMBLogin(name, pw string) {
	if a, is := adminOf(name); is && a.SMB == "" {
		go adminSMBOn(name, pw)
	}
}

func apiAdminSMB(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On       bool   `json:"on"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	name := currentUser(r)
	if !req.On {
		a, _ := adminOf(name)
		adminSMBRemove(a)
		withState(func(s *State) error {
			for i := range s.Admins {
				if s.Admins[i].User == name {
					s.Admins[i].SMB = smbOff
				}
			}
			return nil
		})
		if err := applyShares(); err != nil {
			fail(w, 500, err.Error())
			return
		}
		ok(w, nil)
		return
	}
	ip := clientIP(r)
	if d := lockedOut(ip); d > 0 {
		fail(w, 429, "too many attempts, try again in "+d.Round(time.Second).String())
		return
	}
	if !checkPassword(name, req.Password) {
		addFail(ip)
		fail(w, 400, "current password is wrong")
		return
	}
	if err := adminSMBOn(name, req.Password); err != nil {
		fail(w, 400, err.Error())
		return
	}
	ok(w, nil)
}
