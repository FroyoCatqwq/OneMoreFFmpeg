package render

import (
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func formatCapabilityCountText(shown, matched, unfiltered int, isFiltered, isPaged bool) string {
	if isPaged {
		if isFiltered && unfiltered > 0 {
			return fmt.Sprintf("showing %d of %d/%d", shown, matched, unfiltered)
		}
		return fmt.Sprintf("showing %d of %d", shown, matched)
	}
	if isFiltered && unfiltered > 0 {
		return fmt.Sprintf("%d/%d", matched, unfiltered)
	}
	return fmt.Sprintf("%d", shown)
}

func renderCapabilityListHuman(
	command string,
	src model.CapabilityListData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	records := contractv2.ConvertCapabilityEntries(src.Kind, src.Entries)
	indices, nextCursor, totalMatched, err := contractv2.FilterSliceIndices(records, contractv2.ProjectCapability, filter, limit, cursor)
	if err != nil {
		return "", wrapWhereErr(command, err)
	}
	filtered := src
	filtered.Entries = make([]model.CapabilityEntry, 0, len(indices))
	for _, idx := range indices {
		filtered.Entries = append(filtered.Entries, src.Entries[idx])
	}
	unfilteredTotal := src.UnfilteredTotal
	if unfilteredTotal == 0 {
		unfilteredTotal = len(src.Entries)
	}
	isFiltered := filter != nil || src.Match != "" || src.FlagsFilter != "" || unfilteredTotal > totalMatched
	isPaged := len(filtered.Entries) != totalMatched || limit > 0 || cursor != ""
	countText := formatCapabilityCountText(len(filtered.Entries), totalMatched, unfilteredTotal, isFiltered, isPaged)

	if detail == contractv2.DetailCompact {
		var b strings.Builder
		fmt.Fprintf(&b, "%s: %s entries\n", filtered.Kind, countText)
		for i, entry := range filtered.Entries {
			rec := records[indices[i]]
			if rec.MediaType != "" {
				fmt.Fprintf(&b, "  %-24s [%s]\n", entry.Name, rec.MediaType)
			} else {
				fmt.Fprintf(&b, "  %s\n", entry.Name)
			}
		}
		appendCursorFooter(&b, nextCursor)
		return b.String(), nil
	}
	rendered := capabilitiesListWithCount(filtered, false, countText)
	if detail == contractv2.DetailFull && src.CommandLine != "" {
		rendered += fmt.Sprintf("command: %s\n", src.CommandLine)
	}
	if nextCursor != "" {
		var b strings.Builder
		b.WriteString(rendered)
		appendCursorFooter(&b, nextCursor)
		return b.String(), nil
	}
	return rendered, nil
}

func renderCheckArgsHuman(
	command string,
	src model.CapabilityCheckArgsData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	var (
		items        []contractv2.CheckArgsResultView
		nextCursor   string
		totalMatched int
		err          error
	)
	validCount := src.Valid
	invalidCount := src.Invalid
	if filter == nil {
		items, nextCursor, totalMatched, err = contractv2.FilterAndPaginate(
			src.Results, detail, contractv2.ProjectCheckArgsResult, nil, limit, cursor,
		)
		if err != nil {
			return "", wrapWhereErr(command, err)
		}
	} else {
		var allMatched []contractv2.CheckArgsResultView
		allMatched, _, totalMatched, err = contractv2.FilterAndPaginate(
			src.Results, detail, contractv2.ProjectCheckArgsResult, filter, 0, "",
		)
		if err != nil {
			return "", wrapWhereErr(command, err)
		}
		validCount = 0
		for _, r := range allMatched {
			if r.Valid {
				validCount++
			}
		}
		invalidCount = totalMatched - validCount
		if limit > 0 || cursor != "" {
			items, nextCursor, _, err = contractv2.FilterAndPaginate(
				allMatched, detail, func(v contractv2.CheckArgsResultView, _ contractv2.DetailLevel) contractv2.CheckArgsResultView {
					return v
				}, nil, limit, cursor,
			)
			if err != nil {
				return "", wrapWhereErr(command, err)
			}
		} else {
			items = allMatched
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "check-args: %d/%d results (valid=%d, invalid=%d)\n", len(items), totalMatched, validCount, invalidCount)
	for _, r := range items {
		decodePart := ""
		if r.DecodeStatus != "" {
			decodePart = " decode=" + r.DecodeStatus
		}
		inputPart := ""
		if r.ProbeInputMode != "" {
			inputPart = " input=" + r.ProbeInputMode
		}
		if detail == contractv2.DetailCompact {
			fmt.Fprintf(&b, "- [%d] valid=%t probe=%s%s%s %s\n", r.Index, r.Valid, r.ProbeStatus, inputPart, decodePart, r.Command)
		} else {
			fmt.Fprintf(&b, "- [%d] valid=%t static=%t probe=%s%s%s mode=%s %s\n",
				r.Index, r.Valid, r.StaticValid, r.ProbeStatus, inputPart, decodePart, r.Mode, r.Command)
		}
	}
	appendCursorFooter(&b, nextCursor)
	return b.String(), nil
}
