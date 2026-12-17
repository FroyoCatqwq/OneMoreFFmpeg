package capabilities

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func (c *Collector) analyzeParsedCommand(
	ctx context.Context,
	opts Options,
	cat *checkArgsCatalog,
	parsed *parsedFFmpegCmd,
) ([]model.CheckArgsDiagnostic, []string, bool, bool) {
	var diags []model.CheckArgsDiagnostic
	suggTokens := slices.Clone(parsed.tokens)
	hasSuggestion := false
	fatalStatic := false

	// Check empty `-i` path in full commands.
	for _, inp := range parsed.inputs {
		if strings.TrimSpace(inp.path) == "" {
			diags = append(diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "missing_value",
				Token:      "-i",
				Message:    "Input flag `-i` is missing a file path or source.",
				Suggestion: "Specify an input path after `-i`, e.g. `-i input.mp4`.",
				DocsURL:    FFmpegDocsIndexURL,
			})
			fatalStatic = true
		}
	}

	// Collect selected output encoders so we can validate encoder-specific options.
	outputEncoders := make([]string, 0, 2)
	for _, opt := range parsed.outputOpts {
		base := strings.ToLower(opt.baseFlag)
		if (base == "-c" || base == "-codec" || base == "-vcodec" || base == "-acodec" || base == "-scodec") &&
			opt.hasValue && !strings.EqualFold(opt.value, "copy") {
			outputEncoders = append(outputEncoders, opt.value)
		}
	}
	encoderAVOpts := map[string]bool{}
	for _, enc := range outputEncoders {
		if helpData, ok := cat.helpTopic(ctx, "encoder="+enc); ok {
			for _, o := range helpData.Options {
				name := strings.ToLower(strings.TrimSpace(o.Name))
				if name != "" {
					if !strings.HasPrefix(name, "-") {
						name = "-" + name
					}
					encoderAVOpts[name] = true
				}
			}
		}
	}

	// Gather all options in order to validate.
	allOpts := make([]parsedCmdOption, 0, len(parsed.globalOpts)+len(parsed.outputOpts)+4)
	allOpts = append(allOpts, parsed.globalOpts...)
	for _, inp := range parsed.inputs {
		allOpts = append(allOpts, inp.opts...)
	}
	allOpts = append(allOpts, parsed.outputOpts...)

	// Track whether we should move misplaced `-hwaccel` before `-i`.
	var moveBeforeInput []parsedCmdOption

	for _, opt := range allOpts {
		baseLow := strings.ToLower(opt.baseFlag)

		// 1. Flag existence check.
		if !cat.knownFlags[baseLow] && !encoderAVOpts[baseLow] {
			cands := closestMatches(baseLow, cat.allFlagNames, 3)
			sugg := "Check FFmpeg option spelling via `one-more-ffmpeg capabilities common-args " + opt.flag + "`."
			if len(cands) > 0 {
				sugg = fmt.Sprintf("Did you mean %s?", strings.Join(cands, ", "))
				if opt.tokIdx >= 0 && opt.tokIdx < len(suggTokens) {
					repl := cands[0]
					if opt.streamSpec != "" {
						repl += ":" + opt.streamSpec
					}
					suggTokens[opt.tokIdx] = repl
					hasSuggestion = true
				}
			}
			diags = append(diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "unknown_flag",
				Token:      opt.flag,
				Message:    fmt.Sprintf("Unrecognized FFmpeg option %q.", opt.flag),
				Suggestion: sugg,
				Candidates: cands,
				DocsURL:    FFmpegDocsIndexURL,
			})
			fatalStatic = true
			continue
		}

		// 2. Missing value on known value-taking flags.
		if knownValueFlags[baseLow] && !opt.hasValue {
			diags = append(diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "missing_value",
				Token:      opt.flag,
				Message:    fmt.Sprintf("Option %q requires a value.", opt.flag),
				Suggestion: fmt.Sprintf("Provide a value immediately after %s.", opt.flag),
				DocsURL:    FFmpegDocsIndexURL,
			})
			fatalStatic = true
			continue
		}

		// 3. Flag placement check: `-hwaccel*` placed after `-i`.
		if opt.section == "output" && len(parsed.inputs) > 0 && inputOnlyHWFlags[baseLow] {
			diags = append(diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "flag_placement",
				Token:      strings.TrimSpace(opt.flag + " " + opt.value),
				Message:    fmt.Sprintf("%q is an input (decoding) option but was placed after `-i`.", opt.flag),
				Suggestion: fmt.Sprintf("Move `%s %s` before `-i %s`.", opt.flag, opt.value, parsed.inputs[0].path),
				DocsURL:    FFmpegDocsIndexURL,
			})
			moveBeforeInput = append(moveBeforeInput, opt)
			fatalStatic = true
		}

		// 4. Component validation.
		switch baseLow {
		case "-c", "-codec", "-vcodec", "-acodec", "-scodec":
			if !opt.hasValue || strings.EqualFold(opt.value, "copy") {
				break
			}
			valLow := strings.ToLower(opt.value)
			if opt.section == "input" {
				// Before `-i`, `-c:v` selects a decoder!
				if _, ok := cat.decoders[valLow]; !ok {
					if _, isEnc := cat.encoders[valLow]; isEnc {
						diags = append(diags, model.CheckArgsDiagnostic{
							Severity:   "error",
							Code:       "flag_placement",
							Token:      opt.flag + " " + opt.value,
							Message:    fmt.Sprintf("%q is an encoder, but `%s %s` was placed before `-i` (which selects a decoder).", opt.value, opt.flag, opt.value),
							Suggestion: fmt.Sprintf("Move `%s %s` after `-i` to select it as an output encoder.", opt.flag, opt.value),
							DocsURL:    FFmpegCodecsDocsURL,
						})
						fatalStatic = true
					} else {
						cands := closestMatches(opt.value, cat.decoderNames, 3)
						diags = append(diags, model.CheckArgsDiagnostic{
							Severity:   "error",
							Code:       "unknown_decoder",
							Token:      opt.value,
							Message:    fmt.Sprintf("Decoder %q is not declared by this FFmpeg build.", opt.value),
							Suggestion: buildCandidateSuggestion("decoder", opt.value, cands),
							Candidates: cands,
							DocsURL:    FFmpegCodecsDocsURL,
						})
						if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
							suggTokens[opt.valTokIdx] = cands[0]
							hasSuggestion = true
						}
						fatalStatic = true
					}
				}
			} else {
				// Output encoder check.
				if _, ok := cat.encoders[valLow]; !ok {
					cands := closestMatches(opt.value, cat.encoderNames, 3)
					diags = append(diags, model.CheckArgsDiagnostic{
						Severity:   "error",
						Code:       "unknown_encoder",
						Token:      opt.value,
						Message:    fmt.Sprintf("Encoder %q is not declared by this FFmpeg build.", opt.value),
						Suggestion: buildCandidateSuggestion("encoder", opt.value, cands),
						Candidates: cands,
						DocsURL:    FFmpegCodecsDocsURL,
					})
					if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
						suggTokens[opt.valTokIdx] = cands[0]
						hasSuggestion = true
					}
					fatalStatic = true
				}
			}

		case "-f":
			if !opt.hasValue {
				break
			}
			valLow := strings.ToLower(opt.value)
			if opt.section == "input" {
				if _, ok := cat.demuxers[valLow]; !ok && valLow != "lavfi" {
					cands := closestMatches(opt.value, cat.demuxerNames, 3)
					diags = append(diags, model.CheckArgsDiagnostic{
						Severity:   "error",
						Code:       "unknown_format",
						Token:      opt.value,
						Message:    fmt.Sprintf("Input format (demuxer) %q is not declared by this FFmpeg build.", opt.value),
						Suggestion: buildCandidateSuggestion("demuxer", opt.value, cands),
						Candidates: cands,
						DocsURL:    FFmpegFormatsDocsURL,
					})
					if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
						suggTokens[opt.valTokIdx] = cands[0]
						hasSuggestion = true
					}
					fatalStatic = true
				}
			} else {
				if _, ok := cat.muxers[valLow]; !ok {
					cands := closestMatches(opt.value, cat.muxerNames, 3)
					diags = append(diags, model.CheckArgsDiagnostic{
						Severity:   "error",
						Code:       "unknown_format",
						Token:      opt.value,
						Message:    fmt.Sprintf("Output format (muxer) %q is not declared by this FFmpeg build.", opt.value),
						Suggestion: buildCandidateSuggestion("muxer", opt.value, cands),
						Candidates: cands,
						DocsURL:    FFmpegFormatsDocsURL,
					})
					if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
						suggTokens[opt.valTokIdx] = cands[0]
						hasSuggestion = true
					}
					fatalStatic = true
				}
			}

		case "-hwaccel":
			if !opt.hasValue || strings.EqualFold(opt.value, "none") || strings.EqualFold(opt.value, "auto") {
				break
			}
			if _, ok := cat.hwaccels[strings.ToLower(opt.value)]; !ok {
				cands := closestMatches(opt.value, cat.hwaccelNames, 3)
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "unknown_hwaccel",
					Token:      opt.value,
					Message:    fmt.Sprintf("Hardware acceleration method %q is not declared by this FFmpeg build.", opt.value),
					Suggestion: buildCandidateSuggestion("hwaccel", opt.value, cands),
					Candidates: cands,
					DocsURL:    FFmpegDocsIndexURL,
				})
				if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
					suggTokens[opt.valTokIdx] = cands[0]
					hasSuggestion = true
				}
				fatalStatic = true
			}

		case "-pix_fmt":
			if !opt.hasValue {
				break
			}
			valClean := strings.TrimPrefix(strings.ToLower(opt.value), "+")
			if _, ok := cat.pixFmts[valClean]; !ok {
				cands := closestMatches(valClean, cat.pixFmtNames, 3)
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "unknown_pix_fmt",
					Token:      opt.value,
					Message:    fmt.Sprintf("Pixel format %q is not declared by this FFmpeg build.", opt.value),
					Suggestion: buildCandidateSuggestion("pixel format", opt.value, cands),
					Candidates: cands,
					DocsURL:    FFmpegDocsIndexURL,
				})
				if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
					suggTokens[opt.valTokIdx] = cands[0]
					hasSuggestion = true
				}
				fatalStatic = true
			}

		case "-bsf":
			if !opt.hasValue {
				break
			}
			for bsf := range strings.SplitSeq(opt.value, ",") {
				bsfName := strings.TrimSpace(strings.SplitN(bsf, "=", 2)[0])
				if bsfName == "" {
					continue
				}
				if _, ok := cat.bsfs[strings.ToLower(bsfName)]; !ok {
					cands := closestMatches(bsfName, cat.bsfNames, 3)
					diags = append(diags, model.CheckArgsDiagnostic{
						Severity:   "error",
						Code:       "unknown_bsf",
						Token:      bsfName,
						Message:    fmt.Sprintf("Bitstream filter %q is not declared by this FFmpeg build.", bsfName),
						Suggestion: buildCandidateSuggestion("bitstream filter", bsfName, cands),
						Candidates: cands,
						DocsURL:    FFmpegDocsIndexURL,
					})
					fatalStatic = true
				}
			}

		case "-s", "-video_size", "-canvas_size":
			if !opt.hasValue {
				break
			}
			if _, ok := describeVideoSizeValue(opt.value); !ok {
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "invalid_video_size",
					Token:      opt.flag + " " + opt.value,
					Message:    fmt.Sprintf("Invalid frame size %q for %s.", opt.value, opt.flag),
					Suggestion: "Use WxH dimensions (e.g. 640x360, 1280x720, 1920x1080) or a standard FFmpeg size abbreviation (e.g. hd720, hd1080, vga).",
					DocsURL:    "https://ffmpeg.org/ffmpeg-all.html#Video-Options",
				})
				fatalStatic = true
			}

		case "-vsync":
			diags = append(diags, model.CheckArgsDiagnostic{
				Severity:   "warning",
				Code:       "deprecated_flag",
				Token:      opt.flag,
				Message:    "`-vsync` is deprecated in FFmpeg 5.1+ and removed in FFmpeg 8+.",
				Suggestion: "Replace `-vsync` with `-fps_mode` (e.g. `-fps_mode cfr`, `-fps_mode vfr`, or `-fps_mode passthrough`).",
				DocsURL:    "https://ffmpeg.org/ffmpeg-all.html#Advanced-Video-options",
			})

		case "-vf", "-af", "-filter", "-filter_complex", "-lavfi":
			if !opt.hasValue {
				break
			}
			fgDiags, rewritten, changed, fgFatal := c.analyzeFiltergraphArg(ctx, opts, cat, opt.value)
			diags = append(diags, fgDiags...)
			if changed && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
				suggTokens[opt.valTokIdx] = rewritten
				hasSuggestion = true
			}
			if fgFatal {
				fatalStatic = true
			}
		}

		// 5. Encoder-specific option incompatibility hints (e.g. -crf on h264_nvenc, -preset on libopenh264).
		if opt.section == "output" {
			for _, enc := range outputEncoders {
				if hints, ok := encoderSpecificHints[strings.ToLower(enc)]; ok {
					if hint, bad := hints[baseLow]; bad {
						diags = append(diags, model.CheckArgsDiagnostic{
							Severity:   "warning",
							Code:       "invalid_encoder_option",
							Token:      opt.flag,
							Message:    fmt.Sprintf("Option %q is not supported by encoder %q.", opt.flag, enc),
							Suggestion: hint,
							DocsURL:    DocsURLForTopic("encoder=" + enc),
						})
					}
				}
			}
		}
	}

	// Apply `-hwaccel` move-before-`-i` rewrite to suggested tokens if requested.
	if len(moveBeforeInput) > 0 && len(parsed.inputs) > 0 {
		suggTokens = moveOptionsBeforeToken(suggTokens, moveBeforeInput, parsed.inputs[0].tokIdx)
		hasSuggestion = true
	}

	return diags, suggTokens, hasSuggestion, fatalStatic
}

func (c *Collector) analyzeFiltergraphArg(
	ctx context.Context,
	opts Options,
	cat *checkArgsCatalog,
	graph string,
) ([]model.CheckArgsDiagnostic, string, bool, bool) {
	inspectData, err := c.InspectExpression(ctx, opts, []string{"-vf", graph})
	if err != nil {
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "invalid_filter_option",
			Token:      graph,
			Message:    "Failed to parse filtergraph: " + err.Error(),
			Suggestion: "Verify filterchain syntax (`,` separates filters, `:` separates filter options, `;` separates chains).",
			DocsURL:    FFmpegFiltersDocsURL,
		}}, graph, false, true
	}

	var diags []model.CheckArgsDiagnostic
	rewritten := graph
	changed := false
	fatal := false

	for _, item := range inspectData.Items {
		for _, node := range item.Filters {
			if !node.Found {
				fatal = true
				cands := closestMatches(node.Name, cat.filterNames, 3)
				sugg := node.Hint
				if sugg == "" {
					sugg = buildCandidateSuggestion("filter", node.Name, cands)
				}
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "unknown_filter",
					Token:      node.Raw,
					Message:    fmt.Sprintf("Filter %q is not declared by this FFmpeg build.", node.Name),
					Suggestion: sugg,
					Candidates: cands,
					DocsURL:    FFmpegFiltersDocsURL,
				})
				// Auto-fix known misplaced filter option such as `,round=down` -> `,fps=15:round=down`.
				if ref, ok := knownFilterOptionRefs[strings.ToLower(node.Name)]; ok && ref.example != "" {
					fixed := strings.Replace(rewritten, node.Raw, ref.example, 1)
					if fixed != rewritten {
						rewritten = fixed
						changed = true
					}
				} else if len(cands) > 0 {
					fixed := strings.Replace(rewritten, node.Name, cands[0], 1)
					if fixed != rewritten {
						rewritten = fixed
						changed = true
					}
				}
				continue
			}

			for _, p := range node.Params {
				if p.Matched {
					continue
				}
				fatal = true
				sugg := p.Note
				if sugg == "" {
					sugg = fmt.Sprintf("Check supported options for filter %q with `one-more-ffmpeg capabilities topic filter=%s`.", node.Name, node.Name)
				}
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "invalid_filter_option",
					Token:      node.Name + ":" + p.Raw,
					Message:    fmt.Sprintf("Invalid parameter %q on filter %q: %s", p.Raw, node.Name, emptyOr(p.Note, "option not found")),
					Suggestion: sugg,
					DocsURL:    DocsURLForTopic("filter=" + node.Name),
				})
				// Auto-fix misplaced option like `crop=640:480:round=down` -> `crop=640:480,fps=15:round=down`.
				if p.Key != "" {
					if ref, ok := knownFilterOptionRefs[strings.ToLower(p.Key)]; ok && ref.example != "" {
						needle := ":" + p.Raw
						if strings.Contains(rewritten, needle) {
							rewritten = strings.Replace(rewritten, needle, ","+ref.example, 1)
							changed = true
						}
					}
				}
			}
		}
	}
	return diags, rewritten, changed, fatal
}

func moveOptionsBeforeToken(tokens []string, optsToMove []parsedCmdOption, targetIdx int) []string {
	skip := make(map[int]bool, len(optsToMove)*2)
	var moved []string
	for _, opt := range optsToMove {
		if opt.tokIdx >= 0 && opt.tokIdx < len(tokens) {
			skip[opt.tokIdx] = true
			moved = append(moved, tokens[opt.tokIdx])
		}
		if opt.valTokIdx >= 0 && opt.valTokIdx < len(tokens) {
			skip[opt.valTokIdx] = true
			moved = append(moved, tokens[opt.valTokIdx])
		}
	}
	out := make([]string, 0, len(tokens))
	for i, tok := range tokens {
		if i == targetIdx {
			out = append(out, moved...)
		}
		if skip[i] {
			continue
		}
		out = append(out, tok)
	}
	return out
}

func buildCandidateSuggestion(kind, value string, cands []string) string {
	if len(cands) > 0 {
		return fmt.Sprintf("Did you mean %s? Run `one-more-ffmpeg capabilities %ss` to list all available %ss.", strings.Join(cands, ", "), kind, kind)
	}
	return fmt.Sprintf("%s %q is unavailable in this FFmpeg build; inspect supported components via `one-more-ffmpeg capabilities`.", kind, value)
}
