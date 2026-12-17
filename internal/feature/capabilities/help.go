package capabilities

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"os"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

// CollectHelp runs only `ffmpeg -h [topic]` and returns the parsed topic help.
// Unlike Collect, it never runs the full capability suite.
func (c *Collector) CollectHelp(ctx context.Context, opts Options, topic string) (model.CapabilityHelpData, error) {
	topic = NormalizeHelpTopic(topic)
	if topic == "" {
		return model.CapabilityHelpData{}, apperrors.New(apperrors.E2005, "help topic is required")
	}
	if err := ValidateHelpTopic(topic); err != nil {
		return model.CapabilityHelpData{}, err
	}
	if topic == "formats" {
		return c.collectFormatsOverviewHelp(ctx, opts)
	}
	if kind, argExpr, ok := strings.Cut(topic, "="); ok {
		switch strings.ToLower(strings.TrimSpace(kind)) {
		case "common-args":
			return c.CollectCommonArg(ctx, opts, argExpr, "")
		case "format", "formats":
			return c.collectFormatHelp(ctx, opts, strings.TrimSpace(argExpr))
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Installation.FFmpeg == "" {
		return model.CapabilityHelpData{}, apperrors.New(apperrors.E1002, "ffmpeg executable is required")
	}
	info, err := os.Stat(opts.Installation.FFmpeg)
	if err != nil || info.IsDir() {
		return model.CapabilityHelpData{}, apperrors.New(apperrors.E1002, "ffmpeg executable not found")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return model.CapabilityHelpData{}, apperrors.New(apperrors.E1005, "ffmpeg is not executable")
	}

	spec := helpCommandSpec(topic)
	fingerprint := c.capabilityFingerprint(opts.Installation, topic, []commandSpec{spec}, opts.CommandTimeout)
	cacheDir := ""
	cacheKey := "help-v2:" + topic + ":" + fingerprint
	warnings := []model.Warning{}
	var cacheReadWarnings []model.Warning

	if !opts.NoCache {
		var cacheErr error
		cacheDir, cacheErr = resolveCacheDir(opts.CacheDir)
		if cacheErr != nil {
			return model.CapabilityHelpData{}, cacheErr
		}
		if !opts.Refresh {
			if cached, ok, cacheWarnings := readHelpCache(cacheDir, cacheKey, topic, fingerprint, opts.Installation.ID); ok {
				cached.CacheHit = true
				cached.CommandLine = ffexec.FormatCommand(opts.Installation.FFmpeg, spec.Args)
				if opts.Installation.FFplay == "" {
					cached.Warnings = ensureWarning(cached.Warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
				}
				cached.Warnings = mergeWarnings(cached.Warnings, cacheWarnings)
				return cached.Normalize(), nil
			} else {
				cacheReadWarnings = cacheWarnings
			}
		}
	}

	commands, raw, runWarnings, runErr := c.runCommands(ctx, opts.Installation, []commandSpec{spec}, opts.CommandTimeout)
	warnings = mergeWarnings(warnings, runWarnings)
	if runErr != nil {
		return model.CapabilityHelpData{}, runErr
	}
	if err := ctx.Err(); err != nil {
		if stderrors.Is(err, context.DeadlineExceeded) {
			return model.CapabilityHelpData{}, apperrors.New(apperrors.E1006, "capability help collection timed out").WithCause(err.Error())
		}
		return model.CapabilityHelpData{}, apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
	}

	command := commands[spec.Key]
	notFound := !command.OK && strings.Contains(strings.ToLower(command.Error), "help topic not found")
	if !command.OK && !notFound {
		return model.CapabilityHelpData{}, apperrors.New(apperrors.E2001, "capability help command failed").WithDetails(map[string]any{
			"command": spec.Key,
			"error":   command.Error,
		})
	}

	if opts.Installation.FFplay == "" {
		warnings = ensureWarning(warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
	}

	stdout := raw[spec.Key].Stdout
	var summary string
	var caps []string
	var options []model.HelpOption
	var meta helpStructuredMeta
	if command.OK {
		summary, caps, options = parseHelpTopic(stdout)
		meta = parseHelpStructuredMeta(caps)
	}
	data := model.CapabilityHelpData{
		Schema:                  model.CapabilityHelpSchema,
		InstallationID:          opts.Installation.ID,
		Fingerprint:             fingerprint,
		Topic:                   topic,
		Command:                 strings.Join(spec.Args, " "),
		CommandLine:             ffexec.FormatCommand(opts.Installation.FFmpeg, spec.Args),
		DocsURL:                 DocsURLForTopic(topic),
		Found:                   command.OK,
		StdoutSHA256:            raw[spec.Key].StdoutSHA256,
		Summary:                 summary,
		Capabilities:            caps,
		SupportedPixelFormats:   meta.SupportedPixelFormats,
		SupportedFramerates:     meta.SupportedFramerates,
		SupportedHWDevices:      meta.SupportedHWDevices,
		SupportedSampleRates:    meta.SupportedSampleRates,
		SupportedSampleFormats:  meta.SupportedSampleFormats,
		SupportedChannelLayouts: meta.SupportedChannelLayouts,
		MuxerDefaults:           meta.MuxerDefaults,
		Options:                 options,
		Raw:                     stdout,
		Warnings:                warnings,
	}.Normalize()

	if cacheDir != "" {
		if warning := writeHelpCache(cacheDir, cacheKey, data); warning != nil {
			data.Warnings = ensureWarning(data.Warnings, *warning)
		}
	}
	data.Warnings = mergeWarnings(data.Warnings, cacheReadWarnings)
	return data, nil
}

func readHelpCache(cacheDir, cacheKey, topic, fingerprint, installationID string) (model.CapabilityHelpData, bool, []model.Warning) {
	store, err := cache.New[string, model.CapabilityHelpData](cache.Options{Dir: cacheDir, MaxSize: 32})
	if err != nil {
		return model.CapabilityHelpData{}, false, []model.Warning{newWarning(apperrors.W1003, "capability help cache store cannot be opened", map[string]any{"dir": cacheDir, "cause": err.Error()})}
	}
	cached, ok, err := store.GetErr(cacheKey)
	if err != nil {
		return model.CapabilityHelpData{}, false, []model.Warning{newWarning(apperrors.W1003, "capability help cache is unreadable", map[string]any{"dir": cacheDir, "cause": err.Error()})}
	}
	if !ok {
		return model.CapabilityHelpData{}, false, nil
	}
	if cached.Schema != model.CapabilityHelpSchema || cached.Topic != topic || cached.Fingerprint != fingerprint || cached.InstallationID != installationID {
		return model.CapabilityHelpData{}, false, []model.Warning{newWarning(apperrors.W1003, "capability help cache is stale or corrupt", map[string]any{"dir": cacheDir})}
	}
	return cached.Normalize(), true, nil
}

func writeHelpCache(cacheDir, cacheKey string, value model.CapabilityHelpData) *model.Warning {
	store, err := cache.New[string, model.CapabilityHelpData](cache.Options{Dir: cacheDir, MaxSize: 32})
	if err != nil {
		return new(newWarning(apperrors.W1007, "cannot write capability help cache", map[string]any{"dir": cacheDir, "cause": err.Error()}))
	}
	if err := store.Set(cacheKey, value); err != nil {
		return new(newWarning(apperrors.W1007, "cannot write capability help cache", map[string]any{"dir": cacheDir, "cause": err.Error()}))
	}
	return nil
}

// FilterHelpOptions narrows data.Options by case-insensitive substring match
// across option section, name, type, flags, description, and enum/flag values.
// When match is empty, data is returned normalized without setting TotalOptions.
func FilterHelpOptions(data model.CapabilityHelpData, match string) model.CapabilityHelpData {
	data = data.Normalize()
	match = strings.TrimSpace(match)
	if match == "" {
		return data
	}
	needle := strings.ToLower(match)
	filtered := make([]model.HelpOption, 0, len(data.Options))
	for _, opt := range data.Options {
		if helpOptionMatches(opt, needle) {
			filtered = append(filtered, opt)
		}
	}
	data.TotalOptions = len(data.Options)
	data.Match = match
	data.Options = filtered
	return data
}

func helpOptionMatches(opt model.HelpOption, needle string) bool {
	if strings.Contains(strings.ToLower(opt.Name), needle) ||
		strings.Contains(strings.ToLower(opt.Section), needle) ||
		strings.Contains(strings.ToLower(opt.Type), needle) ||
		strings.Contains(strings.ToLower(opt.Flags), needle) ||
		strings.Contains(strings.ToLower(opt.Description), needle) {
		return true
	}
	for _, val := range opt.Values {
		if strings.Contains(strings.ToLower(val.Name), needle) ||
			strings.Contains(strings.ToLower(val.Value), needle) ||
			strings.Contains(strings.ToLower(val.Flags), needle) ||
			strings.Contains(strings.ToLower(val.Description), needle) {
			return true
		}
	}
	return false
}

// collectFormatsOverviewHelp implements `topic formats` / `--help-topic formats`
// by reusing the cached `ffmpeg -hide_banner -h full` output and extracting the
// generic AVFormatContext AVOptions section (common muxer/demuxer options).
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
	muxSections := make(map[string]struct{})
	if muxFound {
		for _, opt := range muxData.Options {
			if s := strings.TrimSpace(opt.Section); s != "" {
				muxSections[s] = struct{}{}
			}
		}
	}
	demuxSections := make(map[string]struct{})
	if demuxFound {
		for _, opt := range demuxData.Options {
			if s := strings.TrimSpace(opt.Section); s != "" {
				demuxSections[s] = struct{}{}
			}
		}
	}

	if muxFound {
		if s := strings.TrimSpace(muxData.Summary); s != "" {
			summaryParts = append(summaryParts, s)
		} else {
			summaryParts = append(summaryParts, "Muxer "+muxName)
		}
		for _, capLine := range muxData.Capabilities {
			caps = append(caps, "[muxer] "+capLine)
		}
		for _, opt := range muxData.Options {
			sec := strings.TrimSpace(opt.Section)
			if sec == "" {
				sec = "Muxer " + muxName + " AVOptions"
			} else if _, dup := demuxSections[sec]; dup {
				sec += " (muxer)"
			}
			opt.Section = sec
			options = append(options, opt)
		}
		if r := strings.TrimSpace(muxData.Raw); r != "" {
			rawParts = append(rawParts, "# --- "+muxTopic+" ---\n"+r)
		}
	}
	if demuxFound {
		if s := strings.TrimSpace(demuxData.Summary); s != "" {
			summaryParts = append(summaryParts, s)
		} else {
			summaryParts = append(summaryParts, "Demuxer "+demuxName)
		}
		for _, capLine := range demuxData.Capabilities {
			caps = append(caps, "[demuxer] "+capLine)
		}
		for _, opt := range demuxData.Options {
			sec := strings.TrimSpace(opt.Section)
			if sec == "" {
				sec = "Demuxer " + demuxName + " AVOptions"
			} else if _, dup := muxSections[sec]; dup {
				sec += " (demuxer)"
			}
			opt.Section = sec
			options = append(options, opt)
		}
		if r := strings.TrimSpace(demuxData.Raw); r != "" {
			rawParts = append(rawParts, "# --- "+demuxTopic+" ---\n"+r)
		}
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
