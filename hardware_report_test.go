package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestHardwareReportAllowlistAndMissingValues(t *testing.T) {
	r := hardwareReport{SchemaVersion: 1}
	decodeWindowsHardware(&r, []byte(`{
  "cpu":[{"model":"AMD Ryzen 5 3400G","architecture":9,"cores":4,"threads":8,"ProcessorId":"cpu-private-id","SerialNumber":"SERIAL-IS-NOT-ALLOWED"}],
  "gpu":[{"model":"AMD Radeon Vega 11 Graphics","driverVersion":"31.0.12027.9001","PNPDeviceID":"gpu-private-id","AdapterRAM":4294967295}],
  "ramBytes":8589934592,"os":{"name":"Microsoft Windows 10 Pro","version":"10.0.19045","CSName":"alice-pc"},
  "UserName":"private\\alice","IP":"192.0.2.111","Path":"C:\\Users\\alice","InstalledPrograms":["private-app"]
}`))
	if r.CPU.PhysicalCores == nil || *r.CPU.PhysicalCores != 4 || *r.CPU.LogicalThreads != 8 || *r.CPU.Architecture != "x86_64" || *r.RAMBytes != 8589934592 {
		t.Fatal("wrong projected data", r)
	}
	if len(r.GPUs) != 1 || r.GPUs[0].VRAMBytes != nil || r.GPUs[0].SharedMemoryBytes != nil || r.Browser != nil {
		t.Fatal("untrusted or missing data fabricated", r)
	}
	payload, _ := json.Marshal(r)
	for _, bad := range []string{"alice", "private", "192.0.2.111", "SerialNumber", "ProcessorId", "PNPDeviceID", "AdapterRAM", "InstalledPrograms", "CSName", "UserName"} {
		if strings.Contains(string(payload), bad) {
			t.Fatalf("unexpected %q in %s", bad, payload)
		}
	}
	var m map[string]any
	if json.Unmarshal(payload, &m) != nil || len(m) != 6 {
		t.Fatal("report root schema changed", m)
	}
	assertKeys := func(got map[string]any, allowed ...string) {
		t.Helper()
		if len(got) != len(allowed) {
			t.Fatal(got, allowed)
		}
		for _, k := range allowed {
			if _, ok := got[k]; !ok {
				t.Fatal("missing field", k)
			}
		}
	}
	assertKeys(m, "schemaVersion", "cpu", "gpus", "ramBytes", "os", "browser")
	assertKeys(m["cpu"].(map[string]any), "models", "architecture", "physicalCores", "logicalThreads")
	assertKeys(m["os"].(map[string]any), "name", "version")
	assertKeys(m["gpus"].([]any)[0].(map[string]any), "model", "driver", "driverVersion", "vramBytes", "sharedMemoryBytes")
	var missing hardwareReport
	decodeWindowsHardware(&missing, []byte(`{"cpu":[],"gpu":[],"ramBytes":-1,"os":null}`))
	if missing.RAMBytes != nil || missing.CPU.PhysicalCores != nil || missing.CPU.LogicalThreads != nil || missing.GPUs != nil {
		t.Fatal("missing counters not null")
	}
	decodeWindowsHardware(&missing, []byte("not json"))
	if !reflect.DeepEqual(missing, hardwareReport{}) {
		t.Fatal("malformed probe corrupted report")
	}
	if hardwareLabel(`C:\Users\Private\name`) != nil || hardwareLabel("name\nserial") != nil || hardwareLabel(strings.Repeat("a", 161)) != nil {
		t.Fatal("invalid labels accepted")
	}
}

func TestHardwareWindowsCPUAndDXGIMerge(t *testing.T) {
	r := hardwareReport{}
	data := []byte(`{"cpu":[{"model":"Intel Xeon","architecture":9,"cores":6,"threads":12},{"model":"Intel Xeon","architecture":9,"cores":6,"threads":12}],"gpu":[{"model":"NVIDIA GeForce RTX 3060","driverVersion":"31.0.15.5152"},{"model":"AMD Radeon Graphics","driverVersion":"31.0.21029.1006"}],"ramBytes":34359738368,"os":{"name":"Microsoft Windows 11 Pro","version":"10.0.22631"}}`)
	decodeWindowsHardware(&r, append([]byte{0xef, 0xbb, 0xbf}, data...))
	if len(r.CPU.Models) != 1 || *r.CPU.PhysicalCores != 12 || *r.CPU.LogicalThreads != 24 {
		t.Fatal("multi-socket count or BOM parsing")
	}
	r.GPUs = mergeHardwareGPUDetails(r.GPUs, []hardwareGPU{
		{Model: hardwareLabel("AMD Radeon Graphics"), VRAMBytes: hardwareGPUMemoryBytes(0), SharedMemoryBytes: hardwareGPUMemoryBytes(8 << 30)},
		{Model: hardwareLabel("NVIDIA GeForce RTX 3060"), VRAMBytes: hardwareGPUMemoryBytes(12 << 30), SharedMemoryBytes: hardwareGPUMemoryBytes(16 << 30)},
	})
	if len(r.GPUs) != 2 || *r.GPUs[0].VRAMBytes != 12<<30 || *r.GPUs[1].VRAMBytes != 0 || *r.GPUs[1].SharedMemoryBytes != 8<<30 || *r.GPUs[0].DriverVersion != "31.0.15.5152" {
		t.Fatal("DXGI memory misassociated", r.GPUs)
	}
	// Never assign a known capacity to a differently named adapter.
	r.GPUs = mergeHardwareGPUDetails(r.GPUs, []hardwareGPU{{Model: hardwareLabel("Other GPU"), VRAMBytes: hardwareGPUMemoryBytes(1 << 30)}})
	if len(r.GPUs) != 3 || *r.GPUs[0].VRAMBytes != 12<<30 {
		t.Fatal("unmatched adapter overwritten")
	}
}

func TestHardwareNvidiaAllowedFieldsAndMerge(t *testing.T) {
	got := parseNvidiaGPUs([]byte("NVIDIA GeForce RTX 3060, 550.54.14, 12288\n"))
	if len(got) != 1 || *got[0].VRAMBytes != 12<<30 {
		t.Fatal("driver memory wrong", got)
	}
	merged := mergeHardwareGPUDetails([]hardwareGPU{{Model: hardwareLabel("NVIDIA Corporation GA106 [GeForce RTX 3060]"), Driver: hardwareLabel("nvidia")}}, got)
	if len(merged) != 1 || *merged[0].VRAMBytes != 12<<30 {
		t.Fatal("optional GPU duplicated", merged)
	}
	if parseNvidiaGPUs([]byte("unexpected,extra,fields,private-id\n")) != nil {
		t.Fatal("malformed output accepted")
	}
	unknown := parseNvidiaGPUs([]byte("GPU Model, 550.0, [N/A]\n"))
	if len(unknown) != 1 || unknown[0].VRAMBytes != nil {
		t.Fatal("unknown memory fabricated")
	}
}

func TestHardwareReportsAreIndependentFiles(t *testing.T) {
	dir := t.TempDir()
	r := hardwareReport{SchemaVersion: 1}
	one, e := writeHardwareReport(dir, r)
	if e != nil {
		t.Fatal(e)
	}
	two, e := writeHardwareReport(dir, r)
	if e != nil {
		t.Fatal(e)
	}
	if one == two {
		t.Fatal("previous report replaced")
	}
	pattern := regexp.MustCompile(`^SALTWARS-Hardware-[0-9]{8}-[0-9]{6}-[a-f0-9]{12}\.json$`)
	for _, name := range []string{one, two} {
		if !pattern.MatchString(name) {
			t.Fatal("filename contains unexpected metadata", name)
		}
		path := filepath.Join(dir, name)
		raw, e := os.ReadFile(path)
		if e != nil || !json.Valid(raw) {
			t.Fatal("missing JSON", e)
		}
		if runtime.GOOS != "windows" {
			if info, e := os.Stat(path); e != nil || info.Mode().Perm() != 0600 {
				t.Fatal("unexpected file permissions")
			}
		}
	}
	if _, e := writeHardwareReport(filepath.Join(dir, "absent"), r); e == nil {
		t.Fatal("invalid destination silently succeeded")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatal("extra report files", entries)
	}
}

func TestHardwareProbeOutputBound(t *testing.T) {
	var b hardwareBuffer
	if n, e := b.Write(make([]byte, hardwareOutputLimit)); n != hardwareOutputLimit || e != nil {
		t.Fatal("exact bound", n, e)
	}
	if _, e := b.Write([]byte{1}); e == nil {
		t.Fatal("unbounded diagnostic output")
	}
	if b.buf.Len() != hardwareOutputLimit {
		t.Fatal("overflow accepted")
	}
}
