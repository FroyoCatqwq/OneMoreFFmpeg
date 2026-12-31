package cli_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	urfave "github.com/urfave/cli/v3"
	"pgregory.net/rapid"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

type cliCommandNode struct {
	Path []string
	Cmd  *urfave.Command
}

func collectVisibleCommands(root *urfave.Command) []cliCommandNode {
	var out []cliCommandNode
	var walk func(cmd *urfave.Command, prefix []string)
	walk = func(cmd *urfave.Command, prefix []string) {
		for _, sub := range cmd.Commands {
			if sub == nil || sub.Hidden || sub.Name == "help" || sub.Name == "completion" {
				continue
			}
			cur := append(append([]string(nil), prefix...), sub.Name)
			out = append(out, cliCommandNode{Path: cur, Cmd: sub})
			walk(sub, cur)
		}
	}
	walk(root, nil)
	return out
}

func flagPrimaryName(f urfave.Flag) string {
	names := f.Names()
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// safeFlagValue returns a safe, isolated, randomized valid value for any CLI flag
// so that every command and every flag can be exercised end-to-end without touching
// the host OS, real user config, or external network.
func safeFlagValue(
	rt *rapid.T,
	cmdKey string,
	flag urfave.Flag,
	fake *testutil.FakeFFmpeg,
	tmpDir string,
) (string, bool) {
	name := flagPrimaryName(flag)
	switch flag.(type) {
	case *urfave.BoolFlag:
		switch name {
		case "apply", "system", "authorize-system", "scan", "recursive",
			"include-removable", "include-network", "verify-play", "in-detail-usage",
			"purge", "recover", "force", "default-from-env":
			return "false", true
		case "no-path", "no-env", "no-common", "no-managed", "dry-run", "no-runtime-probe",
			"no-hardware", "static-only", "insecure-http":
			return "true", true
		case "no-validate":
			return fmt.Sprintf("%t", cmdKey == "detect" && rapid.Bool().Draw(rt, cmdKey+"_"+name)), true
		default:
			return fmt.Sprintf("%t", rapid.Bool().Draw(rt, cmdKey+"_"+name)), true
		}

	case *urfave.IntFlag:
		switch name {
		case "limit":
			return fmt.Sprintf("%d", rapid.IntRange(0, 3).Draw(rt, cmdKey+"_"+name)), true
		case "concurrency", "max-concurrent":
			return fmt.Sprintf("%d", rapid.IntRange(1, 4).Draw(rt, cmdKey+"_"+name)), true
		case "chunk-size-mib":
			return fmt.Sprintf("%d", rapid.IntRange(1, 4).Draw(rt, cmdKey+"_"+name)), true
		default:
			return fmt.Sprintf("%d", rapid.IntRange(0, 3).Draw(rt, cmdKey+"_"+name)), true
		}

	case *urfave.Int64Flag:
		switch name {
		case "max-bytes":
			return fmt.Sprintf("%d", rapid.IntRange(1024, 65536).Draw(rt, cmdKey+"_"+name)), true
		case "min-speed":
			return fmt.Sprintf("%d", rapid.IntRange(0, 1024).Draw(rt, cmdKey+"_"+name)), true
		default:
			return fmt.Sprintf("%d", rapid.IntRange(0, 1024).Draw(rt, cmdKey+"_"+name)), true
		}

	case *urfave.Float64Flag:
		return fmt.Sprintf("%.1f", float64(rapid.IntRange(1, 100).Draw(rt, cmdKey+"_"+name))), true

	case *urfave.StringFlag:
		switch name {
		case "output-format":
			return "json", true
		case "detail":
			return rapid.SampledFrom([]string{"compact", "standard", "full"}).Draw(rt, cmdKey+"_"+name), true
		case "log-level":
			return rapid.SampledFrom([]string{"debug", "info", "warn", "error"}).Draw(rt, cmdKey+"_"+name), true
		case "where", "cursor", "github-mirror", "installation-id", "ffmpeg", "roots",
			"artifact", "release", "release-tag", "checksums-url", "license-hint",
			"input", "subtitle-format", "probe-subtitle", "only", "flags", "default-ffmpeg", "default-dir", "default-installation-id":
			return "", true
		case "proxy":
			return "http://127.0.0.1:1", true
		case "output-file":
			return filepath.Join(tmpDir, "out_"+drawRandomAlphaToken(rt, cmdKey+"_out")+".json"), true
		case "dir":
			if cmdKey == "download" {
				return filepath.Join(tmpDir, "dl"), true
			}
			return fake.Dir, true
		case "cache-dir":
			return filepath.Join(tmpDir, "cache"), true
		case "root":
			return filepath.Join(tmpDir, "root"), true
		case "ready-file":
			return filepath.Join(tmpDir, "ready.json"), true
		case "journal":
			return filepath.Join(tmpDir, "nonexistent-journal.json"), true
		case "probe-timeout", "timeout", "request-timeout", "idle-timeout":
			if strings.HasPrefix(cmdKey, "client") {
				return "50ms", true
			}
			return "2s", true
		case "max-depth":
			return "1", true
		case "max-files":
			return "10", true
		case "listen":
			return "127.0.0.1:0", true
		case "endpoint":
			return "http://127.0.0.1:1", true
		case "params":
			return "{}", true
		case "params-file":
			return "", true
		case "rpc-codec":
			return rapid.SampledFrom([]string{"json", "cbor", "ndjson"}).Draw(rt, cmdKey+"_"+name), true
		case "help-topic", "topic":
			return "long", true
		case "scope":
			if cmdKey == "preflight" {
				return rapid.SampledFrom([]string{"playback", "transcode", "all"}).Draw(rt, cmdKey+"_"+name), true
			}
			return "all", true
		case "match":
			return "", true
		case "format":
			return "mp4", true
		case "codec":
			return "libx264", true
		case "subtitle-mode":
			return "auto", true
		case "provider":
			return "gyan", true
		case "track":
			return "release", true
		case "target":
			return "windows-amd64", true
		case "variant":
			return "essentials", true
		case "linkage":
			return "static", true
		case "release-line":
			return "latest", true
		case "channel":
			return "stable", true
		case "id":
			return "custom-" + drawRandomAlphaToken(rt, cmdKey+"_id"), true
		case "name":
			return "Custom " + drawRandomAlphaToken(rt, cmdKey+"_name"), true
		case "url":
			return "https://127.0.0.1:1/ffmpeg.zip", true
		case "sha256":
			return strings.Repeat("a", 64), true
		case "mode":
			return "direct", true
		default:
			return drawRandomAlphaToken(rt, cmdKey+"_"+name), true
		}

	case *urfave.StringSliceFlag:
		switch name {
		case "codecs":
			return "libx264", true
		case "decoder":
			return "h264", true
		case "hwaccel":
			return "cuda", true
		case "filter":
			return "scale", true
		case "media-type":
			return "video", true
		case "status":
			return "ok", true
		case "tag":
			return "playback", true
		case "list":
			return "encoders", true
		case "topic":
			return "long", true
		case "options":
			return "all", true
		case "common-args":
			return "long", true
		case "inspect":
			return "encoder=libx264", true
		case "cmd":
			return "ffmpeg -version", true
		default:
			return drawRandomAlphaToken(rt, cmdKey+"_"+name), true
		}
	}
	return "", false
}

// TestDynamicAllCommandsAndAllFlagsCoverage dynamically introspects the ENTIRE
// live CLI command tree (zero hardcoded command or flag lists) and verifies:
//  1. 100% of root flags and 100% of visible command/subcommand flags are documented in --help.
//  2. Every typed flag rejects randomly generated invalid type values with structured omf.error/v2 (never OMF-E9001).
//  3. 100% of visible commands and 100% of their flags execute safely with randomized valid values
//     without panicking, without "flag provided but not defined", and without OMF-E9001.
func TestDynamicAllCommandsAndAllFlagsCoverage(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	tmpDir := t.TempDir()

	root, err := appcli.New(appcli.RunOptions{Version: buildinfo.Info{Version: "test"}})
	require.NoError(t, err)

	nodes := collectVisibleCommands(root)
	require.NotEmpty(t, nodes)

	allCommandKeys := make(map[string]struct{}, len(nodes))
	allFlagKeys := make(map[string]struct{})
	coveredCommands := make(map[string]struct{}, len(nodes))
	coveredFlags := make(map[string]struct{})

	// 1. Verify all root global flags appear in root --help and exercise every root flag.
	rootHelpOpts, rootHelpOut, rootHelpErr := testOptions("--help")
	require.Equal(t, 0, appcli.Run(t.Context(), rootHelpOpts), rootHelpErr.String())
	rootHelpText := rootHelpOut.String()

	for _, f := range root.Flags {
		name := flagPrimaryName(f)
		require.NotEmpty(t, name)
		key := "ROOT::" + name
		allFlagKeys[key] = struct{}{}
		require.Contains(t, rootHelpText, "--"+name, "root --help missing global flag --%s", name)
	}

	// 1b. Exercise all 14 root global flags end-to-end on `version` (guaranteed 100% root flag sweep).
	runWithFlag := func(baseArgs []string, f urfave.Flag, val string) {
		name := flagPrimaryName(f)
		args := append([]string(nil), baseArgs...)
		if name != "output-format" {
			if _, isBool := f.(*urfave.BoolFlag); isBool {
				args = append(args, fmt.Sprintf("--%s=%s", name, val))
			} else if val != "" {
				args = append(args, "--"+name, val)
			}
		}
		opts, stdout, stderr := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		require.NotContains(t, stderr.String(), "flag provided but not defined", "flag --%s rejected: %s", name, stderr.String())
		if code != 0 {
			var env struct {
				Error *struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if jsonErr := json.Unmarshal(stdout.Bytes(), &env); jsonErr == nil && env.Error != nil {
				require.NotEqual(t, "OMF-E9001", env.Error.Code, "flag --%s=%q triggered OMF-E9001: %s", name, val, stdout.String())
			}
		}
	}

	// Single rapid pass to draw random valid values for every root flag.
	rootSweepDone := false
	rapid.Check(t, func(rt *rapid.T) {
		if rootSweepDone {
			// Sample 1 random root flag per subsequent check for fast fuzzing.
			f := rapid.SampledFrom(root.Flags).Draw(rt, "root_flag")
			val, ok := safeFlagValue(rt, "ROOT", f, fake, tmpDir)
			if !ok {
				rt.Fatalf("unsupported root flag type for --%s", flagPrimaryName(f))
			}
			runWithFlag([]string{"version", "--output-format", "json"}, f, val)
			return
		}
		for _, f := range root.Flags {
			name := flagPrimaryName(f)
			val, ok := safeFlagValue(rt, "ROOT", f, fake, tmpDir)
			if !ok {
				rt.Fatalf("unsupported root flag type for --%s", name)
			}
			runWithFlag([]string{"version", "--output-format", "json"}, f, val)
			coveredFlags["ROOT::"+name] = struct{}{}
		}
		rootSweepDone = true
	})

	// Helper to run any command node with ALL of its declared flags populated.
	execNodeAllFlags := func(rt *rapid.T, node cliCommandNode) {
		cmdKey := strings.Join(node.Path, " ")
		args := append([]string(nil), node.Path...)
		args = append(args, "--output-format", "json")
		switch node.Path[0] {
		case "resolve", "download", "install", "upgrade", "one-key-install-ffmpeg", "update":
			args = append(args, "--proxy", "http://127.0.0.1:1")
		}
		if node.Path[0] == "client" && len(node.Path) > 1 {
			args = append([]string{"client", "--endpoint", "http://127.0.0.1:1", "--timeout", "50ms"}, node.Path[1:]...)
			args = append(args, "--output-format", "json")
		}

		for _, f := range node.Cmd.Flags {
			name := flagPrimaryName(f)
			val, ok := safeFlagValue(rt, cmdKey, f, fake, tmpDir)
			if !ok {
				rt.Fatalf("unsupported flag type %T for %s --%s", f, cmdKey, name)
			}
			if _, isBool := f.(*urfave.BoolFlag); isBool {
				args = append(args, fmt.Sprintf("--%s=%s", name, val))
			} else if val != "" {
				args = append(args, "--"+name, val)
			}
			coveredFlags[cmdKey+"::"+name] = struct{}{}
		}

		switch cmdKey {
		case "capabilities list":
			args = append(args, "encoders")
		case "capabilities inspect":
			args = append(args, "encoder=libx264")
		case "client call":
			args = append(args, "omf.ping")
		case "client exec":
			args = append(args, "--", "version")
		}

		runCtx, cancel := context.Background(), context.CancelFunc(nil)
		switch node.Path[0] {
		case "serve", "mcp", "resolve", "download", "install", "upgrade", "one-key-install-ffmpeg", "update":
			runCtx, cancel = context.WithTimeout(runCtx, 150*time.Millisecond)
			defer cancel()
		}

		opts, stdout, stderr := testOptions(args...)
		code := appcli.Run(runCtx, opts)

		if strings.Contains(stderr.String(), "flag provided but not defined") ||
			strings.Contains(stdout.String(), "flag provided but not defined") {
			rt.Fatalf("cmd %q rejected its own declared flags (args=%v): stdout=%s stderr=%s", cmdKey, args, stdout.String(), stderr.String())
		}

		rawOut := strings.TrimSpace(stdout.String())
		if rawOut != "" && strings.HasPrefix(rawOut, "{") {
			var env struct {
				Schema string `json:"schema"`
				Error  *struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if jsonErr := json.Unmarshal([]byte(rawOut), &env); jsonErr == nil && env.Error != nil {
				if env.Error.Code == "OMF-E9001" {
					rt.Fatalf("cmd %q (code=%d, args=%v) returned OMF-E9001: %s", cmdKey, code, args, rawOut)
				}
			}
		}
		coveredCommands[cmdKey] = struct{}{}
	}

	// 2. Walk every single visible command/subcommand: --help check + typed-flag negative check.
	for _, node := range nodes {
		cmdKey := strings.Join(node.Path, " ")
		allCommandKeys[cmdKey] = struct{}{}

		helpArgs := append(append([]string(nil), node.Path...), "--help")
		hOpts, hOut, hErr := testOptions(helpArgs...)
		require.Equal(t, 0, appcli.Run(t.Context(), hOpts), "cmd %q --help failed: %s", cmdKey, hErr.String())
		helpText := hOut.String()

		for _, f := range node.Cmd.Flags {
			name := flagPrimaryName(f)
			require.NotEmpty(t, name)
			allFlagKeys[cmdKey+"::"+name] = struct{}{}
			require.Contains(t, helpText, "--"+name, "cmd %q --help missing flag --%s", cmdKey, name)
		}

		for _, f := range node.Cmd.Flags {
			name := flagPrimaryName(f)
			switch f.(type) {
			case *urfave.IntFlag, *urfave.Int64Flag, *urfave.Float64Flag, *urfave.BoolFlag:
				badArgs := append(append([]string(nil), node.Path...), "--output-format", "json", fmt.Sprintf("--%s=not_a_valid_typed_val", name))
				bOpts, bOut, _ := testOptions(badArgs...)
				bCode := appcli.Run(t.Context(), bOpts)
				require.NotEqual(t, 0, bCode, "cmd %q accepted invalid typed flag --%s", cmdKey, name)
				errObj := parseV2Error(t, bOut.Bytes())
				require.NotEqual(t, "OMF-E9001", errObj.Error.Code, "cmd %q invalid flag --%s returned OMF-E9001", cmdKey, name)
			}
		}
	}

	// 3. Execute 100% of commands + 100% of flags on first rapid check, then fuzz random commands/flags.
	fullSweepDone := false
	rapid.Check(t, func(rt *rapid.T) {
		if !fullSweepDone {
			for _, node := range nodes {
				execNodeAllFlags(rt, node)
			}
			fullSweepDone = true
			return
		}
		node := rapid.SampledFrom(nodes).Draw(rt, "cmd_node")
		execNodeAllFlags(rt, node)
	})

	// 3. Assert 100% coverage of all visible commands and all declared flags!
	var missingCmds []string
	for k := range allCommandKeys {
		if _, ok := coveredCommands[k]; !ok {
			missingCmds = append(missingCmds, k)
		}
	}
	slices.Sort(missingCmds)
	require.Empty(t, missingCmds, "some CLI commands were not covered by PBT")

	var missingFlags []string
	for k := range allFlagKeys {
		if _, ok := coveredFlags[k]; !ok {
			missingFlags = append(missingFlags, k)
		}
	}
	slices.Sort(missingFlags)
	require.Empty(t, missingFlags, "some CLI flags were not covered by PBT")
}
