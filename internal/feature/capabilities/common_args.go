package capabilities

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

var commonArgPattern = regexp.MustCompile(`^-[A-Za-z0-9._+:?-]+$`)

// CommonArgQuery describes a validated single FFmpeg CLI/AVOption argument query.
type CommonArgQuery struct {
	Raw             string
	Flag            string
	BaseFlag        string
	StreamSpecifier string
	StreamTarget    string
	Aliases         []string
	SearchKeys      []string
}

type commonArgAliasSpec struct {
	canonical  string
	aliases    []string
	searchKeys []string
}

// commonArgAliasTable maps FFmpeg shorthand, stream-specific, and legacy aliases
// observed in `ffmpeg -h` / `ffmpeg -h long` / `ffmpeg -h full`.
var commonArgAliasTable = map[string]commonArgAliasSpec{
	"-vcodec": {
		canonical:  "-c:v",
		aliases:    []string{"-c:v", "-codec:v"},
		searchKeys: []string{"-vcodec", "-c", "-codec"},
	},
	"-acodec": {
		canonical:  "-c:a",
		aliases:    []string{"-c:a", "-codec:a"},
		searchKeys: []string{"-acodec", "-c", "-codec"},
	},
	"-scodec": {
		canonical:  "-c:s",
		aliases:    []string{"-c:s", "-codec:s"},
		searchKeys: []string{"-scodec", "-c", "-codec"},
	},
	"-dcodec": {
		canonical:  "-c:d",
		aliases:    []string{"-c:d", "-codec:d"},
		searchKeys: []string{"-dcodec", "-c", "-codec"},
	},
	"-c": {
		aliases:    []string{"-codec", "-vcodec", "-acodec", "-scodec", "-dcodec"},
		searchKeys: []string{"-c", "-codec"},
	},
	"-codec": {
		aliases:    []string{"-c", "-vcodec", "-acodec", "-scodec", "-dcodec"},
		searchKeys: []string{"-codec", "-c"},
	},
	"-vf": {
		canonical:  "-filter:v",
		aliases:    []string{"-filter:v"},
		searchKeys: []string{"-vf", "-filter"},
	},
	"-af": {
		canonical:  "-filter:a",
		aliases:    []string{"-filter:a"},
		searchKeys: []string{"-af", "-filter"},
	},
	"-filter": {
		aliases:    []string{"-vf", "-af"},
		searchKeys: []string{"-filter"},
	},
	"-lavfi": {
		canonical:  "-filter_complex",
		aliases:    []string{"-filter_complex"},
		searchKeys: []string{"-lavfi", "-filter_complex"},
	},
	"-filter_complex": {
		aliases:    []string{"-lavfi"},
		searchKeys: []string{"-filter_complex", "-lavfi"},
	},
	"-vb": {
		canonical:  "-b:v",
		aliases:    []string{"-b:v", "-b"},
		searchKeys: []string{"-b"},
	},
	"-ab": {
		canonical:  "-b:a",
		aliases:    []string{"-b:a", "-b"},
		searchKeys: []string{"-ab", "-b"},
	},
	"-b": {
		aliases:    []string{"-b:v", "-vb", "-b:a", "-ab"},
		searchKeys: []string{"-b"},
	},
	"-vframes": {
		canonical:  "-frames:v",
		aliases:    []string{"-frames:v"},
		searchKeys: []string{"-vframes", "-frames"},
	},
	"-aframes": {
		canonical:  "-frames:a",
		aliases:    []string{"-frames:a"},
		searchKeys: []string{"-aframes", "-frames"},
	},
	"-dframes": {
		canonical:  "-frames:d",
		aliases:    []string{"-frames:d"},
		searchKeys: []string{"-dframes", "-frames"},
	},
	"-frames": {
		aliases:    []string{"-vframes", "-aframes", "-dframes"},
		searchKeys: []string{"-frames"},
	},
	"-qscale": {
		aliases:    []string{"-q"},
		searchKeys: []string{"-qscale", "-q"},
	},
	"-q": {
		aliases:    []string{"-qscale"},
		searchKeys: []string{"-q", "-qscale"},
	},
	"-v": {
		aliases:    []string{"-loglevel"},
		searchKeys: []string{"-v", "-loglevel"},
	},
	"-loglevel": {
		aliases:    []string{"-v"},
		searchKeys: []string{"-loglevel", "-v"},
	},
	"-L": {
		aliases:    []string{"-license"},
		searchKeys: []string{"-L", "-license"},
	},
	"-license": {
		aliases:    []string{"-L"},
		searchKeys: []string{"-license", "-L"},
	},
	"-ch_layout": {
		aliases:    []string{"-channel_layout"},
		searchKeys: []string{"-ch_layout", "-channel_layout"},
	},
	"-channel_layout": {
		aliases:    []string{"-ch_layout"},
		searchKeys: []string{"-channel_layout", "-ch_layout"},
	},
	"-re": {
		aliases:    []string{"-readrate"},
		searchKeys: []string{"-re", "-readrate"},
	},
	"-h": {
		aliases:    []string{"-?", "-help", "--help"},
		searchKeys: []string{"-h", "-?", "-help", "--help"},
	},
	"-?": {
		aliases:    []string{"-h", "-help", "--help"},
		searchKeys: []string{"-?", "-h", "-help", "--help"},
	},
	"-help": {
		aliases:    []string{"-h", "-?", "--help"},
		searchKeys: []string{"-help", "--help", "-h"},
	},
	"--help": {
		aliases:    []string{"-h", "-?", "-help"},
		searchKeys: []string{"--help", "-help", "-h"},
	},
}

// ParseCommonArgQuery validates and decomposes a single FFmpeg CLI/AVOption
// query such as `-bufsize`, `-crf`, `-c:v`, or `-b:a:0`. Leading `-` is mandatory,
// and compound value/filter expressions are rejected.
func ParseCommonArgQuery(raw string) (CommonArgQuery, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return CommonArgQuery{}, apperrors.New(apperrors.E7001,
			"argument is required: pass a single FFmpeg argument starting with '-' (e.g. -bufsize, -crf, -c:v)")
	}
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return CommonArgQuery{}, apperrors.New(apperrors.E7001,
			"expected a single FFmpeg argument expression without spaces (e.g. -bufsize, -crf, -c:v)").
			WithDetails(map[string]any{"arg": raw})
	}
	if !strings.HasPrefix(trimmed, "-") {
		return CommonArgQuery{}, apperrors.New(apperrors.E7001,
			"FFmpeg argument must start with '-' (e.g. -bufsize, -crf, -c:v)").
			WithDetails(map[string]any{"arg": trimmed})
	}
	if trimmed == "-" || trimmed == "--" || strings.Contains(trimmed, "=") || !commonArgPattern.MatchString(trimmed) {
		return CommonArgQuery{}, apperrors.New(apperrors.E7001,
			"invalid FFmpeg argument syntax; pass a single flag such as -bufsize, -crf, or -c:v").
			WithDetails(map[string]any{"arg": trimmed})
	}

	base, spec, hasColon := strings.Cut(trimmed, ":")
	if hasColon && (base == "-" || base == "--" || strings.TrimSpace(spec) == "") {
		return CommonArgQuery{}, apperrors.New(apperrors.E7001,
			"invalid stream specifier syntax (expected -<flag>:<stream_spec>, e.g. -c:v or -b:a:0)").
			WithDetails(map[string]any{"arg": trimmed})
	}

	q := CommonArgQuery{
		Raw:             raw,
		Flag:            trimmed,
		BaseFlag:        base,
		StreamSpecifier: spec,
		SearchKeys:      []string{base},
	}
	if spec != "" {
		q.StreamTarget = describeStreamSpecifier(spec)
		q.SearchKeys = appendUniqueStr(q.SearchKeys, trimmed)
	}
	applyCommonArgAliases(&q)
	return q, nil
}

// ParseCommonArgQueries parses either a single dashed FFmpeg argument
// (`-bufsize`) or a pipe-delimited bracket list (`[-bufsize|-crf]`,
// `[-args1|-args2]`). Each item must still be a valid single dashed argument
// without embedded spaces (compound expressions like `-vf yadif` are rejected).
func ParseCommonArgQueries(raw string) ([]CommonArgQuery, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, apperrors.New(apperrors.E7001,
			"argument is required: pass a single FFmpeg argument (-bufsize) or bracket list ([-bufsize|-crf])")
	}
	if strings.HasPrefix(trimmed, "[") || strings.HasSuffix(trimmed, "]") {
		if !strings.HasPrefix(trimmed, "[") || !strings.HasSuffix(trimmed, "]") {
			return nil, apperrors.New(apperrors.E7001,
				"invalid multi-argument syntax; use [-args1|-args2] (e.g. [-bufsize|-crf])").
				WithDetails(map[string]any{"arg": raw})
		}
		inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		if inner == "" || strings.ContainsAny(inner, "[]") {
			return nil, apperrors.New(apperrors.E7001,
				"invalid multi-argument syntax; use [-args1|-args2] with non-empty arguments starting with '-'").
				WithDetails(map[string]any{"arg": raw})
		}
		parts := strings.Split(inner, "|")
		queries := make([]CommonArgQuery, 0, len(parts))
		seen := make(map[string]struct{}, len(parts))
		for _, part := range parts {
			item := strings.TrimSpace(part)
			if item == "" {
				return nil, apperrors.New(apperrors.E7001,
					"empty argument in list; expected [-args1|-args2] (e.g. [-bufsize|-crf])").
					WithDetails(map[string]any{"arg": raw})
			}
			q, err := ParseCommonArgQuery(item)
			if err != nil {
				return nil, err
			}
			if _, ok := seen[q.Flag]; ok {
				continue
			}
			seen[q.Flag] = struct{}{}
			queries = append(queries, q)
		}
		return queries, nil
	}

	q, err := ParseCommonArgQuery(trimmed)
	if err != nil {
		return nil, err
	}
	return []CommonArgQuery{q}, nil
}

func applyCommonArgAliases(q *CommonArgQuery) {
	if q == nil {
		return
	}
	// Stream-specific shorthands derived from base + :spec first.
	switch q.BaseFlag {
	case "-c", "-codec":
		other := "-codec"
		if q.BaseFlag == "-codec" {
			other = "-c"
		}
		switch firstStreamTypeToken(q.StreamSpecifier) {
		case "v":
			q.Aliases = appendUniqueStr(q.Aliases, other+":v", "-vcodec")
		case "a":
			q.Aliases = appendUniqueStr(q.Aliases, other+":a", "-acodec")
		case "s":
			q.Aliases = appendUniqueStr(q.Aliases, other+":s", "-scodec")
		case "d":
			q.Aliases = appendUniqueStr(q.Aliases, other+":d", "-dcodec")
		default:
			if q.StreamSpecifier == "" {
				q.Aliases = appendUniqueStr(q.Aliases, other, "-vcodec", "-acodec", "-scodec", "-dcodec")
			} else {
				q.Aliases = appendUniqueStr(q.Aliases, other+":"+q.StreamSpecifier)
			}
		}
		q.SearchKeys = appendUniqueStr(q.SearchKeys, q.BaseFlag, other)
		return
	case "-filter":
		switch firstStreamTypeToken(q.StreamSpecifier) {
		case "v":
			q.Aliases = appendUniqueStr(q.Aliases, "-vf")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-filter", "-vf")
		case "a":
			q.Aliases = appendUniqueStr(q.Aliases, "-af")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-filter", "-af")
		default:
			if q.StreamSpecifier == "" {
				q.Aliases = appendUniqueStr(q.Aliases, "-vf", "-af")
			}
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-filter")
		}
		return
	case "-b":
		switch firstStreamTypeToken(q.StreamSpecifier) {
		case "v":
			q.Aliases = appendUniqueStr(q.Aliases, "-vb")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-b")
		case "a":
			q.Aliases = appendUniqueStr(q.Aliases, "-ab")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-b", "-ab")
		default:
			q.Aliases = appendUniqueStr(q.Aliases, "-b:v", "-vb", "-b:a", "-ab")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-b")
		}
		return
	case "-frames":
		switch firstStreamTypeToken(q.StreamSpecifier) {
		case "v":
			q.Aliases = appendUniqueStr(q.Aliases, "-vframes")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-frames", "-vframes")
		case "a":
			q.Aliases = appendUniqueStr(q.Aliases, "-aframes")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-frames", "-aframes")
		case "d":
			q.Aliases = appendUniqueStr(q.Aliases, "-dframes")
			q.SearchKeys = appendUniqueStr(q.Aliases, "-dframes")
		default:
			q.Aliases = appendUniqueStr(q.Aliases, "-vframes", "-aframes", "-dframes")
			q.SearchKeys = appendUniqueStr(q.SearchKeys, "-frames")
		}
		return
	}

	if spec, ok := commonArgAliasTable[q.Flag]; ok {
		q.Aliases = appendUniqueStr(q.Aliases, spec.aliases...)
		q.SearchKeys = appendUniqueStr(q.SearchKeys, spec.searchKeys...)
		return
	}
	if spec, ok := commonArgAliasTable[q.BaseFlag]; ok {
		q.Aliases = appendUniqueStr(q.Aliases, spec.aliases...)
		q.SearchKeys = appendUniqueStr(q.SearchKeys, spec.searchKeys...)
	}
}

func firstStreamTypeToken(spec string) string {
	for part := range strings.SplitSeq(spec, ":") {
		switch part {
		case "v", "V":
			return "v"
		case "a", "s", "d", "t":
			return part
		}
	}
	return ""
}

func describeStreamSpecifier(spec string) string {
	if spec == "" {
		return ""
	}
	parts := strings.Split(spec, ":")
	notes := make([]string, 0, len(parts))
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		switch {
		case part == "v":
			notes = append(notes, "video streams")
		case part == "V":
			notes = append(notes, "video streams (excluding attached pictures)")
		case part == "a":
			notes = append(notes, "audio streams")
		case part == "s":
			notes = append(notes, "subtitle streams")
		case part == "d":
			notes = append(notes, "data streams")
		case part == "t":
			notes = append(notes, "attachment streams")
		case part == "u":
			notes = append(notes, "usable streams")
		case part == "p" && i+1 < len(parts):
			notes = append(notes, "program "+parts[i+1])
			i++
		case part == "i" && i+1 < len(parts):
			notes = append(notes, "stream id "+parts[i+1])
			i++
		case part == "m" && i+1 < len(parts):
			if i+2 < len(parts) {
				notes = append(notes, fmt.Sprintf("metadata %s=%s", parts[i+1], parts[i+2]))
				i += 2
			} else {
				notes = append(notes, "metadata key "+parts[i+1])
				i++
			}
		case isAllDigits(part):
			notes = append(notes, "stream index #"+part)
		default:
			notes = append(notes, "specifier "+part)
		}
	}
	return strings.Join(notes, ", ")
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func appendUniqueStr(dst []string, items ...string) []string {
	for _, item := range items {
		if item == "" {
			continue
		}
		found := false
		for _, existing := range dst {
			if existing == item {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, item)
		}
	}
	return dst
}

// CollectCommonArg queries FFmpeg's option definitions for either a single
// common CLI/AVOption argument (`-bufsize`, `-crf`, `-c:v`, `-b:v`, `-ac`) or
// a pipe-delimited bracket list (`[-bufsize|-crf]`, `[-args1|-args2]`). If
// scopeTopic is non-empty (e.g. "encoder=libx264", "long", "full"), lookup is
// restricted to that FFmpeg help topic; otherwise it queries `-h long` and falls
// back to or enriches from `-h full` (cached) when options live in AVOptions
// sections.
func (c *Collector) CollectCommonArg(ctx context.Context, opts Options, rawArg, scopeTopic string) (model.CapabilityHelpData, error) {
	queries, err := ParseCommonArgQueries(rawArg)
	if err != nil {
		return model.CapabilityHelpData{}, err
	}

	normalizedScope := ""
	if strings.TrimSpace(scopeTopic) != "" {
		normalizedScope = NormalizeHelpTopic(scopeTopic)
		if err := ValidateHelpTopic(normalizedScope); err != nil {
			return model.CapabilityHelpData{}, err
		}
		if strings.HasPrefix(strings.ToLower(normalizedScope), "common-args") {
			return model.CapabilityHelpData{}, apperrors.New(apperrors.E2005,
				"--help-topic cannot recursively target common-args")
		}
	}

	if len(queries) == 1 {
		return c.collectSingleCommonArg(ctx, opts, queries[0], normalizedScope)
	}
	return c.collectMultiCommonArgs(ctx, opts, queries, normalizedScope)
}

func (c *Collector) collectSingleCommonArg(ctx context.Context, opts Options, q CommonArgQuery, normalizedScope string) (model.CapabilityHelpData, error) {
	var baseHelp model.CapabilityHelpData
	var matched []model.HelpOption
	var related []string
	var sourceScopes []string

	if normalizedScope != "" {
		var err error
		baseHelp, err = c.CollectHelp(ctx, opts, normalizedScope)
		if err != nil {
			return model.CapabilityHelpData{}, err
		}
		if baseHelp.Found {
			allowBare := strings.HasPrefix(strings.ToLower(normalizedScope), "filter=")
			matched, related = matchCommonArgOptions(q, baseHelp.Options, allowBare)
			sourceScopes = append(sourceScopes, normalizedScope)
		}
	} else {
		longHelp, longErr := c.CollectHelp(ctx, opts, "long")
		if longErr != nil {
			return model.CapabilityHelpData{}, longErr
		}
		baseHelp = longHelp
		matchedLong, relLong := matchCommonArgOptions(q, longHelp.Options, false)
		matched = append(matched, matchedLong...)
		related = appendUniqueStr(related, relLong...)
		sourceScopes = append(sourceScopes, "long")

		// Codec/format context AVOptions (e.g. -bufsize, -crf, -maxrate, -g, -preset,
		// -probesize) and detailed <int64>/default bounds for bridge options (-b,
		// -profile, -aq) only live in `-h full`.
		if len(matched) == 0 || isCodecOrFormatBridgeArg(q.BaseFlag) {
			fullHelp, fullErr := c.CollectHelp(ctx, opts, "full")
			if fullErr == nil && fullHelp.Found {
				matchedFull, relFull := matchCommonArgOptions(q, fullHelp.Options, false)
				matched = mergeUniqueHelpOptions(matched, matchedFull)
				related = appendUniqueStr(related, relFull...)
				if len(matchedFull) > 0 || len(matched) == 0 {
					baseHelp = fullHelp
					sourceScopes = appendUniqueStr(sourceScopes, "full")
				}
			}
		}
	}

	matched = deduplicateHelpOptions(matched)
	out := baseHelp
	out.Topic = "common-args=" + q.Flag
	out.Query = q.Flag
	out.NormalizedArg = q.BaseFlag
	out.StreamSpecifier = q.StreamSpecifier
	out.StreamTarget = q.StreamTarget
	out.Aliases = q.Aliases
	out.Options = matched
	out.TotalOptions = len(matched)
	out.Match = q.Flag
	out.Found = baseHelp.Found && len(matched) > 0
	out.DocsURL = DocsURLForCommonArg(q, matched, normalizedScope)

	var caps []string
	if len(sourceScopes) > 0 {
		caps = append(caps, "Sources queried: "+strings.Join(sourceScopes, ", "))
	}
	if q.StreamSpecifier != "" {
		caps = append(caps, fmt.Sprintf("Stream specifier ':%s' applies to: %s", q.StreamSpecifier, q.StreamTarget))
	}
	if len(q.Aliases) > 0 {
		caps = append(caps, "Related aliases: "+strings.Join(q.Aliases, ", "))
	}
	if !out.Found && len(related) > 0 {
		limit := min(len(related), 8)
		caps = append(caps, "Did you mean: "+strings.Join(related[:limit], ", "))
	}
	if normalizedScope != "" {
		caps = append(caps, "Topic filter: "+normalizedScope)
	}
	if baseHelp.Summary != "" && normalizedScope != "" {
		out.Summary = baseHelp.Summary
	} else if out.Found {
		out.Summary = fmt.Sprintf("FFmpeg parameter %s (%d matching definition(s))", q.Flag, len(matched))
	} else {
		out.Summary = fmt.Sprintf("No exact definition found for %s", q.Flag)
	}
	out.Capabilities = caps
	return out.Normalize(), nil
}

func (c *Collector) collectMultiCommonArgs(ctx context.Context, opts Options, queries []CommonArgQuery, normalizedScope string) (model.CapabilityHelpData, error) {
	flags := make([]string, len(queries))
	for i, q := range queries {
		flags[i] = q.Flag
	}
	bracketQuery := "[" + strings.Join(flags, "|") + "]"

	var (
		baseHelp     model.CapabilityHelpData
		longHelp     model.CapabilityHelpData
		fullHelp     model.CapabilityHelpData
		haveFull     bool
		sourceScopes []string
	)
	if normalizedScope != "" {
		var err error
		baseHelp, err = c.CollectHelp(ctx, opts, normalizedScope)
		if err != nil {
			return model.CapabilityHelpData{}, err
		}
		sourceScopes = append(sourceScopes, normalizedScope)
	} else {
		var err error
		longHelp, err = c.CollectHelp(ctx, opts, "long")
		if err != nil {
			return model.CapabilityHelpData{}, err
		}
		baseHelp = longHelp
		sourceScopes = append(sourceScopes, "long")
	}

	ensureFull := func() (model.CapabilityHelpData, bool) {
		if haveFull {
			return fullHelp, fullHelp.Found
		}
		haveFull = true
		loaded, fullErr := c.CollectHelp(ctx, opts, "full")
		if fullErr == nil && loaded.Found {
			fullHelp = loaded
			baseHelp = loaded
			sourceScopes = appendUniqueStr(sourceScopes, "full")
			return fullHelp, true
		}
		return model.CapabilityHelpData{}, false
	}

	allMatched := make([]model.HelpOption, 0)
	perArgSummary := make([]string, 0, len(queries))
	missingArgs := make([]string, 0)
	matchedArgCount := 0
	var caps []string

	allowBare := strings.HasPrefix(strings.ToLower(normalizedScope), "filter=")
	for _, q := range queries {
		var qMatched []model.HelpOption
		var qRelated []string

		if normalizedScope != "" {
			if baseHelp.Found {
				qMatched, qRelated = matchCommonArgOptions(q, baseHelp.Options, allowBare)
			}
		} else {
			qMatchedLong, relLong := matchCommonArgOptions(q, longHelp.Options, false)
			qMatched = append(qMatched, qMatchedLong...)
			qRelated = appendUniqueStr(qRelated, relLong...)
			if len(qMatchedLong) == 0 || isCodecOrFormatBridgeArg(q.BaseFlag) {
				if fh, ok := ensureFull(); ok {
					qMatchedFull, relFull := matchCommonArgOptions(q, fh.Options, false)
					qMatched = mergeUniqueHelpOptions(qMatched, qMatchedFull)
					qRelated = appendUniqueStr(qRelated, relFull...)
				}
			}
		}

		qMatched = deduplicateHelpOptions(qMatched)
		if len(qMatched) > 0 {
			matchedArgCount++
			perArgSummary = append(perArgSummary, fmt.Sprintf("%s (%d)", q.Flag, len(qMatched)))
			allMatched = append(allMatched, qMatched...)
		} else {
			missingArgs = append(missingArgs, q.Flag)
			if len(qRelated) > 0 {
				limit := min(len(qRelated), 5)
				caps = append(caps, fmt.Sprintf("Did you mean for %s: %s", q.Flag, strings.Join(qRelated[:limit], ", ")))
			}
		}
		if q.StreamSpecifier != "" {
			caps = append(caps, fmt.Sprintf("%s stream specifier ':%s' applies to: %s", q.Flag, q.StreamSpecifier, q.StreamTarget))
		}
		if len(q.Aliases) > 0 {
			caps = append(caps, fmt.Sprintf("%s aliases: %s", q.Flag, strings.Join(q.Aliases, ", ")))
		}
	}

	allMatched = deduplicateHelpOptions(allMatched)
	out := baseHelp
	out.Topic = "common-args=" + bracketQuery
	out.Query = bracketQuery
	out.Queries = flags
	out.Options = allMatched
	out.TotalOptions = len(allMatched)
	out.Match = bracketQuery
	out.Found = baseHelp.Found && len(allMatched) > 0
	out.DocsURL = DocsURLForCommonArgs(queries, allMatched, normalizedScope)

	headerCaps := make([]string, 0, 3+len(caps))
	if len(sourceScopes) > 0 {
		headerCaps = append(headerCaps, "Sources queried: "+strings.Join(sourceScopes, ", "))
	}
	if len(perArgSummary) > 0 {
		headerCaps = append(headerCaps, "Matched args: "+strings.Join(perArgSummary, ", "))
	}
	if len(missingArgs) > 0 {
		headerCaps = append(headerCaps, "No exact match: "+strings.Join(missingArgs, ", "))
	}
	if normalizedScope != "" {
		headerCaps = append(headerCaps, "Topic filter: "+normalizedScope)
	}
	headerCaps = append(headerCaps, caps...)
	out.Capabilities = headerCaps

	if out.Found {
		out.Summary = fmt.Sprintf("FFmpeg parameters %s (%d/%d matched, %d definition(s))",
			bracketQuery, matchedArgCount, len(queries), len(allMatched))
	} else {
		out.Summary = fmt.Sprintf("No exact definition found for %s", bracketQuery)
	}
	return out.Normalize(), nil
}

func isCodecOrFormatBridgeArg(baseFlag string) bool {
	switch strings.ToLower(baseFlag) {
	case "-b", "-ab", "-vb", "-aq", "-profile", "-q", "-qscale", "-g":
		return true
	}
	return false
}

// optionLookupName strips leading whitespace and `[:<stream_spec>]` templates
// and ensures a leading `-` so CLI flags and bare AVOptions compare uniformly.
func optionLookupName(name string) string {
	s := strings.TrimSpace(name)
	if idx := strings.Index(s, "[:"); idx > 0 {
		s = s[:idx]
	}
	if s != "" && !strings.HasPrefix(s, "-") {
		s = "-" + s
	}
	return s
}

func matchCommonArgOptions(q CommonArgQuery, options []model.HelpOption, allowBare bool) ([]model.HelpOption, []string) {
	exact := make([]model.HelpOption, 0)
	exactCaseInsensitive := make([]model.HelpOption, 0)
	related := make([]string, 0)

	// Normalize search keys to canonical lookup names.
	keySet := make(map[string]struct{}, len(q.SearchKeys))
	lowerKeySet := make(map[string]struct{}, len(q.SearchKeys))
	for _, k := range q.SearchKeys {
		norm := optionLookupName(k)
		keySet[norm] = struct{}{}
		lowerKeySet[strings.ToLower(norm)] = struct{}{}
	}
	baseLower := strings.ToLower(optionLookupName(q.BaseFlag))
	baseBare := strings.TrimPrefix(baseLower, "-")

	for _, opt := range options {
		// Filter AVOptions in `-h full` have no leading `-` (e.g. `b` on bandpass/hue,
		// `ac` on avectorscope, `flags` on scale). Ignore bare options unless we are
		// intentionally querying inside a `filter=<name>` topic.
		if !allowBare && !strings.HasPrefix(strings.TrimSpace(opt.Name), "-") {
			continue
		}
		optKey := optionLookupName(opt.Name)
		optLower := strings.ToLower(optKey)
		if _, ok := keySet[optKey]; ok {
			exact = append(exact, opt)
			continue
		}
		if _, ok := lowerKeySet[optLower]; ok {
			exactCaseInsensitive = append(exactCaseInsensitive, opt)
			continue
		}
		if baseBare != "" && (strings.HasPrefix(optLower, baseLower) || strings.Contains(strings.TrimPrefix(optLower, "-"), baseBare)) {
			related = appendUniqueStr(related, optKey)
		}
	}

	if len(exact) > 0 {
		return exact, related
	}
	return exactCaseInsensitive, related
}

func mergeUniqueHelpOptions(primary, secondary []model.HelpOption) []model.HelpOption {
	out := make([]model.HelpOption, 0, len(primary)+len(secondary))
	out = append(out, primary...)
	out = append(out, secondary...)
	return deduplicateHelpOptions(out)
}

func deduplicateHelpOptions(options []model.HelpOption) []model.HelpOption {
	if len(options) <= 1 {
		return options
	}
	seen := make(map[string]struct{}, len(options))
	out := make([]model.HelpOption, 0, len(options))
	for _, opt := range options {
		key := opt.Section + "\x00" + opt.Name + "\x00" + opt.Type + "\x00" + opt.Description
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, opt)
	}
	return out
}
