//go:build !goexperiment.simd

package simd

// OneMoreFFmpeg v1.4.4+ enables Go 1.27 native SIMD intrinsics (simd/archsimd).
// Recompile with GOEXPERIMENT=simd (and GOAMD64=v2 on amd64).
const _ uint = "OneMoreFFmpeg requires GOEXPERIMENT=simd (Go 1.27 simd/archsimd); set GOEXPERIMENT=simd"
