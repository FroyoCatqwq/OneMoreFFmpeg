//go:build amd64 && !amd64.v2

package simd

// OneMoreFFmpeg v1.4.4+ strictly requires x86-64-v2 + AVX on amd64.
// Recompile with GOAMD64=v2 (or newer) and GOEXPERIMENT=simd.
const _ uint = "OneMoreFFmpeg requires GOAMD64=v2 (x86-64-v2 + AVX) on amd64; set GOAMD64=v2 GOEXPERIMENT=simd"
