package main

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Rights on the disk for shared folders. Who may read or change a share is decided by
// Samba and NFS; on the disk the folder must let them through. Orbit does that with ACLs:
// they add the rights and leave the owner and mode of the files alone, so apps that use
// the same files keep working. New files and folders get the same rights by themselves.

// shareACL returns the ACL entries for the folder p: the rights of every share it is in.
func shareACL(shares []Share, p string) []string {
	smb, nobody := false, 0 // nobody: 1 = read, 2 = write (guests and NFS)
	for _, s := range shares {
		if p != s.Path && !strings.HasPrefix(p, s.Path+"/") {
			continue
		}
		if s.SMB {
			smb = true
		}
		n := 0
		if (s.NFS && !s.NFSReadOnly) || (s.SMB && s.Guest && s.GuestWrite) {
			n = 2
		} else if s.NFS || (s.SMB && s.Guest) {
			n = 1
		}
		if n > nobody {
			nobody = n
		}
	}
	var e []string
	if smb {
		e = append(e, "g:"+nasGroup+":rwX")
	}
	switch nobody {
	case 2:
		e = append(e, "u:nobody:rwX")
	case 1:
		e = append(e, "u:nobody:r-X")
	}
	return e
}

func nasGid() int {
	if g, err := user.LookupGroup(nasGroup); err == nil {
		n, _ := strconv.Atoi(g.Gid)
		return n
	}
	return -1
}

// setRights gives the paths the entries. dirs also get them as default for new files.
// On storage without ACLs it falls back to the group and mode of the files.
func setRights(paths []string, dir bool, entries []string) error {
	if len(paths) == 0 || len(entries) == 0 {
		return nil
	}
	spec := strings.Join(entries, ",")
	if dir {
		spec += ",d:" + strings.Join(entries, ",d:")
	}
	o, err := run(120*time.Second, "setfacl", append([]string{"-m", spec, "--"}, paths...)...)
	if err == nil {
		return nil
	}
	if !strings.Contains(o, "not supported") && !strings.Contains(o, "executable file not found") {
		return fmt.Errorf("%s", lastLines(o, 1))
	}
	gid := nasGid()
	everyone := false
	for _, e := range entries {
		everyone = everyone || e == "u:nobody:rwX"
	}
	for _, p := range paths {
		st, err := os.Lstat(p)
		if err != nil || st.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if err := os.Lchown(p, -1, gid); err != nil {
			return err
		}
		m := st.Mode().Perm() | 0060
		if dir {
			m |= 0070
		}
		if everyone {
			m |= 0006
			if dir {
				m |= 0007
			}
		}
		if dir {
			err = os.Chmod(p, m|os.ModeSetgid)
		} else {
			err = os.Chmod(p, m)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// keepPrivate: files that a program keeps for itself (databases, keys) stay untouched.
// They belong to root or a service and nobody else may look at them.
func keepPrivate(st fs.FileInfo) bool {
	if st.Mode().Perm()&0007 != 0 {
		return false
	}
	sys, isSys := st.Sys().(*syscall.Stat_t)
	return isSys && (sys.Uid < 1000 || sys.Uid >= 64000 && sys.Uid < 65534)
}

// skipRights are folders inside a share that Orbit leaves alone: the app data and the VM disks.
func skipRights(root string) map[string]bool {
	out := map[string]bool{}
	add := func(p string) {
		if p != "" && strings.HasPrefix(p, root+"/") {
			out[p] = true
		}
	}
	add(readState().Settings.AppsPath)
	if virtInstalled() {
		for _, v := range listVMs() {
			for _, d := range v.Disks {
				if d.Device == "disk" && d.Source != "" {
					add(filepath.Dir(d.Source))
				}
			}
		}
	}
	return out
}

// rightsTree sets the rights on root and everything in it. It stops after max items
// (0 = no limit) and then returns false.
func rightsTree(root string, max int) (bool, int, error) {
	shares := readState().Shares
	if e := shareACL(shares, root); len(e) > 0 {
		if err := setRights([]string{root}, true, e); err != nil {
			return true, 0, err
		}
	}
	skip := skipRights(root)
	var dirs, files []string
	var first error
	cur := ""
	flush := func() {
		e := strings.Split(cur, ",")
		if cur == "" {
			e = nil
		}
		if err := setRights(dirs, true, e); err != nil && first == nil {
			first = err
		}
		if err := setRights(files, false, e); err != nil && first == nil {
			first = err
		}
		dirs, files = nil, nil
	}
	n := 0
	full := true
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p == root {
			return nil
		}
		if d.IsDir() && (skip[p] || d.Name() == ".zfs" || d.Name() == "lost+found") {
			return fs.SkipDir
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			return nil
		}
		if keepPrivate(st) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		n++
		if max > 0 && n > max {
			full = false
			return fs.SkipAll
		}
		if e := strings.Join(shareACL(shares, filepath.Dir(p)+"/x"), ","); e != cur {
			flush()
			cur = e
		}
		if d.IsDir() {
			// a share inside this share has its own rights on its folder
			if e := strings.Join(shareACL(shares, p), ","); e != cur {
				flush()
				cur = e
			}
			dirs = append(dirs, p)
		} else {
			files = append(files, p)
		}
		if len(dirs)+len(files) >= 200 {
			flush()
		}
		return nil
	})
	flush()
	return full, n, first
}

// giveRights sets the rights on one new or moved item when it is in a share.
func giveRights(p string) {
	shares := readState().Shares
	st, err := os.Lstat(p)
	if err != nil || st.Mode()&os.ModeSymlink != 0 {
		return
	}
	if e := shareACL(shares, p); len(e) > 0 {
		setRights([]string{p}, st.IsDir(), e)
	}
}

// moveRights does the same for a whole folder that was moved into a share.
func moveRights(p string) {
	if len(shareACL(readState().Shares, p)) == 0 {
		return
	}
	if st, err := os.Lstat(p); err == nil && st.IsDir() {
		rightsTree(p, 0)
	} else {
		giveRights(p)
	}
}

// rightsFor sets the rights of a share: at once for a small folder, as a task for a big one.
func rightsFor(sh Share) (*Job, error) {
	full, _, err := rightsTree(sh.Path, 1500)
	if err != nil {
		return nil, fmt.Errorf("cannot set the rights of the folder: %s", err)
	}
	if full {
		return nil, nil
	}
	return startJobFunc("Set rights "+sh.Name, func(j *Job) error {
		_, n, err := rightsTree(sh.Path, 0)
		j.line(fmt.Sprintf("%d files and folders", n))
		return err
	}), nil
}

// rightsOK checks the folder of a share itself: can users (and guests or NFS) write in it?
func rightsOK(shares []Share, sh Share) bool {
	st, err := os.Stat(sh.Path)
	if err != nil {
		return true
	}
	if st.Mode().Perm()&0007 == 0007 {
		return true
	}
	o, err := run(5*time.Second, "getfacl", "-cpE", "--", sh.Path)
	gid := nasGid()
	sys, _ := st.Sys().(*syscall.Stat_t)
	for _, e := range shareACL(shares, sh.Path) {
		who, need := "group:"+nasGroup+":", "rwx"
		if strings.HasPrefix(e, "u:nobody") {
			who = "user:nobody:"
			if strings.HasSuffix(e, "r-X") {
				if st.Mode().Perm()&0005 == 0005 {
					continue
				}
				need = "r-x"
			}
		} else if sys != nil && int(sys.Gid) == gid && st.Mode().Perm()&0070 == 0070 {
			continue
		} else if len(sh.WriteUsers) == 0 && len(smbAdmins()) == 0 {
			continue // nobody may write, so nothing is missing
		}
		if who == "user:nobody:" && sys != nil && sys.Uid == 65534 {
			continue
		}
		found := false
		for _, l := range strings.Split(o, "\n") {
			l = strings.TrimSpace(l)
			if err == nil && (l == who+need || need == "r-x" && l == who+"rwx") {
				found = true
			}
		}
		// getfacl shows the mask as the group bits: they must let the rights through
		if !found || need == "rwx" && st.Mode().Perm()&0070 != 0070 {
			return false
		}
	}
	return true
}

func apiShareRights(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name string }
	if !decode(w, r, &req) {
		return
	}
	for _, sh := range readState().Shares {
		if sh.Name != req.Name {
			continue
		}
		if _, err := os.Stat(sh.Path); err != nil {
			fail(w, 400, "folder not found")
			return
		}
		ok(w, startJobFunc("Set rights "+sh.Name, func(j *Job) error {
			_, n, err := rightsTree(sh.Path, 0)
			j.line(fmt.Sprintf("%d files and folders", n))
			return err
		}))
		return
	}
	fail(w, 400, "share not found")
}

// migrateShares runs once after the update that brought ACLs: shares made before it get
// the right rights. Shares without a list of people were open for all users; they now get
// that list written out, because an empty list means nobody.
func migrateShares() {
	if readState().ShareRights >= 1 {
		return
	}
	names := []string{}
	for _, u := range nasUsers() {
		names = append(names, u.Name)
	}
	withState(func(s *State) error {
		for i := range s.Shares {
			x := &s.Shares[i]
			if x.SMB && !x.Guest && len(x.ReadUsers) == 0 && len(x.WriteUsers) == 0 {
				x.ReadUsers = append([]string{}, names...)
			}
		}
		s.ShareRights = 1
		return nil
	})
	shares := readState().Shares
	if len(shares) == 0 {
		return
	}
	applyShares()
	startJobFunc("Set rights of shared folders", func(j *Job) error {
		for _, sh := range shares {
			if _, err := os.Stat(sh.Path); err != nil {
				continue
			}
			_, n, err := rightsTree(sh.Path, 0)
			j.line(fmt.Sprintf("%s: %d files and folders", sh.Name, n))
			if err != nil {
				j.line("ERROR: " + err.Error())
			}
		}
		return nil
	})
}
