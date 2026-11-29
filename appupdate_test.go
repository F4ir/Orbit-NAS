package main

import "testing"

func TestParseRef(t *testing.T) {
	cases := map[string]imageRef{
		"nginx":                               {"registry-1.docker.io", "library/nginx", "latest"},
		"nginx:alpine":                        {"registry-1.docker.io", "library/nginx", "alpine"},
		"louislam/uptime-kuma:1":              {"registry-1.docker.io", "louislam/uptime-kuma", "1"},
		"lscr.io/linuxserver/jellyfin:latest": {"ghcr.io", "linuxserver/jellyfin", "latest"},
		"ghcr.io/immich-app/immich-server:release": {"ghcr.io", "immich-app/immich-server", "release"},
		"localhost:5000/app":                       {"localhost:5000", "app", "latest"},
	}
	for in, want := range cases {
		got, ok := parseRef(in)
		if !ok || got != want {
			t.Errorf("%s: got %+v want %+v", in, got, want)
		}
	}
	if _, ok := parseRef("nginx@sha256:abc"); ok {
		t.Error("digest refs must be skipped")
	}
}

// Live check against the real registries (skipped with -short).
func TestRemoteDigest(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	for _, im := range []string{"louislam/uptime-kuma:1", "lscr.io/linuxserver/jellyfin:latest", "ghcr.io/esphome/esphome:latest"} {
		r, _ := parseRef(im)
		d, err := remoteDigest(r)
		if err != nil || len(d) < 70 {
			t.Errorf("%s: %v %q", im, err, d)
		}
	}
}
