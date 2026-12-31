package cli

import (
	"strconv"
	"strings"
	"time"

	urfave "github.com/urfave/cli/v3"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	appdetect "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
)

func detectionFlags() []urfave.Flag {
	return NewFlagSet(
		TargetSelectFlags(""),
		DiscoverySourceFlags(),
		DeepScanFlags(),
	).Exclude("ffmpeg", "installation-id").Build()
}

// stringFlagInChain returns the flag value from the deepest command in cmd's
// lineage that explicitly set name, falling back to cmd's default value.
func stringFlagInChain(cmd *urfave.Command, name string) string {
	for _, c := range cmd.Lineage() {
		if c.IsSet(name) {
			return c.String(name)
		}
	}
	return cmd.String(name)
}

func boolFlagInChain(cmd *urfave.Command, name string) bool {
	for _, c := range cmd.Lineage() {
		if c.IsSet(name) {
			return c.Bool(name)
		}
	}
	return cmd.Bool(name)
}

func isFlagSetInChain(cmd *urfave.Command, name string) bool {
	for _, c := range cmd.Lineage() {
		if c.IsSet(name) {
			return true
		}
	}
	return false
}

// enforceTimeoutBudget applies the detect-only rule that the discovery budget
// must cover a single probe. validate/capabilities do not use the discovery
// budget, so their --probe-timeout may legitimately be larger.
func parseDetectOptions(cmd *urfave.Command, enforceTimeoutBudget bool) (appdetect.Options, error) {
	return parseDetectOptionsInChain(cmd, enforceTimeoutBudget)
}

func parseDetectOptionsInChain(cmd *urfave.Command, enforceTimeoutBudget bool) (appdetect.Options, error) {
	opts := appdetect.DefaultOptions()
	opts.Dir = stringFlagInChain(cmd, "dir")
	opts.Recursive = boolFlagInChain(cmd, "recursive")
	opts.Scan = boolFlagInChain(cmd, "scan")
	opts.Roots = parseRoots(stringFlagInChain(cmd, "roots"))
	opts.IncludeRemovable = boolFlagInChain(cmd, "include-removable")
	opts.IncludeNetwork = boolFlagInChain(cmd, "include-network")
	opts.NoPath = boolFlagInChain(cmd, "no-path")
	opts.NoEnv = boolFlagInChain(cmd, "no-env")
	opts.NoCommon = boolFlagInChain(cmd, "no-common")
	opts.NoManaged = boolFlagInChain(cmd, "no-managed")
	opts.Isolated = boolFlagInChain(cmd, "isolated")
	opts.IsolatedExplicit = isFlagSetInChain(cmd, "isolated")
	opts.NoValidate = boolFlagInChain(cmd, "no-validate")
	opts.NoCache = boolFlagInChain(cmd, "no-cache")

	if raw := strings.TrimSpace(stringFlagInChain(cmd, "max-depth")); raw != "" {
		maxDepth, err := parseNonNegativeInt(raw, "max-depth")
		if err != nil {
			return opts, err
		}
		opts.MaxDepth = maxDepth
	}
	if raw := strings.TrimSpace(stringFlagInChain(cmd, "max-files")); raw != "" {
		maxFiles, err := parsePositiveInt(raw, "max-files")
		if err != nil {
			return opts, err
		}
		opts.MaxFiles = maxFiles
	}
	timeoutSeconds := int(opts.Timeout / time.Second)
	if raw := strings.TrimSpace(stringFlagInChain(cmd, "timeout")); raw != "" {
		parsed, err := parseSeconds(raw, "timeout")
		if err != nil {
			return opts, err
		}
		timeoutSeconds = parsed
		opts.Timeout = time.Duration(parsed) * time.Second
	}
	probeSeconds := int(opts.ProbeTimeout / time.Second)
	if raw := strings.TrimSpace(stringFlagInChain(cmd, "probe-timeout")); raw != "" {
		parsed, err := parseSeconds(raw, "probe-timeout")
		if err != nil {
			return opts, err
		}
		probeSeconds = parsed
		opts.ProbeTimeout = time.Duration(parsed) * time.Second
	}
	if enforceTimeoutBudget && opts.ProbeTimeout > opts.Timeout {
		return opts, apperrors.New(apperrors.E7005, "--probe-timeout must not exceed --timeout").WithDetails(map[string]any{
			"probe_timeout_seconds": probeSeconds,
			"timeout_seconds":       timeoutSeconds,
		})
	}

	if len(opts.Roots) > 0 && !opts.Scan {
		return opts, apperrors.New(apperrors.E7001, "--roots requires --scan")
	}
	if opts.Recursive && strings.TrimSpace(opts.Dir) == "" {
		return opts, apperrors.New(apperrors.E7001, "--recursive requires --dir")
	}
	if !opts.Scan && (opts.IncludeRemovable || opts.IncludeNetwork) {
		return opts, apperrors.New(apperrors.E7001, "--include-removable/--include-network require --scan")
	}
	return opts, nil
}

// rejectExtraArgs makes positional arguments an error. Without it a typo such
// as `validate --dir D:\ffmpeg extra` would be silently ignored.
func rejectExtraArgs(cmd *urfave.Command) error {
	if cmd == nil || cmd.NArg() == 0 {
		return nil
	}
	return apperrors.New(apperrors.E7001, "unexpected positional arguments").WithDetails(map[string]any{"args": cmd.Args().Slice()})
}

// rejectPathDiscoveryConflictInChain guards commands that resolve exactly one
// installation from --dir or --ffmpeg: discovery flags would be silently ignored otherwise.
func rejectPathDiscoveryConflictInChain(cmd *urfave.Command, dir, ffmpegPath string) error {
	if strings.TrimSpace(dir) == "" && strings.TrimSpace(ffmpegPath) == "" {
		return nil
	}
	if boolFlagInChain(cmd, "scan") || boolFlagInChain(cmd, "recursive") || strings.TrimSpace(stringFlagInChain(cmd, "roots")) != "" {
		return apperrors.New(apperrors.E7001, "--dir/--ffmpeg cannot be combined with --scan, --recursive or --roots")
	}
	return nil
}

func parseRoots(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var roots []string
	for part := range strings.SplitSeq(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			roots = append(roots, part)
		}
	}
	return roots
}

func parseNonNegativeInt(raw, name string) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value < 0 {
		return 0, apperrors.New(apperrors.E7005, "invalid "+name)
	}
	return value, nil
}

func parsePositiveInt(raw, name string) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value <= 0 {
		return 0, apperrors.New(apperrors.E7005, "invalid "+name)
	}
	return value, nil
}

// maxSeconds caps durations well below the int64 nanosecond overflow point.
const maxSeconds = 86400

func parseSeconds(raw, name string) (int, error) {
	value, err := parsePositiveInt(raw, name)
	if err != nil {
		return 0, err
	}
	if value > maxSeconds {
		return 0, apperrors.New(apperrors.E7005, "invalid "+name).WithDetails(map[string]any{"max_seconds": maxSeconds})
	}
	return value, nil
}
