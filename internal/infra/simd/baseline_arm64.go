//go:build arm64 && goexperiment.simd

package simd

import (
	"fmt"
	"os"
	"runtime"

	"github.com/klauspost/cpuid/v2"
)

func init() {
	if err := verifyHostCPU(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "FATAL [OMF-E1004]: %v\n", err)
		os.Exit(1)
	}
}

func verifyHostCPU() error {
	// ARMv8.0-A guarantees ASIMD (NEON) across linux/arm64 and darwin/arm64.
	return nil
}

func hostProfile() Profile {
	hasNEON := cpuid.CPU.Has(cpuid.ASIMD) || runtime.GOARCH == "arm64"
	kernels := []string{
		"goarm64:v8.0",
		"archsimd:neon",
		"sonic:simd",
		"zstd:simd",
	}
	if cpuid.CPU.Has(cpuid.SHA2) {
		kernels = append(kernels, "sha256:arm64-sha2")
	}
	return Profile{
		Arch:             runtime.GOARCH,
		Baseline:         "armv8.0-a+neon",
		HasNEON:          hasNEON,
		HasSHANI:         cpuid.CPU.Has(cpuid.SHA2),
		GoExperimentSIMD: true,
		JSONEngine:       "sonic+json/v2",
		ActiveKernels:    kernels,
	}
}
