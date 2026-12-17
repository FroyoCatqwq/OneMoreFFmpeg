# Containerized Fault-Injection Tests (`testcontainers-go`)

This isolated Go module (`github.com/FroyoCatqwq/OneMoreFFmpeg/test/containers`) hosts opt-in Docker container tests powered by [`testcontainers-go`](https://github.com/testcontainers/testcontainers-go).

## Why an Isolated Sub-Module?

- Keeps root `go.mod`, `go.sum`, `govulncheck`, and release SBOMs free from Docker SDK / OpenTelemetry transitive dependencies.
- Keeps `go test ./...` fast and zero-Docker by default.
- Docker containers **do not** replace Windows native API tests (named pipes, HKCU registry, DXGI/NVML) or real GPU/FFmpeg hardware tests.

## Covered Fault Scenarios

- HTTP `301` and `302` redirects (`download --release`)
- HTTP `404` error handling
- Mid-stream TCP drop with automatic HTTP `Range` resume (`/drop-once`)
- Persistent incomplete/truncated stream failure (`/incomplete`)
- SHA-256 checksum verification failure (`OMF-E4003` on `/corrupt`)
- Abrupt socket reset & container abnormal exit (`/crash` + stopped container)

## Running

```bash
# Requires a running Docker daemon
cd test/containers
go test -tags=containers -v ./...

# Fail hard if Docker is unavailable (e.g. dedicated CI job)
OMF_REQUIRE_DOCKER=1 go test -tags=containers -v ./...

# Or via mise / nox from repo root
mise run test-containers
nox -s containers
```
