package cli_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
)

// TestDynamicCLIUnknownFlagReturnsStructuredError walks the live command tree
// and verifies that passing an unknown flag to any command with --output-format json
// yields a structured omf.error/v2 envelope (never OMF-E9001 or panic).
func TestDynamicCLIUnknownFlagReturnsStructuredError(t *testing.T) {
	paths := collectVisibleCommandPaths(t)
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
// or volatile runtime telemetry that can change between two separate CLI runs.
func isVolatileDocumentField(key string) bool {
	k := strings.ToLower(key)
	switch k {
	case "timestamp", "time", "now", "uptime", "request_id", "trace_id", "pid":
		return true
	}
	for _, suffix := range []string{"_at", "_timestamp", "_ms", "_ns", "_us", "_sec", "_secs", "_seconds", "_percent", "_pct"} {
		if strings.HasSuffix(k, suffix) {
			return true
		}
	}
	for _, prefix := range []string{"duration", "elapsed", "latency", "uptime", "available_", "free_", "used_", "usage_", "load_"} {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// TestDynamicCLIDocumentWhereComplementAndNDJSONEquivalence introspects real
// composite document outputs across multiple commands and verifies that
// recursively synthesized random --where ASTs satisfy complement gating
// (expr vs !(expr)), double negation, and JSON == NDJSON equivalence.
func TestDynamicCLIDocumentWhereComplementAndNDJSONEquivalence(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)

	docCacheDir := t.TempDir()
	type docTarget struct {
		name   string
		args   []string
		schema whereSchema
		memo   map[string]bool
	}
	targets := []*docTarget{
		{name: "version", args: []string{"version"}},
		{name: "hardware", args: []string{"hardware", "--no-runtime-probe"}},
		{name: "preflight", args: []string{"preflight", "--dir", fake.Dir, "--cache-dir", docCacheDir, "--no-hardware", "--format", "mp4", "--codecs", "libx264+aac"}},
		{name: "validate", args: []string{"validate", "--dir", fake.Dir, "--no-path", "--no-env", "--no-common"}},
		{name: "env_status", args: []string{"env", "status"}},
		{name: "doctor", args: []string{"doctor"}},
		{name: "journal_list", args: []string{"journal", "list"}},
	}

	for _, tc := range targets {
		baseArgs := append(append([]string(nil), tc.args...), "--output-format", "json", "--detail", "full")
		opts, stdout, stderr := testOptions(baseArgs...)
		require.Equal(t, 0, appcli.Run(t.Context(), opts), "%s: %s", tc.name, stderr.String())

		var env struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
		require.NotEmpty(t, env.Data, "%s returned empty data", tc.name)

		tc.schema = introspectWhereSchema([]map[string]any{env.Data})
		require.NotEmpty(t, tc.schema.Fields, "no dynamic where fields extracted for %s", tc.name)
		tc.memo = make(map[string]bool)
	}

	runDoc := func(tc *docTarget, fmtName, where string) (bool, error) {
		key := fmtName + "\x00" + where
		if cached, ok := tc.memo[key]; ok {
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
			tc.memo[key] = res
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
		tc.memo[key] = hasItem
		return hasItem, nil
	}

	coveredDocs := make(map[string]struct{}, len(targets))
	nextDocIdx := 0
	rapid.Check(t, func(rt *rapid.T) {
		var tc *docTarget
		if nextDocIdx < len(targets) {
			tc = targets[nextDocIdx]
			nextDocIdx++
		} else {
			tc = rapid.SampledFrom(targets).Draw(rt, "doc_target")
		}
		coveredDocs[tc.name] = struct{}{}

		expr := tc.schema.drawExpr(rt, "doc_expr", 2)

		mPos, err := runDoc(tc, "json", expr)
		if err != nil {
			rt.Fatalf("[%s] json expr=%q failed: %v", tc.name, expr, err)
		}
		mPosND, err := runDoc(tc, "ndjson", expr)
		if err != nil {
			rt.Fatalf("[%s] ndjson expr=%q failed: %v", tc.name, expr, err)
		}
		if mPos != mPosND {
			rt.Fatalf("[%s] json(%v) != ndjson(%v) for expr=%q", tc.name, mPos, mPosND, expr)
		}

		neg := fmt.Sprintf("!(%s)", expr)
		mNeg, err := runDoc(tc, "json", neg)
		if err != nil {
			rt.Fatalf("[%s] json neg=%q failed: %v", tc.name, neg, err)
		}
		if mPos == mNeg {
			rt.Fatalf("[%s] complement law violated: expr=%q matched=%v, neg=%q matched=%v", tc.name, expr, mPos, neg, mNeg)
		}

		doubleNeg := fmt.Sprintf("!(!(%s))", expr)
		mDoubleNeg, err := runDoc(tc, "json", doubleNeg)
		if err != nil {
			rt.Fatalf("[%s] json doubleNeg=%q failed: %v", tc.name, doubleNeg, err)
		}
		if mPos != mDoubleNeg {
			rt.Fatalf("[%s] double negation violated: expr=%q matched=%v, doubleNeg=%q matched=%v", tc.name, expr, mPos, doubleNeg, mDoubleNeg)
		}
	})
	require.Len(t, coveredDocs, len(targets), "all document targets must be covered")
}
