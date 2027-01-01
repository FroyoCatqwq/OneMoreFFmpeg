package checkargs

import (
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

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

	case strings.Contains(lower, "code 3074") ||
		strings.Contains(lower, "no path between colorspaces") ||
		strings.Contains(lower, "unsupported input primaries") ||
		strings.Contains(lower, "unsupported input transfer") ||
		strings.Contains(lower, "unsupported input color"):
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "colorspace_mismatch",
			Message:    "Filtergraph colorspace/transfer conversion failed: " + summarizeProbeStderr(stderr),
			Suggestion: "Provide a real input file with explicit color metadata or specify input color parameters (e.g. zscale=pin=bt709:tin=bt709:min=bt709 or setparams).",
			DocsURL:    ffmpegFiltersDocsURL,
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

	case strings.Contains(lower, "matches no streams") || strings.Contains(lower, "error binding filtergraph"):
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "stream_binding_failed",
			Message:    "FFmpeg could not bind one or more streams in `-filter_complex` / `-map`: " + summarizeProbeStderr(stderr),
			Suggestion: "Verify input stream indices and stream types (e.g. [0:v], [0:a], [0:s:0]), pass a real input file, or choose `--probe-subtitle text|bitmap` for subtitle filtergraphs.",
			DocsURL:    ffmpegFiltersDocsURL,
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
