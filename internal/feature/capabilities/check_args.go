package capabilities

import (
	"context"
	"runtime"
	"slices"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/alitto/pond/v2"
)

// CheckArgsOptions configures `capabilities check-args`.
type CheckArgsOptions struct {
	StaticOnly   bool
	Concurrency  int
	ProbeTimeout time.Duration
}

type parsedCmdOption struct {
	tokIdx      int
	valTokIdx   int // -1 if no separate value token
	flag        string
	baseFlag    string
	streamSpec  string
	value       string
	hasValue    bool
	section     string // global | input | output
	inputNumber int
}

type parsedInputSection struct {
	path   string
	tokIdx int
	opts   []parsedCmdOption
}

type parsedFFmpegCmd struct {
	raw              string
	hadBinary        bool
	tokens           []string
	mode             string // full | partial
	globalOpts       []parsedCmdOption
	inputs           []parsedInputSection
	outputOpts       []parsedCmdOption
	outputs          []string
	lastOutputTokIdx int
}

// CheckArgs validates one or more full or partial FFmpeg command lines
// concurrently using real FFmpeg capabilities and (by default) a fast live
// dry-run probe.
func (c *Collector) CheckArgs(
	ctx context.Context,
	opts Options,
	commands []string,
	checkOpts CheckArgsOptions,
) (model.CapabilityCheckArgsData, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateCollectorInstallation(opts.Installation); err != nil {
		return model.CapabilityCheckArgsData{}, err
	}

	cleaned := make([]string, 0, len(commands))
	for _, cmd := range commands {
		if trimmed := strings.TrimSpace(cmd); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return model.CapabilityCheckArgsData{}, apperrors.New(apperrors.E7001,
			"at least one FFmpeg command or argument snippet is required").
			WithDetails(map[string]any{"examples": []string{
				`one-more-ffmpeg capabilities check-args "ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4"`,
				`one-more-ffmpeg capabilities check-args -vf yadif,crop=640:480,round=down`,
				`one-more-ffmpeg capabilities check-args --cmd "ffmpeg -i in.mp4 -c:v flv out.mp4" --cmd "ffmpeg -i in.mp4 -c:v libx264 out.mp4"`,
			}})
	}

	concurrency := checkOpts.Concurrency
	if concurrency <= 0 {
		concurrency = min(max(runtime.NumCPU(), 2), 8)
	}
	if concurrency > len(cleaned) {
		concurrency = len(cleaned)
	}

	cat, warnings, err := c.buildCheckArgsCatalog(ctx, opts, concurrency)
	if err != nil {
		return model.CapabilityCheckArgsData{}, err
	}
	if opts.Installation.FFplay == "" {
		warnings = append(warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
	}

	results := make([]model.CheckArgsCommandResult, len(cleaned))
	pool := pond.NewPool(concurrency)
	defer pool.StopAndWait()
	group := pool.NewGroupContext(ctx)

	for i, rawCmd := range cleaned {
		idx := i
		cmdText := rawCmd
		group.Submit(func() {
			results[idx] = c.checkSingleCommand(ctx, opts, cat, idx, cmdText, checkOpts)
		})
	}
	_ = group.Wait()

	validCount := 0
	for _, r := range results {
		if r.Valid {
			validCount++
		}
	}

	return model.CapabilityCheckArgsData{
		Schema:         model.CapabilityCheckArgsSchema,
		InstallationID: opts.Installation.ID,
		Fingerprint:    cat.fingerprint,
		StaticOnly:     checkOpts.StaticOnly,
		Concurrency:    concurrency,
		Total:          len(results),
		Valid:          validCount,
		Invalid:        len(results) - validCount,
		Results:        results,
		Warnings:       warnings,
	}.Normalize(), nil
}

func (c *Collector) checkSingleCommand(
	ctx context.Context,
	opts Options,
	cat *checkArgsCatalog,
	idx int,
	rawCmd string,
	checkOpts CheckArgsOptions,
) model.CheckArgsCommandResult {
	res := model.CheckArgsCommandResult{
		Index:       idx,
		Command:     rawCmd,
		Mode:        "partial",
		ProbeStatus: "skipped",
		CacheHit:    cat.cacheHit,
		Diagnostics: []model.CheckArgsDiagnostic{},
	}

	rawTokens, err := tokenizeFFmpegCommand(rawCmd)
	if err != nil {
		res.Diagnostics = append(res.Diagnostics, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "syntax_error",
			Message:    "Failed to parse command line syntax: " + err.Error(),
			Suggestion: "Check for unmatched single/double quotes or trailing escape characters.",
		})
		return res
	}
	tokens, hadBinary := stripLeadingFFmpegBinary(rawTokens)
	if len(tokens) == 0 {
		res.Diagnostics = append(res.Diagnostics, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "syntax_error",
			Message:    "Command contains no FFmpeg arguments.",
			Suggestion: "Provide FFmpeg flags or a full command, e.g. `ffmpeg -i in.mp4 -c:v libx264 out.mp4`.",
		})
		return res
	}

	parsed := parseFFmpegCommand(rawCmd, hadBinary, tokens)
	res.Mode = parsed.mode

	diags, suggTokens, hasSuggestion, fatalStatic := c.analyzeParsedCommand(ctx, opts, cat, parsed)
	res.Diagnostics = append(res.Diagnostics, diags...)
	res.StaticValid = !hasErrorDiagnostics(res.Diagnostics)

	// Decide whether to run live FFmpeg short-chain dry-run probe.
	if !checkOpts.StaticOnly && !fatalStatic {
		probeTimeout := checkOpts.ProbeTimeout
		if probeTimeout <= 0 {
			probeTimeout = opts.CommandTimeout
		}
		outcome := c.runCheckArgsLiveProbe(ctx, opts.Installation.FFmpeg, probeTimeout, parsed, cat)
		res.ProbeStatus = outcome.Status
		res.ProbeCommand = outcome.ProbeCommand
		res.ProbeDurationMs = outcome.DurationMs
		res.ProbeStderr = outcome.StderrSummary
		res.RawProbeStderr = outcome.RawStderr
		if len(outcome.Diagnostics) > 0 {
			res.Diagnostics = append(res.Diagnostics, outcome.Diagnostics...)
		}
		if len(outcome.SuggestedReplace) > 0 {
			for tokIdx, repl := range outcome.SuggestedReplace {
				if tokIdx >= 0 && tokIdx < len(suggTokens) {
					suggTokens[tokIdx] = repl
					hasSuggestion = true
				}
			}
		}
	}

	if hasSuggestion {
		suggested := formatSuggestedFFmpegCommand(hadBinary, suggTokens)
		if suggested != "" && suggested != strings.TrimSpace(rawCmd) {
			res.SuggestedCommand = suggested
		}
	}
	res.Valid = !hasErrorDiagnostics(res.Diagnostics) && res.ProbeStatus != "failed"
	return res.Normalize()
}

func hasErrorDiagnostics(diags []model.CheckArgsDiagnostic) bool {
	return slices.ContainsFunc(diags, func(d model.CheckArgsDiagnostic) bool {
		return d.Severity == "error"
	})
}
