// Package checkargs implements static analysis, security gating, and live
// dry-run probing for FFmpeg command lines (`capabilities check-args`).
package checkargs

import (
	"context"
	"runtime"
	"slices"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/alitto/pond/v2"
)

const (
	ffmpegDocsIndexURL   = "https://ffmpeg.org/documentation.html"
	ffmpegCodecsDocsURL  = "https://ffmpeg.org/ffmpeg-codecs.html"
	ffmpegFormatsDocsURL = "https://ffmpeg.org/ffmpeg-formats.html"
	ffmpegFiltersDocsURL = "https://ffmpeg.org/ffmpeg-filters.html"
)

// Options configures `capabilities check-args`.
type Options struct {
	StaticOnly    bool
	VerifyDecode  bool
	ProbeSubtitle string // auto | none | text | bitmap
	Concurrency   int
	ProbeTimeout  time.Duration
}

// Backend abstracts capability collection and helper lookups from the parent
// capabilities package so checkargs can be tested and evolved independently.
type Backend interface {
	CollectList(ctx context.Context, kind string) (model.CapabilityListData, error)
	CollectHelp(ctx context.Context, topic string) (model.CapabilityHelpData, error)
	InspectExpression(ctx context.Context, args []string) (model.CapabilityInspectData, error)
	NormalizeHelpTopic(topic string) string
	DocsURLForTopic(topic string) string
	DescribeVideoSize(raw string) (string, bool)
	FilterOptionExample(key string) (string, bool)
	BuiltinFlagNames() []string
}

// Request carries inputs for running check-args validation.
type Request struct {
	Installation   model.Installation
	CommandTimeout time.Duration
	Runner         ffexec.Runner
	Commands       []string
	Options        Options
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

// ParsedCommand is the structured representation of an FFmpeg command line.
type ParsedCommand struct {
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

// Mode returns "full" or "partial".
func (p *ParsedCommand) Mode() string {
	if p == nil {
		return ""
	}
	return p.mode
}

// Run validates one or more full or partial FFmpeg command lines concurrently
// using real FFmpeg capabilities and (by default) a fast live dry-run probe.
func Run(ctx context.Context, backend Backend, req Request) (model.CapabilityCheckArgsData, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	cleaned := make([]string, 0, len(req.Commands))
	for _, cmd := range req.Commands {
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

	probeSub, err := NormalizeProbeSubtitle(req.Options.ProbeSubtitle)
	if err != nil {
		return model.CapabilityCheckArgsData{}, err
	}
	req.Options.ProbeSubtitle = probeSub

	concurrency := req.Options.Concurrency
	if concurrency <= 0 {
		concurrency = min(max(runtime.NumCPU(), 2), 8)
	}
	if concurrency > len(cleaned) {
		concurrency = len(cleaned)
	}

	cat, warnings, err := buildCatalog(ctx, backend, concurrency)
	if err != nil {
		return model.CapabilityCheckArgsData{}, err
	}
	if req.Installation.FFplay == "" {
		warnings = append(warnings, model.Warning{
			Code:    string(apperrors.W1001),
			Message: "ffplay is missing",
			Details: map[string]any{},
		})
	}

	results := make([]model.CheckArgsCommandResult, len(cleaned))
	var synth *synthPool
	if !req.Options.StaticOnly {
		synth = newSynthPool(ctx, req.Runner, req.Installation.FFmpeg, req.Options.ProbeTimeout, req.CommandTimeout)
		defer synth.Close()
	}
	pool := pond.NewPool(concurrency)
	defer pool.StopAndWait()
	group := pool.NewGroupContext(ctx)

	for i, rawCmd := range cleaned {
		idx := i
		cmdText := rawCmd
		group.Submit(func() {
			results[idx] = checkSingleCommand(ctx, backend, req, cat, synth, idx, cmdText)
		})
	}
	_ = group.Wait()
	pool.StopAndWait()
	if synth != nil {
		synth.Close()
	}

	validCount := 0
	for _, r := range results {
		if r.Valid {
			validCount++
		}
	}

	return model.CapabilityCheckArgsData{
		Schema:         model.CapabilityCheckArgsSchema,
		InstallationID: req.Installation.ID,
		Fingerprint:    cat.fingerprint,
		StaticOnly:     req.Options.StaticOnly,
		VerifyDecode:   req.Options.VerifyDecode && !req.Options.StaticOnly,
		Concurrency:    concurrency,
		Total:          len(results),
		Valid:          validCount,
		Invalid:        len(results) - validCount,
		Results:        results,
		Warnings:       warnings,
	}.Normalize(), nil
}

func checkSingleCommand(
	ctx context.Context,
	backend Backend,
	req Request,
	cat *catalog,
	synth *synthPool,
	idx int,
	rawCmd string,
) model.CheckArgsCommandResult {
	res := model.CheckArgsCommandResult{
		Index:          idx,
		Command:        rawCmd,
		Mode:           "partial",
		ProbeStatus:    "skipped",
		ProbeInputMode: ProbeInputModeNone,
		CacheHit:       cat.cacheHit,
		Diagnostics:    []model.CheckArgsDiagnostic{},
	}

	rawTokens, err := TokenizeCommand(rawCmd)
	if err != nil {
		res.Diagnostics = append(res.Diagnostics, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "syntax_error",
			Message:    "Failed to parse command line syntax: " + err.Error(),
			Suggestion: "Check for unmatched single/double quotes or trailing escape characters.",
		})
		return res
	}
	tokens, hadBinary := StripLeadingFFmpegBinary(rawTokens)
	if len(tokens) == 0 {
		res.Diagnostics = append(res.Diagnostics, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "syntax_error",
			Message:    "Command contains no FFmpeg arguments.",
			Suggestion: "Provide FFmpeg flags or a full command, e.g. `ffmpeg -i in.mp4 -c:v libx264 out.mp4`.",
		})
		return res
	}

	parsed := ParseCommand(rawCmd, hadBinary, tokens)
	res.Mode = parsed.mode

	diags, suggTokens, hasSuggestion, fatalStatic := analyzeParsedCommand(ctx, backend, cat, parsed)
	res.Diagnostics = append(res.Diagnostics, diags...)
	res.StaticValid = !hasErrorDiagnostics(res.Diagnostics)

	// Decide whether to run live FFmpeg short-chain dry-run probe.
	if !req.Options.StaticOnly && !fatalStatic {
		probeTimeout := req.Options.ProbeTimeout
		if probeTimeout <= 0 {
			probeTimeout = req.CommandTimeout
		}
		outcome := runLiveProbe(ctx, liveProbeRequest{
			runner:        req.Runner,
			ffmpeg:        req.Installation.FFmpeg,
			timeout:       probeTimeout,
			verifyDecode:  req.Options.VerifyDecode,
			probeSubtitle: req.Options.ProbeSubtitle,
			synth:         synth,
			parsed:        parsed,
			cat:           cat,
		})
		res.ProbeStatus = outcome.Status
		if outcome.InputMode != "" {
			res.ProbeInputMode = outcome.InputMode
		}
		res.ProbeCommand = outcome.ProbeCommand
		res.ProbeDurationMs = outcome.DurationMs
		res.ProbeStderr = outcome.StderrSummary
		res.RawProbeStderr = outcome.RawStderr
		res.DecodeStatus = outcome.DecodeStatus
		res.DecodeCommand = outcome.DecodeCommand
		res.DecodeDurationMs = outcome.DecodeDurationMs
		res.DecodeStderr = outcome.DecodeStderr
		res.RawDecodeStderr = outcome.RawDecodeStderr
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
