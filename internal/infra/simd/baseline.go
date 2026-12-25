//go:build goexperiment.simd

// Package simd enforces OneMoreFFmpeg's hardware SIMD baseline (x86-64-v2 + AVX
// on amd64, ARMv8.0-A + NEON on arm64) at both compile time and process startup,
// and exposes vectorized hot-path kernels combining Go 1.27 simd/archsimd,
// Plan 9 SSE4.2/AVX assembly, and bytedance/sonic SIMD JSON.
package simd

import (
	"fmt"
	"strings"
)

// AMD64Flags captures the x86-64 microarchitecture and AVX capability bits
// validated at process startup.
type AMD64Flags struct {
	X64Level   int
	SSE3       bool
	SSSE3      bool
	SSE41      bool
	SSE42      bool
	POPCNT     bool
	CMPXCHG16B bool
	AVX        bool
	OSXSAVE    bool
}

// Profile describes the enforced SIMD baseline and active acceleration engines
// for the current binary and host CPU.
type Profile struct {
	Arch             string   `json:"arch"`
	Baseline         string   `json:"baseline"`
	X64Level         int      `json:"x64_level,omitempty"`
	HasX64V2         bool     `json:"has_x64_v2,omitempty"`
	HasAVX           bool     `json:"has_avx,omitempty"`
	HasAVX2          bool     `json:"has_avx2,omitempty"`
	HasSSE42         bool     `json:"has_sse42,omitempty"`
	HasPOPCNT        bool     `json:"has_popcnt,omitempty"`
	HasSHANI         bool     `json:"has_sha_ni,omitempty"`
	HasNEON          bool     `json:"has_neon,omitempty"`
	GoExperimentSIMD bool     `json:"goexperiment_simd"`
	JSONEngine       string   `json:"json_engine"`
	ActiveKernels    []string `json:"active_kernels"`
}

// EvaluateAMD64 validates that an amd64 host satisfies x86-64-v2 + AVX.
// Missing any required instruction set returns a descriptive error listing all
// absent features.
func EvaluateAMD64(flags AMD64Flags) error {
	var missing []string
	if flags.X64Level > 0 && flags.X64Level < 2 {
		missing = append(missing, fmt.Sprintf("x86-64-v2 (detected x86-64-v%d)", flags.X64Level))
	}
	if !flags.SSE3 {
		missing = append(missing, "SSE3")
	}
	if !flags.SSSE3 {
		missing = append(missing, "SSSE3")
	}
	if !flags.SSE41 {
		missing = append(missing, "SSE4.1")
	}
	if !flags.SSE42 {
		missing = append(missing, "SSE4.2")
	}
	if !flags.POPCNT {
		missing = append(missing, "POPCNT")
	}
	if !flags.CMPXCHG16B {
		missing = append(missing, "CMPXCHG16B")
	}
	if !flags.AVX {
		missing = append(missing, "AVX")
	}
	if !flags.OSXSAVE {
		missing = append(missing, "OSXSAVE")
	}
	if len(missing) > 0 {
		return fmt.Errorf(
			"CPU does not satisfy mandatory x86-64-v2 + AVX instruction set baseline (missing: %s); OneMoreFFmpeg cannot start on this processor",
			strings.Join(missing, ", "),
		)
	}
	return nil
}

// ActiveProfile returns the verified SIMD profile for the current process.
func ActiveProfile() Profile {
	return hostProfile()
}

// RequireSupported validates the current host CPU against the mandatory SIMD
// baseline (x86-64-v2 + AVX on amd64; ARMv8.0-A + NEON on arm64).
func RequireSupported() error {
	return verifyHostCPU()
}
