package checkargs

import (
	"slices"
	"strconv"
	"strings"
)

// KnownNoValueFlags lists common standalone FFmpeg boolean flags that do not
// consume a following positional argument.
var KnownNoValueFlags = map[string]bool{
	"-y": true, "-n": true, "-vn": true, "-an": true, "-sn": true, "-dn": true,
	"-re": true, "-nostdin": true, "-hide_banner": true, "-nostats": true,
	"-shortest": true, "-copyts": true, "-start_at_zero": true, "-bitexact": true,
	"-ignore_unknown": true, "-copy_unknown": true, "-stats": true, "-benchmark": true,
	"-report": true, "-accurate_seek": true, "-noaccurate_seek": true,
}

// IsFFmpegFlagToken reports whether tok looks like an FFmpeg CLI option rather
// than a negative numeric value such as `-1` or `-99.5`.
func IsFFmpegFlagToken(tok string) bool {
	if !strings.HasPrefix(tok, "-") || len(tok) < 2 {
		return false
	}
	_, err := strconv.ParseFloat(tok, 64)
	return err != nil
}

// isNegativeMapValue reports whether tok is a negative FFmpeg `-map` stream or
// filter-pad exclusion such as `-0:a`, `-0:s?`, or `-[pad]`.
func isNegativeMapValue(baseFlag, tok string) bool {
	if !strings.EqualFold(baseFlag, "-map") || !strings.HasPrefix(tok, "-") || len(tok) < 2 {
		return false
	}
	next := tok[1]
	return (next >= '0' && next <= '9') || next == '['
}

// ParseCommand parses tokenized FFmpeg CLI arguments into global, input, and
// output sections.
func ParseCommand(raw string, hadBinary bool, tokens []string) *ParsedCommand {
	p := &ParsedCommand{
		raw:              raw,
		hadBinary:        hadBinary,
		tokens:           tokens,
		mode:             "partial",
		lastOutputTokIdx: -1,
	}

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
			p.outputs = append(p.outputs, tok)
			p.lastOutputTokIdx = i
			i++
			continue
		}

		if tok == "-i" {
			opt := parsedCmdOption{tokIdx: i, valTokIdx: -1, flag: "-i", baseFlag: "-i", section: "input", inputNumber: inputNum}
			path := ""
			if i+1 < len(tokens) && !IsFFmpegFlagToken(tokens[i+1]) {
				path = tokens[i+1]
				opt.valTokIdx = i + 1
				opt.value = path
				opt.hasValue = true
				i += 2
			} else {
				i++
			}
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
			if !KnownNoValueFlags[strings.ToLower(base)] && i < len(tokens) &&
				(!IsFFmpegFlagToken(tokens[i]) || isNegativeMapValue(base, tokens[i])) {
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
			if hasAnotherInput(tokens[i:]) {
				pendingInputOpts = append(pendingInputOpts, opt)
			} else {
				opt.section = "output"
				p.outputOpts = append(p.outputOpts, opt)
			}
		}
	}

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
