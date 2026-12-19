//go:build containers

package containers_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

//go:embed fault_server.py
var faultServerScript []byte

var expectedPayload = bytes.Repeat([]byte("OneMoreFFmpeg-Container-Fault-Payload-"), 4096)

func expectedPayloadSHA256() string {
	sum := sha256.Sum256(expectedPayload)
	return hex.EncodeToString(sum[:])
}

func buildCLI(t *testing.T) string {
	t.Helper()
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)

	binName := "one-more-ffmpeg"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(t.TempDir(), binName)

	cmd := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", binPath, "./cmd/one-more-ffmpeg")
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "build one-more-ffmpeg: %s", string(out))
	return binPath
}

func startFaultServerContainer(t *testing.T) (string, testcontainers.Container) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	req := testcontainers.ContainerRequest{
		Image:        "python:3.13-alpine",
		ExposedPorts: []string{"8080/tcp"},
		Cmd:          []string{"python3", "/app/fault_server.py"},
		Files: []testcontainers.ContainerFile{
			{
				Reader:            bytes.NewReader(faultServerScript),
				ContainerFilePath: "/app/fault_server.py",
				FileMode:          0o644,
			},
		},
		WaitingFor: wait.ForHTTP("/healthz").WithPort("8080/tcp").WithStartupTimeout(60 * time.Second),
	}
	ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		if os.Getenv("OMF_REQUIRE_DOCKER") != "1" {
			t.Skipf("Docker daemon unavailable for opt-in testcontainers suite (set OMF_REQUIRE_DOCKER=1 to fail hard): %v", err)
		}
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		termCtx, termCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer termCancel()
		_ = ctr.Terminate(termCtx)
	})

	host, err := ctr.Host(ctx)
	require.NoError(t, err)
	mappedPort, err := ctr.MappedPort(ctx, "8080/tcp")
	require.NoError(t, err)
	return fmt.Sprintf("http://%s:%s", host, mappedPort.Port()), ctr
}

func writeReleaseJSON(t *testing.T, url, sha string) string {
	t.Helper()
	target := "linux64"
	if runtime.GOOS == "windows" {
		target = "win64"
	}
	payload := map[string]any{
		"schema":          "onemoreffmpeg.release/v1",
		"provider":        "custom",
		"repository":      "custom",
		"channel":         "daily",
		"release_tag":     "container-test",
		"release_id":      sha[:12],
		"published_at":    "2026-12-17T00:00:00Z",
		"asset_name":      "ffmpeg-container-test.zip",
		"asset_url":       url,
		"asset_sha256":    sha,
		"variant":         "gpl",
		"linkage":         "static",
		"target":          target,
		"license_hint":    "gpl",
		"redistributable": true,
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "release.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}

func runDownloadJSON(t *testing.T, bin, releasePath string) (int, map[string]any, string) {
	t.Helper()
	homeDir := t.TempDir()
	dlDir := t.TempDir()

	cmd := exec.CommandContext(
		t.Context(),
		bin,
		"download",
		"--release", releasePath,
		"--dir", dlDir,
		"--min-speed", "0",
		"--output-format", "json", "--detail", "full",
	)
	cmd.Env = append(os.Environ(),
		"ONE_MORE_FFMPEG_HOME="+homeDir,
		"OMF_DISABLE_HTTP3=1",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()

	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		require.ErrorAs(t, err, &exitErr, "unexpected exec error: %v (stderr=%s)", err, stderr.String())
		exitCode = exitErr.ExitCode()
	}

	var parsed map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &parsed), "stdout must be valid JSON: %s (stderr=%s)", stdout.String(), stderr.String())
	return exitCode, parsed, stderr.String()
}

func TestContainerDownloadFaultMatrix(t *testing.T) {
	bin := buildCLI(t)
	baseURL, ctr := startFaultServerContainer(t)
	sha := expectedPayloadSHA256()

	t.Run("http_301_redirect_succeeds", func(t *testing.T) {
		rel := writeReleaseJSON(t, baseURL+"/redirect-301", sha)
		code, body, _ := runDownloadJSON(t, bin, rel)
		require.Equal(t, 0, code, "body=%v", body)
		assert.Equal(t, true, body["ok"])
		data := body["data"].(map[string]any)
		assert.Equal(t, true, data["verified"])
		assert.Equal(t, sha, data["sha256"])
	})

	t.Run("http_302_redirect_succeeds", func(t *testing.T) {
		rel := writeReleaseJSON(t, baseURL+"/redirect-302", sha)
		code, body, _ := runDownloadJSON(t, bin, rel)
		require.Equal(t, 0, code, "body=%v", body)
		assert.Equal(t, true, body["ok"])
	})

	t.Run("http_404_returns_download_error", func(t *testing.T) {
		rel := writeReleaseJSON(t, baseURL+"/not-found", sha)
		code, body, _ := runDownloadJSON(t, bin, rel)
		require.NotEqual(t, 0, code)
		assert.Equal(t, false, body["ok"])
		assert.Equal(t, "onemoreffmpeg.error/v1", body["schema"])
	})

	t.Run("mid_stream_drop_recovers_via_range_resume", func(t *testing.T) {
		rel := writeReleaseJSON(t, baseURL+"/drop-once", sha)
		code, body, _ := runDownloadJSON(t, bin, rel)
		require.Equal(t, 0, code, "expected Range auto-resume after single drop, body=%v", body)
		assert.Equal(t, true, body["ok"])
	})

	t.Run("persistent_incomplete_download_fails_cleanly", func(t *testing.T) {
		rel := writeReleaseJSON(t, baseURL+"/incomplete", sha)
		code, body, _ := runDownloadJSON(t, bin, rel)
		require.NotEqual(t, 0, code)
		assert.Equal(t, false, body["ok"])
		assert.Equal(t, "onemoreffmpeg.error/v1", body["schema"])
	})

	t.Run("checksum_mismatch_rejected", func(t *testing.T) {
		rel := writeReleaseJSON(t, baseURL+"/corrupt", sha)
		code, body, _ := runDownloadJSON(t, bin, rel)
		require.NotEqual(t, 0, code)
		assert.Equal(t, false, body["ok"])
		assert.Equal(t, "OMF-E4003", body["code"])
	})

	t.Run("abrupt_server_crash_fails_without_panic", func(t *testing.T) {
		rel := writeReleaseJSON(t, baseURL+"/crash", sha)
		code, body, _ := runDownloadJSON(t, bin, rel)
		require.NotEqual(t, 0, code)
		assert.Equal(t, false, body["ok"])
		assert.Equal(t, "onemoreffmpeg.error/v1", body["schema"])

		// Also verify graceful failure when the container process itself exits abnormally.
		stopCtx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		_ = ctr.Stop(stopCtx, nil)

		relStopped := writeReleaseJSON(t, baseURL+"/ok/ffmpeg.zip", sha)
		code2, body2, _ := runDownloadJSON(t, bin, relStopped)
		require.NotEqual(t, 0, code2)
		assert.Equal(t, false, body2["ok"])
	})
}
