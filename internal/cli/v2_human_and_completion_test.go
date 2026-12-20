package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestProviderListWhereJSONAndTextAtomicFileOutput(t *testing.T) {
	t.Parallel()

	tmpJSON := filepath.Join(t.TempDir(), "providers.json")
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), RunOptions{
		Args: []string{
			"one-more-ffmpeg", "provider", "list",
			"--output-format", "json", "--detail", "full",
			"--where", "id == 'official' && 'stable' in channels",
			"--limit", "1", "--output-file", tmpJSON,
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 0 {
		t.Fatalf("provider list --output-format json --where failed (code=%d): stderr=%s", code, stderr.String())
	}
	raw, err := os.ReadFile(tmpJSON)
	if err != nil {
		t.Fatalf("read atomic output file: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, `"official"`) || strings.Contains(text, `"martin-riedl"`) {
		t.Fatalf("provider list --where did not filter properly:\n%s", text)
	}
	if !strings.Contains(text, `"redistributable":true`) {
		t.Fatalf("expected full detail redistributable field:\n%s", text)
	}

	tmpText := filepath.Join(t.TempDir(), "providers.txt")
	stdout.Reset()
	stderr.Reset()
	code = Run(t.Context(), RunOptions{
		Args:   []string{"one-more-ffmpeg", "provider", "list", "--output-format", "text", "--detail", "full", "--limit", "1", "--output-file", tmpText},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 0 {
		t.Fatalf("provider list --output-format text --limit failed (code=%d): stderr=%s", code, stderr.String())
	}
	textRaw, err := os.ReadFile(tmpText)
	if err != nil {
		t.Fatalf("read text atomic output file: %v", err)
	}
	if !strings.Contains(string(textRaw), "redistributable=true") {
		t.Fatalf("expected full detail redistributable in text output:\n%s", string(textRaw))
	}

	stdout.Reset()
	stderr.Reset()
	code = Run(t.Context(), RunOptions{
		Args:   []string{"one-more-ffmpeg", "provider", "list", "--output-format", "text", "--where", "id == 'official'"},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code == 0 {
		t.Fatalf("expected non-zero exit code for --where in text mode")
	}
	if !strings.Contains(stderr.String(), "OMF-E1001") || !strings.Contains(stderr.String(), "--match") {
		t.Fatalf("expected OMF-E1001 with --match hint in stderr, got:\n%s", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = Run(t.Context(), RunOptions{
		Args:   []string{"one-more-ffmpeg", "provider", "list", "--json"},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 2 {
		t.Fatalf("expected exit code 2 for removed --json flag, got %d", code)
	}
	if !strings.Contains(stderr.String(), "OMF-E7001") {
		t.Fatalf("expected OMF-E7001 for removed --json flag, got:\n%s", stderr.String())
	}
}

func TestWhereErrorsIncludeAvailableFieldsHint(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), RunOptions{
		Args:   []string{"one-more-ffmpeg", "provider", "list", "--output-format", "json", "--where", "nonexistent_field == 'x'"},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code == 0 {
		t.Fatalf("expected non-zero exit code for invalid --where field")
	}
	if !strings.Contains(stdout.String(), "available item fields (detail=compact)") || !strings.Contains(stdout.String(), "--detail full") {
		t.Fatalf("expected dynamic available fields hint in json error envelope, got:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = Run(t.Context(), RunOptions{
		Args:    []string{"one-more-ffmpeg", "version", "--output-format", "json", "--where", "version startsWith '1.4'"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.New("1.4.0-pre3", "test", "2026-12-19T00:00:00Z"),
	})
	if code != 0 {
		t.Fatalf("expected exit code 0 for --where on version, got %d: stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "1.4.0-pre3") {
		t.Fatalf("expected version payload in json envelope, got:\n%s", stdout.String())
	}
}

func TestPreflightFormatProbesWhereJSONAndNDJSON(t *testing.T) {
	t.Parallel()

	sample := model.PreflightData{
		Schema:         model.PreflightSchema,
		InstallationID: "inst-test",
		Scope:          "format",
		Summary:        model.PreflightSummary{Total: 2, Supported: 1, Verified: 1, DeclaredButFailed: 1},
		Checks:         []model.PreflightCheck{},
		FormatProbes: []model.PreflightFormatProbe{
			{Format: "avi", Encoders: []string{"h263p", "libmp3lame"}, MediaTypes: []string{"video", "audio"}, CodecKey: "h263p+libmp3lame", Declared: true, Verified: true, Status: model.PreflightStatusSupported},
			{Format: "mp4", Encoders: []string{"h263p"}, MediaTypes: []string{"video"}, CodecKey: "h263p", Declared: true, Verified: false, Status: model.PreflightStatusDeclaredButFailed, FailureReason: "muxer_rejected"},
		},
	}

	var jsonBuf bytes.Buffer
	if err := writeResultV2(&jsonBuf, "preflight", sample, v2OutputOptions{Format: contractv2.FormatJSON, Detail: "compact", Where: "verified == true"}); err != nil {
		t.Fatalf("writeResultV2 preflight format json failed: %v", err)
	}
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			FormatProbes []contractv2.PreflightFormatProbeView `json:"format_probes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(jsonBuf.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal json: %v\nraw=%s", err, jsonBuf.String())
	}
	if !env.OK || len(env.Data.FormatProbes) != 1 || env.Data.FormatProbes[0].Format != "avi" || !env.Data.FormatProbes[0].Verified {
		t.Fatalf("expected 1 verified avi format probe, got: %+v", env.Data.FormatProbes)
	}

	var ndjsonBuf bytes.Buffer
	if err := writeResultV2(&ndjsonBuf, "preflight", sample, v2OutputOptions{Format: contractv2.FormatNDJSON, Detail: "standard", Where: "format == 'avi' && 'h263p' in encoders"}); err != nil {
		t.Fatalf("writeResultV2 preflight format ndjson failed: %v", err)
	}
	if !strings.Contains(ndjsonBuf.String(), `"codec_key":"h263p+libmp3lame"`) || strings.Contains(ndjsonBuf.String(), `"mp4"`) {
		t.Fatalf("unexpected ndjson stream output:\n%s", ndjsonBuf.String())
	}
}
