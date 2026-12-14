package capabilities

import (
	"context"
	stderrors "errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/mattn/go-shellwords"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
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

type inspectSession struct {
	collector *Collector
	opts      Options
	helpMemo  map[string]model.CapabilityHelpData
	listMemo  map[string]model.CapabilityListData
	argMemo   map[string]model.CapabilityHelpData
}

func (s *inspectSession) help(ctx context.Context, topic string) (model.CapabilityHelpData, error) {
	key := NormalizeHelpTopic(topic)
	if cached, ok := s.helpMemo[key]; ok {
		cached.CacheHit = true
		return cached, nil
	}
	res, err := s.collector.CollectHelp(ctx, s.opts, key)
	if err != nil {
		return model.CapabilityHelpData{}, err
	}
	s.helpMemo[key] = res
	return res, nil
}

func (s *inspectSession) list(ctx context.Context, kind string) (model.CapabilityListData, error) {
	if cached, ok := s.listMemo[kind]; ok {
		cached.CacheHit = true
		return cached, nil
	}
	res, err := s.collector.CollectList(ctx, s.opts, kind)
	if err != nil {
		return model.CapabilityListData{}, err
	}
	s.listMemo[kind] = res
	return res, nil
}

func (s *inspectSession) commonArg(ctx context.Context, flag string) (model.CapabilityHelpData, error) {
	if cached, ok := s.argMemo[flag]; ok {
		cached.CacheHit = true
		return cached, nil
	}
	res, err := s.collector.CollectCommonArg(ctx, s.opts, flag, "")
	if err != nil {
		return model.CapabilityHelpData{}, err
	}
	s.argMemo[flag] = res
	return res, nil
}

// InspectExpression parses and inspects a compound FFmpeg command fragment
// such as `-vf yadif`, `-vf yadif,crop=640:480,round=down`, or
// `-c:v libx264 -b:v 512k -f mp4`.
func (c *Collector) InspectExpression(ctx context.Context, opts Options, args []string) (model.CapabilityInspectData, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	tokens, err := ParseInspectTokens(args)
	if err != nil {
		return model.CapabilityInspectData{}, err
	}
	pairs, err := pairInspectTokens(tokens)
	if err != nil {
		return model.CapabilityInspectData{}, err
	}
	if err := validateCollectorInstallation(opts.Installation); err != nil {
		return model.CapabilityInspectData{}, err
	}

	expression := strings.Join(tokens, " ")
	session := &inspectSession{
		collector: c,
		opts:      opts,
		helpMemo:  map[string]model.CapabilityHelpData{},
		listMemo:  map[string]model.CapabilityListData{},
		argMemo:   map[string]model.CapabilityHelpData{},
	}

	items := make([]model.InspectItem, 0, len(pairs))
	warnings := []model.Warning{}
	if opts.Installation.FFplay == "" {
		warnings = append(warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
	}

	allFound, allCacheHit, primaryDocs := len(pairs) > 0, true, ""
	for _, pair := range pairs {
		item, itemCacheHit, err := session.inspectPair(ctx, pair)
		if err != nil {
			return model.CapabilityInspectData{}, err
		}
		allFound = allFound && item.Found
		allCacheHit = allCacheHit && itemCacheHit
		if primaryDocs == "" && item.DocsURL != "" {
			primaryDocs = item.DocsURL
		}
		warnings = mergeWarnings(warnings, item.Warnings)
		items = append(items, item)
	}
	if primaryDocs == "" {
		primaryDocs = "https://ffmpeg.org/ffmpeg-all.html#Options"
	}

	return model.CapabilityInspectData{
		Schema:         model.CapabilityInspectSchema,
		InstallationID: opts.Installation.ID,
		Fingerprint:    c.capabilityFingerprint(opts.Installation, "inspect-v1:"+expression, nil, opts.CommandTimeout),
		Expression:     expression,
		Found:          allFound,
		DocsURL:        primaryDocs,
		Items:          items,
		CacheHit:       allCacheHit && len(items) > 0,
		Warnings:       warnings,
	}.Normalize(), nil
}

func validateCollectorInstallation(installation model.Installation) error {
	if installation.FFmpeg == "" {
		return apperrors.New(apperrors.E1002, "ffmpeg executable is required")
	}
	info, err := os.Stat(installation.FFmpeg)
	if err != nil || info.IsDir() {
		return apperrors.New(apperrors.E1002, "ffmpeg executable not found")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return apperrors.New(apperrors.E1005, "ffmpeg is not executable")
	}
	return nil
}

func (s *inspectSession) inspectPair(ctx context.Context, pair parsedInspectPair) (model.InspectItem, bool, error) {
	if pair.Flag == "" {
		return s.inspectFiltergraphItem(ctx, pair, nil, true)
	}

	parsedArg, argErr := ParseCommonArgQuery(pair.Flag)
	item := model.InspectItem{Kind: "flag", Raw: pair.Raw, Flag: pair.Flag, Value: pair.Value}
	if argErr == nil {
		item.BaseFlag = parsedArg.BaseFlag
		item.StreamSpecifier = parsedArg.StreamSpecifier
		item.StreamTarget = parsedArg.StreamTarget
	}

	var flagHelp *model.CapabilityHelpData
	cacheHit := true
	if argErr == nil {
		fh, err := s.commonArg(ctx, pair.Flag)
		if err != nil {
			return model.InspectItem{}, false, err
		}
		cacheHit = fh.CacheHit
		flagHelp = new(fh)
		item.FlagHelp = flagHelp
		item.DocsURL = fh.DocsURL
		item.Warnings = mergeWarnings(item.Warnings, fh.Warnings)
	}

	if !pair.HasValue {
		if flagHelp != nil {
			item.Found = flagHelp.Found
			item.Summary = flagHelp.Summary
		}
		if isFiltergraphFlag(item.BaseFlag) || isComponentFlag(item.BaseFlag) || isListLookupFlag(item.BaseFlag) {
			suffix := "value omitted (pass a value to inspect target component/filtergraph)"
			if item.Summary != "" {
				item.Summary += "; " + suffix
			} else {
				item.Summary = suffix
			}
		}
		return item, cacheHit, nil
	}

	switch {
	case isFiltergraphFlag(item.BaseFlag):
		return s.inspectFiltergraphItem(ctx, pair, flagHelp, cacheHit)
	case isCodecFlag(item.BaseFlag):
		return s.inspectCodecItem(ctx, item, cacheHit)
	case item.BaseFlag == "-f":
		return s.inspectFormatItem(ctx, item, cacheHit)
	case isBSFFlag(item.BaseFlag):
		return s.inspectBSFItem(ctx, item, cacheHit)
	case isListLookupFlag(item.BaseFlag):
		return s.inspectListValueItem(ctx, item, cacheHit)
	default:
		return s.inspectGenericFlagItem(item), cacheHit, nil
	}
}

func isFiltergraphFlag(base string) bool {
	return slices.Contains([]string{"-vf", "-af", "-filter", "-filter_complex", "-lavfi"}, base)
}

func isCodecFlag(base string) bool {
	return slices.Contains([]string{"-c", "-codec", "-vcodec", "-acodec", "-scodec", "-dcodec"}, base)
}

func isBSFFlag(base string) bool {
	return slices.Contains([]string{"-bsf", "-vbsf", "-absf"}, base)
}

func isListLookupFlag(base string) bool {
	return slices.Contains([]string{"-pix_fmt", "-hwaccel", "-sample_fmt", "-ch_layout", "-channel_layout"}, base)
}

func isComponentFlag(base string) bool {
	return isCodecFlag(base) || base == "-f" || isBSFFlag(base)
}

func (s *inspectSession) inspectFiltergraphItem(ctx context.Context, pair parsedInspectPair, flagHelp *model.CapabilityHelpData, cacheHit bool) (model.InspectItem, bool, error) {
	item := model.InspectItem{
		Kind:     "filtergraph",
		Raw:      pair.Raw,
		Flag:     pair.Flag,
		Value:    pair.Value,
		FlagHelp: flagHelp,
		DocsURL:  "https://ffmpeg.org/ffmpeg-filters.html",
	}
	if pair.Flag != "" {
		if q, err := ParseCommonArgQuery(pair.Flag); err == nil {
			item.BaseFlag = q.BaseFlag
			item.StreamSpecifier = q.StreamSpecifier
			item.StreamTarget = q.StreamTarget
		}
	}
	if flagHelp != nil {
		item.Warnings = mergeWarnings(item.Warnings, flagHelp.Warnings)
	}

	parsedNodes, err := SplitFiltergraph(pair.Value)
	if err != nil {
		return model.InspectItem{}, false, err
	}

	nodes := make([]model.InspectFilterNode, 0, len(parsedNodes))
	foundCount := 0
	invalidParamCount := 0
	var resolvedHistory []model.InspectFilterNode

	for _, pn := range parsedNodes {
		node := model.InspectFilterNode{
			ChainIndex: pn.ChainIndex,
			Index:      pn.Index,
			Raw:        pn.Raw,
			Inputs:     pn.Inputs,
			Outputs:    pn.Outputs,
			Name:       pn.Name,
			DocsURL:    DocsURLForTopic("filter=" + pn.Name),
		}
		if err := ValidateHelpTopic("filter=" + pn.Name); err != nil {
			node.Summary = fmt.Sprintf("invalid filter name %q", pn.Name)
			node.Hint = s.findMisplacedFilterOptionHint(ctx, pn.Name, pn.Params, resolvedHistory)
			nodes = append(nodes, node)
			continue
		}
		helpData, err := s.help(ctx, "filter="+pn.Name)
		if err != nil {
			return model.InspectItem{}, false, err
		}
		cacheHit = cacheHit && helpData.CacheHit
		item.Warnings = mergeWarnings(item.Warnings, helpData.Warnings)
		node.Found = helpData.Found
		node.Summary = helpData.Summary
		if helpData.DocsURL != "" {
			node.DocsURL = helpData.DocsURL
		}
		node.OptionsCount = len(helpData.Options)
		node.Help = new(helpData)

		if helpData.Found {
			foundCount++
			node.Params = matchFilterParams(pn.Params, helpData.Options)
			var nodeHints []string
			for i := range node.Params {
				p := &node.Params[i]
				if p.Matched {
					continue
				}
				invalidParamCount++
				warnDetails := map[string]any{"filter": pn.Name, "param": p.Raw}
				if p.Key != "" {
					warnDetails["option"] = p.Key
					if suggestion, ownerFilter, example := s.resolveCrossFilterOptionSuggestion(ctx, p.Key, p.Value, pn.Name); suggestion != "" {
						p.Note = fmt.Sprintf("option %q not found on filter %q; %s", p.Key, pn.Name, suggestion)
						if ownerFilter != "" {
							warnDetails["suggested_filter"] = ownerFilter
						}
						if example != "" {
							nodeHints = append(nodeHints, fmt.Sprintf("option %q does not belong to filter %q; use %s (e.g. %s,%s)",
								p.Raw, pn.Name, ownerFilter, stripInvalidParamFromRaw(pn.Raw, p.Raw), example))
						}
					}
				}
				item.Warnings = ensureWarning(item.Warnings, newWarning(
					apperrors.W1002,
					fmt.Sprintf("filter %q does not accept parameter %q", pn.Name, p.Raw),
					warnDetails,
				))
			}
			if len(nodeHints) > 0 {
				node.Hint = strings.Join(nodeHints, "; ")
			}
			resolvedHistory = append(resolvedHistory, node)
		} else {
			node.Params = makeUnmatchedParams(pn.Params)
			node.Hint = s.findMisplacedFilterOptionHint(ctx, pn.Name, pn.Params, resolvedHistory)
		}
		nodes = append(nodes, node)
	}

	item.Filters = nodes
	item.Found = len(nodes) > 0 && foundCount == len(nodes) && invalidParamCount == 0
	if len(nodes) == 1 && nodes[0].DocsURL != "" {
		item.DocsURL = nodes[0].DocsURL
	}
	kindLabel := "filtergraph"
	switch item.BaseFlag {
	case "-vf":
		kindLabel = "video filtergraph"
	case "-af":
		kindLabel = "audio filtergraph"
	case "-filter_complex", "-lavfi":
		kindLabel = "complex filtergraph"
	}
	if invalidParamCount > 0 {
		item.Summary = fmt.Sprintf("%s with %d filter(s) (%d found, %d invalid parameter(s))", kindLabel, len(nodes), foundCount, invalidParamCount)
	} else {
		item.Summary = fmt.Sprintf("%s with %d filter(s) (%d found)", kindLabel, len(nodes), foundCount)
	}
	return item, cacheHit, nil
}

type positionalOptionSlot struct {
	primary model.HelpOption
	aliases []string
}

func buildPositionalSlots(options []model.HelpOption) []positionalOptionSlot {
	slots := make([]positionalOptionSlot, 0, len(options))
	for _, opt := range options {
		name := strings.TrimPrefix(strings.TrimSpace(opt.Name), "-")
		if len(slots) > 0 {
			last := &slots[len(slots)-1]
			if last.primary.Section == opt.Section &&
				last.primary.Type == opt.Type &&
				last.primary.Flags == opt.Flags &&
				last.primary.Description != "" &&
				last.primary.Description == opt.Description {
				last.aliases = append(last.aliases, name)
				continue
			}
		}
		slots = append(slots, positionalOptionSlot{primary: opt})
	}
	return slots
}

func matchFilterParams(params []parsedFilterParam, options []model.HelpOption) []model.InspectFilterParam {
	if len(params) == 0 {
		return nil
	}
	byName := make(map[string]model.HelpOption, len(options))
	byLower := make(map[string]model.HelpOption, len(options))
	for _, opt := range options {
		norm := strings.TrimPrefix(strings.TrimSpace(opt.Name), "-")
		byName[norm] = opt
		byLower[strings.ToLower(norm)] = opt
	}
	slots := buildPositionalSlots(options)

	out := make([]model.InspectFilterParam, 0, len(params))
	for _, p := range params {
		entry := model.InspectFilterParam{Raw: p.Raw, Key: p.Key, Value: p.Value, Position: p.Position}
		switch {
		case p.Key != "":
			if opt, ok := byName[p.Key]; ok {
				entry.Matched, entry.Option, entry.Note = true, new(opt), describeMatchedEnumValue(opt, p.Value)
			} else if opt, ok := byLower[strings.ToLower(p.Key)]; ok {
				entry.Matched, entry.Option, entry.Note = true, new(opt), describeMatchedEnumValue(opt, p.Value)
			} else {
				entry.Note = fmt.Sprintf("option %q not found on this filter", p.Key)
			}
		case p.Position > 0 && p.Position <= len(slots):
			slot := slots[p.Position-1]
			entry.Matched, entry.Option = true, new(slot.primary)
			note := describeMatchedEnumValue(slot.primary, p.Value)
			if len(slot.aliases) > 0 {
				aliasNote := fmt.Sprintf("positional #%d (%s / %s)", p.Position,
					strings.TrimPrefix(slot.primary.Name, "-"), strings.Join(slot.aliases, ", "))
				if note != "" {
					note = aliasNote + "; " + note
				} else {
					note = aliasNote
				}
			}
			entry.Note = note
		default:
			entry.Note = fmt.Sprintf("positional parameter #%d exceeds %d parsed filter option slot(s)", p.Position, len(slots))
		}
		out = append(out, entry)
	}
	return out
}

func makeUnmatchedParams(params []parsedFilterParam) []model.InspectFilterParam {
	if len(params) == 0 {
		return nil
	}
	out := make([]model.InspectFilterParam, 0, len(params))
	for _, p := range params {
		out = append(out, model.InspectFilterParam{Raw: p.Raw, Key: p.Key, Value: p.Value, Position: p.Position})
	}
	return out
}

func describeMatchedEnumValue(opt model.HelpOption, value string) string {
	val := strings.TrimSpace(value)
	if val == "" || len(opt.Values) == 0 {
		return ""
	}
	for _, ev := range opt.Values {
		if strings.EqualFold(ev.Name, val) || (ev.Value != "" && ev.Value == val) {
			head := "enum: " + ev.Name
			if ev.Value != "" {
				head += " = " + ev.Value
			}
			if ev.Description != "" {
				return head + " — " + ev.Description
			}
			return head
		}
	}
	names := make([]string, 0, min(len(opt.Values), 6)+1)
	for i, ev := range opt.Values {
		if i >= 6 {
			names = append(names, "...")
			break
		}
		names = append(names, ev.Name)
	}
	return fmt.Sprintf("value %q is not in parsed enum values (%s)", val, strings.Join(names, ", "))
}

func stripInvalidParamFromRaw(raw, badParam string) string {
	trimmed := strings.TrimSpace(raw)
	if badParam == "" {
		return trimmed
	}
	trimmed = strings.Replace(trimmed, ":"+badParam, "", 1)
	trimmed = strings.Replace(trimmed, "="+badParam, "", 1)
	return trimmed
}

func findOptionInHelp(options []model.HelpOption, key string) (model.HelpOption, bool) {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "" {
		return model.HelpOption{}, false
	}
	for _, opt := range options {
		if strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(opt.Name), "-"), lower) {
			return opt, true
		}
	}
	return model.HelpOption{}, false
}

func formatCrossFilterOptionDetail(filterName string, opt model.HelpOption, val string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "belongs to filter %q -> %s", filterName, strings.TrimPrefix(strings.TrimSpace(opt.Name), "-"))
	if opt.Type != "" {
		b.WriteString(" " + opt.Type)
	}
	if opt.Description != "" {
		b.WriteString(": " + opt.Description)
	}
	if enumNote := describeMatchedEnumValue(opt, val); enumNote != "" {
		b.WriteString(" [" + enumNote + "]")
	}
	return b.String()
}

func (s *inspectSession) resolveCrossFilterOptionSuggestion(ctx context.Context, optKey, optVal, excludeFilter string) (detail, ownerFilter, example string) {
	ref, ok := knownFilterOptionRefs[strings.ToLower(strings.TrimSpace(optKey))]
	if !ok {
		return "", "", ""
	}
	var bestFilter string
	var bestOpt model.HelpOption
	bestScore := 0

	for _, cand := range ref.filters {
		if strings.EqualFold(cand, excludeFilter) {
			continue
		}
		helpData, err := s.help(ctx, "filter="+cand)
		if err != nil || !helpData.Found {
			continue
		}
		opt, found := findOptionInHelp(helpData.Options, optKey)
		if !found {
			continue
		}
		score := 1
		if optVal != "" && len(opt.Values) > 0 {
			for _, ev := range opt.Values {
				if strings.EqualFold(ev.Name, optVal) || (ev.Value != "" && ev.Value == optVal) {
					score = 3
					break
				}
			}
		} else if optVal != "" && len(opt.Values) == 0 {
			score = 2
		}
		if score > bestScore {
			bestScore = score
			bestFilter = cand
			bestOpt = opt
		}
	}
	if bestScore > 0 {
		detail = formatCrossFilterOptionDetail(bestFilter, bestOpt, optVal)
		if ref.example != "" {
			detail += fmt.Sprintf(" (e.g. %s)", ref.example)
		}
		return detail, bestFilter, ref.example
	}
	if len(ref.filters) > 0 {
		owner := ref.filters[0]
		detail = fmt.Sprintf("belongs to filter %q", owner)
		if ref.example != "" {
			detail += fmt.Sprintf(" (e.g. %s)", ref.example)
		}
		return detail, owner, ref.example
	}
	return "", "", ""
}

func (s *inspectSession) findMisplacedFilterOptionHint(ctx context.Context, name string, params []parsedFilterParam, history []model.InspectFilterNode) string {
	lowerName := strings.ToLower(strings.TrimSpace(name))
	if lowerName == "" {
		return ""
	}
	optVal := ""
	if len(params) > 0 {
		optVal = strings.TrimSpace(params[0].Value)
	}
	for i := len(history) - 1; i >= 0; i-- {
		prev := history[i]
		if prev.Help == nil {
			continue
		}
		if opt, ok := findOptionInHelp(prev.Help.Options, lowerName); ok {
			exampleVal := "<value>"
			if optVal != "" {
				exampleVal = optVal
			}
			extra := ""
			if enumNote := describeMatchedEnumValue(opt, optVal); enumNote != "" {
				extra = " [" + enumNote + "]"
			}
			return fmt.Sprintf("%q is an option of filter %q%s; separate filter options with ':' instead of ',' (e.g. %s=...:%s=%s)",
				name, prev.Name, extra, prev.Name, name, exampleVal)
		}
	}
	if detail, _, _ := s.resolveCrossFilterOptionSuggestion(ctx, lowerName, optVal, ""); detail != "" {
		return fmt.Sprintf("%q is not a standalone FFmpeg filter; it %s; separate filter options with ':' instead of ','",
			name, detail)
	}
	if len(params) > 0 && params[0].Position == 1 && params[0].Key == "" {
		return fmt.Sprintf("%q is not a standalone FFmpeg filter; if this is a key=value option for a preceding filter, separate options with ':' instead of ','", name)
	}
	return ""
}

func (s *inspectSession) inspectCodecItem(ctx context.Context, item model.InspectItem, cacheHit bool) (model.InspectItem, bool, error) {
	item.Kind = "component"
	val := strings.TrimSpace(item.Value)
	if strings.EqualFold(val, "copy") {
		item.Found = true
		item.Summary = "stream copy (copies packets without re-encoding)"
		item.DocsURL = "https://ffmpeg.org/ffmpeg-all.html#Stream-copy"
		return item, cacheHit, nil
	}
	if err := ValidateHelpTopic("encoder=" + val); err != nil {
		item.Summary = fmt.Sprintf("invalid codec name %q", val)
		return item, cacheHit, nil
	}
	encHelp, err := s.help(ctx, "encoder="+val)
	if err != nil {
		return model.InspectItem{}, false, err
	}
	cacheHit = cacheHit && encHelp.CacheHit
	if encHelp.Found {
		item.Found, item.ComponentTopic, item.ComponentHelp = true, "encoder="+val, new(encHelp)
		item.Summary, item.DocsURL = encHelp.Summary, encHelp.DocsURL
		item.Warnings = mergeWarnings(item.Warnings, encHelp.Warnings)
		return item, cacheHit, nil
	}
	decHelp, err := s.help(ctx, "decoder="+val)
	if err != nil {
		return model.InspectItem{}, false, err
	}
	cacheHit = cacheHit && decHelp.CacheHit
	if decHelp.Found {
		item.Found, item.ComponentTopic, item.ComponentHelp = true, "decoder="+val, new(decHelp)
		item.Summary, item.DocsURL = decHelp.Summary, decHelp.DocsURL
		item.Warnings = mergeWarnings(item.Warnings, decHelp.Warnings)
		return item, cacheHit, nil
	}
	item.ComponentTopic, item.ComponentHelp = "encoder="+val, new(encHelp)
	item.Summary = fmt.Sprintf("codec %q not found as encoder or decoder", val)
	item.DocsURL = DocsURLForTopic("encoder=" + val)
	return item, cacheHit, nil
}

func (s *inspectSession) inspectFormatItem(ctx context.Context, item model.InspectItem, cacheHit bool) (model.InspectItem, bool, error) {
	item.Kind = "component"
	val := strings.TrimSpace(item.Value)
	topic := "format=" + val
	if err := ValidateHelpTopic(topic); err != nil {
		item.Summary = fmt.Sprintf("invalid format name %q", val)
		return item, cacheHit, nil
	}
	helpData, err := s.help(ctx, topic)
	if err != nil {
		return model.InspectItem{}, false, err
	}
	cacheHit = cacheHit && helpData.CacheHit
	item.Found, item.ComponentTopic, item.ComponentHelp = helpData.Found, topic, new(helpData)
	item.Summary = helpData.Summary
	if item.Summary == "" && !helpData.Found {
		item.Summary = fmt.Sprintf("format %q not found as muxer or demuxer", val)
	}
	item.DocsURL = helpData.DocsURL
	item.Warnings = mergeWarnings(item.Warnings, helpData.Warnings)
	return item, cacheHit, nil
}

func (s *inspectSession) inspectBSFItem(ctx context.Context, item model.InspectItem, cacheHit bool) (model.InspectItem, bool, error) {
	item.Kind = "component"
	firstName := ""
	for _, part := range splitRespectingQuotes(item.Value, ',', false) {
		name, _, _ := strings.Cut(strings.TrimSpace(part), "=")
		if name = strings.TrimSpace(name); name != "" {
			firstName = name
			break
		}
	}
	if firstName == "" {
		item.Summary = "bitstream filter name is empty"
		return item, cacheHit, nil
	}
	topic := "bsf=" + firstName
	if err := ValidateHelpTopic(topic); err != nil {
		item.Summary = fmt.Sprintf("invalid bitstream filter name %q", firstName)
		return item, cacheHit, nil
	}
	helpData, err := s.help(ctx, topic)
	if err != nil {
		return model.InspectItem{}, false, err
	}
	cacheHit = cacheHit && helpData.CacheHit
	item.Found, item.ComponentTopic, item.ComponentHelp = helpData.Found, topic, new(helpData)
	item.Summary = helpData.Summary
	if item.Summary == "" && !helpData.Found {
		item.Summary = fmt.Sprintf("bitstream filter %q not found", firstName)
	}
	item.DocsURL = helpData.DocsURL
	item.Warnings = mergeWarnings(item.Warnings, helpData.Warnings)
	return item, cacheHit, nil
}

func (s *inspectSession) inspectListValueItem(ctx context.Context, item model.InspectItem, cacheHit bool) (model.InspectItem, bool, error) {
	item.Kind = "component"
	val := strings.TrimSpace(item.Value)
	var listKind string
	switch item.BaseFlag {
	case "-pix_fmt":
		listKind = "pixel_formats"
	case "-hwaccel":
		listKind = "hwaccels"
		if strings.EqualFold(val, "none") || strings.EqualFold(val, "auto") {
			item.Found, item.ListKind = true, listKind
			item.Summary = fmt.Sprintf("built-in hwaccel mode %q", strings.ToLower(val))
			item.DocsURL = DocsURLForKind(listKind)
			return item, cacheHit, nil
		}
	case "-sample_fmt":
		listKind = "sample_formats"
	case "-ch_layout", "-channel_layout":
		listKind = "channel_layouts"
	}
	listData, err := s.list(ctx, listKind)
	if err != nil {
		return model.InspectItem{}, false, err
	}
	cacheHit = cacheHit && listData.CacheHit
	item.ListKind, item.DocsURL = listKind, listData.DocsURL
	item.Warnings = mergeWarnings(item.Warnings, listData.Warnings)

	if idx := slices.IndexFunc(listData.Entries, func(e model.CapabilityEntry) bool {
		return strings.EqualFold(e.Name, val)
	}); idx >= 0 {
		entry := listData.Entries[idx]
		item.Found, item.ListEntry = true, new(entry)
		switch {
		case entry.Flags != "" && entry.Description != "":
			item.Summary = fmt.Sprintf("%s [%s] %s", entry.Name, entry.Flags, entry.Description)
		case entry.Description != "":
			item.Summary = fmt.Sprintf("%s: %s", entry.Name, entry.Description)
		case entry.Flags != "":
			item.Summary = fmt.Sprintf("%s [%s]", entry.Name, entry.Flags)
		default:
			item.Summary = fmt.Sprintf("%s supported (%s)", entry.Name, listKind)
		}
	} else {
		item.Summary = fmt.Sprintf("%q not found in %s", val, listKind)
	}
	return item, cacheHit, nil
}

func (s *inspectSession) inspectGenericFlagItem(item model.InspectItem) model.InspectItem {
	item.Kind = "flag"
	if item.FlagHelp == nil {
		item.Summary = fmt.Sprintf("flag %q could not be parsed", item.Flag)
		return item
	}
	item.Found = item.FlagHelp.Found
	item.Summary = item.FlagHelp.Summary
	if item.Value != "" {
		for _, opt := range item.FlagHelp.Options {
			if note := describeMatchedEnumValue(opt, item.Value); note != "" {
				if item.Summary != "" {
					item.Summary += " | value " + item.Value + " (" + note + ")"
				} else {
					item.Summary = "value " + item.Value + " (" + note + ")"
				}
				break
			}
		}
	}
	return item
}

// ============================================================================
// Multi-capability batch query engine (`capabilities batch`)
// ============================================================================

// BatchSpec describes one normalized query unit inside `capabilities batch`.
type BatchSpec struct {
	Query  string
	Kind   string // "all" | "list" | "topic" | "options" | "common-args" | "inspect"
	Target string
}

// BatchOptions controls filtering and failure behavior for `capabilities batch`.
type BatchOptions struct {
	Match    string
	Flags    string
	FailFast bool
}

// ParseBatchSpecs parses positional or prefixed batch query expressions into
// expanded BatchSpecs.
func ParseBatchSpecs(rawSpecs []string) ([]BatchSpec, error) {
	var out []BatchSpec
	for _, raw := range rawSpecs {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			expanded, err := parseOneBatchSpec(trimmed)
			if err != nil {
				return nil, err
			}
			out = append(out, expanded...)
		}
	}
	if len(out) == 0 {
		return nil, apperrors.New(apperrors.E7001,
			"at least one batch query is required (e.g. encoders,decoders, encoder=libx264,decoder=wmv3, or --inspect \"-vf yadif\")").
			WithDetails(map[string]any{"examples": []string{
				"encoders,decoders",
				"encoder=libx264,decoder=wmv3",
				"list:encoders,formats topic:format=mp4 common-args:-crf",
				"inspect:-vf yadif,crop=640:480",
			}})
	}
	return out, nil
}

// ParseBatchListSpecs expands comma-separated list kinds into BatchSpecs.
func ParseBatchListSpecs(raw string) ([]BatchSpec, error) {
	parts := splitCommaNonEmpty(raw)
	if len(parts) == 0 {
		return nil, apperrors.New(apperrors.E7001, "list batch query requires at least one capability kind").
			WithDetails(map[string]any{"allowed": CapabilityKinds()})
	}
	out := make([]BatchSpec, 0, len(parts))
	for _, part := range parts {
		canonical, ok := ResolveCapabilityKind(part)
		if !ok {
			return nil, apperrors.New(apperrors.E7005, "unsupported capability kind in batch").
				WithDetails(map[string]any{"kind": part, "allowed": CapabilityKinds()})
		}
		out = append(out, BatchSpec{Query: "list:" + canonical, Kind: "list", Target: canonical})
	}
	return out, nil
}

// ParseBatchTopicSpecs expands comma-separated help topics while preserving
// commas inside FFmpeg demuxer names such as `demuxer=mov,mp4`.
func ParseBatchTopicSpecs(raw string) ([]BatchSpec, error) {
	parts := splitBatchTopics(raw)
	if len(parts) == 0 {
		return nil, apperrors.New(apperrors.E7001, "topic batch query requires at least one help topic")
	}
	out := make([]BatchSpec, 0, len(parts))
	for _, part := range parts {
		norm := NormalizeHelpTopic(part)
		if err := ValidateHelpTopic(norm); err != nil {
			return nil, err
		}
		out = append(out, BatchSpec{Query: "topic:" + norm, Kind: "topic", Target: norm})
	}
	return out, nil
}

// ParseBatchOptionsSpecs expands comma-separated option scopes (basic|long|full).
func ParseBatchOptionsSpecs(raw string) ([]BatchSpec, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []BatchSpec{{Query: "options:long", Kind: "options", Target: "long"}}, nil
	}
	parts := splitCommaNonEmpty(trimmed)
	if len(parts) == 0 {
		return nil, apperrors.New(apperrors.E7001, "options batch query requires basic, long, or full")
	}
	out := make([]BatchSpec, 0, len(parts))
	for _, part := range parts {
		norm := NormalizeHelpTopic(part)
		if !slices.Contains([]string{"basic", "long", "full"}, norm) {
			return nil, apperrors.New(apperrors.E2005, "invalid options scope in batch (expected basic, long, or full)").
				WithDetails(map[string]any{"scope": part, "allowed": []string{"basic", "long", "full"}})
		}
		out = append(out, BatchSpec{Query: "options:" + norm, Kind: "options", Target: norm})
	}
	return out, nil
}

// ParseBatchCommonArgsSpec validates a common-args batch query (`-crf` or `[-bufsize|-crf]`).
func ParseBatchCommonArgsSpec(raw string) ([]BatchSpec, error) {
	trimmed := strings.TrimSpace(raw)
	if _, err := ParseCommonArgQueries(trimmed); err != nil {
		return nil, err
	}
	return []BatchSpec{{Query: "common-args:" + trimmed, Kind: "common-args", Target: trimmed}}, nil
}

// ParseBatchInspectSpec validates an inspect batch query (`-vf yadif,crop=640:480`).
func ParseBatchInspectSpec(raw string) ([]BatchSpec, error) {
	tokens, err := ParseInspectTokens([]string{strings.TrimSpace(raw)})
	if err != nil {
		return nil, err
	}
	expr := strings.Join(tokens, " ")
	return []BatchSpec{{Query: "inspect:" + expr, Kind: "inspect", Target: expr}}, nil
}

func parseOneBatchSpec(raw string) ([]BatchSpec, error) {
	if strings.EqualFold(raw, "all") {
		return []BatchSpec{{Query: "all", Kind: "all", Target: "all"}}, nil
	}
	if prefix, payload, ok := strings.Cut(raw, ":"); ok {
		switch strings.ToLower(strings.TrimSpace(prefix)) {
		case "list":
			return ParseBatchListSpecs(payload)
		case "topic", "help-topic":
			return ParseBatchTopicSpecs(payload)
		case "options", "common":
			return ParseBatchOptionsSpecs(payload)
		case "common-args":
			return ParseBatchCommonArgsSpec(payload)
		case "inspect", "expr":
			return ParseBatchInspectSpec(payload)
		}
	}
	if strings.HasPrefix(raw, "-") && strings.ContainsAny(raw, " \t\r\n") {
		return ParseBatchInspectSpec(raw)
	}
	if strings.HasPrefix(raw, "-") || (strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]")) {
		return ParseBatchCommonArgsSpec(raw)
	}
	if strings.Contains(raw, "=") {
		return ParseBatchTopicSpecs(raw)
	}
	if parts := splitCommaNonEmpty(raw); len(parts) > 0 {
		if !slices.ContainsFunc(parts, func(p string) bool { _, ok := ResolveCapabilityKind(p); return !ok }) {
			return ParseBatchListSpecs(raw)
		}
		if !slices.ContainsFunc(parts, func(p string) bool { return !slices.Contains([]string{"basic", "long", "full"}, NormalizeHelpTopic(p)) }) {
			return ParseBatchOptionsSpecs(raw)
		}
	}
	return nil, apperrors.New(apperrors.E7001, "unrecognized batch query expression").
		WithDetails(map[string]any{
			"query": raw,
			"examples": []string{
				"encoders,decoders",
				"encoder=libx264,decoder=wmv3",
				"list:encoders,formats",
				"topic:formats,format=mp4",
				"options:basic,long",
				"common-args:[-bufsize|-crf]",
				"inspect:-vf yadif,crop=640:480",
			},
		})
}

func splitCommaNonEmpty(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func splitBatchTopics(raw string) []string {
	var out []string
	for seg := range strings.SplitSeq(raw, ",") {
		trimmed := strings.TrimSpace(seg)
		if trimmed == "" {
			continue
		}
		if len(out) == 0 || startsNewBatchTopic(trimmed) {
			out = append(out, trimmed)
		} else {
			out[len(out)-1] += "," + trimmed
		}
	}
	return out
}

func startsNewBatchTopic(seg string) bool {
	if strings.Contains(seg, "=") {
		return true
	}
	return slices.Contains([]string{"basic", "common", "long", "full", "formats", "format"}, strings.ToLower(seg))
}

// CollectBatch executes multiple capability queries concurrently (bounded by
// Collector.MaxParallel), coalescing duplicate in-flight queries via
// golang.org/x/sync/singleflight while preserving input order.
func (c *Collector) CollectBatch(ctx context.Context, opts Options, specs []BatchSpec, batchOpts BatchOptions) (model.CapabilityBatchData, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(specs) == 0 {
		return model.CapabilityBatchData{}, apperrors.New(apperrors.E7001, "at least one batch query is required")
	}
	if err := validateCollectorInstallation(opts.Installation); err != nil {
		return model.CapabilityBatchData{}, err
	}

	type execResult struct {
		item     model.BatchItem
		warnings []model.Warning
		err      error
	}

	results := make([]execResult, len(specs))
	var sf singleflight.Group
	var mu sync.Mutex
	var firstFailErr, panicErr error

	runCtx := ctx
	var cancel context.CancelFunc
	if batchOpts.FailFast {
		runCtx, cancel = context.WithCancel(ctx)
		defer cancel()
	}

	var group errgroup.Group
	limit := c.MaxParallel
	if limit <= 0 {
		limit = defaultParallel
	}
	group.SetLimit(limit)

	for i, spec := range specs {
		group.Go(func() error {
			defer func() {
				if recovered := recover(); recovered != nil {
					mu.Lock()
					if panicErr == nil {
						panicErr = apperrors.New(apperrors.E9002, "panic recovered during batch capability collection").
							WithCause(fmt.Sprintf("panic of type %T", recovered)).
							WithDetails(map[string]any{"query": spec.Query})
					}
					mu.Unlock()
				}
			}()
			key := spec.Kind + "\x00" + spec.Target
			v, _, _ := sf.Do(key, func() (any, error) {
				item, warns, err := c.executeBatchSpec(runCtx, opts, spec, batchOpts)
				return execResult{item: item, warnings: warns, err: err}, nil
			})
			res := v.(execResult)
			results[i] = res
			if res.err != nil && batchOpts.FailFast {
				mu.Lock()
				if firstFailErr == nil {
					firstFailErr = res.err
					if cancel != nil {
						cancel()
					}
				}
				mu.Unlock()
			}
			return nil
		})
	}
	_ = group.Wait()

	if panicErr != nil {
		return model.CapabilityBatchData{}, panicErr
	}
	if batchOpts.FailFast && firstFailErr != nil {
		return model.CapabilityBatchData{}, firstFailErr
	}
	if err := ctx.Err(); err != nil {
		if stderrors.Is(err, context.DeadlineExceeded) {
			return model.CapabilityBatchData{}, apperrors.New(apperrors.E1006, "batch capability collection timed out").WithCause(err.Error())
		}
		return model.CapabilityBatchData{}, apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
	}

	items := make([]model.BatchItem, 0, len(specs))
	warnings := []model.Warning{}
	if opts.Installation.FFplay == "" {
		warnings = append(warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
	}
	succeeded, failed := 0, 0
	fingerprintParts := make([]string, 0, len(specs))

	for i, spec := range specs {
		res := results[i]
		item := res.item
		item.Index, item.Query, item.Kind, item.Target = i, spec.Query, spec.Kind, spec.Target
		if res.err != nil {
			item.OK = false
			item.Error = toBatchItemError(res.err)
			failed++
		} else {
			item.OK = true
			succeeded++
		}
		warnings = mergeWarnings(warnings, res.warnings)
		items = append(items, item)
		fingerprintParts = append(fingerprintParts, spec.Kind+":"+spec.Target)
	}

	return model.CapabilityBatchData{
		Schema:         model.CapabilityBatchSchema,
		InstallationID: opts.Installation.ID,
		Fingerprint: c.capabilityFingerprint(opts.Installation,
			"batch-v1:"+strings.Join(fingerprintParts, "|")+":"+batchOpts.Match+":"+batchOpts.Flags,
			nil, opts.CommandTimeout),
		Total:     len(items),
		Succeeded: succeeded,
		Failed:    failed,
		Items:     items,
		Warnings:  warnings,
	}.Normalize(), nil
}

func (c *Collector) executeBatchSpec(ctx context.Context, opts Options, spec BatchSpec, batchOpts BatchOptions) (model.BatchItem, []model.Warning, error) {
	switch spec.Kind {
	case "all":
		allOpts := opts
		allOpts.HelpTopic = "full"
		set, err := c.Collect(ctx, allOpts)
		if err != nil {
			return model.BatchItem{}, nil, err
		}
		return model.BatchItem{CacheHit: set.CacheHit, All: new(set)}, set.Warnings, nil
	case "list":
		list, err := c.CollectList(ctx, opts, spec.Target)
		if err != nil {
			return model.BatchItem{}, nil, err
		}
		list = FilterList(list, batchOpts.Match, batchOpts.Flags)
		return model.BatchItem{CacheHit: list.CacheHit, List: new(list)}, list.Warnings, nil
	case "topic", "options":
		helpData, err := c.CollectHelp(ctx, opts, spec.Target)
		if err != nil {
			return model.BatchItem{}, nil, err
		}
		helpData = FilterHelpOptions(helpData, batchOpts.Match)
		return model.BatchItem{CacheHit: helpData.CacheHit, Help: new(helpData)}, helpData.Warnings, nil
	case "common-args":
		helpData, err := c.CollectCommonArg(ctx, opts, spec.Target, "")
		if err != nil {
			return model.BatchItem{}, nil, err
		}
		return model.BatchItem{CacheHit: helpData.CacheHit, Help: new(helpData)}, helpData.Warnings, nil
	case "inspect":
		inspectData, err := c.InspectExpression(ctx, opts, []string{spec.Target})
		if err != nil {
			return model.BatchItem{}, nil, err
		}
		return model.BatchItem{CacheHit: inspectData.CacheHit, Inspect: new(inspectData)}, inspectData.Warnings, nil
	default:
		return model.BatchItem{}, nil, apperrors.New(apperrors.E7005, "unsupported batch query kind").
			WithDetails(map[string]any{"kind": spec.Kind})
	}
}

func toBatchItemError(err error) *model.BatchItemError {
	if typed, ok := apperrors.As(err); ok {
		return &model.BatchItemError{
			Code:    string(typed.Code),
			Message: typed.Message,
			Details: typed.Details,
			Cause:   typed.Cause,
		}
	}
	return &model.BatchItemError{
		Code:    string(apperrors.E9001),
		Message: err.Error(),
	}
}
