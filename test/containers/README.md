# Containerized Fault-Injection Tests (`testcontainers-go`)

> **Scope**: Isolated opt-in Docker fault-injection Go module (`github.com/FroyoCatqwq/OneMoreFFmpeg/test/containers`) · **Main Test Index**: [`test/README.md`](../README.md)

This sub-module hosts opt-in Docker container tests powered by [`testcontainers-go`](https://github.com/testcontainers/testcontainers-go).

Keeping it isolated preserves a fast, zero-Docker `go test ./...` and keeps Docker SDK / OpenTelemetry dependencies out of the root `go.mod` and release SBOMs.

(Docker tests complement—never replace—native Windows API and real GPU/FFmpeg tests.)

## Covered Scenarios

- HTTP `301` / `302` redirects (`download --release`) and `404` handling;
- Mid-stream TCP drop with automatic HTTP `Range` resume (`/drop-once`);
- Persistent truncated stream failure (`/incomplete`);
- SHA-256 verification failure (`OMF-E4003` on `/corrupt`);
- Abrupt socket reset and abnormal container exit (`/crash`).

## Running

```bash
# From repo root (requires a running Docker daemon)
mise run test-containers
# or: nox -s containers

# Directly inside test/containers (set OMF_REQUIRE_DOCKER=1 in CI to fail if Docker is unavailable)
cd test/containers && go test -tags=containers -v ./...
```
