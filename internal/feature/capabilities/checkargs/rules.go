package checkargs

import (
	"context"
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func validateComponentOption(
	ctx context.Context,
	backend Backend,
	cat *catalog,
	st *analysisState,
	opt parsedCmdOption,
	baseLow string,
) {
	switch baseLow {
	case "-c", "-codec", "-vcodec", "-acodec", "-scodec":
		validateCodecOption(cat, st, opt)
	case "-f":
		validateFormatOption(cat, st, opt)
	case "-hwaccel":
		if !opt.hasValue || strings.EqualFold(opt.value, "none") || strings.EqualFold(opt.value, "auto") {
			return
		}
		validateCatalogLookup(st, opt, strings.ToLower(opt.value), cat.hwaccels, cat.hwaccelNames, catalogLookupRule{
			diagCode: "unknown_hwaccel", kind: "hwaccel", label: "Hardware acceleration method", docsURL: ffmpegDocsIndexURL,
		})
	case "-pix_fmt":
		if !opt.hasValue {
			return
		}
		valClean := strings.TrimPrefix(strings.ToLower(opt.value), "+")
		validateCatalogLookup(st, opt, valClean, cat.pixFmts, cat.pixFmtNames, catalogLookupRule{
			diagCode: "unknown_pix_fmt", kind: "pixel format", label: "Pixel format", docsURL: ffmpegDocsIndexURL,
		})
	case "-bsf":
		validateBSFOption(cat, st, opt)
	case "-s", "-video_size", "-canvas_size":
		if !opt.hasValue {
			return
		}
		if _, ok := backend.DescribeVideoSize(opt.value); !ok {
			st.diags = append(st.diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "invalid_video_size",
				Token:      opt.flag + " " + opt.value,
				Message:    fmt.Sprintf("Invalid frame size %q for %s.", opt.value, opt.flag),
				Suggestion: "Use WxH dimensions (e.g. 640x360, 1280x720, 1920x1080) or a standard FFmpeg size abbreviation (e.g. hd720, hd1080, vga).",
				DocsURL:    "https://ffmpeg.org/ffmpeg-all.html#Video-Options",
			})
			st.fatalStatic = true
		}
	case "-vsync":
		st.diags = append(st.diags, model.CheckArgsDiagnostic{
			Severity:   "warning",
			Code:       "deprecated_flag",
			Token:      opt.flag,
			Message:    "`-vsync` is deprecated in FFmpeg 5.1+ and removed in FFmpeg 8+.",
			Suggestion: "Replace `-vsync` with `-fps_mode` (e.g. `-fps_mode cfr`, `-fps_mode vfr`, or `-fps_mode passthrough`).",
			DocsURL:    "https://ffmpeg.org/ffmpeg-all.html#Advanced-Video-options",
		})
	case "-vf", "-af", "-filter", "-filter_complex", "-lavfi":
		if !opt.hasValue {
			return
		}
		fgDiags, rewritten, changed, fgFatal := analyzeFiltergraphArg(ctx, backend, cat, opt.baseFlag, opt.value)
		st.diags = append(st.diags, fgDiags...)
		if changed {
			st.replaceToken(opt.valTokIdx, rewritten)
		}
		if fgFatal {
			st.fatalStatic = true
		}
	}
}

func validateCodecOption(cat *catalog, st *analysisState, opt parsedCmdOption) {
	if !opt.hasValue || strings.EqualFold(opt.value, "copy") {
		return
	}
	valLow := strings.ToLower(opt.value)
	if opt.section == "input" {
		if _, ok := cat.decoders[valLow]; ok {
			return
		}
		if _, isEnc := cat.encoders[valLow]; isEnc {
			st.diags = append(st.diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "flag_placement",
				Token:      opt.flag + " " + opt.value,
				Message:    fmt.Sprintf("%q is an encoder, but `%s %s` was placed before `-i` (which selects a decoder).", opt.value, opt.flag, opt.value),
				Suggestion: fmt.Sprintf("Move `%s %s` after `-i` to select it as an output encoder.", opt.flag, opt.value),
				DocsURL:    ffmpegCodecsDocsURL,
			})
			st.fatalStatic = true
			return
		}
		validateCatalogLookup(st, opt, valLow, cat.decoders, cat.decoderNames, catalogLookupRule{
			diagCode: "unknown_decoder", kind: "decoder", label: "Decoder", docsURL: ffmpegCodecsDocsURL,
		})
		return
	}
	validateCatalogLookup(st, opt, valLow, cat.encoders, cat.encoderNames, catalogLookupRule{
		diagCode: "unknown_encoder", kind: "encoder", label: "Encoder", docsURL: ffmpegCodecsDocsURL,
	})
}

func validateFormatOption(cat *catalog, st *analysisState, opt parsedCmdOption) {
	if !opt.hasValue {
		return
	}
	valLow := strings.ToLower(opt.value)
	if opt.section == "input" {
		if valLow == "lavfi" {
			return
		}
		validateCatalogLookup(st, opt, valLow, cat.demuxers, cat.demuxerNames, catalogLookupRule{
			diagCode: "unknown_format", kind: "demuxer", label: "Input format (demuxer)", docsURL: ffmpegFormatsDocsURL,
		})
		return
	}
	validateCatalogLookup(st, opt, valLow, cat.muxers, cat.muxerNames, catalogLookupRule{
		diagCode: "unknown_format", kind: "muxer", label: "Output format (muxer)", docsURL: ffmpegFormatsDocsURL,
	})
}

type catalogLookupRule struct {
	diagCode string
	kind     string
	label    string
	docsURL  string
}

func validateCatalogLookup[V any](
	st *analysisState,
	opt parsedCmdOption,
	lookupKey string,
	table map[string]V,
	allNames []string,
	rule catalogLookupRule,
) {
	if _, ok := table[lookupKey]; ok {
		return
	}
	cands := ClosestMatches(lookupKey, allNames, 3)
	st.diags = append(st.diags, model.CheckArgsDiagnostic{
		Severity:   "error",
		Code:       rule.diagCode,
		Token:      opt.value,
		Message:    fmt.Sprintf("%s %q is not declared by this FFmpeg build.", rule.label, opt.value),
		Suggestion: buildCandidateSuggestion(rule.kind, opt.value, cands),
		Candidates: cands,
		DocsURL:    rule.docsURL,
	})
	if len(cands) > 0 {
		st.replaceToken(opt.valTokIdx, cands[0])
	}
	st.fatalStatic = true
}

func validateBSFOption(cat *catalog, st *analysisState, opt parsedCmdOption) {
	if !opt.hasValue {
		return
	}
	for bsf := range strings.SplitSeq(opt.value, ",") {
		bsfName := strings.TrimSpace(strings.SplitN(bsf, "=", 2)[0])
		if bsfName == "" {
			continue
		}
		if _, ok := cat.bsfs[strings.ToLower(bsfName)]; !ok {
			cands := ClosestMatches(bsfName, cat.bsfNames, 3)
			st.diags = append(st.diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "unknown_bsf",
				Token:      bsfName,
				Message:    fmt.Sprintf("Bitstream filter %q is not declared by this FFmpeg build.", bsfName),
				Suggestion: buildCandidateSuggestion("bitstream filter", bsfName, cands),
				Candidates: cands,
				DocsURL:    ffmpegDocsIndexURL,
			})
			st.fatalStatic = true
		}
	}
}

func validateEncoderSpecificHints(backend Backend, st *analysisState, outputEncoders []string, opt parsedCmdOption, baseLow string) {
	for _, enc := range outputEncoders {
		if hints, ok := encoderSpecificHints[strings.ToLower(enc)]; ok {
			if hint, bad := hints[baseLow]; bad {
				st.diags = append(st.diags, model.CheckArgsDiagnostic{
					Severity:   "warning",
					Code:       "invalid_encoder_option",
					Token:      opt.flag,
					Message:    fmt.Sprintf("Option %q is not supported by encoder %q.", opt.flag, enc),
					Suggestion: hint,
					DocsURL:    backend.DocsURLForTopic("encoder=" + enc),
				})
			}
		}
	}
}
