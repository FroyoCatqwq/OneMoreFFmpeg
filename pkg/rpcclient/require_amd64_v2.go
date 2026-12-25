//go:build amd64 && !amd64.v2

package rpcclient

// OneMoreFFmpeg pkg/rpcclient strictly requires GOAMD64=v2 (x86-64-v2 + AVX) on amd64.
const _ uint = "OneMoreFFmpeg pkg/rpcclient requires GOAMD64=v2 (x86-64-v2 + AVX) on amd64"
