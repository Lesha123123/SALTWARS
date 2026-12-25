//go:build !linux && !windows

package main

func collectPlatformHardware(r *hardwareReport) {}

func hardwareAuxiliaryMode() bool { return false }
