package capabilities

import (
	"slices"
	"strings"
)

func parseFFmpegCommand(raw string, hadBinary bool, tokens []string) *parsedFFmpegCmd {
	p := &parsedFFmpegCmd{
		raw:              raw,
		hadBinary:        hadBinary,
		tokens:           tokens,
		mode:             "partial",
		lastOutputTokIdx: -1,
	}

	// Find all `-i` indices first so we know whether this is a full command.
	hasInput := false
	for i := 0; i < len(tokens); i++ {
		if tokens[i] == "-i" {
			hasInput = true
			break
		}
	}
	if hadBinary || hasInput {
		p.mode = "full"
	}

	var pendingInputOpts []parsedCmdOption
	seenAnyInput := false
	inputNum := 0

	for i := 0; i < len(tokens); {
		tok := tokens[i]
		if !strings.HasPrefix(tok, "-") || tok == "-" {
			// Positional token -> output target (when after inputs or at end).
			p.outputs = append(p.outputs, tok)
			p.lastOutputTokIdx = i
			i++
			continue
		}

		// Handle `-i <input>`
		if tok == "-i" {
			opt := parsedCmdOption{tokIdx: i, valTokIdx: -1, flag: "-i", baseFlag: "-i", section: "input", inputNumber: inputNum}
			path := ""
			if i+1 < len(tokens) && !isFFmpegFlagToken(tokens[i+1]) {
				path = tokens[i+1]
				opt.valTokIdx = i + 1
				opt.value = path
				opt.hasValue = true
				i += 2
			} else {
				i++
			}
			// Split pending options into truly global vs input-specific.
			var thisInputOpts []parsedCmdOption
			for _, po := range pendingInputOpts {
				if !seenAnyInput && globalSafeFlags[strings.ToLower(po.baseFlag)] {
					po.section = "global"
					p.globalOpts = append(p.globalOpts, po)
				} else {
					po.section = "input"
					po.inputNumber = inputNum
					thisInputOpts = append(thisInputOpts, po)
				}
			}
			pendingInputOpts = nil
			p.inputs = append(p.inputs, parsedInputSection{
				path:   path,
				tokIdx: opt.tokIdx,
				opts:   thisInputOpts,
			})
			seenAnyInput = true
			inputNum++
			continue
		}

		flagTok, val, hasVal, valIdx := tok, "", false, -1
		if fPart, vPart, ok := strings.Cut(tok, "="); ok && fPart != "-" && fPart != "--" {
			flagTok, val, hasVal = fPart, vPart, true
			i++
		} else {
			base := splitFlagBase(flagTok)
			i++
			if !knownNoValueFlags[strings.ToLower(base)] && i < len(tokens) && !isFFmpegFlagToken(tokens[i]) {
				val, hasVal, valIdx = tokens[i], true, i
				i++
			}
		}

		base, spec := splitFlagBaseAndSpec(flagTok)
		opt := parsedCmdOption{
			tokIdx:     i - 1,
			valTokIdx:  valIdx,
			flag:       flagTok,
			baseFlag:   base,
			streamSpec: spec,
			value:      val,
			hasValue:   hasVal,
		}
		if hasVal && valIdx >= 0 {
			opt.tokIdx = valIdx - 1
		}

		if !hasInput {
			if globalSafeFlags[strings.ToLower(base)] {
				opt.section = "global"
				p.globalOpts = append(p.globalOpts, opt)
			} else {
				opt.section = "output"
				p.outputOpts = append(p.outputOpts, opt)
			}
		} else if !seenAnyInput {
			pendingInputOpts = append(pendingInputOpts, opt)
		} else {
			// Look ahead: if there's another `-i` later, these belong to the next input!
			if hasAnotherInput(tokens[i:]) {
				pendingInputOpts = append(pendingInputOpts, opt)
			} else {
				opt.section = "output"
				p.outputOpts = append(p.outputOpts, opt)
			}
		}
	}

	// Any trailing pending options belong to output.
	for _, po := range pendingInputOpts {
		po.section = "output"
		p.outputOpts = append(p.outputOpts, po)
	}
	return p
}

func hasAnotherInput(rest []string) bool {
	return slices.Contains(rest, "-i")
}

func splitFlagBase(flag string) string {
	b, _ := splitFlagBaseAndSpec(flag)
	return b
}

func splitFlagBaseAndSpec(flag string) (string, string) {
	if idx := strings.IndexByte(flag, ':'); idx > 1 {
		return flag[:idx], flag[idx+1:]
	}
	return flag, ""
}
