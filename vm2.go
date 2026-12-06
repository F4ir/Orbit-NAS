package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// VM extras: ZFS snapshots, clone, USB/PCI passthrough.

// vmDir returns the folder of the VM's first disk.
func vmDir(name string) (string, error) {
	v := vmByName(name)
	if v.Name == "" {
		return "", fmt.Errorf("VM not found")
	}
	for _, d := range v.Disks {
		if d.Device == "disk" && d.Source != "" {
			return filepath.Dir(d.Source), nil
		}
	}
	return "", fmt.Errorf("this VM has no disk")
}

func vmState(name string) string {
	if !reVMName.MatchString(name) {
		return ""
	}
	o, err := virsh("domstate", name)
	if err != nil {
		return ""
	}
	return o
}

// datasetForDir finds the ZFS dataset mounted exactly at dir.
func datasetForDir(dir string) string {
	if ds, mnt := datasetContaining(dir); mnt == dir {
		return ds
	}
	return ""
}

// makeVMDir creates the VM folder, as its own ZFS dataset when it is on a pool (so the VM
// can have snapshots). Only folders that are not there yet become a dataset: a dataset on
// top of an existing folder would hide the files in it.
func makeVMDir(dir string) {
	var missing []string
	d := dir
	for ; !exists(d) && d != "/" && d != "/mnt"; d = filepath.Dir(d) {
		missing = append([]string{d}, missing...)
	}
	ds := ""
	if zfsAvailable() {
		ds = datasetForDir(d)
	}
	for _, m := range missing {
		if ds == "" {
			break
		}
		next := ds + "/" + filepath.Base(m)
		if !reDataset.MatchString(next) {
			break
		}
		run(time.Minute, "zfs", "create", next)
		if datasetForDir(m) != next {
			break
		}
		ds = next
	}
	os.MkdirAll(dir, 0755)
}

func apiVMSnapshots(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	dir, err := vmDir(name)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ds := datasetForDir(dir)
	if ds == "" {
		ok(w, map[string]any{"supported": false, "snapshots": []Snapshot{}})
		return
	}
	ok(w, map[string]any{"supported": true, "dataset": ds, "snapshots": listSnapshots(ds)})
}

func apiVMSnapshotAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name, Action, Snap string }
	if !decode(w, r, &req) {
		return
	}
	dir, err := vmDir(req.Name)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ds := datasetForDir(dir)
	if ds == "" {
		fail(w, 400, "snapshots need the VM on a ZFS pool")
		return
	}
	if req.Snap == "" {
		req.Snap = time.Now().Format("2006-01-02_15-04")
	}
	if !reSnapName.MatchString(req.Snap) {
		fail(w, 400, "invalid snapshot name")
		return
	}
	var o string
	switch req.Action {
	case "take":
		// keep the VM settings with the snapshot so a restore brings them back too
		if xml, err := virsh("dumpxml", req.Name); err == nil {
			os.WriteFile(filepath.Join(dir, "vm.xml"), []byte(xml), 0644)
		}
		o, err = run(time.Minute, "zfs", "snapshot", ds+"@"+req.Snap)
	case "restore":
		if vmState(req.Name) != "shut off" {
			fail(w, 400, "shut down the VM first")
			return
		}
		if o, err = run(5*time.Minute, "zfs", "rollback", "-r", ds+"@"+req.Snap); err == nil {
			if exists(filepath.Join(dir, "vm.xml")) {
				virsh("define", filepath.Join(dir, "vm.xml"))
			}
		}
	case "delete":
		o, err = run(time.Minute, "zfs", "destroy", ds+"@"+req.Snap)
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

func apiVMClone(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name, NewName string }
	if !decode(w, r, &req) {
		return
	}
	if !reVMName.MatchString(req.NewName) {
		fail(w, 400, "name: letters, numbers, - and _")
		return
	}
	if vmState(req.Name) != "shut off" {
		fail(w, 400, "shut down the VM first")
		return
	}
	if vmState(req.NewName) != "" {
		fail(w, 400, "a VM with this name exists")
		return
	}
	dir, err := vmDir(req.Name)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	newDir := filepath.Join(filepath.Dir(dir), req.NewName)
	if hasFiles(newDir) {
		fail(w, 400, "a folder with this name already has files in it")
		return
	}
	low := strings.ToLower(req.NewName)
	if _, busy := vmCreating.LoadOrStore(low, true); busy {
		fail(w, 400, "a VM with this name exists")
		return
	}
	j := startJob("Clone VM "+req.Name, func(j *Job) error {
		defer vmCreating.Delete(low)
		makeVMDir(newDir)
		return j.exec("virt-clone", "--connect", "qemu:///system", "--original", req.Name, "--name", req.NewName,
			"--file", filepath.Join(newDir, "disk0.qcow2"))
	})
	ok(w, j)
}

// ---------- passthrough ----------

type HostDevice struct {
	Type  string `json:"type"` // pci, usb
	ID    string `json:"id"`   // 0000:01:00.0 or 046d:c52b
	Name  string `json:"name"`
	Group string `json:"group"`
	Used  string `json:"used"` // VM that has it
}

func readSys(p string) string { b, _ := os.ReadFile(p); return strings.TrimSpace(string(b)) }

var rePassClass = regexp.MustCompile(`^0x(03|0401|0403|02|0c03|0106)`)

func hostDevices() (bool, []HostDevice) {
	out := []HostDevice{}
	groups, _ := filepath.Glob("/sys/kernel/iommu_groups/*")
	iommu := len(groups) > 0
	names := map[string]string{}
	if o, err := run(10*time.Second, "lspci", "-D"); err == nil {
		for _, l := range strings.Split(o, "\n") {
			if f := strings.SplitN(l, " ", 2); len(f) == 2 {
				names[f[0]] = f[1]
			}
		}
	}
	devs, _ := filepath.Glob("/sys/bus/pci/devices/*")
	for _, d := range devs {
		addr := filepath.Base(d)
		class := readSys(d + "/class")
		// only things people pass through: graphics, audio, network, USB/SATA controllers
		if !rePassClass.MatchString(class) {
			continue
		}
		g := ""
		if l, err := os.Readlink(d + "/iommu_group"); err == nil {
			g = filepath.Base(l)
		}
		n := names[addr]
		if n == "" {
			n = readSys(d+"/vendor") + ":" + readSys(d+"/device")
		}
		out = append(out, HostDevice{Type: "pci", ID: addr, Name: n, Group: g})
	}
	usbNames := map[string]string{}
	if o, err := run(10*time.Second, "lsusb"); err == nil {
		for _, m := range regexp.MustCompile(`ID ([0-9a-f]{4}:[0-9a-f]{4}) (.*)`).FindAllStringSubmatch(o, -1) {
			usbNames[m[1]] = m[2]
		}
	}
	udevs, _ := filepath.Glob("/sys/bus/usb/devices/*")
	seen := map[string]bool{}
	for _, d := range udevs {
		v, p := readSys(d+"/idVendor"), readSys(d+"/idProduct")
		if v == "" || v == "1d6b" { // skip the root hubs
			continue
		}
		id := v + ":" + p
		if seen[id] {
			continue
		}
		seen[id] = true
		n := usbNames[id]
		if n == "" {
			n = strings.TrimSpace(readSys(d+"/manufacturer") + " " + readSys(d+"/product"))
		}
		if n == "" {
			n = id
		}
		out = append(out, HostDevice{Type: "usb", ID: id, Name: n})
	}
	// which VM uses what
	for _, vm := range listVMs() {
		x, _ := virsh("dumpxml", "--inactive", vm.Name)
		for i := range out {
			if out[i].Type == "pci" {
				a := strings.Split(strings.Replace(out[i].ID, ".", ":", 1), ":")
				if len(a) == 4 && strings.Contains(x, fmt.Sprintf("bus='0x%s' slot='0x%s' function='0x%s'", a[1], a[2], a[3])) {
					out[i].Used = vm.Name
				}
			} else {
				a := strings.Split(out[i].ID, ":")
				if strings.Contains(x, "vendor id='0x"+a[0]+"'") && strings.Contains(x, "product id='0x"+a[1]+"'") {
					out[i].Used = vm.Name
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Type > out[j].Type })
	return iommu, out
}

func apiVMDevices(w http.ResponseWriter, r *http.Request) {
	iommu, devs := hostDevices()
	ok(w, map[string]any{"iommu": iommu, "devices": devs})
}

var rePCI = regexp.MustCompile(`^([0-9a-f]{4}):([0-9a-f]{2}):([0-9a-f]{2})\.([0-7])$`)
var reUSB = regexp.MustCompile(`^([0-9a-f]{4}):([0-9a-f]{4})$`)

func apiVMDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string `json:"name"`
		Type   string `json:"type"`
		ID     string `json:"id"`
		Attach bool   `json:"attach"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !reVMName.MatchString(req.Name) {
		fail(w, 400, "bad name")
		return
	}
	var xml string
	switch req.Type {
	case "pci":
		m := rePCI.FindStringSubmatch(req.ID)
		if m == nil {
			fail(w, 400, "bad device")
			return
		}
		xml = fmt.Sprintf("<hostdev mode='subsystem' type='pci' managed='yes'><source><address domain='0x%s' bus='0x%s' slot='0x%s' function='0x%s'/></source></hostdev>", m[1], m[2], m[3], m[4])
	case "usb":
		m := reUSB.FindStringSubmatch(req.ID)
		if m == nil {
			fail(w, 400, "bad device")
			return
		}
		xml = fmt.Sprintf("<hostdev mode='subsystem' type='usb' managed='yes'><source><vendor id='0x%s'/><product id='0x%s'/></source></hostdev>", m[1], m[2])
	default:
		fail(w, 400, "bad device")
		return
	}
	f, err := os.CreateTemp("", "orbit-dev-*.xml")
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	f.WriteString(xml)
	f.Close()
	defer os.Remove(f.Name())
	cmd := "detach-device"
	if req.Attach {
		cmd = "attach-device"
	}
	args := []string{cmd, req.Name, f.Name(), "--config"}
	if vmState(req.Name) == "running" && req.Type == "usb" {
		args = append(args, "--live") // USB can be plugged in while the VM runs
	}
	if o, err := virsh(args...); err != nil {
		fail(w, 400, plainVM(o))
		return
	}
	ok(w, nil)
}

// hasFiles: the folder is there and something is in it.
func hasFiles(d string) bool {
	ents, err := os.ReadDir(d)
	return err == nil && len(ents) > 0
}
