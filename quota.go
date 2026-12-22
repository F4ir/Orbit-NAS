package main

import (
	"net/http"
	"os/user"
	"strconv"
	"strings"
	"time"
)

// How much space each person uses and may use (ZFS user quota). ZFS counts per dataset, so
// the limit is set on every dataset that has a shared folder on it.

type UserSpace struct {
	Used  int64 `json:"used"`
	Limit int64 `json:"limit"` // 0 = no limit
}

// shareDatasets are the datasets below the shared folders.
func shareDatasets() []string {
	var out []string
	if !zfsAvailable() {
		return out
	}
	for _, s := range readState().Shares {
		if mountGone(s.Path) || !exists(s.Path) {
			continue
		}
		o, err := run(10*time.Second, "zfs", "list", "-H", "-o", "name", "-t", "filesystem", s.Path)
		if err == nil && !strings.Contains(o, "\n") && !has(out, o) {
			out = append(out, o)
		}
	}
	return out
}

// applyQuotas sets the limits again: after a change, and for a new share on another dataset.
func applyQuotas() error {
	q := readState().Quotas
	if len(q) == 0 {
		return nil
	}
	var bad error
	for _, ds := range shareDatasets() {
		args := []string{"set"}
		for name, limit := range q {
			if u, err := user.Lookup(name); err == nil {
				args = append(args, "userquota@"+u.Uid+"="+strconv.FormatInt(limit, 10))
			}
		}
		if len(args) > 1 {
			if o, err := run(30*time.Second, "zfs", append(args, ds)...); err != nil {
				bad = errPlain(plainZFS(o))
			}
		}
	}
	return bad
}

// setQuota changes the limit of one person. 0 takes it away.
func setQuota(name string, limit int64) error {
	err := withState(func(s *State) error {
		if s.Quotas == nil {
			s.Quotas = map[string]int64{}
		}
		if limit <= 0 {
			delete(s.Quotas, name)
		} else {
			s.Quotas[name] = limit
		}
		return nil
	})
	if err != nil {
		return err
	}
	if limit > 0 {
		return applyQuotas()
	}
	if u, err := user.Lookup(name); err == nil {
		for _, ds := range listDatasets() { // also where a share was before
			run(20*time.Second, "zfs", "set", "userquota@"+u.Uid+"=none", ds.Name)
		}
	}
	return nil
}

func apiQuota(w http.ResponseWriter, r *http.Request) {
	out := map[string]*UserSpace{}
	ids := map[string]string{}
	q := readState().Quotas
	for _, u := range nasUsers() {
		out[u.Name] = &UserSpace{Limit: q[u.Name]}
		ids[u.UID] = u.Name
	}
	sets := shareDatasets()
	for _, ds := range sets {
		o, err := run(20*time.Second, "zfs", "userspace", "-Hpn", "-o", "name,used", "-t", "posixuser", ds)
		if err != nil {
			continue
		}
		for _, l := range strings.Split(o, "\n") {
			f := strings.Fields(l)
			if len(f) == 2 && ids[f[0]] != "" {
				out[ids[f[0]]].Used += atoi64(f[1])
			}
		}
	}
	ok(w, map[string]any{"supported": len(sets) > 0, "users": out})
}

type errPlain string

func (e errPlain) Error() string { return string(e) }
