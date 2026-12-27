package checkargs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

const defaultProbeTimeout = 6 * time.Second

type probeOutcome struct {
	Status           string // passed | failed | skipped
	ProbeCommand     string
	DurationMs       int64
	StderrSummary    string
	RawStderr        string
	DecodeStatus     string // "" | passed | failed | skipped
	DecodeCommand    string
	DecodeDurationMs int64
	DecodeStderr     string
	RawDecodeStderr  string
	Diagnostics      []model.CheckArgsDiagnostic
	SuggestedReplace map[int]string
}

func runLiveProbe(
	ctx context.Context,
	baseRunner ffexec.Runner,
	ffmpeg string,
	timeout time.Duration,
	verifyDecode bool,
	parsed *ParsedCommand,
	cat *catalog,
) probeOutcome {
	if unsafeDiags := CheckDangerousProbeOptions(parsed); len(unsafeDiags) > 0 {
		return probeOutcome{
			Status:        "failed",
			StderrSummary: unsafeDiags[0].Message,
			Diagnostics:   unsafeDiags,
		}
	}
	if timeout <= 0 {
		timeout = defaultProbeTimeout
	}
	tmpDir, err := os.MkdirTemp("", "omf-check-args-*")
	if err != nil {
		return probeOutcome{Status: "skipped"}
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	probeArgs, outExt, outFile, explicitMuxer, muxValTokIdx := buildDryRunProbeArgs(parsed, tmpDir)
	runner := baseRunner
	if runner.Timeout <= 0 || timeout < runner.Timeout {
		runner.Timeout = timeout
	}
	res, runErr := runner.Run(ffexec.WithCommandPhase(ctx, "check-args-probe"), ffmpeg, probeArgs...)
	probeCmdStr := ffexec.FormatCommand(ffmpeg, probeArgs)
	if runErr == nil && res.ExitCode == 0 {
		if verifyDecode {
			return runDecodeVerifyProbe(ctx, decodeVerifyInput{
				runner:           runner,
				ffmpeg:           ffmpeg,
				timeout:          timeout,
				parsed:           parsed,
				outFile:          outFile,
				explicitMuxer:    explicitMuxer,
				outExt:           outExt,
				muxValTokIdx:     muxValTokIdx,
				encodeCmd:        probeCmdStr,
				encodeDurationMs: res.DurationMs,
			})
		}
		return probeOutcome{
			Status:       "passed",
			ProbeCommand: probeCmdStr,
			DurationMs:   res.DurationMs,
		}
	}

	rawErr := strings.TrimSpace(res.Stderr)
	if rawErr == "" && runErr != nil {
		rawErr = runErr.Error()
	}
	summary := summarizeProbeStderr(rawErr)
	diags, suggReplaces := diagnoseProbeStderr(rawErr, parsed, explicitMuxer, outExt, muxValTokIdx, cat)
	return probeOutcome{
		Status:           "failed",
		ProbeCommand:     probeCmdStr,
		DurationMs:       res.DurationMs,
		StderrSummary:    summary,
		RawStderr:        rawErr,
		Diagnostics:      diags,
		SuggestedReplace: suggReplaces,
	}
}

func buildDryRunProbeArgs(parsed *ParsedCommand, tmpDir string) ([]string, string, string, string, int) {
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}

	for _, opt := range parsed.globalOpts {
		low := strings.ToLower(opt.flag)
		if low == "-hide_banner" || low == "-y" || low == "-n" || low == "-loglevel" || low == "-v" {
			continue
		}
		args = append(args, opt.flag)
		if opt.hasValue {
			args = append(args, opt.value)
		}
	}

	if len(parsed.inputs) == 0 {
		args = append(args,
			"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=25",
			"-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=48000:duration=1",
		)
	} else {
		for _, inp := range parsed.inputs {
			isRealFile := false
			if inp.path != "" && !strings.HasPrefix(inp.path, "pipe:") && inp.path != "-" && !isUNCPath(inp.path) {
				if st, err := os.Stat(inp.path); err == nil && !st.IsDir() {
					isRealFile = true
				}
			}
			isLavfi := false
			for _, opt := range inp.opts {
				if strings.EqualFold(opt.flag, "-f") && strings.EqualFold(opt.value, "lavfi") {
					isLavfi = true
				}
			}
			if isRealFile || isLavfi {
				for _, opt := range inp.opts {
					args = append(args, opt.flag)
					if opt.hasValue {
						args = append(args, opt.value)
					}
				}
				args = append(args, "-i", inp.path)
			} else {
				for _, opt := range inp.opts {
					low := strings.ToLower(opt.flag)
					if low == "-f" || low == "-ss" || low == "-t" || low == "-to" || low == "-r" || low == "-framerate" {
						continue
					}
					if strings.HasPrefix(low, "-hwaccel") {
						continue
					}
					args = append(args, opt.flag)
					if opt.hasValue {
						args = append(args, opt.value)
					}
				}
				args = append(args,
					"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=25",
					"-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=48000:duration=1",
				)
			}
		}
	}

	hasExplicitLimit := false
	hasExplicitFormat := false
	hasVN := false
	for _, opt := range parsed.outputOpts {
		low := strings.ToLower(opt.flag)
		if low == "-frames:v" || low == "-vframes" || low == "-t" || low == "-frames:a" || low == "-aframes" {
			hasExplicitLimit = true
		}
		if low == "-f" {
			hasExplicitFormat = true
		}
		if low == "-vn" {
			hasVN = true
		}
		args = append(args, opt.flag)
		if opt.hasValue {
			args = append(args, opt.value)
		}
	}
	if !hasExplicitLimit {
		if !hasVN {
			args = append(args, "-frames:v", "2")
		}
		args = append(args, "-t", "0.2")
	}

	outExt := ""
	if len(parsed.outputs) > 0 {
		outExt = strings.ToLower(filepath.Ext(parsed.outputs[0]))
	}
	explicitMuxer, muxValTokIdx := extractExplicitMuxer(parsed)
	outFile := ""
	switch {
	case hasExplicitFormat:
		outFile = filepath.Join(tmpDir, "probe-out"+probeFileExtForMuxer(explicitMuxer, outExt))
		args = append(args, outFile)
	case outExt != "" && len(outExt) <= 8 && !strings.ContainsAny(outExt, `\/:*?"<>|`):
		outFile = filepath.Join(tmpDir, "probe-out"+outExt)
		args = append(args, outFile)
	default:
		args = append(args, "-f", "null", "-")
	}
	return args, outExt, outFile, explicitMuxer, muxValTokIdx
}

func summarizeProbeStderr(stderr string) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	var useful []string
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "frame=") || strings.HasPrefix(line, "Input #") ||
			strings.HasPrefix(line, "Stream #") || strings.HasPrefix(line, "Duration:") {
			continue
		}
		useful = append(useful, line)
		if len(useful) >= 3 {
			break
		}
	}
	if len(useful) == 0 && len(lines) > 0 {
		useful = append(useful, strings.TrimSpace(lines[len(lines)-1]))
	}
	joined := strings.Join(useful, " | ")
	if len(joined) > 320 {
		return joined[:317] + "..."
	}
	return joined
}

func diagnoseProbeStderr(
	stderr string,
	parsed *ParsedCommand,
	explicitMuxer, outExt string,
	muxValTokIdx int,
	cat *catalog,
) ([]model.CheckArgsDiagnostic, map[int]string) {
	lower := strings.ToLower(stderr)
	replaces := map[int]string{}

	switch {
	case strings.Contains(lower, "could not find tag for codec") ||
		strings.Contains(lower, "codec not currently supported in container") ||
		strings.Contains(lower, "only vp8 or vp9 or av1 video") ||
		strings.Contains(lower, "does not yet support muxing") ||
		strings.Contains(lower, "could not write header"):
		sugg, suggReplaces := suggestFormatCodecMismatch(parsed, explicitMuxer, outExt, muxValTokIdx)
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "format_codec_mismatch",
			Token:      currentContainerToken(explicitMuxer, outExt),
			Message:    "Container/codec combination rejected by FFmpeg muxer: " + summarizeProbeStderr(stderr),
			Suggestion: sugg,
			DocsURL:    ffmpegFormatsDocsURL,
		}}, suggReplaces

	case strings.Contains(lower, "valid sizes are") || strings.Contains(lower, "not valid for the h.261") || strings.Contains(lower, "not valid for the h.263"):
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "invalid_picture_size",
			Message:    "Encoder rejected the frame dimensions: " + summarizeProbeStderr(stderr),
			Suggestion: "Scale to a codec-supported resolution (e.g. -vf scale=352:288 for H.261/H.263) and standard frame rate.",
			DocsURL:    ffmpegCodecsDocsURL,
		}}, replaces

	case strings.Contains(lower, "incompatible pixel format") || strings.Contains(lower, "impossible to convert between the formats"):
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "pixel_format_mismatch",
			Message:    "Pixel format negotiation failed: " + summarizeProbeStderr(stderr),
			Suggestion: "Explicitly set a supported pixel format such as -pix_fmt yuv420p (or -pix_fmt nv12 for hardware encoders).",
			DocsURL:    ffmpegFiltersDocsURL,
		}}, replaces

	case strings.Contains(lower, "unrecognized option") || strings.Contains(lower, "option not found"):
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "unknown_flag",
			Message:    "FFmpeg rejected an option during live probe: " + summarizeProbeStderr(stderr),
			Suggestion: "Verify option spelling and check `one-more-ffmpeg capabilities common-args -<opt>` or `capabilities topic encoder=<name>`.",
			DocsURL:    ffmpegDocsIndexURL,
		}}, replaces

	case strings.Contains(lower, "no such filter") || strings.Contains(lower, "error initializing filter") || strings.Contains(lower, "error parsing filterchain"):
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "invalid_filter_option",
			Message:    "FFmpeg filtergraph initialization failed: " + summarizeProbeStderr(stderr),
			Suggestion: "Inspect the filter syntax and options with `one-more-ffmpeg capabilities inspect -vf <filtergraph>`.",
			DocsURL:    ffmpegFiltersDocsURL,
		}}, replaces

	case strings.Contains(lower, "cannot load") || strings.Contains(lower, "no capable devices found") || strings.Contains(lower, "device creation failed"):
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "hw_unavailable",
			Message:    "Hardware acceleration / GPU encoder runtime unavailable on this host: " + summarizeProbeStderr(stderr),
			Suggestion: "Run `one-more-ffmpeg hardware` or `one-more-ffmpeg preflight --scope hardware` to see usable GPU backends, or switch to a CPU encoder (e.g. libx264).",
			DocsURL:    ffmpegDocsIndexURL,
		}}, replaces

	default:
		_ = cat
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "probe_failed",
			Message:    fmt.Sprintf("Live FFmpeg dry-run probe failed: %s", summarizeProbeStderr(stderr)),
			Suggestion: "Rerun with --raw to inspect full FFmpeg stderr output, or verify component options via `one-more-ffmpeg capabilities topic`.",
			DocsURL:    ffmpegDocsIndexURL,
		}}, replaces
	}
}

func emptyOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func (p *ParsedCommand) hasOutputEncoder(name string) bool {
	return slices.ContainsFunc(p.outputOpts, func(opt parsedCmdOption) bool {
		base := strings.ToLower(opt.baseFlag)
		return (base == "-c" || base == "-codec" || base == "-vcodec" || base == "-acodec" || base == "-scodec") &&
			strings.EqualFold(opt.value, name)
	})
}
