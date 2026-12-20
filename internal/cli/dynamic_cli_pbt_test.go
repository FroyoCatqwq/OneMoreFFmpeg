package cli_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	urfave "github.com/urfave/cli/v3"
	"pgregory.net/rapid"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
)

func collectVisibleCommandPaths(t *testing.T) [][]string {
	t.Helper()
	root, err := appcli.New(appcli.RunOptions{Version: buildinfo.Info{Version: "test"}})
	require.NoError(t, err)

	var paths [][]string
	var walk func(cmd *urfave.Command, prefix []string)
	walk = func(cmd *urfave.Command, prefix []string) {
		for _, sub := range cmd.Commands {
			if sub == nil || sub.Hidden || sub.Name == "help" || sub.Name == "completion" {
				continue
			}
			cur := append(append([]string(nil), prefix...), sub.Name)
			paths = append(paths, cur)
			walk(sub, cur)
		}
	}
	walk(root, nil)
	return paths
}

// TestDynamicCLITreeIntrospectionHelpAndUsage walks the live urfave/cli command
// tree dynamically (zero hardcoded command list) and verifies that every visible
// command and subcommand responds cleanly to `--help` and `--usage`.
func TestDynamicCLITreeIntrospectionHelpAndUsage(t *testing.T) {
	paths := collectVisibleCommandPaths(t)
	require.NotEmpty(t, paths, "expected live CLI command tree to contain commands")

	for _, cmdPath := range paths {
		helpArgs := append(append([]string(nil), cmdPath...), "--help")
		opts, stdout, stderr := testOptions(helpArgs...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, "command %v --help failed: stderr=%s", cmdPath, stderr.String())
		require.NotEmpty(t, strings.TrimSpace(stdout.String()), "command %v --help produced empty output", cmdPath)

		if len(cmdPath) == 1 {
			usageArgs := []string{cmdPath[0], "--usage"}
			uOpts, uOut, uErr := testOptions(usageArgs...)
			uCode := appcli.Run(t.Context(), uOpts)
			require.Equal(t, 0, uCode, "command %v --usage failed: stderr=%s", cmdPath, uErr.String())
			require.NotEmpty(t, strings.TrimSpace(uOut.String()), "command %v --usage produced empty output", cmdPath)
		}
	}
}

// TestDynamicCLIWhereJSONEqualsNDJSONAndSetAlgebra runs property-based tests
// with a recursive random --where AST generator (zero hardcoded expressions)
// against live CLI outputs.
func TestDynamicCLIWhereJSONEqualsNDJSONAndSetAlgebra(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", strings.Join([]string{
		"Encoders:",
		" ------",
		" V..... libx264        libx264 H.264 / AVC (codec h264)",
		" V..... libsvtav1      SVT-AV1 encoder (codec av1)",
		" V..... h264_nvenc     NVIDIA NVENC H.264 encoder (codec h264)",
		" V..... hevc_amf       AMD AMF HEVC encoder (codec hevc)",
		" A..... aac            AAC (Advanced Audio Coding)",
		" A..... libmp3lame     libmp3lame MP3 (codec mp3)",
		" S..... srt            SubRip subtitle",
		"",
	}, "\n"))

	cacheDir := t.TempDir()
	type listTarget struct {
		name       string
		baseArgs   []string
		sliceField string
		itemField  string
		schemas    map[string]whereSchema
		memo       map[string][]string
	}
	listTargets := []*listTarget{
		{name: "capabilities_encoders", baseArgs: []string{"capabilities", "encoders", "--dir", fake.Dir, "--cache-dir", cacheDir}, sliceField: "items", itemField: "name"},
		{name: "capabilities_decoders", baseArgs: []string{"capabilities", "decoders", "--dir", fake.Dir, "--cache-dir", cacheDir}, sliceField: "items", itemField: "name"},
		{name: "capabilities_formats", baseArgs: []string{"capabilities", "formats", "--dir", fake.Dir, "--cache-dir", cacheDir}, sliceField: "items", itemField: "name"},
		{name: "capabilities_filters", baseArgs: []string{"capabilities", "filters", "--dir", fake.Dir, "--cache-dir", cacheDir}, sliceField: "items", itemField: "name"},
		{name: "provider_list", baseArgs: []string{"provider", "list"}, sliceField: "providers", itemField: "id"},
	}

	extractJSONItems := func(raw []byte, sliceField string) ([]map[string]any, error) {
		var env struct {
			Data map[string]json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, err
		}
		arrRaw, ok := env.Data[sliceField]
		if !ok {
			return nil, fmt.Errorf("missing data.%s in %s", sliceField, string(raw))
		}
		var items []map[string]any
		if err := json.Unmarshal(arrRaw, &items); err != nil {
			return nil, err
		}
		return items, nil
	}

	for _, target := range listTargets {
		target.schemas = make(map[string]whereSchema, 3)
		target.memo = make(map[string][]string)
		for _, detail := range []string{"compact", "standard", "full"} {
			args := append(append([]string(nil), target.baseArgs...), "--output-format", "json", "--detail", detail)
			opts, stdout, stderr := testOptions(args...)
			require.Equal(t, 0, appcli.Run(t.Context(), opts), "%s (%s): %s", target.name, detail, stderr.String())
			items, err := extractJSONItems(stdout.Bytes(), target.sliceField)
			require.NoError(t, err)
			require.NotEmpty(t, items, "%s (%s) returned empty %s", target.name, detail, target.sliceField)
			schema := introspectWhereSchema(items)
			require.NotEmpty(t, schema.Fields, "no dynamic where fields extracted for %s (%s)", target.name, detail)
			target.schemas[detail] = schema
		}
	}

	runKeys := func(rt *rapid.T, target *listTarget, format, detail, where string, limit int) []string {
		key := fmt.Sprintf("%s\x00%s\x00%s\x00%d", format, detail, where, limit)
		if cached, ok := target.memo[key]; ok {
			return cached
		}
		args := append(append([]string(nil), target.baseArgs...), "--output-format", format, "--detail", detail)
		if where != "" {
			args = append(args, "--where", where)
		}
		if limit > 0 {
			args = append(args, "--limit", fmt.Sprintf("%d", limit))
		}
		opts, stdout, stderr := testOptions(args...)
		code := appcli.Run(context.Background(), opts)
		if code != 0 {
			rt.Fatalf("cli %v failed (code=%d): stdout=%s stderr=%s", args, code, stdout.String(), stderr.String())
		}
		if format == "json" {
			items, err := extractJSONItems(stdout.Bytes(), target.sliceField)
			if err != nil {
				rt.Fatalf("invalid json output: %v\n%s", err, stdout.String())
			}
			out := make([]string, 0, len(items))
			for _, it := range items {
				out = append(out, fmt.Sprint(it[target.itemField]))
			}
			target.memo[key] = out
			return out
		}
		var out []string
		for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var frame struct {
				Type string         `json:"type"`
				Item map[string]any `json:"item"`
			}
			if err := json.Unmarshal([]byte(line), &frame); err != nil {
				rt.Fatalf("invalid ndjson frame %q: %v", line, err)
			}
			if frame.Type == "item" {
				out = append(out, fmt.Sprint(frame.Item[target.itemField]))
			}
		}
		target.memo[key] = out
		return out
	}

	coveredListTargets := make(map[string]struct{}, len(listTargets))
	nextForcedIdx := 0
	rapid.Check(t, func(rt *rapid.T) {
		var target *listTarget
		if nextForcedIdx < len(listTargets) {
			target = listTargets[nextForcedIdx]
			nextForcedIdx++
		} else {
			target = rapid.SampledFrom(listTargets).Draw(rt, "list_target")
		}
		coveredListTargets[target.name] = struct{}{}

		detail := rapid.SampledFrom([]string{"compact", "standard", "full"}).Draw(rt, "detail")
		schema := target.schemas[detail]
		exprA := schema.drawExpr(rt, "A", 1)
		exprB := schema.drawExpr(rt, "B", 1)
		law := rapid.IntRange(0, 2).Draw(rt, "law")

		switch law {
		case 0:
			exprAnd := fmt.Sprintf("(%s) && (%s)", exprA, exprB)
			jsonA := runKeys(rt, target, "json", detail, exprA, 0)
			jsonB := runKeys(rt, target, "json", detail, exprB, 0)
			jsonAnd := runKeys(rt, target, "json", detail, exprAnd, 0)
			ndjsonAnd := runKeys(rt, target, "ndjson", detail, exprAnd, 0)
			if !slices.Equal(jsonAnd, ndjsonAnd) {
				rt.Fatalf("[%s] json != ndjson for detail=%s where=%q: json=%v ndjson=%v", target.name, detail, exprAnd, jsonAnd, ndjsonAnd)
			}
			var wantInter []string
			for _, k := range jsonA {
				if slices.Contains(jsonB, k) {
					wantInter = append(wantInter, k)
				}
			}
			if !slices.Equal(jsonAnd, wantInter) {
				rt.Fatalf("[%s] AND intersection violated for where=%q: got=%v want=%v", target.name, exprAnd, jsonAnd, wantInter)
			}

		case 1:
			exprOr := fmt.Sprintf("(%s) || (%s)", exprA, exprB)
			jsonA := runKeys(rt, target, "json", detail, exprA, 0)
			jsonB := runKeys(rt, target, "json", detail, exprB, 0)
			jsonOr := runKeys(rt, target, "json", detail, exprOr, 0)
			for _, k := range jsonA {
				if !slices.Contains(jsonOr, k) {
					rt.Fatalf("[%s] OR union missing %q from A for where=%q", target.name, k, exprOr)
				}
			}
			for _, k := range jsonB {
				if !slices.Contains(jsonOr, k) {
					rt.Fatalf("[%s] OR union missing %q from B for where=%q", target.name, k, exprOr)
				}
			}
			limit := rapid.IntRange(1, 3).Draw(rt, "limit")
			jPage := runKeys(rt, target, "json", detail, exprOr, limit)
			ndPage := runKeys(rt, target, "ndjson", detail, exprOr, limit)
			if !slices.Equal(jPage, ndPage) {
				rt.Fatalf("[%s] paginated json != ndjson for where=%q limit=%d: json=%v ndjson=%v", target.name, exprOr, limit, jPage, ndPage)
			}
			if len(jPage) > limit {
				rt.Fatalf("[%s] limit=%d exceeded: got %d items", target.name, limit, len(jPage))
			}

		default:
			exprDoubleNeg := fmt.Sprintf("!(!(%s))", exprA)
			exprDeMorganL := fmt.Sprintf("!((%s) && (%s))", exprA, exprB)
			exprDeMorganR := fmt.Sprintf("(!(%s)) || (!(%s))", exprA, exprB)
			jsonA := runKeys(rt, target, "json", detail, exprA, 0)
			jsonDoubleNeg := runKeys(rt, target, "json", detail, exprDoubleNeg, 0)
			if !slices.Equal(jsonDoubleNeg, jsonA) {
				rt.Fatalf("[%s] double negation violated for where=%q: got=%v want=%v", target.name, exprDoubleNeg, jsonDoubleNeg, jsonA)
			}
			jsonDeMorganL := runKeys(rt, target, "json", detail, exprDeMorganL, 0)
			jsonDeMorganR := runKeys(rt, target, "json", detail, exprDeMorganR, 0)
			if !slices.Equal(jsonDeMorganL, jsonDeMorganR) {
				rt.Fatalf("[%s] De Morgan law violated: !(%s && %s)=%v vs (!A || !B)=%v", target.name, exprA, exprB, jsonDeMorganL, jsonDeMorganR)
			}
		}
	})
	require.Len(t, coveredListTargets, len(listTargets), "all list targets must be covered")

	rapid.Check(t, func(rt *rapid.T) {
		bad := drawMalformedWhereExpr(rt, "bad")
		opts, stdout, _ := testOptions("provider", "list", "--output-format", "json", "--detail", "standard", "--where", bad)
		code := appcli.Run(context.Background(), opts)
		if code == 0 {
			rt.Fatalf("expected malformed --where %q to fail", bad)
		}
		var env struct {
			Schema string `json:"schema"`
			Error  *struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
			rt.Fatalf("malformed --where %q produced invalid JSON error: %v (%s)", bad, err, stdout.String())
		}
		if env.Error == nil || env.Error.Code != "OMF-E1001" {
			rt.Fatalf("malformed --where %q returned %+v instead of OMF-E1001", bad, env.Error)
		}
	})
}
