package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
)

func TestWhereCommandAllowlistStrictness(t *testing.T) {
	t.Parallel()

	allowed := []string{
		"capabilities encoders", "capabilities decoders", "capabilities check-args",
		"preflight", "detect", "hardware",
		"provider list", "provider.list", "journal list", "journal.list",
		"validate", "doctor",
	}
	for _, cmd := range allowed {
		if _, ok := contractv2.WhereFieldGuide(cmd); !ok {
			t.Errorf("expected WhereFieldGuide(%q) == true", cmd)
		}
	}

	rejected := []string{
		"capabilities", "capabilities all", "capabilities topic", "capabilities options",
		"capabilities common-args", "capabilities inspect", "capabilities batch",
		"provider", "provider add", "provider.add",
		"journal", "journal rollback", "journal.rollback",
		"resolve", "download", "install", "uninstall", "upgrade", "update", "env status",
	}
	for _, cmd := range rejected {
		if _, ok := contractv2.WhereFieldGuide(cmd); ok {
			t.Errorf("expected WhereFieldGuide(%q) == false", cmd)
		}
	}

	var buf bytes.Buffer
	err := writeResultV2(&buf, "capabilities", model.CapabilitySet{InstallationID: "inst-1"}, v2OutputOptions{
		Format: contractv2.FormatJSON,
		Where:  "installation_id == 'inst-1'",
	})
	if err != nil || !strings.Contains(buf.String(), "inst-1") {
		t.Fatalf("expected dynamic --where on capabilities all to succeed, got err=%v out=%s", err, buf.String())
	}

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
			code := Run(t.Context(), RunOptions{Args: tc.args, Stdout: &stdout, Stderr: &stderr})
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
