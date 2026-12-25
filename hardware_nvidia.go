package main

import (
	"encoding/csv"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// The optional, already-installed driver utility returns only three
// explicitly requested fields. It is not downloaded or installed.
func nvidiaLocalGPUs() []hardwareGPU {
	bin, err := exec.LookPath("nvidia-smi")
	if err != nil {
		return nil
	}
	return parseNvidiaGPUs(hardwareProbe(bin, 4*time.Second, "--query-gpu=name,driver_version,memory.total", "--format=csv,noheader,nounits"))
}
func parseNvidiaGPUs(raw []byte) []hardwareGPU {
	parser := csv.NewReader(strings.NewReader(string(raw)))
	parser.TrimLeadingSpace = true
	parser.FieldsPerRecord = 3
	var out []hardwareGPU
	for {
		row, err := parser.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		} // malformed or diagnostic output, not GPU data
		model := hardwareLabel(row[0])
		if model == nil {
			continue
		}
		v := hardwareGPU{Model: model, Driver: hardwareLabel("NVIDIA"), DriverVersion: hardwareLabel(row[1])}
		if mb, err := strconv.ParseUint(strings.TrimSpace(row[2]), 10, 64); err == nil && mb <= (1<<60)/(1<<20) {
			v.VRAMBytes = hardwareGPUMemoryBytes(mb << 20)
		}
		out = append(out, v)
	}
	return out
}
