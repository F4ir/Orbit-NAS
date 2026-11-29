package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Share links from the internet: a Cloudflare tunnel that only reaches a small
// web server with the /s/<token> links. The Orbit web page itself stays private
// and no router port has to be opened.

const shareAddr = "127.0.0.1:8790"

var (
	tunMu     sync.Mutex
	tunGen    int
	tunCmd    *exec.Cmd
	tunURL    string
	tunStatus = "off" // off, starting, online, error
	tunErr    string
	reQuick   = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)
)

// shareServer serves only the share links, for the tunnel.
func shareServer() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /s/", publicLink)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Nothing here. Ask for a new link.", 404)
	})
	srv := &http.Server{Addr: shareAddr, Handler: securityHeaders(mux), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Printf("share server: %v", err)
	}
}

func cloudflaredPath() string { return filepath.Join(dataDir, "cloudflared") }

// ensureCloudflared downloads the official cloudflared program once.
func ensureCloudflared() error {
	p := cloudflaredPath()
	if exists(p) {
		return nil
	}
	url := "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-" + runtime.GOARCH
	c := &http.Client{Timeout: 5 * time.Minute}
	resp, err := c.Get(url)
	if err != nil {
		return fmt.Errorf("download of cloudflared failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download of cloudflared failed: %s", resp.Status)
	}
	tmp := p + ".download"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("download of cloudflared failed: %v", err)
	}
	f.Close()
	if _, err := run(30*time.Second, tmp, "--version"); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("cloudflared does not run here: %v", err)
	}
	return os.Rename(tmp, p)
}

func tunAlive(gen int) bool {
	tunMu.Lock()
	defer tunMu.Unlock()
	return gen == tunGen
}

func tunSet(gen int, status, url, errText string) {
	tunMu.Lock()
	defer tunMu.Unlock()
	if gen == tunGen {
		tunStatus, tunURL, tunErr = status, url, errText
	}
}

// restartTunnel stops the running tunnel and starts it again when turned on.
func restartTunnel() {
	s := readState().Settings
	tunMu.Lock()
	tunGen++
	gen := tunGen
	if tunCmd != nil && tunCmd.Process != nil {
		tunCmd.Process.Kill()
	}
	tunCmd, tunURL, tunErr = nil, "", ""
	if !s.ShareOnline {
		tunStatus = "off"
		tunMu.Unlock()
		return
	}
	tunStatus = "starting"
	tunMu.Unlock()
	go func() {
		wait := 10 * time.Second
		for tunAlive(gen) {
			start := time.Now()
			err := runTunnel(gen, s)
			if !tunAlive(gen) {
				return
			}
			msg := "the tunnel stopped"
			if err != nil {
				msg = err.Error()
			}
			tunSet(gen, "error", "", msg)
			if time.Since(start) > 5*time.Minute {
				wait = 10 * time.Second
			}
			time.Sleep(wait)
			if wait < 5*time.Minute {
				wait *= 2
			}
			tunSet(gen, "starting", "", "")
		}
	}()
}

func runTunnel(gen int, s Settings) error {
	if err := ensureCloudflared(); err != nil {
		return err
	}
	args := []string{"tunnel", "--no-autoupdate"}
	own := s.ShareToken != ""
	if own {
		args = append(args, "run", "--token", s.ShareToken)
	} else {
		args = append(args, "--url", "http://"+shareAddr)
	}
	cmd := exec.Command(cloudflaredPath(), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	out, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	cmd.Stdout = cmd.Stderr
	tunMu.Lock()
	if gen != tunGen {
		tunMu.Unlock()
		return nil
	}
	if err := cmd.Start(); err != nil {
		tunMu.Unlock()
		return err
	}
	tunCmd = cmd
	tunMu.Unlock()

	url := ""
	if own {
		url = "https://" + s.ShareHost
	}
	last := ""
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		line := sc.Text()
		if strings.Contains(line, " ERR ") {
			last = line
		}
		if m := quickURL(line); !own && url == "" && m != "" {
			url = m
		}
		if url != "" && strings.Contains(line, "Registered tunnel connection") {
			tunSet(gen, "online", url, "")
		}
	}
	err = cmd.Wait()
	if last != "" {
		if i := strings.Index(last, " ERR "); i >= 0 {
			last = strings.TrimSpace(last[i+5:])
		}
		return fmt.Errorf("%s", last)
	}
	return err
}

// quickURL finds the address of a quick tunnel in a cloudflared log line.
func quickURL(line string) string {
	if m := reQuick.FindString(line); m != "https://api.trycloudflare.com" {
		return m
	}
	return ""
}

// stopOldTunnels ends tunnels left behind by an earlier Orbit run.
func stopOldTunnels() {
	run(5*time.Second, "pkill", "-f", "^"+regexp.QuoteMeta(cloudflaredPath())+" tunnel")
}

// shareBase is the internet address for share links, or "" when there is none.
func shareBase() string {
	tunMu.Lock()
	defer tunMu.Unlock()
	if tunStatus == "online" {
		return tunURL
	}
	return ""
}

func apiShareOnline(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var req struct {
			On    bool    `json:"on"`
			Own   bool    `json:"own"`
			Token *string `json:"token"`
			Host  string  `json:"host"`
		}
		if !decode(w, r, &req) {
			return
		}
		host := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(req.Host), "https://"), "http://"), "/")
		err := withState(func(s *State) error {
			if req.Own {
				if req.Token != nil && strings.TrimSpace(*req.Token) != "" {
					s.Settings.ShareToken = strings.TrimSpace(*req.Token)
				}
				if s.Settings.ShareToken == "" || host == "" || hasCtl(host) || strings.ContainsAny(host, "/ ") {
					return fmt.Errorf("fill in the tunnel token and the address")
				}
				s.Settings.ShareHost = host
			} else {
				s.Settings.ShareToken, s.Settings.ShareHost = "", ""
			}
			s.Settings.ShareOnline = req.On
			return nil
		})
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		restartTunnel()
	}
	s := readState().Settings
	tunMu.Lock()
	defer tunMu.Unlock()
	ok(w, map[string]any{"on": s.ShareOnline, "own": s.ShareToken != "", "host": s.ShareHost,
		"status": tunStatus, "url": tunURL, "error": tunErr})
}
