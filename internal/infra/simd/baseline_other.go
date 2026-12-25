//go:build !amd64 && !arm64 && goexperiment.simd

package simd

import "runtime"

func verifyHostCPU() error {
	return nil
}

func hostProfile() Profile {
	return Profile{
		Arch:             runtime.GOARCH,
		Baseline:         "portable",
		GoExperimentSIMD: true,
		JSONEngine:       "json/v2",
		ActiveKernels:    []string{"portable"},
	}
}
