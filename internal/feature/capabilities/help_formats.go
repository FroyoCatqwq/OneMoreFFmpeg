package capabilities

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func (c *Collector) collectFormatsOverviewHelp(ctx context.Context, opts Options) (model.CapabilityHelpData, error) {
	fullData, err := c.CollectHelp(ctx, opts, "full")
	if err != nil {
		return model.CapabilityHelpData{}, err
	}
	matched := make([]model.HelpOption, 0)
	for _, opt := range fullData.Options {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(opt.Section)), "avformatcontext") {
			matched = append(matched, opt)
		}
	}
	rawSection := extractTopLevelHelpSection(fullData.Raw, "avformatcontext")
	if rawSection == "" && len(matched) > 0 {
		rawSection = fullData.Raw
	}
	spec := helpCommandSpec("full")
	fp := c.capabilityFingerprint(opts.Installation, "formats", []commandSpec{spec}, opts.CommandTimeout)
	data := model.CapabilityHelpData{
		Schema:         model.CapabilityHelpSchema,
		InstallationID: fullData.InstallationID,
		Fingerprint:    fp,
		Topic:          "formats",
		Command:        "-hide_banner -h full (AVFormatContext)",
		CommandLine:    fullData.CommandLine,
		DocsURL:        DocsURLForTopic("formats"),
		Found:          len(matched) > 0,
		StdoutSHA256:   sha256Hex(rawSection),
		Summary:        "AVFormatContext AVOptions (common muxer/demuxer format options)",
		Options:        matched,
		Raw:            rawSection,
		CacheHit:       fullData.CacheHit,
		Warnings:       fullData.Warnings,
	}.Normalize()
	return data, nil
}

// collectFormatHelp implements `topic format=<name>` / `topic formats=<name>`
// because FFmpeg's native `-h` accepts `muxer=<name>` and `demuxer=<name>`
// rather than `format=<name>`. It probes both and merges their summaries,
// capabilities, options, and raw output into one CapabilityHelpData payload.
func (c *Collector) collectFormatHelp(ctx context.Context, opts Options, name string) (model.CapabilityHelpData, error) {
	muxName := name
	demuxName := name
	aliasNote := ""

	muxData, muxErr, demuxData, demuxErr, err := c.probeFormatMuxDemux(ctx, opts, muxName, demuxName)
	if err != nil {
		return model.CapabilityHelpData{}, err
	}
	muxFound := muxErr == nil && muxData.Found
	demuxFound := demuxErr == nil && demuxData.Found
	if !muxFound && !demuxFound {
		if aMux, aDemux, aHint, ok := resolveFormatTopicAlias(name); ok && (aMux != name || aDemux != name) {
			muxName = aMux
			demuxName = aDemux
			aliasNote = aHint
			muxData, muxErr, demuxData, demuxErr, err = c.probeFormatMuxDemux(ctx, opts, muxName, demuxName)
			if err != nil {
				return model.CapabilityHelpData{}, err
			}
			muxFound = muxErr == nil && muxData.Found
			demuxFound = demuxErr == nil && demuxData.Found
		}
	}

	muxTopic := ""
	if muxName != "" {
		muxTopic = "muxer=" + muxName
	}
	demuxTopic := ""
	if demuxName != "" {
		demuxTopic = "demuxer=" + demuxName
	}

	var warnings []model.Warning
	if muxTopic != "" {
		if muxErr != nil {
			warnings = ensureWarning(warnings, newWarning(apperrors.W1002, "muxer help probe failed", map[string]any{"topic": muxTopic, "cause": muxErr.Error()}))
		} else {
			warnings = mergeWarnings(warnings, muxData.Warnings)
		}
	}
	if demuxTopic != "" {
		if demuxErr != nil {
			warnings = ensureWarning(warnings, newWarning(apperrors.W1002, "demuxer help probe failed", map[string]any{"topic": demuxTopic, "cause": demuxErr.Error()}))
		} else {
			warnings = mergeWarnings(warnings, demuxData.Warnings)
		}
	}

	found := muxFound || demuxFound

	var summaryParts []string
	var caps []string
	if aliasNote != "" {
		caps = append(caps, "alias: "+aliasNote)
	}
	var options []model.HelpOption
	var rawParts []string

	// Detect overlapping section titles so muxer vs demuxer options stay distinct.
	muxSections := collectHelpOptionSections(muxFound, muxData.Options)
	demuxSections := collectHelpOptionSections(demuxFound, demuxData.Options)

	mergeState := &formatHelpMergeState{
		summaryParts: &summaryParts,
		caps:         &caps,
		options:      &options,
		rawParts:     &rawParts,
	}
	if muxFound {
		mergeFormatSideHelp("muxer", "Muxer", muxName, muxTopic, muxData, demuxSections, mergeState)
	}
	if demuxFound {
		mergeFormatSideHelp("demuxer", "Demuxer", demuxName, demuxTopic, demuxData, muxSections, mergeState)
	}

	var cmdParts []string
	var cmdLines []string
	var specs []commandSpec
	if muxTopic != "" {
		cmdParts = append(cmdParts, "-hide_banner -h "+muxTopic)
		specs = append(specs, helpCommandSpec(muxTopic))
		if muxErr == nil && strings.TrimSpace(muxData.CommandLine) != "" {
			cmdLines = append(cmdLines, muxData.CommandLine)
		}
	}
	if demuxTopic != "" {
		cmdParts = append(cmdParts, "-hide_banner -h "+demuxTopic)
		specs = append(specs, helpCommandSpec(demuxTopic))
		if demuxErr == nil && strings.TrimSpace(demuxData.CommandLine) != "" {
			cmdLines = append(cmdLines, demuxData.CommandLine)
		}
	}

	rawMerged := strings.Join(rawParts, "\n\n")
	if rawMerged != "" {
		rawMerged += "\n"
	}
	fp := c.capabilityFingerprint(opts.Installation, "format="+name, specs, opts.CommandTimeout)
	installID := opts.Installation.ID
	if installID == "" {
		if muxErr == nil && muxData.InstallationID != "" {
			installID = muxData.InstallationID
		} else if demuxErr == nil && demuxData.InstallationID != "" {
			installID = demuxData.InstallationID
		}
	}
	cacheHit := (muxTopic == "" || (muxErr == nil && muxData.CacheHit)) &&
		(demuxTopic == "" || (demuxErr == nil && demuxData.CacheHit))

	docsTopic := "format=" + name
	if muxFound && muxName != "" {
		docsTopic = "format=" + muxName
	} else if demuxFound && demuxName != "" {
		docsTopic = "format=" + demuxName
	}

	mergedMeta := parseHelpStructuredMeta(caps)
	data := model.CapabilityHelpData{
		Schema:                  model.CapabilityHelpSchema,
		InstallationID:          installID,
		Fingerprint:             fp,
		Topic:                   "format=" + name,
		Command:                 strings.Join(cmdParts, " + "),
		CommandLine:             strings.Join(cmdLines, "; "),
		DocsURL:                 DocsURLForTopic(docsTopic),
		Found:                   found,
		StdoutSHA256:            sha256Hex(rawMerged),
		Summary:                 strings.Join(summaryParts, " | "),
		Capabilities:            caps,
		SupportedPixelFormats:   mergedMeta.SupportedPixelFormats,
		SupportedFramerates:     mergedMeta.SupportedFramerates,
		SupportedHWDevices:      mergedMeta.SupportedHWDevices,
		SupportedSampleRates:    mergedMeta.SupportedSampleRates,
		SupportedSampleFormats:  mergedMeta.SupportedSampleFormats,
		SupportedChannelLayouts: mergedMeta.SupportedChannelLayouts,
		MuxerDefaults:           mergedMeta.MuxerDefaults,
		Options:                 options,
		Raw:                     rawMerged,
		CacheHit:                cacheHit,
		Warnings:                warnings,
	}.Normalize()
	return data, nil
}

func collectHelpOptionSections(found bool, opts []model.HelpOption) map[string]struct{} {
	sections := make(map[string]struct{})
	if !found {
		return sections
	}
	for _, opt := range opts {
		if s := strings.TrimSpace(opt.Section); s != "" {
			sections[s] = struct{}{}
		}
	}
	return sections
}

type formatHelpMergeState struct {
	summaryParts *[]string
	caps         *[]string
	options      *[]model.HelpOption
	rawParts     *[]string
}

func mergeFormatSideHelp(
	roleLower, roleTitle, name, topic string,
	side model.CapabilityHelpData,
	otherSections map[string]struct{},
	out *formatHelpMergeState,
) {
	if s := strings.TrimSpace(side.Summary); s != "" {
		*out.summaryParts = append(*out.summaryParts, s)
	} else {
		*out.summaryParts = append(*out.summaryParts, roleTitle+" "+name)
	}
	for _, capLine := range side.Capabilities {
		*out.caps = append(*out.caps, "["+roleLower+"] "+capLine)
	}
	for _, opt := range side.Options {
		sec := strings.TrimSpace(opt.Section)
		if sec == "" {
			sec = roleTitle + " " + name + " AVOptions"
		} else if _, dup := otherSections[sec]; dup {
			sec += " (" + roleLower + ")"
		}
		opt.Section = sec
		*out.options = append(*out.options, opt)
	}
	if r := strings.TrimSpace(side.Raw); r != "" {
		*out.rawParts = append(*out.rawParts, "# --- "+topic+" ---\n"+r)
	}
}

func (c *Collector) probeFormatMuxDemux(ctx context.Context, opts Options, muxName, demuxName string) (model.CapabilityHelpData, error, model.CapabilityHelpData, error, error) {
	var muxData, demuxData model.CapabilityHelpData
	var muxErr, demuxErr error
	if muxName != "" {
		muxData, muxErr = c.CollectHelp(ctx, opts, "muxer="+muxName)
		if muxErr != nil && isContextError(muxErr) {
			return model.CapabilityHelpData{}, nil, model.CapabilityHelpData{}, nil, muxErr
		}
	}
	if demuxName != "" {
		demuxData, demuxErr = c.CollectHelp(ctx, opts, "demuxer="+demuxName)
		if demuxErr != nil && isContextError(demuxErr) {
			return model.CapabilityHelpData{}, nil, model.CapabilityHelpData{}, nil, demuxErr
		}
	}
	if muxName != "" && demuxName != "" && muxErr != nil && demuxErr != nil {
		return model.CapabilityHelpData{}, nil, model.CapabilityHelpData{}, nil, muxErr
	}
	if muxName != "" && demuxName == "" && muxErr != nil {
		return model.CapabilityHelpData{}, nil, model.CapabilityHelpData{}, nil, muxErr
	}
	if muxName == "" && demuxName != "" && demuxErr != nil {
		return model.CapabilityHelpData{}, nil, model.CapabilityHelpData{}, nil, demuxErr
	}
	return muxData, muxErr, demuxData, demuxErr, nil
}

func isContextError(err error) bool {
	if err == nil {
		return false
	}
	if stderrors.Is(err, context.Canceled) || stderrors.Is(err, context.DeadlineExceeded) {
		return true
	}
	if typed, ok := apperrors.As(err); ok {
		return typed.Code == apperrors.E9004 || typed.Code == apperrors.E1006
	}
	return false
}

// extractTopLevelHelpSection slices out a top-level (column-0) help section
// whose header starts with lowerPrefix (e.g. "avformatcontext") from `ffmpeg -h full`.
func extractTopLevelHelpSection(raw, lowerPrefix string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var out []string
	capturing := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		isTopLevel := line != "" && line[0] != ' ' && line[0] != '\t'
		if !capturing {
			if isTopLevel && strings.HasPrefix(strings.ToLower(trimmed), lowerPrefix) {
				capturing = true
				out = append(out, line)
			}
			continue
		}
		if isTopLevel {
			break
		}
		out = append(out, line)
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
