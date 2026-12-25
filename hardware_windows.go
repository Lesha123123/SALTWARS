package main

import (
	"os"
	"path/filepath"
	"time"
)

// Local CIM only. Explicit property projection means no ComputerName,
// UserName, PNPDeviceID, BIOS/serials, profiles, installed applications,
// adapter addresses or other personal/system-identifying fields are output.
const hardwarePowerShell = `
try { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 } catch {}
$ErrorActionPreference = 'Stop'
$cpu = @(); $gpu = @(); $ram = $null; $os = $null
try { $cpu = @(Get-CimInstance -ClassName Win32_Processor -Property Name,Architecture,NumberOfCores,NumberOfLogicalProcessors | ForEach-Object {
  [ordered]@{model=$_.Name; architecture=$_.Architecture; cores=$_.NumberOfCores; threads=$_.NumberOfLogicalProcessors}
}) } catch {}
try { $gpu = @(Get-CimInstance -ClassName Win32_VideoController -Property Name,DriverVersion | ForEach-Object {
  [ordered]@{model=$_.Name; driverVersion=$_.DriverVersion}
}) } catch {}
try { $ram = (Get-CimInstance -ClassName Win32_ComputerSystem -Property TotalPhysicalMemory).TotalPhysicalMemory } catch {}
try { $os = Get-CimInstance -ClassName Win32_OperatingSystem -Property Caption,Version | Select-Object -First 1 | ForEach-Object {
  [ordered]@{name=$_.Caption; version=$_.Version}
} } catch {}
ConvertTo-Json -InputObject ([ordered]@{cpu=$cpu; gpu=$gpu; ramBytes=$ram; os=$os}) -Depth 4 -Compress
`

func collectPlatformHardware(r *hardwareReport) {
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) {
		return
	}
	ps := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	decodeWindowsHardware(r, hardwareProbe(ps, 12*time.Second, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", hardwarePowerShell))
	// AdapterRAM is a 32-bit CIM field and truncates modern cards. Use the
	// system graphics interface instead. If unavailable, keep explicit nulls.
	r.GPUs = mergeHardwareGPUDetails(r.GPUs, boundedWindowsDXGI())
}
