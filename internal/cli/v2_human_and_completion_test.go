package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestHumanTextV2FilterLimitCursorAndDetail(t *testing.T) {
	t.Parallel()

	sample := model.CapabilityListData{
		Schema:         model.CapabilityListSchema,
		InstallationID: "inst-test",
		Kind:           "encoders",
		CacheHit:       true,
		TotalEntries:   4,
		Entries: []model.CapabilityEntry{
			{Name: "a64multi", Flags: "Video, Supports direct rendering method 1", Description: "C64 video", Raw: " V....D a64multi C64 video"},
			{Name: "aac", Flags: "Audio, Supports direct rendering method 1", Description: "AAC audio", Raw: " A....D aac AAC audio"},
			{Name: "ac3", Flags: "Audio, Supports direct rendering method 1", Description: "AC-3 audio", Raw: " A....D ac3 AC-3 audio"},
			{Name: "libopus", Flags: "Audio, Frame-level multithreading", Description: "Opus audio", Raw: " AF...D libopus Opus audio"},
		},
	}

	var buf bytes.Buffer
	opts := v2OutputOptions{
		Detail:    "full",
		DetailSet: true,
		Where:     "media_type == 'audio'",
		Limit:     2,
	}
	if err := writeHumanResultV2(&buf, "capabilities", sample, "fallback", opts, false); err != nil {
		t.Fatalf("writeHumanResultV2 failed: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "a64multi") {
		t.Fatalf("video encoder leaked into audio --where filter:\n%s", out)
	}
	if !strings.Contains(out, "aac") || !strings.Contains(out, "ac3") {
		t.Fatalf("expected first 2 audio encoders, got:\n%s", out)
	}
	if strings.Contains(out, "libopus") {
		t.Fatalf("limit=2 did not cap output:\n%s", out)
	}
	if !strings.Contains(out, "cursor: 2") {
		t.Fatalf("expected next cursor hint in text output:\n%s", out)
	}

	// Compact detail level must STILL match media_type == 'audio' (filter runs on DetailFull).
	var compactBuf bytes.Buffer
	compactOpts := v2OutputOptions{
		Detail:    "compact",
		DetailSet: true,
		Where:     "media_type == 'audio'",
		Limit:     1,
		Cursor:    "2",
	}
	if err := writeHumanResultV2(&compactBuf, "capabilities", sample, "fallback", compactOpts, false); err != nil {
		t.Fatalf("writeHumanResultV2 compact failed: %v", err)
	}
	compactOut := compactBuf.String()
	if !strings.Contains(compactOut, "libopus") || strings.Contains(compactOut, "aac") {
		t.Fatalf("expected page 2 (libopus) in compact view, got:\n%s", compactOut)
	}
}

func TestProviderListWhereTextAndJSONAndAtomicFileOutput(t *testing.T) {
	t.Parallel()

	tmpFile := filepath.Join(t.TempDir(), "providers.txt")
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), RunOptions{
		Args: []string{
			"one-more-ffmpeg", "provider", "list",
			"--output-format", "text",
			"--detail", "full",
			"--where", "id == 'official' && 'stable' in channels",
			"--limit", "1",
			"--output", tmpFile,
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 0 {
		t.Fatalf("provider list --where failed (code=%d): stderr=%s", code, stderr.String())
	}
	raw, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("read atomic output file: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "official") || strings.Contains(text, "martin-riedl") {
		t.Fatalf("provider list --where did not filter properly:\n%s", text)
	}
	if !strings.Contains(text, "redistributable=true") {
		t.Fatalf("expected full detail redistributable field:\n%s", text)
	}
}

func TestWhereErrorsIncludeAvailableFieldsHint(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), RunOptions{
		Args: []string{
			"one-more-ffmpeg", "provider", "list",
			"--output-format", "text",
			"--where", "nonexistent_field == 'x'",
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code == 0 {
		t.Fatalf("expected non-zero exit code for invalid --where field")
	}
	if !strings.Contains(stderr.String(), "available fields:") || !strings.Contains(stderr.String(), "channels") {
		t.Fatalf("expected available fields hint in stderr, got:\n%s", stderr.String())
	}

	// Non-filterable command must reject --where with OMF-E1001.
	stdout.Reset()
	stderr.Reset()
	code = Run(t.Context(), RunOptions{
		Args: []string{
			"one-more-ffmpeg", "version",
			"--output-format", "json",
			"--where", "version != ''",
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.New("1.4.0-pre3", "test", "2026-12-18T00:00:00Z"),
	})
	if code == 0 {
		t.Fatalf("expected non-zero exit code for --where on version")
	}
	if !strings.Contains(stdout.String(), "OMF-E1001") {
		t.Fatalf("expected OMF-E1001 in json error envelope, got:\n%s", stdout.String())
	}
}

func TestCompletionV2GlobalFlagsAcrossSubcommands(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      []string
		wantItems []string
	}{
		{
			name:      "provider_list_output_format",
			args:      []string{"one-more-ffmpeg", "provider", "list", "--output-format", "", "--generate-shell-completion"},
			wantItems: []string{"text:", "json:", "ndjson:", "cbor:", "cbor-seq:"},
		},
		{
			name:      "provider_list_detail",
			args:      []string{"one-more-ffmpeg", "provider", "list", "--detail", "", "--generate-shell-completion"},
			wantItems: []string{"compact:", "standard:", "full:"},
		},
		{
			name:      "provider_list_where_fields",
			args:      []string{"one-more-ffmpeg", "provider", "list", "--where", "", "--generate-shell-completion"},
			wantItems: []string{"id == 'official'", "channels:"},
		},
		{
			name:      "capabilities_encoders_output_format_inline",
			args:      []string{"one-more-ffmpeg", "capabilities", "encoders", "--output-format=cb", "--generate-shell-completion"},
			wantItems: []string{"--output-format=cbor:", "--output-format=cbor-seq:"},
		},
		{
			name:      "capabilities_encoders_where_fields",
			args:      []string{"one-more-ffmpeg", "capabilities", "encoders", "--where", "", "--generate-shell-completion"},
			wantItems: []string{"media_type == 'audio'", "hwaccel:"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := Run(t.Context(), RunOptions{
				Args:   tc.args,
				Stdout: &stdout,
				Stderr: &stderr,
			})
			if code != 0 {
				t.Fatalf("completion returned code=%d stderr=%s", code, stderr.String())
			}
			out := stdout.String()
			for _, want := range tc.wantItems {
				if !strings.Contains(out, want) {
					t.Fatalf("missing completion item %q in output:\n%s", want, out)
				}
			}
		})
	}
}

func TestProjectSliceCompactStillMatchesFullFields(t *testing.T) {
	t.Parallel()

	filter, err := contractv2.CompileFilter("media_type == 'audio'")
	if err != nil {
		t.Fatalf("CompileFilter: %v", err)
	}
	records := []contractv2.CapabilityRecord{
		{Name: "libx264", Kind: "encoders", MediaType: "video"},
		{Name: "aac", Kind: "encoders", MediaType: "audio"},
	}
	items, _, total, err := contractv2.FilterAndPaginate(records, contractv2.DetailCompact, contractv2.ProjectCapability, filter, 10, "")
	if err != nil {
		t.Fatalf("FilterAndPaginate: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].Name != "aac" {
		t.Fatalf("expected 1 audio encoder under compact detail, got total=%d items=%+v", total, items)
	}
}
