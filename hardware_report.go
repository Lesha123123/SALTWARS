package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Deliberately separate from match telemetry. No configurable destinations,
// user/profile fields, hardware identifiers or automatic network transport.
type hardwareReport struct {
	SchemaVersion int           `json:"schemaVersion"`
	CPU           hardwareCPU   `json:"cpu"`
	GPUs          []hardwareGPU `json:"gpus"`
	RAMBytes      *uint64       `json:"ramBytes"`
	OS            hardwareOS    `json:"os"`
	// The active browser cannot be identified safely by an independent
	// launcher. Never inspect browser profiles or installed-app inventories.
	Browser *hardwareBrowser `json:"browser"`
}
type hardwareCPU struct {
	Models         []string `json:"models"`
	Architecture   *string  `json:"architecture"`
	PhysicalCores  *int     `json:"physicalCores"`
	LogicalThreads *int     `json:"logicalThreads"`
}
type hardwareGPU struct {
	Model             *string `json:"model"`
	Driver            *string `json:"driver"`
	DriverVersion     *string `json:"driverVersion"`
	VRAMBytes         *uint64 `json:"vramBytes"`
	SharedMemoryBytes *uint64 `json:"sharedMemoryBytes"`
}
type hardwareOS struct {
	Name    *string `json:"name"`
	Version *string `json:"version"`
}
type hardwareBrowser struct {
	Name    *string `json:"name"`
	Version *string `json:"version"`
}

// Only used for fields known to be machine-independent hardware/OS labels.
// Reject unexpected multi-line values, paths and obviously personal strings.
func hardwareLabel(raw string) *string {
	s := strings.TrimSpace(raw)
	if len(s) == 0 || len(s) > 160 || !utf8.ValidString(s) {
		return nil
	}
	for _, c := range s {
		if !unicode.IsPrint(c) {
			return nil
		}
	}
	low := strings.ToLower(s)
	switch low {
	case "n/a", "[n/a]", "unknown", "not supported", "-":
		return nil
	}
	for _, bad := range []string{":\\", ":/", "\\\\", "/home/", "/users/", "/root/", "%userprofile%", "file://"} {
		if strings.Contains(low, bad) {
			return nil
		}
	}
	return &s
}

func hardwareInt(n int) *int {
	if n <= 0 || n > 1<<20 {
		return nil
	}
	return &n
}
func hardwareBytes(n uint64) *uint64 {
	// Bound pathological probe output to a realistic system-memory domain.
	if n == 0 || n > 1<<60 {
		return nil
	}
	return &n
}

// Zero can be a meaningful dedicated-memory capacity on an integrated GPU.
func hardwareGPUMemoryBytes(n uint64) *uint64 {
	if n > 1<<60 {
		return nil
	}
	return &n
}
func appendHardwareModel(out []string, raw string) []string {
	if v := hardwareLabel(raw); v != nil {
		for _, x := range out {
			if strings.EqualFold(x, *v) {
				return out
			}
		}
		return append(out, *v)
	}
	return out
}
func hardwareArchitecture(arch string) *string {
	switch arch {
	case "amd64", "x64", "x86_64":
		return hardwareLabel("x86_64")
	case "386", "x86", "i386":
		return hardwareLabel("x86")
	case "arm64", "aarch64":
		return hardwareLabel("arm64")
	case "arm":
		return hardwareLabel("arm")
	case "riscv64", "ppc64", "ppc64le", "s390x", "loong64", "mips64", "mips64le":
		return hardwareLabel(arch)
	default:
		return nil
	}
}

func collectHardwareReport() hardwareReport {
	r := hardwareReport{SchemaVersion: 1}
	r.CPU.Architecture = hardwareArchitecture(runtime.GOARCH)
	r.OS.Name = hardwareLabel(runtime.GOOS)
	collectPlatformHardware(&r)
	return r
}

func writeHardwareReport(dir string, r hardwareReport) (string, error) {
	payload, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	payload = append(payload, '\n')
	// Suffix is fresh random entropy, not a persistent machine ID. O_EXCL
	// also prevents overwriting a previous report even on a collision.
	for range 8 {
		var random [6]byte
		if _, err := rand.Read(random[:]); err != nil {
			return "", err
		}
		name := "SALTWARS-Hardware-" + time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(random[:]) + ".json"
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(payload)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(filepath.Join(dir, name)) // remove only our partial report
			return "", err
		}
		return name, nil
	}
	return "", errors.New("report filename collision")
}

func hardwareReportMain() error {
	fmt.Println("Добровольная диагностика ПК. Сохраняются только характеристики железа и версия ОС. Ничего не отправляется автоматически.")
	name, err := writeHardwareReport(".", collectHardwareReport())
	if err != nil {
		return err
	}
	fmt.Printf("Готово: %s\n", name)
	fmt.Println("Файл сохранён в папке диагностики. Если согласны, передайте его организатору матча; при необходимости укажите номер места 1–8 отдельно.")
	return nil
}

// Limit both output and time; no stderr (which may contain paths or IDs)
// ever reaches the report or console. No shell is used to execute probes.
const hardwareOutputLimit = 256 << 10

type hardwareBuffer struct{ buf bytes.Buffer }

func (b *hardwareBuffer) Write(p []byte) (int, error) {
	if len(p) > hardwareOutputLimit-b.buf.Len() {
		return 0, errors.New("hardware probe output limit")
	}
	return b.buf.Write(p)
}
func hardwareProbe(path string, timeout time.Duration, args ...string) []byte {
	if path == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	var output hardwareBuffer
	cmd.Stdout, cmd.Stderr = &output, io.Discard
	cmd.WaitDelay = 300 * time.Millisecond
	// Probe locale is stable, no profile or browser is opened.
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	if err := cmd.Run(); err != nil {
		return nil
	}
	return output.buf.Bytes()
}
func readHardwareFile(path string, limit int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil
	}
	return b
}

// Match a local detail probe (DXGI or a driver utility) to previously
// detected models, without retrieving or outputting hardware identifiers.
// Unmatched adapters are retained instead of assigning memory to the wrong GPU.
func mergeHardwareGPUDetails(base, more []hardwareGPU) []hardwareGPU {
	original := len(base)
	matched := make([]bool, original)
	key := func(label *string) string {
		if label == nil {
			return ""
		}
		s := strings.ToLower(strings.TrimSpace(*label))
		if a := strings.LastIndexByte(s, '['); a >= 0 && strings.HasSuffix(s, "]") {
			s = s[a+1 : len(s)-1]
		}
		for _, p := range []string{"nvidia corporation ", "nvidia ", "(r)", "(tm)"} {
			s = strings.ReplaceAll(s, p, "")
		}
		return strings.Join(strings.Fields(s), " ")
	}
	for _, next := range more {
		k := key(next.Model)
		n := -1
		for i := 0; i < original && k != ""; i++ {
			if !matched[i] && key(base[i].Model) == k {
				n = i
				break
			}
		}
		if n < 0 {
			base = append(base, next)
			continue
		}
		matched[n] = true
		if next.Driver != nil {
			base[n].Driver = next.Driver
		}
		if next.DriverVersion != nil {
			base[n].DriverVersion = next.DriverVersion
		}
		if next.VRAMBytes != nil {
			base[n].VRAMBytes = next.VRAMBytes
		}
		if next.SharedMemoryBytes != nil {
			base[n].SharedMemoryBytes = next.SharedMemoryBytes
		}
	}
	return base
}
