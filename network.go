package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type NetIf struct {
	Name    string   `json:"name"`
	MAC     string   `json:"mac"`
	Up      bool     `json:"up"`
	Speed   int      `json:"speed"`
	MTU     int      `json:"mtu"`
	Addrs   []string `json:"addrs"`
	DHCP    bool     `json:"dhcp"`
	Gateway string   `json:"gateway"`
	DNS     []string `json:"dns"`
	Managed bool     `json:"managed"` // config written by us
}

const netDir = "/etc/systemd/network"
const cloudNetCfg = "/etc/cloud/cloud.cfg.d/99-nasos-network.cfg"

func physicalIfs() []string {
	var out []string
	ents, _ := os.ReadDir("/sys/class/net")
	for _, e := range ents {
		n := e.Name()
		if _, err := os.Stat("/sys/class/net/" + n + "/device"); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func readIfs() []NetIf {
	o, _ := run(5*time.Second, "ip", "-j", "addr")
	var raw []struct {
		Ifname    string   `json:"ifname"`
		Address   string   `json:"address"`
		Operstate string   `json:"operstate"`
		Flags     []string `json:"flags"`
		AddrInfo  []struct {
			Family    string `json:"family"`
			Local     string `json:"local"`
			Prefixlen int    `json:"prefixlen"`
			Dynamic   bool   `json:"dynamic"`
			Scope     string `json:"scope"`
		} `json:"addr_info"`
	}
	json.Unmarshal([]byte(o), &raw)
	ro, _ := run(5*time.Second, "ip", "-j", "-4", "route", "show", "default")
	var routes []struct {
		Gateway string `json:"gateway"`
		Dev     string `json:"dev"`
	}
	json.Unmarshal([]byte(ro), &routes)
	dns := readDNS()
	phys := map[string]bool{}
	for _, p := range physicalIfs() {
		phys[p] = true
	}
	if len(phys) == 0 || !features().Network {
		// in a container the network card is virtual (veth): show those too
		for _, r := range raw {
			n := r.Ifname
			if !virtualIf(n) {
				phys[n] = true
			}
		}
	}
	out := []NetIf{}
	for _, r := range raw {
		if !phys[r.Ifname] {
			continue
		}
		i := NetIf{Name: r.Ifname, MAC: r.Address, Up: r.Operstate == "UP", DNS: dns}
		mb, _ := os.ReadFile("/sys/class/net/" + r.Ifname + "/mtu")
		fmt.Sscanf(strings.TrimSpace(string(mb)), "%d", &i.MTU)
		sb, _ := os.ReadFile("/sys/class/net/" + r.Ifname + "/speed")
		fmt.Sscanf(strings.TrimSpace(string(sb)), "%d", &i.Speed)
		for _, a := range r.AddrInfo {
			if a.Family == "inet" || (a.Family == "inet6" && a.Scope == "global") {
				i.Addrs = append(i.Addrs, fmt.Sprintf("%s/%d", a.Local, a.Prefixlen))
				if a.Family == "inet" && a.Dynamic {
					i.DHCP = true
				}
			}
		}
		for _, rt := range routes {
			if rt.Dev == r.Ifname {
				i.Gateway = rt.Gateway
			}
		}
		if _, err := os.Stat(filepath.Join(netDir, "10-nasos-"+r.Ifname+".network")); err == nil {
			i.Managed = true
		}
		out = append(out, i)
	}
	return out
}

func readDNS() []string {
	o, err := run(5*time.Second, "resolvectl", "dns")
	var out []string
	if err == nil {
		for _, l := range strings.Split(o, "\n") {
			if i := strings.Index(l, ":"); i > 0 {
				for _, f := range strings.Fields(l[i+1:]) {
					if net.ParseIP(f) != nil {
						out = append(out, f)
					}
				}
			}
		}
	}
	if len(out) == 0 {
		b, _ := os.ReadFile("/etc/resolv.conf")
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "nameserver ") {
				out = append(out, strings.TrimSpace(l[11:]))
			}
		}
	}
	seen := map[string]bool{}
	var uniq []string
	for _, d := range out {
		if !seen[d] {
			seen[d] = true
			uniq = append(uniq, d)
		}
	}
	return uniq
}

var (
	netMu      sync.Mutex
	netPending *pendingNet
)

type pendingNet struct {
	Iface    string            `json:"iface"`
	Deadline int64             `json:"deadline"`
	NewIP    string            `json:"newIp"`
	backup   map[string][]byte // file -> old content (nil = did not exist)
	ifupdown bool              // set up by ifupdown, not by networkd
	timer    *time.Timer
}

func apiNetwork(w http.ResponseWriter, r *http.Request) {
	netMu.Lock()
	p := netPending
	netMu.Unlock()
	ok(w, map[string]any{"ifs": readIfs(), "pending": p, "hostname": hostname()})
}

var reCIDR = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}/\d{1,2}$`)

func apiNetworkSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action  string   `json:"action"` // apply, confirm, revert
		Iface   string   `json:"iface"`
		DHCP    bool     `json:"dhcp"`
		Address string   `json:"address"` // 192.168.1.10/24
		Gateway string   `json:"gateway"`
		DNS     []string `json:"dns"`
		MTU     int      `json:"mtu"`
	}
	if !decode(w, r, &req) {
		return
	}
	netMu.Lock()
	defer netMu.Unlock()
	switch req.Action {
	case "confirm":
		if netPending != nil {
			netPending.timer.Stop()
			netPending = nil
		}
		ok(w, nil)
		return
	case "revert":
		if netPending != nil {
			netPending.timer.Stop()
			revertNet(netPending)
			netPending = nil
		}
		ok(w, nil)
		return
	}
	if netPending != nil {
		fail(w, 400, "confirm or undo the last change first")
		return
	}
	valid := false
	for _, p := range physicalIfs() {
		if p == req.Iface {
			valid = true
		}
	}
	if !valid {
		fail(w, 400, "unknown network port")
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Managed by the NAS web interface\n[Match]\nName=%s\n\n[Network]\n", req.Iface)
	newIP := ""
	if req.DHCP {
		b.WriteString("DHCP=yes\n")
	} else {
		if !reCIDR.MatchString(req.Address) {
			fail(w, 400, "address must look like 192.168.1.10/24")
			return
		}
		ip, ipn, err := net.ParseCIDR(req.Address)
		if err != nil || ip.IsLoopback() || ip.IsMulticast() || ip.IsUnspecified() || !hostAddr(ip, ipn) {
			fail(w, 400, "bad address")
			return
		}
		newIP = ip.String()
		if net.ParseIP(req.Gateway) == nil {
			fail(w, 400, "bad gateway")
			return
		}
		if gw := net.ParseIP(req.Gateway); !ipn.Contains(gw) || gw.Equal(ip) {
			fail(w, 400, "the gateway must be in the same network as the address")
			return
		}
		fmt.Fprintf(&b, "Address=%s\nGateway=%s\n", req.Address, req.Gateway)
	}
	var dns []string
	for _, d := range req.DNS {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if net.ParseIP(d) == nil {
			fail(w, 400, "bad DNS server "+d)
			return
		}
		fmt.Fprintf(&b, "DNS=%s\n", d)
		dns = append(dns, d)
	}
	if req.MTU != 0 {
		if req.MTU < 576 || req.MTU > 9216 {
			fail(w, 400, "MTU must be 576-9216")
			return
		}
		fmt.Fprintf(&b, "\n[Link]\nMTUBytes=%d\n", req.MTU)
	}
	if req.DHCP && len(dns) > 0 {
		b.WriteString("\n[DHCPv4]\nUseDNS=no\n")
	}

	p := &pendingNet{Iface: req.Iface, NewIP: newIP, backup: map[string][]byte{}}
	target := filepath.Join(netDir, "10-nasos-"+req.Iface+".network")
	keep := func(f string) {
		if _, done := p.backup[f]; done {
			return
		}
		old, err := os.ReadFile(f)
		if err != nil {
			p.backup[f] = nil
		} else {
			p.backup[f] = old
		}
	}
	keep(target)
	if file := ifupdownFile(req.Iface); file != "" {
		p.ifupdown = true
		old, err := os.ReadFile(file)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		if !req.DHCP && len(dns) == 0 {
			dns = readDNS() // a fixed address without DNS: keep the ones in use
		}
		files := map[string][]byte{
			file:   []byte(replaceStanza(string(old), req.Iface, ifupdownStanza(req.Iface, req.DHCP, req.Address, req.Gateway, dns, req.MTU))),
			target: nil, // from an older Orbit that used networkd here too
		}
		switch {
		case !req.DHCP:
			files[resolvConf], files[resolvHead] = nameservers(dns), nil
		case len(dns) > 0:
			files[resolvHead] = nameservers(dns)
		default:
			files[resolvHead] = nil
		}
		for f := range files {
			keep(f)
		}
		go func() {
			time.Sleep(time.Second) // let the response go out first
			ifupdownApply(req.Iface, files)
		}()
		startNetTimer(p)
		ok(w, p)
		return
	}
	keep(cloudNetCfg)
	// netplan (cloud images) would fight with us; move its files away
	np, _ := filepath.Glob("/etc/netplan/*.yaml")
	for _, f := range np {
		keep(f)
	}
	os.MkdirAll(netDir, 0755)
	if err := os.WriteFile(target, []byte(b.String()), 0644); err != nil {
		fail(w, 500, err.Error())
		return
	}
	for _, f := range np {
		os.Rename(f, f+".bak-nasos")
	}
	if len(np) > 0 {
		os.MkdirAll("/etc/cloud/cloud.cfg.d", 0755)
		os.WriteFile(cloudNetCfg, []byte("network: {config: disabled}\n"), 0644)
		run(30*time.Second, "netplan", "generate")
	}
	run(10*time.Second, "systemctl", "enable", "systemd-networkd")
	go func() {
		time.Sleep(time.Second) // let the response go out first
		run(30*time.Second, "networkctl", "reload")
		run(30*time.Second, "networkctl", "reconfigure", req.Iface)
	}()
	startNetTimer(p)
	ok(w, p)
}

// startNetTimer puts the old setup back when the change is not confirmed (netMu is held).
func startNetTimer(p *pendingNet) {
	p.Deadline = time.Now().Add(90 * time.Second).Unix()
	p.timer = time.AfterFunc(90*time.Second, func() {
		netMu.Lock()
		defer netMu.Unlock()
		if netPending == p {
			revertNet(p)
			netPending = nil
		}
	})
	netPending = p
}

func revertNet(p *pendingNet) {
	if p.ifupdown {
		ifupdownApply(p.Iface, p.backup)
		return
	}
	for f, old := range p.backup {
		if old == nil {
			os.Remove(f)
		} else {
			os.WriteFile(f, old, 0644)
			os.Remove(f + ".bak-nasos")
		}
	}
	run(30*time.Second, "netplan", "generate")
	run(30*time.Second, "networkctl", "reload")
	run(30*time.Second, "networkctl", "reconfigure", p.Iface)
}

// hostAddr is false for the first and last address of a network: those are for the network itself.
func hostAddr(ip net.IP, n *net.IPNet) bool {
	v4, ones := ip.To4(), 0
	if v4 == nil {
		return true
	}
	if ones, _ = n.Mask.Size(); ones >= 31 {
		return true
	}
	zero, full := true, true
	for i := range v4 {
		host := v4[i] &^ n.Mask[i]
		if host != 0 {
			zero = false
		}
		if host != ^n.Mask[i] {
			full = false
		}
	}
	return !zero && !full
}
