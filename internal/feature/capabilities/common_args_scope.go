package capabilities

import (
	"context"
	stderrors "errors"
	"fmt"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"golang.org/x/sync/errgroup"
)

type bareScopeSpec struct {
	listKind    string
	topicPrefix string
}

// bareScopeOrder defines the canonical disambiguation priority when a caller
// passes an unqualified component name (e.g. "libx264", "flv", "scale", "h264_metadata")
// as scope_topic.
var bareScopeOrder = []bareScopeSpec{
	{listKind: "encoders", topicPrefix: "encoder"},
	{listKind: "filters", topicPrefix: "filter"},
	{listKind: "formats", topicPrefix: "format"},
	{listKind: "decoders", topicPrefix: "decoder"},
	{listKind: "protocols", topicPrefix: "protocol"},
	{listKind: "bsfs", topicPrefix: "bsf"},
}

func isGlobalHelpScope(scope string) bool {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "basic", "long", "full", "formats":
		return true
	default:
		return false
	}
}

// ResolveScopeTopics resolves a caller-supplied scope_topic into one or more
// canonical FFmpeg help topics.
//   - Qualified topics ("encoder=libx264", "format=mp4", "long", "full") are
//     validated directly with zero extra probes.
//   - Bare component names ("libx264", "flv", "gif", "scale", "h264_metadata")
//     are resolved concurrently against the 6 cached capability lists in
//     canonical priority order (encoder -> filter -> format -> decoder -> protocol -> bsf).
func (c *Collector) ResolveScopeTopics(ctx context.Context, opts Options, rawScope string) ([]string, error) {
	trimmed := strings.TrimSpace(rawScope)
	if trimmed == "" {
		return nil, nil
	}
	normalized := NormalizeHelpTopic(trimmed)
	if strings.HasPrefix(strings.ToLower(normalized), "common-args") {
		return nil, apperrors.New(apperrors.E2005,
			"--help-topic cannot recursively target common-args")
	}
	if isGlobalHelpScope(normalized) || strings.Contains(normalized, "=") {
		if err := ValidateHelpTopic(normalized); err != nil {
			return nil, err
		}
		return []string{normalized}, nil
	}

	// Bare component name: validate character allowlist first to prevent injection.
	if !topicNamePattern.MatchString(trimmed) {
		return nil, apperrors.New(apperrors.E2005, "invalid help topic name").
			WithDetails(map[string]any{"scope_topic": trimmed})
	}

	matched := make([]string, len(bareScopeOrder))
	var group errgroup.Group
	limit := c.MaxParallel
	if limit <= 0 {
		limit = defaultParallel
	}
	group.SetLimit(limit)

	for i, spec := range bareScopeOrder {
		group.Go(func() error {
			list, err := c.CollectList(ctx, opts, spec.listKind)
			if err != nil {
				return nil
			}
			if name, ok := matchBareComponentInList(spec.listKind, list.Entries, trimmed); ok {
				matched[i] = spec.topicPrefix + "=" + name
			}
			return nil
		})
	}
	_ = group.Wait()

	if err := ctx.Err(); err != nil {
		if stderrors.Is(err, context.DeadlineExceeded) {
			return nil, apperrors.New(apperrors.E1006, "scope resolution timed out").WithCause(err.Error())
		}
		return nil, apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
	}

	var resolved []string
	for _, topic := range matched {
		if topic != "" {
			resolved = append(resolved, topic)
		}
	}
	// Format extension alias fallback (e.g. "mkv" -> format=matroska, "jpg" -> format=image2).
	if len(resolved) == 0 {
		if alias, _, ok := lookupFormatAlias(trimmed); ok {
			switch {
			case alias.TopicMuxer != "":
				resolved = append(resolved, "format="+alias.TopicMuxer)
			case alias.TopicDemuxer != "":
				resolved = append(resolved, "format="+alias.TopicDemuxer)
			case len(alias.Muxers) > 0:
				resolved = append(resolved, "format="+alias.Muxers[0])
			case len(alias.Demuxers) > 0:
				resolved = append(resolved, "format="+alias.Demuxers[0])
			}
		}
	}
	if len(resolved) == 0 {
		return nil, apperrors.New(apperrors.E2005,
			fmt.Sprintf("unknown component scope %q (not found in encoders, filters, formats, decoders, protocols, or bsfs)", trimmed)).
			WithDetails(map[string]any{"scope_topic": trimmed})
	}
	return resolved, nil
}

func matchBareComponentInList(listKind string, entries []model.CapabilityEntry, rawName string) (string, bool) {
	needle := strings.TrimSpace(rawName)
	for _, entry := range entries {
		if strings.EqualFold(entry.Name, needle) {
			return entry.Name, true
		}
		if listKind == "formats" && strings.Contains(entry.Name, ",") {
			for seg := range strings.SplitSeq(entry.Name, ",") {
				if strings.EqualFold(strings.TrimSpace(seg), needle) {
					return needle, true
				}
			}
		}
	}
	return "", false
}

// parseScopedCommonArgQueries allows bare option names (without leading '-')
// when an explicit scope_topic is provided (e.g. "crf" in "libx264" or "aud"
// in "h264_metadata"), while preserving strict '-' validation for global queries.
func parseScopedCommonArgQueries(rawArg string, hasScope bool) ([]CommonArgQuery, error) {
	trimmed := strings.TrimSpace(rawArg)
	if !hasScope {
		return ParseCommonArgQueries(trimmed)
	}
	if trimmed == "" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		if inner == "" || strings.ContainsAny(inner, "[]") {
			return ParseCommonArgQueries(trimmed)
		}
		parts := splitMultiArgList(inner)
		normParts := make([]string, len(parts))
		for i, part := range parts {
			item := strings.TrimSpace(part)
			if item != "" && !strings.HasPrefix(item, "-") && !strings.ContainsAny(item, " \t\r\n") {
				item = "-" + item
			}
			normParts[i] = item
		}
		return ParseCommonArgQueries("[" + strings.Join(normParts, "|") + "]")
	}
	if !strings.HasPrefix(trimmed, "-") && !strings.ContainsAny(trimmed, " \t\r\n") {
		trimmed = "-" + trimmed
	}
	return ParseCommonArgQueries(trimmed)
}

func (c *Collector) collectScopedAllOptions(ctx context.Context, opts Options, scopes []string) (model.CapabilityHelpData, error) {
	var (
		baseHelp      model.CapabilityHelpData
		allOptions    []model.HelpOption
		matchedScopes []string
		warnings      []model.Warning
		haveBase      bool
	)
	for _, scope := range scopes {
		help, err := c.CollectHelp(ctx, opts, scope)
		if err != nil {
			return model.CapabilityHelpData{}, err
		}
		warnings = mergeWarnings(warnings, help.Warnings)
		if !haveBase {
			baseHelp = help
			haveBase = true
		}
		if help.Found {
			if len(matchedScopes) == 0 {
				baseHelp = help
			}
			matchedScopes = appendUniqueStr(matchedScopes, scope)
			allOptions = append(allOptions, help.Options...)
		}
	}
	allOptions = deduplicateHelpOptions(allOptions)
	primaryScope := scopes[0]
	if len(matchedScopes) > 0 {
		primaryScope = matchedScopes[0]
	}

	out := baseHelp
	out.Capabilities = slices.Clone(baseHelp.Capabilities)
	out.Topic = primaryScope
	out.ScopeTopic = primaryScope
	out.MatchedScopes = matchedScopes
	out.Options = allOptions
	out.TotalOptions = len(allOptions)
	out.Found = len(matchedScopes) > 0
	out.Warnings = warnings
	if len(matchedScopes) > 1 {
		out.Summary = fmt.Sprintf("FFmpeg options for %s (%d option(s) across %d scopes)",
			strings.Join(matchedScopes, ", "), len(allOptions), len(matchedScopes))
		out.Capabilities = appendUniqueStr(out.Capabilities, "Matched scopes: "+strings.Join(matchedScopes, ", "))
	}
	return out.Normalize(), nil
}

func (c *Collector) collectScopedCommonArgs(
	ctx context.Context,
	opts Options,
	queries []CommonArgQuery,
	scopes []string,
) (model.CapabilityHelpData, error) {
	helps := make([]model.CapabilityHelpData, 0, len(scopes))
	var warnings []model.Warning
	for _, scope := range scopes {
		help, err := c.CollectHelp(ctx, opts, scope)
		if err != nil {
			return model.CapabilityHelpData{}, err
		}
		warnings = mergeWarnings(warnings, help.Warnings)
		helps = append(helps, help)
	}

	if len(queries) == 1 {
		return buildScopedSingleCommonArg(queries[0], scopes, helps, warnings), nil
	}
	return buildScopedMultiCommonArgs(queries, scopes, helps, warnings), nil
}

func buildScopedSingleCommonArg(
	q CommonArgQuery,
	scopes []string,
	helps []model.CapabilityHelpData,
	warnings []model.Warning,
) model.CapabilityHelpData {
	var (
		baseHelp      = helps[0]
		matched       []model.HelpOption
		related       []string
		matchedScopes []string
	)
	for i, scope := range scopes {
		h := helps[i]
		if !h.Found {
			continue
		}
		allowBare := !isGlobalHelpScope(scope)
		m, rel := matchCommonArgOptions(q, h.Options, allowBare)
		if len(m) == 0 && (scope == "basic" || scope == "long" || scope == "full") {
			if builtinOpt, ok := lookupBuiltinCommonArg(q, h.Options); ok {
				m = append(m, builtinOpt)
			}
		}
		if len(m) > 0 {
			if len(matchedScopes) == 0 {
				baseHelp = h
			}
			matchedScopes = appendUniqueStr(matchedScopes, scope)
			matched = append(matched, m...)
		}
		related = appendUniqueStr(related, rel...)
	}

	matched = deduplicateHelpOptions(matched)
	primaryScope := scopes[0]
	if len(matchedScopes) > 0 {
		primaryScope = matchedScopes[0]
	}

	out := baseHelp
	out.Topic = "common-args=" + q.Flag
	out.ScopeTopic = primaryScope
	out.MatchedScopes = matchedScopes
	out.Query = q.Flag
	out.NormalizedArg = q.BaseFlag
	out.StreamSpecifier = q.StreamSpecifier
	out.StreamTarget = q.StreamTarget
	out.Aliases = q.Aliases
	out.Options = matched
	out.TotalOptions = len(matched)
	out.Match = q.Flag
	out.Found = len(matched) > 0
	out.DocsURL = DocsURLForCommonArg(q, matched, primaryScope)
	out.Warnings = warnings

	caps := []string{"Sources queried: " + strings.Join(scopes, ", ")}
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
	caps = append(caps, "Topic filter: "+primaryScope)
	if len(matchedScopes) > 1 {
		caps = append(caps, "Matched scopes: "+strings.Join(matchedScopes, ", "))
	}
	out.Capabilities = caps

	if baseHelp.Summary != "" && out.Found {
		out.Summary = baseHelp.Summary
	} else if out.Found {
		out.Summary = fmt.Sprintf("FFmpeg parameter %s in %s (%d matching definition(s))", q.Flag, primaryScope, len(matched))
	} else {
		out.Summary = fmt.Sprintf("No exact definition found for %s in %s", q.Flag, strings.Join(scopes, ", "))
	}
	return out.Normalize()
}

func buildScopedMultiCommonArgs(
	queries []CommonArgQuery,
	scopes []string,
	helps []model.CapabilityHelpData,
	warnings []model.Warning,
) model.CapabilityHelpData {
	flags := make([]string, len(queries))
	for i, q := range queries {
		flags[i] = q.Flag
	}
	bracketQuery := "[" + strings.Join(flags, "|") + "]"

	var (
		baseHelp      = helps[0]
		allMatched    []model.HelpOption
		matchedScopes []string
		perArgSummary []string
		missingArgs   []string
		caps          []string
		matchedCount  int
	)
	for _, q := range queries {
		var qMatched []model.HelpOption
		var qRelated []string
		for i, scope := range scopes {
			h := helps[i]
			if !h.Found {
				continue
			}
			allowBare := !isGlobalHelpScope(scope)
			m, rel := matchCommonArgOptions(q, h.Options, allowBare)
			if len(m) == 0 && (scope == "basic" || scope == "long" || scope == "full") {
				if builtinOpt, ok := lookupBuiltinCommonArg(q, h.Options); ok {
					m = append(m, builtinOpt)
				}
			}
			if len(m) > 0 {
				if len(matchedScopes) == 0 {
					baseHelp = h
				}
				matchedScopes = appendUniqueStr(matchedScopes, scope)
				qMatched = append(qMatched, m...)
			}
			qRelated = appendUniqueStr(qRelated, rel...)
		}
		qMatched = deduplicateHelpOptions(qMatched)
		if len(qMatched) > 0 {
			matchedCount++
			perArgSummary = append(perArgSummary, fmt.Sprintf("%s (%d)", q.Flag, len(qMatched)))
			allMatched = append(allMatched, qMatched...)
		} else {
			missingArgs = append(missingArgs, q.Flag)
			if len(qRelated) > 0 {
				limit := min(len(qRelated), 5)
				caps = append(caps, fmt.Sprintf("Did you mean for %s: %s", q.Flag, strings.Join(qRelated[:limit], ", ")))
			}
		}
	}

	allMatched = deduplicateHelpOptions(allMatched)
	primaryScope := scopes[0]
	if len(matchedScopes) > 0 {
		primaryScope = matchedScopes[0]
	}

	out := baseHelp
	out.Topic = "common-args=" + bracketQuery
	out.ScopeTopic = primaryScope
	out.MatchedScopes = matchedScopes
	out.Query = bracketQuery
	out.Queries = flags
	out.Options = allMatched
	out.TotalOptions = len(allMatched)
	out.Match = bracketQuery
	out.Found = len(allMatched) > 0
	out.DocsURL = DocsURLForCommonArgs(queries, allMatched, primaryScope)
	out.Warnings = warnings

	headerCaps := []string{"Sources queried: " + strings.Join(scopes, ", ")}
	if len(perArgSummary) > 0 {
		headerCaps = append(headerCaps, "Matched args: "+strings.Join(perArgSummary, ", "))
	}
	if len(missingArgs) > 0 {
		headerCaps = append(headerCaps, "No exact match: "+strings.Join(missingArgs, ", "))
	}
	headerCaps = append(headerCaps, "Topic filter: "+primaryScope)
	if len(matchedScopes) > 1 {
		headerCaps = append(headerCaps, "Matched scopes: "+strings.Join(matchedScopes, ", "))
	}
	out.Capabilities = append(headerCaps, caps...)

	if out.Found {
		out.Summary = fmt.Sprintf("FFmpeg parameters %s in %s (%d/%d matched, %d definition(s))",
			bracketQuery, primaryScope, matchedCount, len(queries), len(allMatched))
	} else {
		out.Summary = fmt.Sprintf("No exact definition found for %s in %s", bracketQuery, strings.Join(scopes, ", "))
	}
	return out.Normalize()
}
