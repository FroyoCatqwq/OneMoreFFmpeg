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
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
)

func TestHumanTextV2LimitCursorDetailAndRejectWhere(t *testing.T) {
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

	// Human text mode MUST reject --where with OMF-E1001 and hint --match/--flags/--status.
	var rejectBuf bytes.Buffer
	rejectOpts := v2OutputOptions{
		Detail:    "full",
		DetailSet: true,
		Where:     "media_type == 'audio'",
		Limit:     2,
	}
	err := writeHumanResultV2(&rejectBuf, "capabilities", sample, "fallback", rejectOpts, false)
	if err == nil {
		t.Fatalf("expected human text mode to reject --where")
	}
	if !strings.Contains(err.Error(), "OMF-E1001") || !strings.Contains(err.Error(), "--output-format") {
		t.Fatalf("expected OMF-E1001 --output-format guidance, got: %v", err)
	}

	// Human text mode still honors --detail/--limit/--cursor without --where.
	var buf bytes.Buffer
	opts := v2OutputOptions{
		Detail:    "full",
		DetailSet: true,
		Limit:     2,
	}
	if err := writeHumanResultV2(&buf, "capabilities", sample, "fallback", opts, false); err != nil {
		t.Fatalf("writeHumanResultV2 failed: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "a64multi") || !strings.Contains(out, "aac") {
		t.Fatalf("expected first 2 encoders, got:\n%s", out)
	}
	if strings.Contains(out, "ac3") || strings.Contains(out, "libopus") {
		t.Fatalf("limit=2 did not cap output:\n%s", out)
	}
	if !strings.Contains(out, "cursor: 2") {
		t.Fatalf("expected next cursor hint in text output:\n%s", out)
	}

	// Compact detail + cursor page 2.
	var compactBuf bytes.Buffer
	compactOpts := v2OutputOptions{
		Detail:    "compact",
		DetailSet: true,
		Limit:     2,
		Cursor:    "2",
	}
	if err := writeHumanResultV2(&compactBuf, "capabilities", sample, "fallback", compactOpts, false); err != nil {
		t.Fatalf("writeHumanResultV2 compact failed: %v", err)
	}
	compactOut := compactBuf.String()
	if !strings.Contains(compactOut, "ac3") || !strings.Contains(compactOut, "libopus") || strings.Contains(compactOut, "a64multi") {
		t.Fatalf("expected page 2 (ac3, libopus) in compact view, got:\n%s", compactOut)
	}
}

func TestProviderListWhereJSONAndTextAtomicFileOutput(t *testing.T) {
	t.Parallel()

	// Structured JSON supports --where + --limit + --output.
	tmpJSON := filepath.Join(t.TempDir(), "providers.json")
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), RunOptions{
		Args: []string{
			"one-more-ffmpeg", "provider", "list",
			"--output-format", "json",
			"--detail", "full",
			"--where", "id == 'official' && 'stable' in channels",
			"--limit", "1",
			"--output", tmpJSON,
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

	// Human text mode supports --detail + --limit + --output (without --where).
	tmpText := filepath.Join(t.TempDir(), "providers.txt")
	stdout.Reset()
	stderr.Reset()
	code = Run(t.Context(), RunOptions{
		Args: []string{
			"one-more-ffmpeg", "provider", "list",
			"--output-format", "text",
			"--detail", "full",
			"--limit", "1",
			"--output", tmpText,
		},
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

	// Human text mode rejects --where with OMF-E1001.
	stdout.Reset()
	stderr.Reset()
	code = Run(t.Context(), RunOptions{
		Args: []string{
			"one-more-ffmpeg", "provider", "list",
			"--output-format", "text",
			"--where", "id == 'official'",
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code == 0 {
		t.Fatalf("expected non-zero exit code for --where in text mode")
	}
	if !strings.Contains(stderr.String(), "OMF-E1001") || !strings.Contains(stderr.String(), "--match") {
		t.Fatalf("expected OMF-E1001 with --match hint in stderr, got:\n%s", stderr.String())
	}

	// Legacy --json rejects --where with OMF-E1001.
	stdout.Reset()
	stderr.Reset()
	code = Run(t.Context(), RunOptions{
		Args: []string{
			"one-more-ffmpeg", "provider", "list",
			"--json",
			"--where", "id == 'official'",
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code == 0 {
		t.Fatalf("expected non-zero exit code for --where under legacy --json")
	}
	if !strings.Contains(stdout.String(), "OMF-E1001") {
		t.Fatalf("expected OMF-E1001 in legacy --json error envelope, got:\n%s", stdout.String())
	}
}

func TestWhereErrorsIncludeAvailableFieldsHint(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), RunOptions{
		Args: []string{
			"one-more-ffmpeg", "provider", "list",
			"--output-format", "json",
			"--where", "nonexistent_field == 'x'",
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code == 0 {
		t.Fatalf("expected non-zero exit code for invalid --where field")
	}
	if !strings.Contains(stdout.String(), "available item fields (detail=compact)") || !strings.Contains(stdout.String(), "--detail full") {
		t.Fatalf("expected dynamic available fields hint in json error envelope, got:\n%s", stdout.String())
	}

	// v1.4.0-pre3: experimental --where works dynamically on ALL JSON/NDJSON commands including version.
	stdout.Reset()
	stderr.Reset()
	code = Run(t.Context(), RunOptions{
		Args: []string{
			"one-more-ffmpeg", "version",
			"--output-format", "json",
			"--where", "version startsWith '1.4'",
		},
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
			{
				Format:     "avi",
				Encoders:   []string{"h263p", "libmp3lame"},
				MediaTypes: []string{"video", "audio"},
				CodecKey:   "h263p+libmp3lame",
				Declared:   true,
				Verified:   true,
				Status:     model.PreflightStatusSupported,
			},
			{
				Format:        "mp4",
				Encoders:      []string{"h263p"},
				MediaTypes:    []string{"video"},
				CodecKey:      "h263p",
				Declared:      true,
				Verified:      false,
				Status:        model.PreflightStatusDeclaredButFailed,
				FailureReason: "muxer_rejected",
			},
		},
	}

	// Single JSON with --where "verified == true" must return the verified format probe.
	var jsonBuf bytes.Buffer
	if err := writeResultV2(&jsonBuf, "preflight", sample, v2OutputOptions{
		Format: contractv2.FormatJSON,
		Detail: "compact",
		Where:  "verified == true",
	}); err != nil {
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

	// Streaming NDJSON with format-specific expression.
	var ndjsonBuf bytes.Buffer
	if err := writeResultV2(&ndjsonBuf, "preflight", sample, v2OutputOptions{
		Format: contractv2.FormatNDJSON,
		Detail: "standard",
		Where:  "format == 'avi' && 'h263p' in encoders",
	}); err != nil {
		t.Fatalf("writeResultV2 preflight format ndjson failed: %v", err)
	}
	if !strings.Contains(ndjsonBuf.String(), `"codec_key":"h263p+libmp3lame"`) || strings.Contains(ndjsonBuf.String(), `"mp4"`) {
		t.Fatalf("unexpected ndjson stream output:\n%s", ndjsonBuf.String())
	}

	// Human text mode with --detail compact renders format probes (not 0/0 checks).
	var humanBuf bytes.Buffer
	if err := writeHumanResultV2(&humanBuf, "preflight", sample, "fallback", v2OutputOptions{
		Detail:    "compact",
		DetailSet: true,
		Limit:     1,
	}, false); err != nil {
		t.Fatalf("writeHumanResultV2 preflight format failed: %v", err)
	}
	if !strings.Contains(humanBuf.String(), "format/avi [h263p+libmp3lame]") || !strings.Contains(humanBuf.String(), "1/2 format probes") {
		t.Fatalf("unexpected human format probe rendering:\n%s", humanBuf.String())
	}
}

func TestWhereCommandAllowlistStrictness(t *testing.T) {
	t.Parallel()

	allowed := []string{
		"capabilities encoders",
		"capabilities decoders",
		"capabilities check-args",
		"preflight",
		"detect",
		"hardware",
		"provider list",
		"provider.list",
		"journal list",
		"journal.list",
		"validate",
		"doctor",
	}
	for _, cmd := range allowed {
		if _, ok := contractv2.WhereFieldGuide(cmd); !ok {
			t.Errorf("expected WhereFieldGuide(%q) == true", cmd)
		}
	}

	rejected := []string{
		"capabilities",
		"capabilities all",
		"capabilities topic",
		"capabilities options",
		"capabilities common-args",
		"capabilities inspect",
		"capabilities batch",
		"provider",
		"provider add",
		"provider.add",
		"journal",
		"journal rollback",
		"journal.rollback",
		"resolve",
		"download",
		"install",
		"uninstall",
		"upgrade",
		"update",
		"env status",
	}
	for _, cmd := range rejected {
		if _, ok := contractv2.WhereFieldGuide(cmd); ok {
			t.Errorf("expected WhereFieldGuide(%q) == false", cmd)
		}
	}

	// Verify capabilities all supports dynamic document-level --where on its actual JSON fields.
	var buf bytes.Buffer
	err := writeResultV2(&buf, "capabilities", model.CapabilitySet{InstallationID: "inst-1"}, v2OutputOptions{
		Format: contractv2.FormatJSON,
		Where:  "installation_id == 'inst-1'",
	})
	if err != nil || !strings.Contains(buf.String(), "inst-1") {
		t.Fatalf("expected dynamic --where on capabilities all to succeed, got err=%v out=%s", err, buf.String())
	}

	// PipeSafeWriter wrapping a non-TTY buffer must not report as TTY.
	if output.IsTerminalOutput(output.NewPipeSafeWriter(&buf)) {
		t.Fatalf("bytes.Buffer wrapped in PipeSafeWriter must not report IsTerminalOutput=true")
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
		{
			name:      "preflight_where_list_membership_example",
			args:      []string{"one-more-ffmpeg", "preflight", "--where", "", "--generate-shell-completion"},
			wantItems: []string{"format == 'avi' && 'libx264' in encoders", "encoders:", "media_types:"},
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

func TestFormatWhereHintIncludesListFieldGuidance(t *testing.T) {
	t.Parallel()

	preflightHint := contractv2.FormatWhereHint("preflight")
	if !strings.Contains(preflightHint, "list fields (encoders, media_types, verify_commands) support") {
		t.Fatalf("expected list fields hint for preflight, got: %s", preflightHint)
	}
	if !strings.Contains(preflightHint, "format == 'avi' && 'libx264' in encoders") {
		t.Fatalf("expected encoders membership example in preflight hint, got: %s", preflightHint)
	}

	providerHint := contractv2.FormatWhereHint("provider list")
	if !strings.Contains(providerHint, "list fields (channels, variants, linkages) support") {
		t.Fatalf("expected list fields hint for provider list, got: %s", providerHint)
	}
}
