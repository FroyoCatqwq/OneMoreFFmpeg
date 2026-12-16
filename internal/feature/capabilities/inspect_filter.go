package capabilities

import (
	"context"
	"fmt"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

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
