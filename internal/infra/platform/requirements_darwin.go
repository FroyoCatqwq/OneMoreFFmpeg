//go:build darwin

package platform

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func probeOSBaseline(info *BaselineInfo) {
	info.Requirement = fmt.Sprintf("macOS >= %s (Sonoma, Apple Silicon arm64)", MinMacOSVersion)
	ver := detectMacOSVersion()
	if ver != "" {
		info.MacOSVersion = ver
		info.Detected = "macOS " + ver
	}
}

func detectMacOSVersion() string {
	if raw, err := unix.Sysctl("kern.osproductversion"); err == nil {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			return trimmed
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "sw_vers", "-productVersion").Output(); err == nil {
		if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
			return trimmed
		}
	}
	if rel, err := unix.Sysctl("kern.osrelease"); err == nil {
		if inferred := macOSVersionFromDarwinKernel(rel); inferred != "" {
			return inferred
		}
	}
	return ""
}

// macOSVersionFromDarwinKernel maps Darwin kernel major versions (e.g. 23.x ->
// macOS 14.0 Sonoma, 24.x -> macOS 15.0 Sequoia) as a last-resort fallback.
func macOSVersionFromDarwinKernel(rel string) string {
	majorStr, _, _ := strings.Cut(strings.TrimSpace(rel), ".")
	major, err := strconv.Atoi(majorStr)
	if err != nil || major < 20 {
		return ""
	}
	return fmt.Sprintf("%d.0", major-9)
}
