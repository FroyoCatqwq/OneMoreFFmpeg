package capabilities

import (
	"context"
	"fmt"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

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
			if len(matched) == 0 && (normalizedScope == "basic" || normalizedScope == "long" || normalizedScope == "full") {
				if builtinOpt, ok := lookupBuiltinCommonArg(q, baseHelp.Options); ok {
					matched = append(matched, builtinOpt)
					sourceScopes = appendUniqueStr(sourceScopes, "builtin-cli-catalog")
				}
			}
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
		if len(matched) == 0 {
			if builtinOpt, ok := lookupBuiltinCommonArg(q, longHelp.Options); ok {
				matched = append(matched, builtinOpt)
				sourceScopes = appendUniqueStr(sourceScopes, "builtin-cli-catalog")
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
				if len(qMatched) == 0 && (normalizedScope == "basic" || normalizedScope == "long" || normalizedScope == "full") {
					if builtinOpt, ok := lookupBuiltinCommonArg(q, baseHelp.Options); ok {
						qMatched = append(qMatched, builtinOpt)
						sourceScopes = appendUniqueStr(sourceScopes, "builtin-cli-catalog")
					}
				}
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
			if len(qMatched) == 0 {
				if builtinOpt, ok := lookupBuiltinCommonArg(q, longHelp.Options); ok {
					qMatched = append(qMatched, builtinOpt)
					sourceScopes = appendUniqueStr(sourceScopes, "builtin-cli-catalog")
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
