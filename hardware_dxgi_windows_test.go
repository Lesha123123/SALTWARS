//go:build windows && amd64

package main

import (
	"testing"
	"unsafe"
)

// Compile-time ABI witness for the distributed amd64 PE (the Windows
// runtime itself is exercised only on a real Windows machine).
var (
	_ [unsafe.Offsetof(dxgiAdapterDesc1{}.DedicatedVideoMemory) - 272]byte
	_ [272 - unsafe.Offsetof(dxgiAdapterDesc1{}.DedicatedVideoMemory)]byte
	_ [unsafe.Offsetof(dxgiAdapterDesc1{}.SharedSystemMemory) - 288]byte
	_ [288 - unsafe.Offsetof(dxgiAdapterDesc1{}.SharedSystemMemory)]byte
	_ [unsafe.Offsetof(dxgiAdapterDesc1{}.Flags) - 304]byte
	_ [304 - unsafe.Offsetof(dxgiAdapterDesc1{}.Flags)]byte
	_ [unsafe.Sizeof(dxgiAdapterDesc1{}) - 312]byte
	_ [312 - unsafe.Sizeof(dxgiAdapterDesc1{})]byte
)

func TestHardwareDXGIABI(t *testing.T) {
	if !dxgiResultOK(0) || dxgiResultOK(0x887a0002) {
		t.Fatal("HRESULT failure handling")
	}
}
