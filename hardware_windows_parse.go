package main

import (
	"bytes"
	"encoding/json"
	"strconv"
)

type windowsHardwareRaw struct {
	CPU []struct {
		Model        string `json:"model"`
		Architecture *int   `json:"architecture"`
		Cores        int    `json:"cores"`
		Threads      int    `json:"threads"`
	} `json:"cpu"`
	GPU []struct {
		Model         string `json:"model"`
		DriverVersion string `json:"driverVersion"`
	} `json:"gpu"`
	RAMBytes json.RawMessage `json:"ramBytes"`
	OS       struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"os"`
}

func windowsCPUArchitecture(code int) *string {
	switch code {
	case 0:
		return hardwareArchitecture("386")
	case 5:
		return hardwareArchitecture("arm")
	case 9:
		return hardwareArchitecture("amd64")
	case 12:
		return hardwareArchitecture("arm64")
	default:
		return nil
	}
}
func decodeWindowsHardware(r *hardwareReport, raw []byte) {
	var src windowsHardwareRaw
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}), &src) != nil {
		return
	}
	cores, threads := 0, 0
	allCores, allThreads := len(src.CPU) > 0, len(src.CPU) > 0
	for _, cpu := range src.CPU {
		r.CPU.Models = appendHardwareModel(r.CPU.Models, cpu.Model)
		if cpu.Architecture != nil {
			if arch := windowsCPUArchitecture(*cpu.Architecture); arch != nil {
				r.CPU.Architecture = arch
			}
		}
		if hardwareInt(cpu.Cores) == nil {
			allCores = false
		} else {
			cores += cpu.Cores
		}
		if hardwareInt(cpu.Threads) == nil {
			allThreads = false
		} else {
			threads += cpu.Threads
		}
	}
	if allCores {
		r.CPU.PhysicalCores = hardwareInt(cores)
	}
	if allThreads {
		r.CPU.LogicalThreads = hardwareInt(threads)
	}
	for _, gpu := range src.GPU {
		a := hardwareGPU{Model: hardwareLabel(gpu.Model), DriverVersion: hardwareLabel(gpu.DriverVersion)}
		if a.Model != nil || a.DriverVersion != nil {
			r.GPUs = append(r.GPUs, a)
		}
	}
	if n, err := strconv.ParseUint(string(src.RAMBytes), 10, 64); err == nil {
		r.RAMBytes = hardwareBytes(n)
	}
	if name := hardwareLabel(src.OS.Name); name != nil {
		r.OS.Name = name
	}
	r.OS.Version = hardwareLabel(src.OS.Version)
}
