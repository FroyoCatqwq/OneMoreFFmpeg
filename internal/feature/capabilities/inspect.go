package capabilities

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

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
		switch strings.ToLower(item.BaseFlag) {
		case "-s", "-video_size", "-canvas_size":
			if note, ok := describeVideoSizeValue(item.Value); ok {
				if item.Summary != "" {
					item.Summary += " | " + note
				} else {
					item.Summary = note
				}
			} else {
				item.Found = false
				item.Summary = fmt.Sprintf("invalid video size %q (expected WxH such as 640x360 or FFmpeg size abbreviation such as hd720, hd1080, vga)", item.Value)
			}
			return item
		}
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
