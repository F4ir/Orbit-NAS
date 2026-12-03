package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A Debian that was installed with its own installer (also the Orbit ISO) sets up the
// network with ifupdown: /etc/network/interfaces. There Orbit changes that file. A second
// network program next to it would fight over the address.

const (
	resolvConf = "/etc/resolv.conf"
	resolvHead = "/etc/resolv.conf.head" // dhcpcd puts this above its own DNS servers
)

var netInterfaces = "/etc/network/interfaces"

// ifupdownFile is the file that sets up the port, or "" when ifupdown does not do that.
func ifupdownFile(iface string) string {
	re := regexp.MustCompile(`(?m)^[ \t]*iface[ \t]+` + regexp.QuoteMeta(iface) + `[ \t]+inet[ \t]`)
	more, _ := filepath.Glob(netInterfaces + ".d/*")
	for _, f := range append([]string{netInterfaces}, more...) {
		if b, err := os.ReadFile(f); err == nil && re.Match(b) {
			return f
		}
	}
	return ""
}

// replaceStanza puts the new lines in the place of "iface <port> inet ..." and leaves the rest alone.
func replaceStanza(content, iface, stanza string) string {
	var out []string
	inside := false
	for _, l := range strings.Split(content, "\n") {
		f := strings.Fields(l)
		if len(f) > 0 {
			switch {
			case len(f) >= 3 && f[0] == "iface" && f[1] == iface && f[2] == "inet":
				inside = true
				out = append(out, strings.TrimRight(stanza, "\n"))
				continue
			case f[0] == "iface" || f[0] == "auto" || f[0] == "mapping" || f[0] == "source" || f[0] == "source-directory" || strings.HasPrefix(f[0], "allow-") || strings.HasPrefix(f[0], "no-"):
				inside = false
			}
		} else if inside {
			inside = false // an empty line ends it too
		}
		if !inside {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// ifupdownStanza is the new setup of a port.
func ifupdownStanza(iface string, dhcp bool, address, gateway string, dns []string, mtu int) string {
	var b strings.Builder
	if dhcp {
		fmt.Fprintf(&b, "iface %s inet dhcp\n", iface)
		if mtu != 0 {
			fmt.Fprintf(&b, "\tpre-up ip link set dev %s mtu %d\n", iface, mtu)
		}
	} else {
		fmt.Fprintf(&b, "iface %s inet static\n\taddress %s\n\tgateway %s\n", iface, address, gateway)
		if len(dns) > 0 {
			fmt.Fprintf(&b, "\tdns-nameservers %s\n", strings.Join(dns, " "))
		}
		if mtu != 0 {
			fmt.Fprintf(&b, "\tmtu %d\n", mtu)
		}
	}
	return b.String()
}

func nameservers(dns []string) []byte {
	s := "# Managed by the NAS web interface\n"
	for _, d := range dns {
		s += "nameserver " + d + "\n"
	}
	return []byte(s)
}

// ifupdownApply writes the files (nil = remove) between taking the port down and up again.
// "ifdown" must see the old setup: it stops the DHCP program that belongs to it.
func ifupdownApply(iface string, files map[string][]byte) {
	run(40*time.Second, "ifdown", "--force", iface)
	later := map[string][]byte{}
	for f, b := range files {
		if f == resolvConf { // stopping DHCP changes it again, so it goes last
			later[f] = b
		} else {
			putFile(f, b)
		}
	}
	// without our file for networkd there is nothing left for it to do here
	if left, _ := filepath.Glob(netDir + "/*.network"); len(left) == 0 {
		run(20*time.Second, "systemctl", "disable", "--now", "systemd-networkd.socket", "systemd-networkd")
	}
	run(10*time.Second, "ip", "addr", "flush", "dev", iface, "scope", "global")
	run(60*time.Second, "ifup", "--force", iface)
	for f, b := range later {
		putFile(f, b)
	}
}

func putFile(f string, b []byte) {
	if b == nil {
		os.Remove(f)
		return
	}
	if st, err := os.Lstat(f); err == nil && st.Mode()&os.ModeSymlink != 0 {
		os.WriteFile(f, b, 0644) // keep the link
		return
	}
	writeFileAtomic(f, b, 0644)
}
