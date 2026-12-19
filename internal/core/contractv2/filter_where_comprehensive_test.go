package contractv2_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/google/go-cmp/cmp"
	"pgregory.net/rapid"
)

func sampleFormatProbesWithVerifyCommands() []model.PreflightFormatProbe {
	return []model.PreflightFormatProbe{
		{
			Format:     "avi",
			Encoders:   []string{"h263p", "libmp3lame"},
			MediaTypes: []string{"video", "audio"},
			Declared:   true,
			Verified:   true,
			Status:     model.PreflightStatusSupported,
			VerifyCommands: []model.PreflightVerifyStep{
				{Phase: "probe", Tool: "ffprobe", CommandLine: "ffprobe -v error -show_streams out.avi"},
				{Phase: "decode", Tool: "ffmpeg", CommandLine: "ffmpeg -v error -i out.avi -f null -"},
			},
		},
		{
			Format:        "mkv",
			Encoders:      []string{"libx264", "aac"},
			MediaTypes:    []string{"video", "audio"},
			Declared:      true,
			Verified:      false,
			Status:        model.PreflightStatusDeclaredButFailed,
			FailureReason: "muxer timeout",
		},
	}
}

func TestWhereTruthySubfieldsAndVerifyCommands(t *testing.T) {
	t.Parallel()

	probes := sampleFormatProbesWithVerifyCommands()

	cases := []struct {
		name     string
		expr     string
		wantFmts []string
	}{
		{
			name:     "truthy_slice_verify_commands",
			expr:     `verify_commands`,
			wantFmts: []string{"avi"},
		},
		{
			name:     "negated_truthy_slice",
			expr:     `len(verify_commands) == 0`,
			wantFmts: []string{"mkv"},
		},
		{
			name:     "nested_any_subfield",
			expr:     `any(verify_commands, .phase == 'decode' && .tool == 'ffmpeg')`,
			wantFmts: []string{"avi"},
		},
		{
			name:     "pipe_and_len",
			expr:     `verify_commands | len() >= 2`,
			wantFmts: []string{"avi"},
		},
		{
			name:     "optional_chaining_and_nil_coalesce",
			expr:     `len(verify_commands) > 0 && (verify_commands[0]?.tool ?? '') == 'ffprobe'`,
			wantFmts: []string{"avi"},
		},
		{
			name:     "let_binding_and_map_predicate",
			expr:     `let tools = map(verify_commands, .tool); 'ffprobe' in tools && 'ffmpeg' in tools`,
			wantFmts: []string{"avi"},
		},
		{
			name:     "negative_index_and_command_line",
			expr:     `len(verify_commands) > 0 && verify_commands[-1].command_line contains 'out.avi'`,
			wantFmts: []string{"avi"},
		},
		{
			name:     "truthy_string_failure_reason",
			expr:     `failure_reason`,
			wantFmts: []string{"mkv"},
		},
		{
			name:     "ternary_expression",
			expr:     `verified ? (format == 'avi') : false`,
			wantFmts: []string{"avi"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dw := contractv2.NewDynamicWhere("preflight", tc.expr)
			got, _, _, compiled, _, err := contractv2.FilterDynamicSlice(
				probes,
				contractv2.DetailFull,
				contractv2.ProjectPreflightFormatProbe,
				nil,
				dw,
				0,
				"",
			)
			if err != nil || !compiled {
				t.Fatalf("expr %q failed: compiled=%v err=%v", tc.expr, compiled, err)
			}
			var gotFmts []string
			for _, item := range got {
				gotFmts = append(gotFmts, item.Format)
			}
			if diff := cmp.Diff(tc.wantFmts, gotFmts); diff != "" {
				t.Fatalf("expr %q mismatch (-want +got):\n%s", tc.expr, diff)
			}
		})
	}
}

func TestWhereDetailLevelFieldVisibilityAndDynamicHints(t *testing.T) {
	t.Parallel()

	probes := sampleFormatProbesWithVerifyCommands()
	dw := contractv2.NewDynamicWhere("preflight", "verify_commands")

	// At compact detail, verify_commands is NOT projected, so compilation must fail cleanly
	// and BuildDynamicWhereHint must recommend --detail standard / --detail full.
	_, _, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
		probes,
		contractv2.DetailCompact,
		contractv2.ProjectPreflightFormatProbe,
		nil,
		dw,
		0,
		"",
	)
	if compiled || err == nil {
		t.Fatalf("expected compact detail to reject verify_commands, got compiled=%v err=%v", compiled, err)
	}
	hint := contractv2.BuildDynamicWhereHint(contractv2.DetailCompact, itemEnv, nil)
	if !strings.Contains(hint, "detail=compact") || !strings.Contains(hint, "--detail full") {
		t.Fatalf("expected dynamic compact hint to mention detail=compact and --detail full, got: %s", hint)
	}

	// At compact and standard detail, fields present in compact/standard work seamlessly.
	for _, detail := range []contractv2.DetailLevel{contractv2.DetailCompact, contractv2.DetailStandard, contractv2.DetailFull} {
		dwFmt := contractv2.NewDynamicWhere("preflight", "format == 'avi' && 'libmp3lame' in encoders")
		got, _, total, ok, _, fErr := contractv2.FilterDynamicSlice(
			probes,
			detail,
			contractv2.ProjectPreflightFormatProbe,
			nil,
			dwFmt,
			0,
			"",
		)
		if fErr != nil || !ok || total != 1 || len(got) != 1 || got[0].Format != "avi" {
			t.Fatalf("detail=%s failed for format/encoders query: ok=%v total=%d err=%v", detail, ok, total, fErr)
		}
	}
}

func TestWhereExpandedExprLangBuiltins(t *testing.T) {
	t.Parallel()

	doc := map[string]any{
		"name":   "  LibX264_Encoder  ",
		"tags":   []string{"video", "h264", "software", "h264"},
		"scores": []int{10, 25, 40},
		"nested": map[string]any{"active": true, "level": 3},
	}

	exprs := []struct {
		expr string
		want bool
	}{
		{`trim(name) | lower() startsWith 'libx264'`, true},
		{`trim(name) | upper() endsWith 'ENCODER'`, true},
		{`replace(lower(trim(name)), '_', '-') == 'libx264-encoder'`, true},
		{`trim(name) matches '^LibX[0-9]+_'`, true},
		{`split('a,b,c', ',') | len() == 3`, true},
		{`join(uniq(tags), ',') contains 'software'`, true},
		{`count(tags, # == 'h264') == 2`, true},
		{`one(tags, # == 'software')`, true},
		{`none(tags, # == 'av1')`, true},
		{`all(scores, # >= 10)`, true},
		{`sum(scores) == 75 && min(scores) == 10 && max(scores) == 40`, true},
		{`first(scores) == 10 && last(scores) == 40`, true},
		{`scores[0:2] | len() == 2`, true},
		{`'active' in keys(nested) && nested.level == 3`, true},
		{`'av1' not in tags`, true},
		{`filter(scores, # > 20) | len() == 2`, true},
		{`find(scores, # > 20) == 25`, true},
		{`sort(scores)[-1] == 40`, true},
		{`(nested?.missing ?? 'fallback') == 'fallback'`, true},
	}

	for _, tc := range exprs {
		dw := contractv2.NewDynamicWhere("custom", tc.expr)
		matched, compiled, _, err := dw.EvalDocument(doc)
		if err != nil || !compiled {
			t.Fatalf("expr %q failed: compiled=%v err=%v", tc.expr, compiled, err)
		}
		if matched != tc.want {
			t.Fatalf("expr %q = %v, want %v", tc.expr, matched, tc.want)
		}
	}
}

func TestRapidPropertyDynamicWhereMatchesReferenceFilter(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(1, 20).Draw(rt, "n")
		vendors := []string{"nvidia", "amd", "intel"}
		kinds := []string{"discrete", "integrated"}
		gpus := make([]model.GPUAdapter, n)
		for i := range n {
			gpus[i] = model.GPUAdapter{
				Index:           i,
				Name:            rapid.StringMatching(`GPU-[A-Z0-9]{3,8}`).Draw(rt, "name"),
				Vendor:          rapid.SampledFrom(vendors).Draw(rt, "vendor"),
				Kind:            rapid.SampledFrom(kinds).Draw(rt, "kind"),
				DedicatedVRAMMB: rapid.Uint64Range(256, 24576).Draw(rt, "vram"),
			}
		}

		detail := rapid.SampledFrom([]contractv2.DetailLevel{
			contractv2.DetailCompact,
			contractv2.DetailStandard,
			contractv2.DetailFull,
		}).Draw(rt, "detail")

		threshold := rapid.Uint64Range(512, 16384).Draw(rt, "threshold")
		targetVendor := rapid.SampledFrom(vendors).Draw(rt, "targetVendor")

		exprStr := "vendor == '" + targetVendor + "' && dedicated_vram_mib >= " + strconv.FormatUint(threshold, 10)
		dw := contractv2.NewDynamicWhere("hardware", exprStr)
		got, _, total, compiled, _, err := contractv2.FilterDynamicSlice(
			gpus, detail, contractv2.ProjectGPU, nil, dw, 0, "",
		)
		if err != nil || !compiled {
			rt.Fatalf("detail=%s expr=%q failed: compiled=%v err=%v", detail, exprStr, compiled, err)
		}

		var want []contractv2.GPUView
		for _, g := range gpus {
			if g.Vendor == targetVendor && g.DedicatedVRAMMB >= threshold {
				want = append(want, contractv2.ProjectGPU(g, detail))
			}
		}
		if want == nil {
			want = []contractv2.GPUView{}
		}
		if total != len(want) {
			rt.Fatalf("total=%d, want %d", total, len(want))
		}
		if diff := cmp.Diff(want, got); diff != "" {
			rt.Fatalf("detail=%s expr=%q mismatch (-want +got):\n%s", detail, exprStr, diff)
		}
	})
}
