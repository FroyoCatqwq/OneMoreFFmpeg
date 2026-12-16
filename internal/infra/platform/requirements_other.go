//go:build !linux && !windows

package platform

func probeOSBaseline(_ *BaselineInfo) {}
