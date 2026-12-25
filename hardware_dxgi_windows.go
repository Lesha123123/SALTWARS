package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// Documented DXGI 1.1 ABI. The reserved words below are deliberately never
// read: they contain vendor/device IDs and an adapter LUID, neither of which
// belongs in the report. Unlike CIM AdapterRAM, SIZE_T is 64-bit in our PE.
// https://learn.microsoft.com/windows/win32/api/dxgi/ns-dxgi-dxgi_adapter_desc1
type dxgiAdapterDesc1 struct {
	Description          [128]uint16
	_                    [4]uint32 // vendor/device/subsystem/revision ignored
	DedicatedVideoMemory uintptr
	_                    uintptr // dedicated system memory (not requested)
	SharedSystemMemory   uintptr
	_                    [2]uint32 // LUID ignored
	Flags                uint32
}

type dxgiGUID struct {
	Data1        uint32
	Data2, Data3 uint16
	Data4        [8]byte
}

type dxgiCOM struct{ vtable *[14]uintptr }

func dxgiResultOK(result uintptr) bool { return int32(result) >= 0 }
func windowsDXGI(root string) []hardwareGPU {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Absolute system path: never load a DLL supplied by the game archive.
	dll := syscall.NewLazyDLL(filepath.Join(root, "System32", "dxgi.dll"))
	create := dll.NewProc("CreateDXGIFactory1")
	if create.Find() != nil {
		return nil
	}
	// IID_IDXGIFactory1: 770aae78-f26f-4dba-a829-253c83d1b387
	iid := dxgiGUID{0x770aae78, 0xf26f, 0x4dba, [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	var factory *dxgiCOM
	hr, _, _ := create.Call(uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&factory)))
	if !dxgiResultOK(hr) || factory == nil {
		return nil
	}
	defer syscall.SyscallN(factory.vtable[2], uintptr(unsafe.Pointer(factory))) // IUnknown::Release
	var out []hardwareGPU
	for i := uintptr(0); i < 32; i++ {
		var adapter *dxgiCOM
		// IDXGIFactory1::EnumAdapters1, after the 12 inherited slots.
		hr, _, _ = syscall.SyscallN(factory.vtable[12], uintptr(unsafe.Pointer(factory)), i, uintptr(unsafe.Pointer(&adapter)))
		if !dxgiResultOK(hr) || adapter == nil {
			break
		}
		var desc dxgiAdapterDesc1
		// IDXGIAdapter1::GetDesc1, after the 10 inherited slots.
		hr, _, _ = syscall.SyscallN(adapter.vtable[10], uintptr(unsafe.Pointer(adapter)), uintptr(unsafe.Pointer(&desc)))
		syscall.SyscallN(adapter.vtable[2], uintptr(unsafe.Pointer(adapter)))
		if !dxgiResultOK(hr) || desc.Flags&2 != 0 {
			continue
		} // no software renderer
		model := hardwareLabel(syscall.UTF16ToString(desc.Description[:]))
		if model == nil {
			continue
		}
		out = append(out, hardwareGPU{Model: model, VRAMBytes: hardwareGPUMemoryBytes(uint64(desc.DedicatedVideoMemory)), SharedMemoryBytes: hardwareGPUMemoryBytes(uint64(desc.SharedSystemMemory))})
	}
	return out
}

// A potentially defective graphics driver runs in a short child invocation
// of this same executable. A native crash or timeout cannot prevent the
// main diagnostic process from saving CPU/OS and CIM GPU information.
func boundedWindowsDXGI() []hardwareGPU {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	var out []hardwareGPU
	if json.Unmarshal(hardwareProbe(exe, 4*time.Second, "--hardware-dxgi-probe"), &out) != nil {
		return nil
	}
	return out
}

func hardwareAuxiliaryMode() bool {
	if len(os.Args) != 2 || os.Args[1] != "--hardware-dxgi-probe" {
		return false
	}
	var out []hardwareGPU
	if root := os.Getenv("SystemRoot"); filepath.IsAbs(root) {
		out = windowsDXGI(root)
	}
	_ = json.NewEncoder(os.Stdout).Encode(out)
	return true
}
