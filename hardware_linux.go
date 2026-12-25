package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func hardwareKeyValues(raw []byte, separator string, allowed ...string) map[string]string {
	keys := make(map[string]bool, len(allowed))
	for _, k := range allowed {
		keys[k] = true
	}
	m := make(map[string]string)
	for _, line := range strings.Split(string(raw), "\n") {
		if k, v, ok := strings.Cut(line, separator); ok {
			k = strings.TrimSpace(k)
			if keys[k] {
				m[k] = strings.TrimSpace(v)
			}
		}
	}
	return m
}

func linuxCPU(raw []byte) hardwareCPU {
	var out hardwareCPU
	cores := make(map[[2]string]bool)
	socketCoreCounts := make(map[string]int)
	threads, topologyRecords, socketRecords := 0, 0, 0
	var fallbackModel string
	for _, record := range strings.Split(string(raw), "\n\n") {
		m := hardwareKeyValues([]byte(record), ":", "processor", "model name", "Processor", "physical id", "core id", "cpu cores")
		if fallbackModel == "" {
			fallbackModel = m["Processor"]
		}
		if processor, ok := m["processor"]; !ok || processor == "" {
			continue
		}
		if _, err := strconv.Atoi(m["processor"]); err != nil {
			continue
		}
		threads++
		out.Models = appendHardwareModel(out.Models, m["model name"])
		if pkg, core := m["physical id"], m["core id"]; pkg != "" && core != "" {
			cores[[2]string{pkg, core}] = true
			topologyRecords++
		}
		if pkg := m["physical id"]; pkg != "" {
			if n, err := strconv.Atoi(m["cpu cores"]); err == nil && hardwareInt(n) != nil {
				if old, present := socketCoreCounts[pkg]; !present || old == n {
					socketCoreCounts[pkg] = n
					socketRecords++
				}
			}
		}
	}
	if len(out.Models) == 0 {
		out.Models = appendHardwareModel(out.Models, fallbackModel)
	}
	out.LogicalThreads = hardwareInt(threads)
	if threads > 0 && topologyRecords == threads {
		out.PhysicalCores = hardwareInt(len(cores))
	} else if threads > 0 && socketRecords == threads {
		total := 0
		for _, n := range socketCoreCounts {
			total += n
		}
		if total <= threads {
			out.PhysicalCores = hardwareInt(total)
		}
	}
	return out
}

func linuxMemory(raw []byte) *uint64 {
	fields := strings.Fields(hardwareKeyValues(raw, ":", "MemTotal")["MemTotal"])
	if len(fields) != 2 || fields[1] != "kB" {
		return nil
	}
	n, err := strconv.ParseUint(fields[0], 10, 64)
	if err != nil || n > (1<<60)/1024 {
		return nil
	}
	return hardwareBytes(n * 1024)
}
func linuxOS(raw []byte) hardwareOS {
	m := hardwareKeyValues(raw, "=", "NAME", "VERSION_ID")
	unquote := func(s string) string {
		if len(s) > 1 && s[0] == '\'' && s[len(s)-1] == '\'' {
			return s[1 : len(s)-1]
		}
		if len(s) > 1 && s[0] == '"' && s[len(s)-1] == '"' {
			if v, err := strconv.Unquote(s); err == nil {
				return v
			}
			return ""
		}
		return s
	}
	name := hardwareLabel(unquote(m["NAME"]))
	if name == nil {
		name = hardwareLabel("Linux")
	}
	return hardwareOS{Name: name, Version: hardwareLabel(unquote(m["VERSION_ID"]))}
}

// PCI slot addresses are used only temporarily to match DRM and lspci
// records. No addresses, numeric PCI IDs, subdevice IDs, UUIDs or paths
// are part of the output type or ever serialized.
type linuxGPURecord struct {
	slot string
	gpu  hardwareGPU
}

func linuxPCIGPUs(raw []byte) []linuxGPURecord {
	var out []linuxGPURecord
	for _, block := range strings.Split(string(raw), "\n\n") {
		m := hardwareKeyValues([]byte(block), ":", "Class", "Device", "Slot", "Vendor", "Driver")
		class := strings.ToLower(m["Class"])
		if !strings.Contains(class, "vga") && !strings.Contains(class, "3d controller") && !strings.Contains(class, "display controller") {
			continue
		}
		if m["Slot"] == "" {
			continue
		}
		model := m["Device"]
		// With a missing local PCI name database lspci can only return a
		// numeric device code. Do not present an ID as a graphics model.
		if model == "" || strings.HasPrefix(strings.ToLower(model), "device ") {
			model = ""
		}
		if model != "" && m["Vendor"] != "" && !strings.HasPrefix(strings.ToLower(model), strings.ToLower(m["Vendor"])) {
			model = m["Vendor"] + " " + model
		}
		out = append(out, linuxGPURecord{slot: m["Slot"], gpu: hardwareGPU{Model: hardwareLabel(model), Driver: hardwareLabel(m["Driver"])}})
	}
	return out
}
func linuxCardName(name string) bool {
	if !strings.HasPrefix(name, "card") || len(name) <= 4 {
		return false
	}
	_, err := strconv.ParseUint(name[4:], 10, 32)
	return err == nil
}
func linuxGPUProbe() []hardwareGPU {
	var rows []linuxGPURecord
	if bin, err := exec.LookPath("lspci"); err == nil {
		// No -q/-Q: local PCI names only, never ask a remote database.
		rows = linuxPCIGPUs(hardwareProbe(bin, 4*time.Second, "-D", "-vmm", "-k", "-d", "::03xx"))
	}
	cards, _ := filepath.Glob("/sys/class/drm/card*")
	for _, card := range cards {
		if !linuxCardName(filepath.Base(card)) {
			continue
		}
		device := filepath.Join(card, "device")
		real, err := filepath.EvalSymlinks(device)
		if err != nil {
			continue
		}
		slot := filepath.Base(real)
		n := -1
		for i := range rows {
			if rows[i].slot == slot {
				n = i
				break
			}
		}
		if n < 0 {
			rows = append(rows, linuxGPURecord{slot: slot})
			n = len(rows) - 1
		}
		gpu := &rows[n].gpu
		if label := hardwareLabel(string(readHardwareFile(filepath.Join(device, "product_name"), 1024))); label != nil {
			gpu.Model = label
		}
		if driver, err := os.Readlink(filepath.Join(device, "driver")); err == nil {
			gpu.Driver = hardwareLabel(filepath.Base(driver))
		}
		if total, err := strconv.ParseUint(strings.TrimSpace(string(readHardwareFile(filepath.Join(device, "mem_info_vram_total"), 128))), 10, 64); err == nil {
			gpu.VRAMBytes = hardwareGPUMemoryBytes(total)
		}
	}
	var out []hardwareGPU
	for _, row := range rows {
		gpu := row.gpu
		if gpu.Driver != nil && !strings.ContainsAny(*gpu.Driver, "/\\") && *gpu.Driver != "." && *gpu.Driver != ".." {
			gpu.DriverVersion = hardwareLabel(string(readHardwareFile(filepath.Join("/sys/module", *gpu.Driver, "version"), 512)))
		}
		if gpu.Model != nil || gpu.Driver != nil || gpu.VRAMBytes != nil {
			out = append(out, gpu)
		}
	}
	return out
}

func collectPlatformHardware(r *hardwareReport) {
	arch := r.CPU.Architecture
	r.CPU = linuxCPU(readHardwareFile("/proc/cpuinfo", 2<<20))
	r.CPU.Architecture = arch
	r.RAMBytes = linuxMemory(readHardwareFile("/proc/meminfo", 128<<10))
	osinfo := readHardwareFile("/etc/os-release", 64<<10)
	if len(osinfo) == 0 {
		osinfo = readHardwareFile("/usr/lib/os-release", 64<<10)
	}
	r.OS = linuxOS(osinfo)
	r.GPUs = mergeHardwareGPUDetails(linuxGPUProbe(), nvidiaLocalGPUs())
}

func hardwareAuxiliaryMode() bool { return false }
