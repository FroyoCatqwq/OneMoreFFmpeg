//go:build !linux && !windows && !darwin

package platform

func probeOSBaseline(_ *BaselineInfo) {}
