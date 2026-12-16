package preflight

import (
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// ValidateOptions validates required targets, scope, media types, format, and
// encoder/decoder/hwaccel/filter identifiers.
func ValidateOptions(opts Options) error {
	scope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if scope != "" {
		switch scope {
		case "hardware", "all":
		default:
			return apperrors.New(apperrors.E7005, "invalid preflight scope (expected hardware or all; bare auto scope was removed — use --all or explicit targets)").
				WithDetails(map[string]any{"scope": opts.Scope, "allowed": []string{"hardware", "all"}})
		}
	}

	for _, rawMT := range opts.MediaTypes {
		mt := strings.ToLower(strings.TrimSpace(rawMT))
		if !slices.Contains(validMediaTypes, mt) {
			return apperrors.New(apperrors.E7005, "invalid --media-type (expected video, audio, image, or subtitle)").
				WithDetails(map[string]any{"flag": "--media-type", "value": rawMT, "allowed": validMediaTypes})
		}
	}

	if rawCodec := strings.TrimSpace(opts.Codec); rawCodec != "" {
		if strings.ContainsAny(rawCodec, ",+") {
			return apperrors.New(apperrors.E7005, "--codec accepts only a single encoder; use --codecs for multiple encoders or '+' combinations").
				WithDetails(map[string]any{"flag": "--codec", "value": opts.Codec})
		}
		if !safeIdentifierPattern.MatchString(rawCodec) {
			return apperrors.New(apperrors.E7005, "invalid identifier for --codec").
				WithDetails(map[string]any{"flag": "--codec", "value": opts.Codec})
		}
	}

	hasFormat := strings.TrimSpace(opts.Format) != ""
	for _, raw := range opts.Codecs {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return apperrors.New(apperrors.E7005, "empty identifier for --codecs").
				WithDetails(map[string]any{"flag": "--codecs", "value": raw})
		}
		if strings.Contains(trimmed, "+") {
			if !hasFormat {
				return apperrors.New(apperrors.E7005, "'+' encoder combinations require --format").
					WithDetails(map[string]any{"flag": "--codecs", "value": trimmed})
			}
			for p := range strings.SplitSeq(trimmed, "+") {
				p = strings.TrimSpace(p)
				if p == "" || !safeIdentifierPattern.MatchString(p) {
					return apperrors.New(apperrors.E7005, "invalid encoder identifier in '+' combination for --codecs").
						WithDetails(map[string]any{"flag": "--codecs", "value": trimmed})
				}
			}
			continue
		}
		if !safeIdentifierPattern.MatchString(trimmed) {
			return apperrors.New(apperrors.E7005, "invalid identifier for --codecs").
				WithDetails(map[string]any{"flag": "--codecs", "value": raw})
		}
	}

	checkList := func(flag string, values []string) error {
		for _, v := range values {
			trimmed := strings.TrimSpace(v)
			if trimmed == "" || !safeIdentifierPattern.MatchString(trimmed) {
				return apperrors.New(apperrors.E7005, "invalid identifier for "+flag).
					WithDetails(map[string]any{"flag": flag, "value": v})
			}
		}
		return nil
	}
	if err := checkList("--decoder", opts.Decoders); err != nil {
		return err
	}
	if err := checkList("--hwaccel", opts.HWAccels); err != nil {
		return err
	}
	if err := checkList("--filter", opts.Filters); err != nil {
		return err
	}
	if hasFormat && !safeIdentifierPattern.MatchString(strings.TrimPrefix(strings.TrimSpace(opts.Format), ".")) {
		return apperrors.New(apperrors.E7005, "invalid identifier for --format").
			WithDetails(map[string]any{"flag": "--format", "value": opts.Format})
	}
	if sm := strings.ToLower(strings.TrimSpace(opts.SubtitleMode)); sm != "" && !slices.Contains(validSubtitleModes, sm) {
		return apperrors.New(apperrors.E7005, "invalid --subtitle-mode (expected soft, burn, both, or none)").
			WithDetails(map[string]any{"flag": "--subtitle-mode", "value": opts.SubtitleMode, "allowed": validSubtitleModes})
	}
	if sf := strings.ToLower(strings.TrimSpace(opts.SubtitleFormat)); sf != "" && !slices.Contains(validSubtitleFormats, sf) {
		return apperrors.New(apperrors.E7005, "invalid --subtitle-format (expected auto, srt, ass, vtt, pgs, dvdsub, or dvbsub)").
			WithDetails(map[string]any{"flag": "--subtitle-format", "value": opts.SubtitleFormat, "allowed": validSubtitleFormats})
	}
	if _, err := NormalizeStatusFilters(opts.StatusFilters); err != nil {
		return err
	}
	if _, err := NormalizeTagFilters(opts.TagFilters); err != nil {
		return err
	}

	// Require explicit targets: bare `one-more-ffmpeg preflight` is rejected.
	hasTargets := opts.All ||
		scope != "" ||
		len(requestedEncoders(opts)) > 0 ||
		len(opts.Decoders) > 0 ||
		len(opts.HWAccels) > 0 ||
		len(opts.Filters) > 0 ||
		hasFormat
	if !hasTargets {
		return apperrors.New(apperrors.E7001,
			"preflight requires explicit targets (use --all, --scope hardware, --codec, --codecs, --decoder, --hwaccel, --filter, or --format with --codec/--codecs/--all)").
			WithDetails(map[string]any{
				"examples": []string{
					"one-more-ffmpeg preflight --all",
					"one-more-ffmpeg preflight --all --media-type video,audio",
					"one-more-ffmpeg preflight --codec h264_nvenc",
					"one-more-ffmpeg preflight --format mp4 --codecs libx264+aac,mpeg1video+mp2",
					"one-more-ffmpeg preflight --format mp4 --all",
				},
			})
	}

	// Require explicit encoder(s) or --all when --format is specified.
	if hasFormat && !opts.All && scope != "all" && len(requestedEncoders(opts)) == 0 {
		return apperrors.New(apperrors.E7001,
			"preflight --format requires explicit encoder(s) via --codec, --codecs, or --all").
			WithDetails(map[string]any{
				"format": opts.Format,
				"examples": []string{
					"one-more-ffmpeg preflight --format " + opts.Format + " --all",
					"one-more-ffmpeg preflight --format " + opts.Format + " --codecs libx264+aac,mpeg1video+mp2",
					"one-more-ffmpeg preflight --format " + opts.Format + " --codec libx264",
				},
			})
	}

	return nil
}

func requestedEncoders(opts Options) []string {
	var out []string
	if single := strings.TrimSpace(opts.Codec); single != "" {
		out = appendUnique(out, single)
	}
	for _, raw := range opts.Codecs {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			out = appendUnique(out, trimmed)
		}
	}
	return out
}

func resolveEffectiveScope(opts Options) string {
	explicit := strings.ToLower(strings.TrimSpace(opts.Scope))
	hasFormat := strings.TrimSpace(opts.Format) != ""
	hasOtherTargets := len(opts.Decoders) > 0 || len(opts.HWAccels) > 0 || len(opts.Filters) > 0

	if hasFormat && !hasOtherTargets && explicit != "hardware" {
		return "format"
	}
	if opts.All || explicit == "all" {
		return "all"
	}
	if explicit == "hardware" {
		return "hardware"
	}
	return "targeted"
}
