package checkargs

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

type analysisState struct {
	diags           []model.CheckArgsDiagnostic
	suggTokens      []string
	hasSuggestion   bool
	fatalStatic     bool
	moveBeforeInput []parsedCmdOption
}

func (st *analysisState) replaceToken(idx int, val string) {
	if idx >= 0 && idx < len(st.suggTokens) {
		st.suggTokens[idx] = val
		st.hasSuggestion = true
	}
}

func analyzeParsedCommand(
	ctx context.Context,
	backend Backend,
	cat *catalog,
	parsed *ParsedCommand,
) ([]model.CheckArgsDiagnostic, []string, bool, bool) {
	st := &analysisState{
		suggTokens: slices.Clone(parsed.tokens),
	}

	validateParsedInputs(st, parsed)
	outputEncoders, encoderAVOpts := collectOutputEncoderAVOpts(ctx, cat, parsed.outputOpts)
	allOpts := gatherAllParsedOptions(parsed)

	for _, opt := range allOpts {
		baseLow := strings.ToLower(opt.baseFlag)
		if !validateFlagBasics(st, cat, parsed, encoderAVOpts, opt, baseLow) {
			continue
		}
		validateComponentOption(ctx, backend, cat, st, opt, baseLow)
		if opt.section == "output" {
			validateEncoderSpecificHints(backend, st, outputEncoders, opt, baseLow)
		}
	}

	if topoDiags, topoFatal := analyzeFilterComplexTopology(parsed); len(topoDiags) > 0 {
		st.diags = append(st.diags, topoDiags...)
		if topoFatal {
			st.fatalStatic = true
		}
	}

	if len(st.moveBeforeInput) > 0 && len(parsed.inputs) > 0 {
		st.suggTokens = moveOptionsBeforeToken(st.suggTokens, st.moveBeforeInput, parsed.inputs[0].tokIdx)
		st.hasSuggestion = true
	}

	return st.diags, st.suggTokens, st.hasSuggestion, st.fatalStatic
}

func validateParsedInputs(st *analysisState, parsed *ParsedCommand) {
	for _, inp := range parsed.inputs {
		if strings.TrimSpace(inp.path) == "" {
			st.diags = append(st.diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "missing_value",
				Token:      "-i",
				Message:    "Input flag `-i` is missing a file path or source.",
				Suggestion: "Specify an input path after `-i`, e.g. `-i input.mp4`.",
				DocsURL:    ffmpegDocsIndexURL,
			})
			st.fatalStatic = true
		}
	}
}

func collectOutputEncoderAVOpts(ctx context.Context, cat *catalog, outputOpts []parsedCmdOption) ([]string, map[string]bool) {
	outputEncoders := make([]string, 0, 2)
	for _, opt := range outputOpts {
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
	return outputEncoders, encoderAVOpts
}

func gatherAllParsedOptions(parsed *ParsedCommand) []parsedCmdOption {
	allOpts := make([]parsedCmdOption, 0, len(parsed.globalOpts)+len(parsed.outputOpts)+4)
	allOpts = append(allOpts, parsed.globalOpts...)
	for _, inp := range parsed.inputs {
		allOpts = append(allOpts, inp.opts...)
	}
	allOpts = append(allOpts, parsed.outputOpts...)
	return allOpts
}

func validateFlagBasics(
	st *analysisState,
	cat *catalog,
	parsed *ParsedCommand,
	encoderAVOpts map[string]bool,
	opt parsedCmdOption,
	baseLow string,
) bool {
	if !cat.knownFlags[baseLow] && !encoderAVOpts[baseLow] {
		cands := ClosestMatches(baseLow, cat.allFlagNames, 3)
		sugg := "Check FFmpeg option spelling via `one-more-ffmpeg capabilities common-args " + opt.flag + "`."
		if len(cands) > 0 {
			sugg = fmt.Sprintf("Did you mean %s?", strings.Join(cands, ", "))
			repl := cands[0]
			if opt.streamSpec != "" {
				repl += ":" + opt.streamSpec
			}
			st.replaceToken(opt.tokIdx, repl)
		}
		st.diags = append(st.diags, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "unknown_flag",
			Token:      opt.flag,
			Message:    fmt.Sprintf("Unrecognized FFmpeg option %q.", opt.flag),
			Suggestion: sugg,
			Candidates: cands,
			DocsURL:    ffmpegDocsIndexURL,
		})
		st.fatalStatic = true
		return false
	}

	if knownValueFlags[baseLow] && !opt.hasValue {
		st.diags = append(st.diags, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "missing_value",
			Token:      opt.flag,
			Message:    fmt.Sprintf("Option %q requires a value.", opt.flag),
			Suggestion: fmt.Sprintf("Provide a value immediately after %s.", opt.flag),
			DocsURL:    ffmpegDocsIndexURL,
		})
		st.fatalStatic = true
		return false
	}

	if opt.section == "output" && len(parsed.inputs) > 0 && inputOnlyHWFlags[baseLow] {
		st.diags = append(st.diags, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "flag_placement",
			Token:      strings.TrimSpace(opt.flag + " " + opt.value),
			Message:    fmt.Sprintf("%q is an input (decoding) option but was placed after `-i`.", opt.flag),
			Suggestion: fmt.Sprintf("Move `%s %s` before `-i %s`.", opt.flag, opt.value, parsed.inputs[0].path),
			DocsURL:    ffmpegDocsIndexURL,
		})
		st.moveBeforeInput = append(st.moveBeforeInput, opt)
		st.fatalStatic = true
	}
	return true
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
