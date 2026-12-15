//go:build !windows && !linux

package hardware

import "context"

func probePlatform(_ context.Context, _ Options) platformProbeResult {
	return platformProbeResult{}
}

func probeRuntimes(_ context.Context, _ Options) runtimeProbeResult {
	return runtimeProbeResult{}
}
