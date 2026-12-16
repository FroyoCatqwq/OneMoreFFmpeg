package capabilities

import (
	"strconv"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/mattn/go-shellwords"
)

type knownFilterOptionRef struct {
	filters []string
	example string
}

// knownFilterOptionRefs maps common FFmpeg filter options to their owning
// filter(s) and usage examples so `capabilities inspect` can dynamically query
// real FFmpeg filter help (including enum values such as fps `round=down`) when
// an option is placed on the wrong filter (e.g. `crop=640:480:round=down`) or
// separated with ',' instead of ':' (e.g. `yadif,crop=640:480,round=down`).
var knownFilterOptionRefs = map[string]knownFilterOptionRef{
	"round":                       {filters: []string{"fps", "cropdetect"}, example: "fps=15:round=down"},
	"eof_action":                  {filters: []string{"fps"}, example: "fps=15:eof_action=round"},
	"flags":                       {filters: []string{"scale"}, example: "scale=640:360:flags=lanczos"},
	"sws_dither":                  {filters: []string{"scale"}, example: "scale=640:360:sws_dither=ed"},
	"force_original_aspect_ratio": {filters: []string{"scale"}, example: "scale=640:360:force_original_aspect_ratio=decrease"},
	"mode":                        {filters: []string{"yadif", "bwdif"}, example: "yadif=mode=send_frame"},
	"parity":                      {filters: []string{"yadif", "bwdif"}, example: "yadif=parity=auto"},
	"deint":                       {filters: []string{"yadif", "bwdif"}, example: "yadif=deint=interlaced"},
	"fontsdir":                    {filters: []string{"subtitles", "ass"}, example: "subtitles=sub.ass:fontsdir=/path/to/fonts"},
	"force_style":                 {filters: []string{"subtitles"}, example: "subtitles=sub.srt:force_style='FontSize=24'"},
	"exact":                       {filters: []string{"crop"}, example: "crop=640:480:0:0:exact=1"},
	"keep_aspect":                 {filters: []string{"crop"}, example: "crop=640:480:0:0:keep_aspect=1"},
}

// knownNoValueFlags lists common standalone FFmpeg boolean flags that do not
// consume a following positional argument.
var knownNoValueFlags = map[string]bool{
	"-y": true, "-n": true, "-vn": true, "-an": true, "-sn": true, "-dn": true,
	"-re": true, "-nostdin": true, "-hide_banner": true, "-nostats": true,
	"-shortest": true, "-copyts": true, "-start_at_zero": true, "-bitexact": true,
	"-ignore_unknown": true, "-copy_unknown": true, "-stats": true, "-benchmark": true,
	"-report": true, "-accurate_seek": true, "-noaccurate_seek": true,
}

// ============================================================================
// Compound FFmpeg expression & filtergraph inspection (`capabilities inspect`)
// ============================================================================

type parsedInspectPair struct {
	Raw      string
	Flag     string
	Value    string
	HasValue bool
}

type parsedFilterParam struct {
	Raw      string
	Key      string
	Value    string
	Position int
}

type parsedFilterNode struct {
	ChainIndex int
	Index      int
	Raw        string
	Inputs     []string
	Outputs    []string
	Name       string
	Params     []parsedFilterParam
}

// ParseInspectTokens splits raw CLI arguments for `capabilities inspect` into
// normalized tokens. When a single argument contains whitespace,
// github.com/mattn/go-shellwords tokenizes it safely (with env and backtick
// expansion disabled).
func ParseInspectTokens(args []string) ([]string, error) {
	cleaned := make([]string, 0, len(args))
	for _, arg := range args {
		if trimmed := strings.TrimSpace(arg); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return nil, apperrors.New(apperrors.E7001,
			"expression is required (e.g. -vf yadif, -vf yadif,crop=640:480, -c:v libx264)").
			WithDetails(map[string]any{"examples": []string{
				"-vf yadif",
				"-vf yadif,crop=640:480,fps=15:round=down",
				"-c:v libx264 -b:v 512k -f mp4",
			}})
	}
	if len(cleaned) == 1 && strings.ContainsAny(cleaned[0], " \t\r\n") {
		parser := shellwords.NewParser()
		parser.ParseEnv = false
		parser.ParseBacktick = false
		parser.ParseComment = false
		tokens, err := parser.Parse(cleaned[0])
		if err != nil {
			return nil, apperrors.New(apperrors.E7001, "invalid inspect expression syntax").
				WithCause(err.Error()).
				WithDetails(map[string]any{"expression": cleaned[0]})
		}
		if len(tokens) == 0 {
			return nil, apperrors.New(apperrors.E7001, "expression is empty")
		}
		return tokens, nil
	}
	return cleaned, nil
}

func pairInspectTokens(tokens []string) ([]parsedInspectPair, error) {
	if len(tokens) == 0 {
		return nil, apperrors.New(apperrors.E7001, "expression is empty")
	}
	if !strings.HasPrefix(tokens[0], "-") {
		raw := strings.Join(tokens, " ")
		return []parsedInspectPair{{Raw: raw, Value: raw, HasValue: true}}, nil
	}
	pairs := make([]parsedInspectPair, 0, len(tokens))
	for i := 0; i < len(tokens); {
		tok := tokens[i]
		if !strings.HasPrefix(tok, "-") || tok == "-" || tok == "--" {
			return nil, apperrors.New(apperrors.E7001,
				"unexpected standalone token in inspect expression; expected FFmpeg flag starting with '-'").
				WithDetails(map[string]any{"token": tok})
		}
		flagTok, val, hasVal, raw := tok, "", false, tok
		if flagPart, valuePart, ok := strings.Cut(tok, "="); ok && flagPart != "-" && flagPart != "--" {
			flagTok, val, hasVal = flagPart, valuePart, true
			i++
		} else {
			i++
			if !knownNoValueFlags[strings.ToLower(flagTok)] && i < len(tokens) && !isFFmpegFlagToken(tokens[i]) {
				val, hasVal = tokens[i], true
				raw = flagTok + " " + val
				i++
			}
		}
		pairs = append(pairs, parsedInspectPair{Raw: raw, Flag: flagTok, Value: val, HasValue: hasVal})
	}
	return pairs, nil
}

// isFFmpegFlagToken reports whether tok looks like an FFmpeg CLI option rather
// than a negative numeric value such as `-1` or `-99.5`.
func isFFmpegFlagToken(tok string) bool {
	if !strings.HasPrefix(tok, "-") || len(tok) < 2 {
		return false
	}
	_, err := strconv.ParseFloat(tok, 64)
	return err != nil
}

// SplitFiltergraph parses an FFmpeg filtergraph string into chains (`;`),
// filters (`,`), optional `[in]`/`[out]` pad labels, filter name (stripping
// optional `@instance` suffix), and `:`-separated parameters.
func SplitFiltergraph(graph string) ([]parsedFilterNode, error) {
	trimmed := strings.TrimSpace(graph)
	if trimmed == "" {
		return nil, apperrors.New(apperrors.E7001, "filtergraph cannot be empty")
	}
	chains := splitRespectingQuotes(trimmed, ';', false)
	nodes := make([]parsedFilterNode, 0, len(chains)*2)
	for chainIdx, chain := range chains {
		chain = strings.TrimSpace(chain)
		if chain == "" {
			continue
		}
		nodeIdx := 0
		for _, rawNode := range splitRespectingQuotes(chain, ',', true) {
			rawNode = strings.TrimSpace(rawNode)
			if rawNode == "" {
				continue
			}
			node, err := parseSingleFilterNode(chainIdx, nodeIdx, rawNode)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, node)
			nodeIdx++
		}
	}
	if len(nodes) == 0 {
		return nil, apperrors.New(apperrors.E7001, "filtergraph contains no filters").
			WithDetails(map[string]any{"filtergraph": graph})
	}
	return nodes, nil
}

func parseSingleFilterNode(chainIdx, idx int, raw string) (parsedFilterNode, error) {
	rest := strings.TrimSpace(raw)
	var inputs []string
	for strings.HasPrefix(rest, "[") {
		end := strings.IndexByte(rest, ']')
		if end <= 0 {
			break
		}
		if label := strings.TrimSpace(rest[1:end]); label != "" {
			inputs = append(inputs, label)
		}
		rest = strings.TrimSpace(rest[end+1:])
	}

	var outputs []string
	for strings.HasSuffix(rest, "]") {
		start := strings.LastIndexByte(rest, '[')
		if start < 0 || isInsideSingleQuote(rest, start) {
			break
		}
		if label := strings.TrimSpace(rest[start+1 : len(rest)-1]); label != "" {
			outputs = append([]string{label}, outputs...)
		}
		rest = strings.TrimSpace(rest[:start])
	}

	namePart, argsPart := rest, ""
	if eqIdx := indexUnquoted(rest, '='); eqIdx >= 0 {
		namePart = strings.TrimSpace(rest[:eqIdx])
		argsPart = strings.TrimSpace(rest[eqIdx+1:])
	}
	if before, _, ok := strings.Cut(namePart, "@"); ok && before != "" {
		namePart = before
	}
	namePart = strings.TrimSpace(namePart)
	if namePart == "" {
		return parsedFilterNode{}, apperrors.New(apperrors.E7001, "filter node is missing filter name").
			WithDetails(map[string]any{"node": raw})
	}

	var params []parsedFilterParam
	if argsPart != "" {
		pos := 0
		for _, part := range splitRespectingQuotes(argsPart, ':', false) {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if eq := indexUnquoted(part, '='); eq > 0 {
				params = append(params, parsedFilterParam{
					Raw:   part,
					Key:   strings.TrimSpace(unquoteFilterToken(part[:eq])),
					Value: strings.TrimSpace(unquoteFilterToken(part[eq+1:])),
				})
			} else {
				pos++
				params = append(params, parsedFilterParam{
					Raw:      part,
					Value:    strings.TrimSpace(unquoteFilterToken(part)),
					Position: pos,
				})
			}
		}
	}

	return parsedFilterNode{
		ChainIndex: chainIdx,
		Index:      idx,
		Raw:        raw,
		Inputs:     inputs,
		Outputs:    outputs,
		Name:       namePart,
		Params:     params,
	}, nil
}

func splitRespectingQuotes(s string, sep rune, respectBrackets bool) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	escaped, bracketDepth := false, 0

	for _, r := range s {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			cur.WriteRune(r)
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			cur.WriteRune(r)
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			cur.WriteRune(r)
			continue
		}
		if respectBrackets {
			switch r {
			case '[':
				bracketDepth++
			case ']':
				if bracketDepth > 0 {
					bracketDepth--
				}
			}
		}
		if r == sep && bracketDepth == 0 {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	return append(out, cur.String())
}

func indexUnquoted(s string, target byte) int {
	var quote byte
	escaped := false
	for i := range len(s) {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			continue
		}
		if ch == target {
			return i
		}
	}
	return -1
}

func isInsideSingleQuote(s string, idx int) bool {
	inSingle := false
	for i := range min(idx, len(s)) {
		if s[i] == '\'' {
			inSingle = !inSingle
		}
	}
	return inSingle
}

func unquoteFilterToken(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"')) {
		return s[1 : len(s)-1]
	}
	return s
}
