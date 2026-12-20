package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
)

func TestCLIVersionV2FormatsAndDetails(t *testing.T) {
	info := buildinfo.Info{
		Version:   "v1.4.0-pre1",
		GoVersion: "go1.27.5",
		Commit:    "1234567890ab",
		BuildTime: "2026-12-18T12:00:00Z",
		OS:        "windows",
		Arch:      "amd64",
	}

	var compactJSON, fullJSON, compactCBOR bytes.Buffer
	var stderr bytes.Buffer

	code := Run(t.Context(), RunOptions{
		Args:    []string{"one-more-ffmpeg", "version", "--output-format", "json", "--detail", "compact"},
		Stdout:  &compactJSON,
		Stderr:  &stderr,
		Version: info,
	})
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("compact json failed: code=%d stderr=%q", code, stderr.String())
	}

	code = Run(t.Context(), RunOptions{
		Args:    []string{"one-more-ffmpeg", "version", "--output-format", "json", "--detail", "full"},
		Stdout:  &fullJSON,
		Stderr:  &stderr,
		Version: info,
	})
	if code != 0 {
		t.Fatalf("full json failed: code=%d stderr=%q", code, stderr.String())
	}
	if compactJSON.Len() >= fullJSON.Len() {
		t.Fatalf("expected compact(%d) < full(%d)", compactJSON.Len(), fullJSON.Len())
	}

	code = Run(t.Context(), RunOptions{
		Args:    []string{"one-more-ffmpeg", "version", "--output-format", "cbor", "--detail", "compact"},
		Stdout:  &compactCBOR,
		Stderr:  &stderr,
		Version: info,
	})
	if code != 0 {
		t.Fatalf("compact cbor failed: code=%d stderr=%q", code, stderr.String())
	}

	var envJSON, envCBOR contractv2.Envelope[contractv2.VersionView]
	if err := contractv2.Decode(contractv2.FormatJSON, compactJSON.Bytes(), &envJSON); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if err := contractv2.Decode(contractv2.FormatCBOR, compactCBOR.Bytes(), &envCBOR); err != nil {
		t.Fatalf("decode cbor: %v", err)
	}
	if envJSON.Schema != envCBOR.Schema || envJSON.OK != envCBOR.OK || envJSON.Command != envCBOR.Command || envJSON.Detail != envCBOR.Detail || envJSON.Data != envCBOR.Data {
		t.Fatalf("json vs cbor mismatch:\njson=%+v\ncbor=%+v", envJSON, envCBOR)
	}
	if envJSON.Schema != contractv2.SchemaVersion || !envJSON.OK || envJSON.Data.Version != "v1.4.0-pre1" {
		t.Fatalf("unexpected envelope: %+v", envJSON)
	}
}

func TestCLIV2AtomicOutputFileAndStreaming(t *testing.T) {
	info := buildinfo.Info{
		Version:   "v1.4.0-pre1",
		GoVersion: "go1.27.5",
		Commit:    "abcdef123456",
		BuildTime: "2026-12-18T12:00:00Z",
		OS:        "windows",
		Arch:      "amd64",
	}

	outPath := filepath.Join(t.TempDir(), "nested", "version.cborseq")
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), RunOptions{
		Args:    []string{"one-more-ffmpeg", "version", "--output-format", "cbor-seq", "--output-file", outPath},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: info,
	})
	if code != 0 || stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("cbor-seq file output failed: code=%d stdout=%d stderr=%q", code, stdout.Len(), stderr.String())
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	var frames []contractv2.StreamFrame
	for frame, decErr := range contractv2.DecodeStream(bytes.NewReader(raw), contractv2.FormatCBORSeq) {
		if decErr != nil {
			t.Fatalf("decode cbor-seq: %v", decErr)
		}
		frames = append(frames, frame)
	}
	if len(frames) != 3 || frames[0].Type != contractv2.FrameMeta || frames[1].Type != contractv2.FrameItem || frames[2].Type != contractv2.FrameEnd {
		t.Fatalf("unexpected cbor-seq frames: %+v", frames)
	}
}

func TestCLIV2InvalidDetailReturnsErrorEnvelope(t *testing.T) {
	info := buildinfo.Info{
		Version:   "v1.4.0-pre1",
		GoVersion: "go1.27.5",
		Commit:    "1234567890ab",
		BuildTime: "2026-12-18T12:00:00Z",
		OS:        "windows",
		Arch:      "amd64",
	}
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), RunOptions{
		Args:    []string{"one-more-ffmpeg", "version", "--output-format", "json", "--detail", "invalid"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: info,
	})
	if code == 0 {
		t.Fatalf("expected non-zero exit code for invalid detail")
	}
	var env contractv2.Envelope[struct{}]
	if err := contractv2.Decode(contractv2.FormatJSON, stdout.Bytes(), &env); err != nil {
		t.Fatalf("decode v2 error envelope: %v (stdout=%q)", err, stdout.String())
	}
	if env.Schema != contractv2.SchemaError || env.OK || env.Error == nil || env.Error.Code != "OMF-E1001" {
		t.Fatalf("unexpected v2 error envelope: %+v (err=%+v)", env, env.Error)
	}
}
