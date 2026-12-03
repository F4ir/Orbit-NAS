package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceStanza(t *testing.T) {
	in := "source /etc/network/interfaces.d/*\n\nauto lo\niface lo inet loopback\n\n# The primary network interface\nallow-hotplug enp0s2\niface enp0s2 inet dhcp\n\tmetric 5\niface enp0s2 inet6 auto\n\nauto eth1\niface eth1 inet static\n\taddress 10.1.1.1/24\n"
	out := replaceStanza(in, "enp0s2", ifupdownStanza("enp0s2", false, "192.168.1.5/24", "192.168.1.1", []string{"1.1.1.1", "9.9.9.9"}, 9000))
	for _, want := range []string{"allow-hotplug enp0s2", "iface enp0s2 inet static\n\taddress 192.168.1.5/24\n\tgateway 192.168.1.1\n\tdns-nameservers 1.1.1.1 9.9.9.9\n\tmtu 9000\niface enp0s2 inet6 auto", "iface lo inet loopback", "iface eth1 inet static\n\taddress 10.1.1.1/24", "source /etc"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "metric 5") || strings.Contains(out, "inet dhcp") {
		t.Error("the old setup is still there:\n" + out)
	}
	// and back to DHCP: again and again gives the same
	b := replaceStanza(out, "enp0s2", ifupdownStanza("enp0s2", true, "", "", nil, 0))
	if !strings.Contains(b, "iface enp0s2 inet dhcp\niface enp0s2 inet6 auto") || strings.Contains(b, "192.168.1.5") || replaceStanza(b, "enp0s2", ifupdownStanza("enp0s2", true, "", "", nil, 0)) != b {
		t.Error(b)
	}
}

func TestIfupdownFile(t *testing.T) {
	old := netInterfaces
	netInterfaces = filepath.Join(t.TempDir(), "interfaces")
	defer func() { netInterfaces = old }()
	if ifupdownFile("eth0") != "" {
		t.Error("no file")
	}
	os.Mkdir(netInterfaces+".d", 0755)
	os.WriteFile(netInterfaces, []byte("iface lo inet loopback\n# iface eth0 inet dhcp\niface eth01 inet dhcp\n"), 0644)
	if ifupdownFile("eth0") != "" {
		t.Error("a comment or another port is not eth0")
	}
	f := filepath.Join(netInterfaces+".d", "eth0")
	os.WriteFile(f, []byte("auto eth0\niface eth0 inet dhcp\n"), 0644)
	if ifupdownFile("eth0") != f {
		t.Error("not found")
	}
}
