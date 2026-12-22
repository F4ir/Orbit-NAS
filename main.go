package main

import (
	"bufio"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

//go:embed web
var webFS embed.FS

var (
	Version = "1.0.1"
	dataDir = "/var/lib/nasos"
)

const usage = `NAS web interface

  nasos                 start the web interface (as a service)
  nasos reset-admin     forgot your password? removes the admin account,
                        the next visit to the web page asks for a new one
  nasos set-password    a new password for the admin (and Linux, when they are the same)
  nasos screen on|off   on: no login on the screen of the NAS itself
  nasos version         show the version
  nasos rollback        go back to the version before the last update
`

func main() {
	addr := flag.String("addr", ":80", "http listen address")
	tlsAddr := flag.String("tls", ":443", "https listen address (empty = off)")
	flag.StringVar(&dataDir, "data", dataDir, "data directory")
	dev := flag.Bool("dev", false, "dev mode: serve ./web from disk")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()

	switch flag.Arg(0) {
	case "version":
		fmt.Println(Version)
		return
	case "reset-admin":
		loadState()
		for _, a := range readState().Admins {
			adminSMBRemove(a)
		}
		if err := withState(func(s *State) error { s.Admins = nil; return nil }); err != nil {
			log.Fatal(err)
		}
		applyShares()
		os.Remove(sessPath())
		// the running service keeps the state in memory: restart it
		exec.Command("systemctl", "try-restart", "nasos").Run()
		fmt.Println("Admin account removed. Open the web page to create a new one.")
		fmt.Println("Your pools, shares, users and apps are not touched.")
		return
	case "set-password": // reads the new password from stdin, for the screen of the NAS
		loadState()
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		msg, err := setPasswordCLI(strings.TrimRight(line, "\r\n"))
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		exec.Command("systemctl", "try-restart", "nasos").Run()
		fmt.Println(msg)
		return
	case "screen":
		if a := flag.Arg(1); a != "on" && a != "off" {
			flag.Usage()
			os.Exit(2)
		}
		if err := setNoLogin(flag.Arg(1) == "on"); err != nil {
			log.Fatal(err)
		}
		return
	case "rollback":
		if err := rollback(); err != nil {
			log.Fatal(err)
		}
		exec.Command("systemctl", "try-restart", "nasos").Run()
		fmt.Println("The previous version is back.")
		return
	case "":
	default:
		flag.Usage()
		os.Exit(2)
	}

	if err := os.MkdirAll(dataDir, 0700); err != nil {
		log.Fatal(err)
	}
	loadState()
	loadSessions()
	setFlags := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })
	if st := readState().Settings; true {
		if !setFlags["addr"] && st.HTTPPort > 0 {
			*addr = fmt.Sprintf(":%d", st.HTTPPort)
		}
		if !setFlags["tls"] && st.HTTPSPort > 0 {
			*tlsAddr = fmt.Sprintf(":%d", st.HTTPSPort)
		}
	}
	go applySpindown()
	if !*dev {
		go protectMounts()
	}

	mux := http.NewServeMux()
	registerAPI(mux)

	var static http.Handler
	if *dev {
		static = http.FileServer(http.Dir("web"))
	} else {
		sub, _ := fs.Sub(webFS, "web")
		static = http.FileServer(http.FS(sub))
	}
	mux.Handle("/", noCache(static))

	loadActivity()
	go statsLoop()
	go snapshotLoop()
	go updateLoop()
	go appUpdateLoop()
	if !*dev {
		go migrateShares()
		go fixBins()
		go backupLoop()
		go alertLoop()
		go diskHistoryLoop()
		go upsLoop()
		go backupTaskLoop()
		go runningLoop()
		go applyQuotas()
		go func() { time.Sleep(5 * time.Second); applyISCSI() }() // after the pools
		// a new version can write the Samba settings better: use them right after an update
		go func() {
			if b, err := os.ReadFile("/etc/samba/smb.conf"); err == nil && strings.HasPrefix(string(b), "# Managed by the NAS") && string(b) != smbConf(readState()) {
				applyShares()
			}
		}()
	}
	go recycleLoop()
	go powerPlanLoop()
	if *dev && os.Getenv("ORBIT_FILES_ROOT") != "" {
		filesRoot = os.Getenv("ORBIT_FILES_ROOT") // only for testing
	}
	go shareServer()
	stopOldTunnels()
	restartTunnel()

	handler := securityHeaders(mux)
	if *tlsAddr != "" {
		go func() {
			if err := serveTLS(*tlsAddr, handler); err != nil {
				log.Printf("https not available: %v", err)
			}
		}()
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpsRedirect(*tlsAddr, handler),
		ReadHeaderTimeout: 10 * time.Second,
	}
	l, used, err := listenWeb(*addr, ":80", ":8080", ":8090")
	if err != nil {
		log.Fatal(err)
	}
	// the screen of the NAS shows the address with this port
	os.WriteFile("/run/orbit-web", []byte(used[strings.LastIndex(used, ":")+1:]+"\n"), 0644)
	log.Printf("nasos %s listening on %s (https %s)", Version, used, *tlsAddr)
	log.Fatal(srv.Serve(l))
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		h.ServeHTTP(w, r)
	})
}
