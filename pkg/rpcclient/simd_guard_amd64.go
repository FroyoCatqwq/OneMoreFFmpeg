//go:build amd64 && amd64.v2

package rpcclient

import (
	"fmt"
	"os"
	"strings"

	"github.com/klauspost/cpuid/v2"
)

func init() {
	if err := checkAMD64SIMDBaseline(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "FATAL [OMF-E1004]: %v\n", err)
		os.Exit(1)
	}
}

func checkAMD64SIMDBaseline() error {
	var missing []string
	if lvl := cpuid.CPU.X64Level(); lvl > 0 && lvl < 2 {
		missing = append(missing, fmt.Sprintf("x86-64-v2 (detected x86-64-v%d)", lvl))
	}
	if !cpuid.CPU.Has(cpuid.SSE3) {
		missing = append(missing, "SSE3")
	}
	if !cpuid.CPU.Has(cpuid.SSSE3) {
		missing = append(missing, "SSSE3")
	}
	if !cpuid.CPU.Has(cpuid.SSE4) {
		missing = append(missing, "SSE4.1")
	}
	if !cpuid.CPU.Has(cpuid.SSE42) {
		missing = append(missing, "SSE4.2")
	}
	if !cpuid.CPU.Has(cpuid.POPCNT) {
		missing = append(missing, "POPCNT")
	}
	if !cpuid.CPU.Has(cpuid.CX16) {
		missing = append(missing, "CMPXCHG16B")
	}
	if !cpuid.CPU.Has(cpuid.AVX) {
		missing = append(missing, "AVX")
	}
	if !cpuid.CPU.Has(cpuid.OSXSAVE) {
		missing = append(missing, "OSXSAVE")
	}
	if len(missing) > 0 {
		return fmt.Errorf(
			"CPU does not satisfy mandatory x86-64-v2 + AVX baseline (missing: %s); OneMoreFFmpeg rpcclient cannot start",
			strings.Join(missing, ", "),
		)
	}
	return nil
}
