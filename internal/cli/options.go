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
	return []urfave.Flag{
		&urfave.StringFlag{Name: "dir", Usage: "explicit FFmpeg trio directory or executable path"},
		&urfave.BoolFlag{Name: "recursive", Usage: "recursively scan --dir for ffmpeg-like binaries"},
		&urfave.BoolFlag{Name: "scan", Usage: "explicitly scan configured/default roots"},
		&urfave.StringFlag{Name: "roots", Usage: "comma-separated scan roots; requires --scan"},
		&urfave.StringFlag{Name: "max-depth", Value: "8", Usage: "maximum scan depth"},
		&urfave.StringFlag{Name: "max-files", Value: "200000", Usage: "maximum files visited per scan"},
		&urfave.StringFlag{Name: "timeout", Value: "10", Usage: "discovery/scan budget in seconds (detect only requires >= --probe-timeout)"},
		&urfave.StringFlag{Name: "probe-timeout", Value: "5", Usage: "per-process probe timeout in seconds"},
		&urfave.BoolFlag{Name: "include-removable", Usage: "include removable Windows drives in default roots (requires --scan)"},
		&urfave.BoolFlag{Name: "include-network", Usage: "include network Windows drives in default roots (requires --scan)"},
		&urfave.BoolFlag{Name: "no-path", Usage: "skip PATH discovery"},
		&urfave.BoolFlag{Name: "no-env", Usage: "skip environment variable discovery"},
		&urfave.BoolFlag{Name: "no-common", Usage: "skip common directory discovery"},
		&urfave.BoolFlag{Name: "no-validate", Usage: "skip running ffmpeg validation commands"},
	}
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
	opts.NoValidate = boolFlagInChain(cmd, "no-validate")

	maxDepth, err := parseNonNegativeInt(stringFlagInChain(cmd, "max-depth"), "max-depth")
	if err != nil {
		return opts, err
	}
	opts.MaxDepth = maxDepth
	maxFiles, err := parsePositiveInt(stringFlagInChain(cmd, "max-files"), "max-files")
	if err != nil {
		return opts, err
	}
	opts.MaxFiles = maxFiles
	timeoutSeconds, err := parseSeconds(stringFlagInChain(cmd, "timeout"), "timeout")
	if err != nil {
		return opts, err
	}
	opts.Timeout = time.Duration(timeoutSeconds) * time.Second
	probeSeconds, err := parseSeconds(stringFlagInChain(cmd, "probe-timeout"), "probe-timeout")
	if err != nil {
		return opts, err
	}
	opts.ProbeTimeout = time.Duration(probeSeconds) * time.Second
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
