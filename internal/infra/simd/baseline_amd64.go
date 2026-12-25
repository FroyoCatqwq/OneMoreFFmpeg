//go:build amd64 && amd64.v2 && goexperiment.simd

package simd

import (
	"fmt"
	"os"
	"runtime"
	"simd/archsimd"

	"github.com/klauspost/cpuid/v2"
)

var (
	hostHasAVX2 = cpuid.CPU.Has(cpuid.AVX2) && archsimd.X86.AVX2()
)

func init() {
	if err := verifyHostCPU(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "FATAL [OMF-E1004]: %v\n", err)
		os.Exit(1)
	}
}

func currentAMD64Flags() AMD64Flags {
	return AMD64Flags{
		X64Level:   cpuid.CPU.X64Level(),
		SSE3:       cpuid.CPU.Has(cpuid.SSE3),
		SSSE3:      cpuid.CPU.Has(cpuid.SSSE3),
		SSE41:      cpuid.CPU.Has(cpuid.SSE4),
		SSE42:      cpuid.CPU.Has(cpuid.SSE42),
		POPCNT:     cpuid.CPU.Has(cpuid.POPCNT),
		CMPXCHG16B: cpuid.CPU.Has(cpuid.CX16),
		AVX:        cpuid.CPU.Has(cpuid.AVX) && archsimd.X86.AVX(),
		OSXSAVE:    cpuid.CPU.Has(cpuid.OSXSAVE),
	}
}

func verifyHostCPU() error {
	return EvaluateAMD64(currentAMD64Flags())
}

func hostProfile() Profile {
	flags := currentAMD64Flags()
	kernels := []string{
		"goamd64:v2",
		"archsimd:avx",
		"asm:sse4.2+avx",
		"sonic:simd",
		"zstd:simd",
	}
	if hostHasAVX2 {
		kernels = append(kernels, "archsimd:avx2", "sha256:avx2")
	}
	if cpuid.CPU.Has(cpuid.SHA) {
		kernels = append(kernels, "sha256:sha-ni")
	}
	return Profile{
		Arch:             runtime.GOARCH,
		Baseline:         "x86-64-v2+avx",
		X64Level:         flags.X64Level,
		HasX64V2:         flags.X64Level >= 2 && flags.SSE42 && flags.POPCNT,
		HasAVX:           flags.AVX,
		HasAVX2:          hostHasAVX2,
		HasSSE42:         flags.SSE42,
		HasPOPCNT:        flags.POPCNT,
		HasSHANI:         cpuid.CPU.Has(cpuid.SHA),
		GoExperimentSIMD: true,
		JSONEngine:       "sonic+json/v2",
		ActiveKernels:    kernels,
	}
}
