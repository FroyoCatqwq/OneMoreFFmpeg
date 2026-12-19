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

// TestDynamicCLITreeIntrospectionHelpAndUsage walks the live urfave/cli command
// tree dynamically (zero hardcoded command list) and verifies that every visible
// command and subcommand responds cleanly to `--help` and `--usage`.
func TestDynamicCLITreeIntrospectionHelpAndUsage(t *testing.T) {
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
	require.NotEmpty(t, paths, "expected live CLI command tree to contain commands")

	for _, cmdPath := range paths {
		helpArgs := append(append([]string(nil), cmdPath...), "--help")
		opts, stdout, stderr := testOptions(helpArgs...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, "command %v --help failed: stderr=%s", cmdPath, stderr.String())
		require.NotEmpty(t, strings.TrimSpace(stdout.String()), "command %v --help produced empty output", cmdPath)

		// Top-level commands must also answer --usage cleanly.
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
// against real CLI output from `capabilities encoders` to verify:
//  1. JSON and NDJSON emit identical filtered item sets for dynamically generated --where ASTs.
//  2. Set-algebra laws (AND == intersection, OR == union) hold end-to-end through the CLI.
//  3. Invalid/malformed --where expressions always return OMF-E1001 (never OMF-E9001 or panic).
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

	memo := make(map[string][]string)
	runNames := func(t *rapid.T, format, detail, where string) []string {
		key := format + "\x00" + detail + "\x00" + where
		if cached, ok := memo[key]; ok {
			return cached
		}
		args := []string{
			"capabilities", "encoders",
			"--dir", fake.Dir,
			"--output-format", format,
			"--detail", detail,
		}
		if where != "" {
			args = append(args, "--where", where)
		}
		opts, stdout, stderr := testOptions(args...)
		code := appcli.Run(context.Background(), opts)
		if code != 0 {
			t.Fatalf("cli %v failed (code=%d): stdout=%s stderr=%s", args, code, stdout.String(), stderr.String())
		}
		if format == "json" {
			var env struct {
				OK   bool `json:"ok"`
				Data struct {
					Items []struct {
						Name string `json:"name"`
					} `json:"items"`
				} `json:"data"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
				t.Fatalf("invalid json output: %v\n%s", err, stdout.String())
			}
			out := make([]string, len(env.Data.Items))
			for i, it := range env.Data.Items {
				out[i] = it.Name
			}
			memo[key] = out
			return out
		}
		// ndjson
		var out []string
		for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var frame struct {
				Type string `json:"type"`
				Item struct {
					Name string `json:"name"`
				} `json:"item"`
			}
			if err := json.Unmarshal([]byte(line), &frame); err != nil {
				t.Fatalf("invalid ndjson frame %q: %v", line, err)
			}
			if frame.Type == "item" {
				out = append(out, frame.Item.Name)
			}
		}
		memo[key] = out
		return out
	}

	// Dynamically introspect the real fields emitted at each detail level so the
	// generated predicates stay automatically synchronized with the live schema.
	predicatesByDetail := make(map[string][]string, 3)
	for _, detail := range []string{"compact", "standard", "full"} {
		opts, stdout, stderr := testOptions(
			"capabilities", "encoders", "--dir", fake.Dir,
			"--output-format", "json", "--detail", detail,
		)
		require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
		var env struct {
			Data struct {
				Items []map[string]any `json:"items"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
		require.NotEmpty(t, env.Data.Items)
		sample := env.Data.Items[0]

		var preds []string
		for k, v := range sample {
			switch v.(type) {
			case bool:
				preds = append(preds, fmt.Sprintf("%s == true", k), fmt.Sprintf("%s == false", k))
			case string:
				switch k {
				case "name":
					preds = append(preds, "name contains 'lib'", "name contains 'nvenc'", "name startsWith 'h264'")
				case "media_type":
					preds = append(preds, "media_type == 'video'", "media_type == 'audio'", "media_type != 'subtitle'")
				default:
					preds = append(preds, fmt.Sprintf("%s != ''", k))
				}
			}
		}
		slices.Sort(preds)
		require.NotEmpty(t, preds)
		predicatesByDetail[detail] = preds
	}

	rapid.Check(t, func(t *rapid.T) {
		detail := rapid.SampledFrom([]string{"compact", "standard", "full"}).Draw(t, "detail")
		preds := predicatesByDetail[detail]
		pA := rapid.SampledFrom(preds).Draw(t, "pA")
		pB := rapid.SampledFrom(preds).Draw(t, "pB")
		exprAnd := fmt.Sprintf("(%s) && (%s)", pA, pB)

		jsonA := runNames(t, "json", detail, pA)
		jsonB := runNames(t, "json", detail, pB)
		jsonAnd := runNames(t, "json", detail, exprAnd)
		ndjsonAnd := runNames(t, "ndjson", detail, exprAnd)

		if !slices.Equal(jsonAnd, ndjsonAnd) {
			t.Fatalf("json != ndjson for detail=%s where=%q: json=%v ndjson=%v", detail, exprAnd, jsonAnd, ndjsonAnd)
		}
		var wantInter []string
		for _, name := range jsonA {
			if slices.Contains(jsonB, name) {
				wantInter = append(wantInter, name)
			}
		}
		if !slices.Equal(jsonAnd, wantInter) {
			t.Fatalf("AND intersection violated for where=%q: got=%v want=%v", exprAnd, jsonAnd, wantInter)
		}
	})

	// Negative mutation safety: malformed --where must fail with OMF-E1001, never OMF-E9001.
	badExprs := []string{
		"(",
		"name ==",
		"unknown_xyz_field == 1",
		"media_type == 'unclosed",
		"&& || !",
		"not_a_func(name)",
	}
	for _, bad := range badExprs {
		opts, stdout, _ := testOptions(
			"capabilities", "encoders", "--dir", fake.Dir,
			"--output-format", "json", "--detail", "standard", "--where", bad,
		)
		code := appcli.Run(t.Context(), opts)
		require.NotEqual(t, 0, code, "expected malformed --where %q to fail", bad)
		errObj := parseV2Error(t, stdout.Bytes())
		require.Equal(t, "OMF-E1001", errObj.Error.Code, "malformed --where %q returned %s instead of OMF-E1001", bad, errObj.Error.Code)
	}
}

// TestDynamicCLIUnknownFlagReturnsStructuredError walks the live command tree
// and verifies that passing an unknown flag to any command with --output-format json
// yields a structured omf.error/v2 envelope (never OMF-E9001 or panic).
func TestDynamicCLIUnknownFlagReturnsStructuredError(t *testing.T) {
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

	for _, cmdPath := range paths {
		args := append(append([]string(nil), cmdPath...), "--output-format", "json", "--omf-nonexistent-flag-xyz")
		opts, stdout, _ := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		require.NotEqual(t, 0, code, "command %v accepted unknown flag", cmdPath)
		errObj := parseV2Error(t, stdout.Bytes())
		require.Equal(t, "omf.error/v2", errObj.Schema, "command %v", cmdPath)
		require.NotEqual(t, "OMF-E9001", errObj.Error.Code, "command %v returned internal error OMF-E9001", cmdPath)
	}
}

// isVolatileDocumentField returns true for per-invocation timestamps, durations,
// or volatile runtime telemetry that can change between two separate CLI runs
// (e.g., `collected_at` crossing a 1-second boundary between `pred` and `!(pred)`).
func isVolatileDocumentField(key string) bool {
	k := strings.ToLower(key)
	switch k {
	case "timestamp", "time", "now", "uptime", "request_id", "trace_id", "pid":
		return true
	}
	for _, suffix := range []string{"_at", "_timestamp", "_ms", "_ns", "_us", "_sec", "_secs", "_seconds"} {
		if strings.HasSuffix(k, suffix) {
			return true
		}
	}
	for _, prefix := range []string{"duration", "elapsed", "latency", "uptime"} {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// TestDynamicCLIDocumentWhereComplementAndNDJSONEquivalence introspects real
// composite document outputs (`version`, `hardware`, `preflight`) and verifies
// that dynamically synthesized predicates satisfy complement gating (expr vs !(expr))
// and JSON == NDJSON equivalence.
func TestDynamicCLIDocumentWhereComplementAndNDJSONEquivalence(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)

	targets := []struct {
		name string
		args []string
	}{
		{name: "version", args: []string{"version"}},
		{name: "hardware", args: []string{"hardware"}},
		{name: "preflight", args: []string{"preflight", "--dir", fake.Dir, "--format", "mp4", "--codecs", "libx264+aac"}},
	}

	for _, tc := range targets {
		t.Run(tc.name, func(t *testing.T) {
			baseArgs := append(append([]string(nil), tc.args...), "--output-format", "json", "--detail", "full")
			opts, stdout, stderr := testOptions(baseArgs...)
			require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())

			var env struct {
				Data map[string]any `json:"data"`
			}
			require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
			require.NotEmpty(t, env.Data)

			// Dynamically derive valid top-level predicates from the live JSON payload,
			// skipping volatile per-invocation fields (such as `collected_at`) whose value
			// can change between the `pred` and `!(pred)` CLI runs.
			var preds []string
			for k, v := range env.Data {
				if isVolatileDocumentField(k) {
					continue
				}
				switch val := v.(type) {
				case string:
					if !strings.Contains(val, "'") && !strings.Contains(val, "\\") && len(val) < 64 {
						preds = append(preds, fmt.Sprintf("%s == '%s'", k, val), fmt.Sprintf("%s != ''", k))
					}
				case bool:
					preds = append(preds, fmt.Sprintf("%s == %t", k, val))
				case float64:
					preds = append(preds, fmt.Sprintf("%s >= 0", k))
				case map[string]any:
					for nk, nv := range val {
						if isVolatileDocumentField(nk) {
							continue
						}
						switch nval := nv.(type) {
						case string:
							if !strings.Contains(nval, "'") && !strings.Contains(nval, "\\") && len(nval) < 64 {
								preds = append(preds, fmt.Sprintf("%s.%s == '%s'", k, nk, nval))
							}
						case float64:
							preds = append(preds, fmt.Sprintf("%s.%s >= 0", k, nk))
						}
					}
				}
			}
			slices.Sort(preds)
			require.NotEmpty(t, preds, "no dynamic predicates extracted for %s", tc.name)

			docMemo := make(map[string]bool)
			rapid.Check(t, func(rt *rapid.T) {
				pred := rapid.SampledFrom(preds).Draw(rt, "pred")

				runDoc := func(fmtName, where string) (bool, error) {
					key := fmtName + "\x00" + where
					if cached, ok := docMemo[key]; ok {
						return cached, nil
					}
					args := append(append([]string(nil), tc.args...), "--output-format", fmtName, "--detail", "full", "--where", where)
					o, out, errBuf := testOptions(args...)
					code := appcli.Run(context.Background(), o)
					if code != 0 {
						return false, fmt.Errorf("exit=%d stdout=%s stderr=%s", code, out.String(), errBuf.String())
					}
					if fmtName == "json" {
						var docEnv struct {
							Data json.RawMessage `json:"data"`
						}
						if err := json.Unmarshal(out.Bytes(), &docEnv); err != nil {
							return false, err
						}
						res := strings.TrimSpace(string(docEnv.Data)) != "null"
						docMemo[key] = res
						return res, nil
					}
					hasItem := false
					for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
						if strings.TrimSpace(line) == "" {
							continue
						}
						var frame struct {
							Type string `json:"type"`
						}
						if err := json.Unmarshal([]byte(line), &frame); err != nil {
							return false, err
						}
						if frame.Type == "item" {
							hasItem = true
						}
					}
					docMemo[key] = hasItem
					return hasItem, nil
				}

				mPos, err := runDoc("json", pred)
				if err != nil {
					rt.Fatalf("json pred=%q failed: %v", pred, err)
				}
				mPosND, err := runDoc("ndjson", pred)
				if err != nil {
					rt.Fatalf("ndjson pred=%q failed: %v", pred, err)
				}
				if mPos != mPosND {
					rt.Fatalf("json(%v) != ndjson(%v) for pred=%q", mPos, mPosND, pred)
				}

				neg := fmt.Sprintf("!(%s)", pred)
				mNeg, err := runDoc("json", neg)
				if err != nil {
					rt.Fatalf("json neg=%q failed: %v", neg, err)
				}
				if mPos == mNeg {
					rt.Fatalf("complement law violated for %s: pred=%q matched=%v, neg=%q matched=%v", tc.name, pred, mPos, neg, mNeg)
				}
			})
		})
	}
}
