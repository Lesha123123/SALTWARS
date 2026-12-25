package main

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestHardwareLinuxCPUAndRAM(t *testing.T) {
	cpu := linuxCPU([]byte(`processor : 0
model name : AMD test CPU
physical id : 0
core id : 0
cpu cores : 1
Serial : PRIVATE-SERIAL

processor : 1
model name : AMD test CPU
physical id : 0
core id : 0
cpu cores : 1

processor : 2
model name : AMD test CPU
physical id : 1
core id : 0
cpu cores : 1

processor : 3
model name : AMD test CPU
physical id : 1
core id : 0
cpu cores : 1
`))
	if *cpu.PhysicalCores != 2 || *cpu.LogicalThreads != 4 || len(cpu.Models) != 1 || cpu.Models[0] != "AMD test CPU" {
		t.Fatal("wrong topology", cpu)
	}
	partial := linuxCPU([]byte("processor:0\nmodel name:ARM test\nSerial:private-id\n\nprocessor:1\n"))
	if partial.PhysicalCores != nil || *partial.LogicalThreads != 2 {
		t.Fatal("invented missing topology")
	}
	for _, bad := range []string{"MemFree:1234 kB", "MemTotal:18446744073709551615 kB", "MemTotal:1000 MB", "MemTotal:-2 kB"} {
		if linuxMemory([]byte(bad)) != nil {
			t.Fatal("wrong RAM", bad)
		}
	}
	if n := linuxMemory([]byte("MemTotal: 1048576 kB\nMemFree: 3 kB\n")); n == nil || *n != 1<<30 {
		t.Fatal("RAM conversion")
	}
	os := linuxOS([]byte(`NAME="Astra Linux"
VERSION_ID="1.7"
HOME_URL=https://example.com
MACHINE_ID=private-id
`))
	if os.Name == nil || *os.Name != "Astra Linux" || *os.Version != "1.7" {
		t.Fatal("OS release", os)
	}
}

func TestHardwareLinuxLocalGPUProjection(t *testing.T) {
	raw := `Slot: 0000:01:00.0
Class: VGA compatible controller
Vendor: Advanced Micro Devices, Inc. [AMD/ATI]
Device: Radeon RX 580
SVendor: personal-subsystem
Driver: amdgpu
Serial: private-serial

Slot: 0000:03:00.0
Class: Ethernet controller
Vendor: Secret vendor
Device: Secret NIC

Slot: 0000:04:00.0
Class: 3D controller
Vendor: Vendor 10de
Device: Device 2684
Driver: nvidia
`
	gpus := linuxPCIGPUs([]byte(raw))
	if len(gpus) != 2 || gpus[0].gpu.Model == nil || !strings.Contains(*gpus[0].gpu.Model, "RX 580") || *gpus[0].gpu.Driver != "amdgpu" || gpus[1].gpu.Model != nil {
		t.Fatal("GPU projection incorrect", gpus)
	}
	if linuxCardName("card0-DP-1") || !linuxCardName("card23") || linuxCardName("card") {
		t.Fatal("DRM connectors misidentified as cards")
	}
}

func TestHardwareLocalProbeTimeoutAndMissingCommand(t *testing.T) {
	if hardwareProbe("", time.Millisecond) != nil {
		t.Fatal("missing command returned data")
	}
	if sleep, e := exec.LookPath("sleep"); e == nil {
		start := time.Now()
		if hardwareProbe(sleep, 50*time.Millisecond, "3") != nil || time.Since(start) > time.Second {
			t.Fatal("probe exceeded deadline")
		}
	}
	if head, e := exec.LookPath("head"); e == nil {
		if got := hardwareProbe(head, time.Second, "-c", "262145", "/dev/zero"); got != nil {
			t.Fatal("process output cap bypassed")
		}
	}
}
