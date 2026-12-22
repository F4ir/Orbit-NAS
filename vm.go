package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Virtual machines with KVM/QEMU through libvirt (virsh / virt-install).
// Off by default: the admin turns it on, then the packages are installed.

var vmPackages = []string{"qemu-system-x86", "qemu-utils", "libvirt-daemon-system", "libvirt-clients", "virtinst", "ovmf", "swtpm", "swtpm-tools", "pciutils", "usbutils"}

var reVirtSize = regexp.MustCompile(`"virtual-size":\s*(\d+)`)
var reVMIPv4 = regexp.MustCompile(`ipv4\s+(\d+\.\d+\.\d+\.\d+)`)
var reVMName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,40}$`)

type VM struct {
	Name      string   `json:"name"`
	State     string   `json:"state"` // running, shut off, paused, ...
	CPUs      int      `json:"cpus"`
	MemoryMB  int      `json:"memoryMB"`
	Autostart bool     `json:"autostart"`
	Disks     []VMDisk `json:"disks"`
	VNC       int      `json:"vnc"`
	IPs       []string `json:"ips"`
}

type VMDisk struct {
	Device string `json:"device"` // disk, cdrom
	Target string `json:"target"`
	Source string `json:"source"`
	Size   int64  `json:"size"`
}

func kvmAvailable() bool {
	_, err := os.Stat("/dev/kvm")
	return err == nil
}

func virtInstalled() bool {
	_, err1 := os.Stat("/usr/bin/virsh")
	_, err2 := os.Stat("/usr/bin/virt-install")
	return err1 == nil && err2 == nil
}

func virsh(args ...string) (string, error) {
	return run(60*time.Second, "virsh", append([]string{"-c", "qemu:///system"}, args...)...)
}

// vmNetOn turns on the shared network of the VMs, also when libvirt was there before Orbit.
func vmNetOn() {
	virsh("net-autostart", "default")
	virsh("net-start", "default")
}

// plainVM: the errors of libvirt that people run into, in plain words.
func plainVM(o string) string {
	for _, t := range vmTexts {
		if strings.Contains(o, t[0]) {
			return t[1]
		}
	}
	return plainZFS(lastLines(o, 2))
}

var vmTexts = [][2]string{
	{"domain is not running", "the VM is off"},
	{"already active", "the VM is already on"},
	{"domain is already running", "the VM is already on"},
	{"annot allocate memory", "there is not enough free memory for this VM"},
	{"annot set up guest memory", "there is not enough free memory for this VM"},
	{"dataset does not exist", "this snapshot does not exist anymore"},
}

// tooBig: more memory than the NAS has.
func tooBig(memGB int) bool {
	total, _ := readMem()
	return total > 0 && uint64(memGB)<<30 > total
}

var vmCreating sync.Map

func listVMs() []VM {
	out := []VM{}
	names, err := virsh("list", "--all", "--name")
	if err != nil {
		return out
	}
	var list []string
	for _, n := range strings.Split(names, "\n") {
		if n = strings.TrimSpace(n); n != "" {
			list = append(list, n)
		}
	}
	// all VMs at the same time: each one needs a few slow virsh calls
	res := make([]VM, len(list))
	var wg sync.WaitGroup
	for i, n := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res[i] = vmInfo(n)
		}()
	}
	wg.Wait()
	out = append(out, res...)
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// vmInfo reads the state, disks and addresses of one VM.
func vmInfo(n string) VM {
	vm := VM{Name: n, Disks: []VMDisk{}, IPs: []string{}}
	if info, err := virsh("dominfo", n); err == nil {
		for _, l := range strings.Split(info, "\n") {
			k, v, ok := strings.Cut(l, ":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch strings.TrimSpace(k) {
			case "State":
				vm.State = v
			case "CPU(s)":
				vm.CPUs, _ = strconv.Atoi(v)
			case "Max memory":
				kb, _ := strconv.Atoi(strings.Fields(v + " 0")[0])
				vm.MemoryMB = kb / 1024
			case "Autostart":
				vm.Autostart = v == "enable"
			}
		}
	}
	if bl, err := virsh("domblklist", n, "--details"); err == nil {
		for i, l := range strings.Split(bl, "\n") {
			f := strings.Fields(l)
			if i < 2 || len(f) < 4 { // two header lines
				continue
			}
			d := VMDisk{Device: f[1], Target: f[2], Source: strings.Join(f[3:], " ")}
			if d.Source == "-" {
				d.Source = ""
			}
			if st, err := os.Stat(d.Source); err == nil && d.Device == "disk" {
				d.Size = st.Size()
				if o, err := run(10*time.Second, "qemu-img", "info", "--output=json", "-U", d.Source); err == nil {
					if m := reVirtSize.FindStringSubmatch(o); m != nil {
						d.Size = atoi64(m[1])
					}
				}
			}
			vm.Disks = append(vm.Disks, d)
		}
	}
	if vm.State == "running" {
		if d, err := virsh("vncdisplay", n); err == nil {
			if i := strings.LastIndex(d, ":"); i >= 0 {
				num, _ := strconv.Atoi(strings.TrimSpace(d[i+1:]))
				vm.VNC = 5900 + num
			}
		}
		for _, src := range []string{"agent", "lease"} {
			if a, err := virsh("domifaddr", n, "--source", src); err == nil {
				for _, m := range reVMIPv4.FindAllStringSubmatch(a, -1) {
					if !strings.HasPrefix(m[1], "127.") {
						vm.IPs = append(vm.IPs, m[1])
					}
				}
			}
			if len(vm.IPs) > 0 {
				break
			}
		}
	}
	return vm
}

// vmByName returns the VM, or an empty one.
func vmByName(name string) VM {
	for _, v := range listVMs() {
		if v.Name == name {
			return v
		}
	}
	return VM{}
}

func apiVMs(w http.ResponseWriter, r *http.Request) {
	inst := virtInstalled()
	active := false
	if inst {
		a, _ := run(5*time.Second, "systemctl", "is-active", "libvirtd")
		active = a == "active"
	}
	vms := []VM{}
	if inst && active {
		vms = listVMs()
	}
	ok(w, map[string]any{"kvm": kvmAvailable(), "installed": inst, "active": active, "vms": vms,
		"ifaces": physicalIfs(), "container": !features().Disks})
}

func apiVMEnable(w http.ResponseWriter, r *http.Request) {
	if !features().Disks {
		fail(w, 400, "virtual machines do not work in a container")
		return
	}
	j := startJob("Turn on virtual machines", func(j *Job) error {
		env := append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
		if err := j.execEnv(env, "", "apt-get", "update"); err != nil {
			return err
		}
		if err := j.execEnv(env, "", "apt-get", append([]string{"install", "-y", "--no-install-recommends"}, vmPackages...)...); err != nil {
			return err
		}
		j.exec("systemctl", "enable", "--now", "libvirtd")
		vmNetOn()
		return nil
	})
	ok(w, j)
}

type vmReq struct {
	Name    string `json:"name"`
	OS      string `json:"os"` // linux, windows11, windows, other
	CPUs    int    `json:"cpus"`
	MemGB   int    `json:"memGB"`
	DiskGB  int    `json:"diskGB"`
	Folder  string `json:"folder"`
	ISO     string `json:"iso"`
	Network string `json:"network"` // nat or lan:<iface>
	UEFI    bool   `json:"uefi"`
	Start   bool   `json:"start"`
}

func apiVMCreate(w http.ResponseWriter, r *http.Request) {
	var req vmReq
	if !decode(w, r, &req) {
		return
	}
	if !virtInstalled() {
		fail(w, 400, "turn on virtual machines first")
		return
	}
	if !reVMName.MatchString(req.Name) {
		fail(w, 400, "name: letters, numbers, - and _")
		return
	}
	for _, v := range listVMs() {
		if strings.EqualFold(v.Name, req.Name) {
			fail(w, 400, "a VM with this name exists")
			return
		}
	}
	if req.CPUs < 1 || req.CPUs > 128 || req.MemGB < 1 || req.MemGB > 1024 || req.DiskGB < 1 || req.DiskGB > 65536 {
		fail(w, 400, "check processors, memory and disk size")
		return
	}
	if tooBig(req.MemGB) {
		fail(w, 400, "the NAS does not have that much memory")
		return
	}
	folder := filepath.Clean(req.Folder)
	if mountGone(folder) {
		fail(w, 400, errPoolGone.Error())
		return
	}
	if !strings.HasPrefix(folder, "/mnt/") || hasCtl(folder) || strings.Contains(folder, ",") {
		fail(w, 400, "the folder must be on a pool or disk (under /mnt)")
		return
	}
	if _, err := os.Stat(folder); err != nil && !onDataDisk(folder) {
		fail(w, 400, "this folder would be on the system disk, is the pool connected?")
		return
	}
	iso := ""
	if req.ISO != "" {
		iso = filepath.Clean(req.ISO)
		if !strings.HasPrefix(iso, "/mnt/") || !strings.HasSuffix(strings.ToLower(iso), ".iso") || strings.Contains(iso, ",") {
			fail(w, 400, "choose an .iso file under /mnt")
			return
		}
		if _, err := os.Stat(iso); err != nil {
			fail(w, 400, "the ISO file was not found")
			return
		}
	}
	win := strings.HasPrefix(req.OS, "windows")
	bus, nic := "virtio", "virtio"
	if win { // Windows has no VirtIO drivers out of the box
		bus, nic = "sata", "e1000e"
	}
	netArg := "network=default,model=" + nic
	if strings.HasPrefix(req.Network, "lan:") {
		iface := strings.TrimPrefix(req.Network, "lan:")
		valid := false
		for _, p := range physicalIfs() {
			if p == iface {
				valid = true
			}
		}
		if !valid {
			fail(w, 400, "unknown network port")
			return
		}
		netArg = "type=direct,source=" + iface + ",source_mode=bridge,model=" + nic
	}
	dir := filepath.Join(folder, req.Name)
	if hasFiles(dir) { // the VM would mix with files that are already there
		fail(w, 400, "a folder with this name already has files in it")
		return
	}
	disk := filepath.Join(dir, "disk0.qcow2")
	args := []string{"--connect", "qemu:///system", "--name", req.Name, "--memory", strconv.Itoa(req.MemGB * 1024),
		"--vcpus", strconv.Itoa(req.CPUs), "--cpu", "host-passthrough",
		// the page says GB (1000-based, like disks are sold); virt-install wants GiB
		"--disk", fmt.Sprintf("path=%s,size=%.2f,format=qcow2,bus=%s", disk, float64(req.DiskGB)*1e9/(1<<30), bus),
		"--network", netArg, "--graphics", "vnc,listen=127.0.0.1", "--noautoconsole", "--wait", "0"}
	switch req.OS {
	case "windows11":
		args = append(args, "--osinfo", "win11", "--tpm", "emulator")
	case "windows":
		args = append(args, "--osinfo", "win10")
	case "linux":
		args = append(args, "--osinfo", "detect=on,require=off,name=linux2022")
	default:
		args = append(args, "--osinfo", "detect=on,require=off,name=generic")
	}
	if req.UEFI && req.OS != "windows11" {
		// without Secure Boot: many Linux ISOs are not signed and would only show the firmware menu
		args = append(args, "--boot", "uefi,firmware.feature0.name=secure-boot,firmware.feature0.enabled=no,firmware.feature1.name=enrolled-keys,firmware.feature1.enabled=no")
	}
	if iso != "" {
		// the ISO is taken out by itself after the first restart, so nobody forgets it
		args = append(args, "--cdrom", iso)
	} else {
		args = append(args, "--import")
	}
	if !req.Start {
		args = append(args, "--noreboot")
	}
	low := strings.ToLower(req.Name)
	if _, busy := vmCreating.LoadOrStore(low, true); busy {
		fail(w, 400, "a VM with this name exists")
		return
	}
	j := startJob("Create VM "+req.Name, func(j *Job) error {
		defer vmCreating.Delete(low)
		if strings.HasPrefix(netArg, "network=default") {
			vmNetOn()
		}
		makeVMDir(dir) // own ZFS dataset when on a pool, so the VM can have snapshots
		if err := j.exec("virt-install", args...); err != nil {
			return err
		}
		if !req.Start {
			virsh("destroy", req.Name)
		}
		return nil
	})
	ok(w, j)
}

func apiVMAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Action      string `json:"action"`
		DeleteDisks bool   `json:"deleteDisks"`
		CPUs        int    `json:"cpus"`
		MemGB       int    `json:"memGB"`
		ISO         string `json:"iso"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !reVMName.MatchString(req.Name) {
		fail(w, 400, "bad name")
		return
	}
	var o string
	var err error
	switch req.Action {
	case "start":
		o, err = virsh("start", req.Name)
		if err != nil && strings.Contains(o, "network 'default' is not active") {
			vmNetOn()
			o, err = virsh("start", req.Name)
		}
	case "shutdown":
		o, err = virsh("shutdown", req.Name)
	case "poweroff":
		o, err = virsh("destroy", req.Name)
	case "reboot":
		o, err = virsh("reboot", req.Name)
	case "autostart":
		o, err = virsh("autostart", req.Name)
	case "noautostart":
		o, err = virsh("autostart", "--disable", req.Name)
	case "edit": // only while the VM is off
		if req.CPUs < 1 || req.MemGB < 1 {
			fail(w, 400, "check processors and memory")
			return
		}
		if tooBig(req.MemGB) {
			fail(w, 400, "the NAS does not have that much memory")
			return
		}
		mem := strconv.Itoa(req.MemGB*1024*1024) + "KiB"
		if o, err = virsh("setvcpus", req.Name, strconv.Itoa(req.CPUs), "--config", "--maximum"); err == nil {
			if o, err = virsh("setvcpus", req.Name, strconv.Itoa(req.CPUs), "--config"); err == nil {
				if o, err = virsh("setmaxmem", req.Name, mem, "--config"); err == nil {
					o, err = virsh("setmem", req.Name, mem, "--config")
				}
			}
		}
	case "iso": // put in or take out an ISO
		target := ""
		for _, d := range vmByName(req.Name).Disks {
			if d.Device == "cdrom" {
				target = d.Target
			}
		}
		if target == "" {
			fail(w, 400, "this VM has no CD drive")
			return
		}
		if req.ISO == "" {
			o, err = virsh("change-media", req.Name, target, "--eject", "--config", "--force")
		} else {
			iso := filepath.Clean(req.ISO)
			if !strings.HasPrefix(iso, "/mnt/") || !strings.HasSuffix(strings.ToLower(iso), ".iso") {
				fail(w, 400, "choose an .iso file under /mnt")
				return
			}
			o, err = virsh("change-media", req.Name, target, iso, "--update", "--config", "--force")
			if err == nil {
				cdInBootOrder(req.Name, target)
			}
		}
	case "delete":
		dir, _ := vmDir(req.Name)
		a := []string{"undefine", req.Name, "--nvram", "--tpm"}
		if req.DeleteDisks {
			// only the disks: "--remove-all-storage" would also delete an ISO in the CD drive
			var targets []string
			for _, d := range vmByName(req.Name).Disks {
				if d.Device == "disk" && d.Source != "" {
					targets = append(targets, d.Target)
				}
			}
			if len(targets) > 0 {
				a = append(a, "--storage", strings.Join(targets, ","))
			}
		}
		virsh("destroy", req.Name)
		o, err = virsh(a...)
		if err == nil && req.DeleteDisks && dir != "" && filepath.Base(dir) == req.Name {
			removeVMDir(dir)
		}
	default:
		fail(w, 400, "unknown action")
		return
	}
	if err != nil {
		fail(w, 400, plainVM(o))
		return
	}
	ok(w, nil)
}

// apiVMConsole tunnels the VM's VNC screen to noVNC in the browser.
func apiVMConsole(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if !reVMName.MatchString(name) || !sameOrigin(r) {
		fail(w, 400, "bad request")
		return
	}
	port := vmByName(name).VNC
	if port == 0 {
		fail(w, 400, "the VM is not running")
		return
	}
	ws, err := wsUpgrade(w, r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	wsProxy(ws, fmt.Sprintf("127.0.0.1:%d", port))
}

// removeVMDir removes the folder of a deleted VM (its own dataset with the VM
// snapshots, or a plain folder), but only when nothing else is left in it.
func removeVMDir(dir string) {
	// Orbit gives every VM its own dataset: all in it was made for the VM. In a plain folder
	// only the files of a VM go, other files of the user stay. ISO files always stay.
	own := datasetForDir(dir) != ""
	ents, _ := os.ReadDir(dir)
	keep := false
	for _, e := range ents {
		n := strings.ToLower(e.Name())
		vmFile := n == "vm.xml" || strings.HasSuffix(n, ".qcow2") || strings.HasSuffix(n, ".img") || strings.HasSuffix(n, ".raw")
		switch {
		case n == ".zfs":
		case strings.HasSuffix(n, ".iso") || (!own && !vmFile):
			keep = true
		default:
			os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
	if keep {
		return
	}
	if ds := datasetForDir(dir); ds != "" && strings.Count(ds, "/") >= 1 {
		run(time.Minute, "zfs", "destroy", "-r", ds)
		return
	}
	os.Remove(filepath.Join(dir, "vm.xml"))
	os.Remove(dir)
}

// cdInBootOrder makes sure the CD drive can start the VM (older VMs only had the disk
// in their boot order). The disk stays first, so an installed system still starts.
func cdInBootOrder(name, target string) {
	x, err := virsh("dumpxml", "--inactive", name)
	if err != nil {
		return
	}
	if !strings.Contains(x, "<boot order=") {
		// order set for the whole VM: disk first, then the CD drive
		run(30*time.Second, "virt-xml", name, "--edit", "--boot", "hd,cdrom")
		return
	}
	// order set per device: give the CD drive a place after the disk if it has none
	for _, part := range strings.Split(x, "</disk>") {
		if strings.Contains(part, "dev='"+target+"'") && !strings.Contains(part, "<boot order=") {
			run(30*time.Second, "virt-xml", name, "--edit", "target="+target, "--disk", "boot.order=9")
		}
	}
}
