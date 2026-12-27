package capabilities

import (
	"context"
	stderrors "errors"
	"os"
	"runtime"
	"slices"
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
			if cached, ok, cacheWarnings := c.readHelpCache(cacheDir, cacheKey, topic, fingerprint, opts.Installation.ID); ok {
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

	if cacheDir != "" && data.Found {
		if warning := c.writeHelpCache(cacheDir, cacheKey, data); warning != nil {
			data.Warnings = ensureWarning(data.Warnings, *warning)
		}
	}
	data.Warnings = mergeWarnings(data.Warnings, cacheReadWarnings)
	return data, nil
}

func (c *Collector) openHelpCache(cacheDir string) (*cache.Store[string, model.CapabilityHelpData], error) {
	if c != nil && c.helpCache != nil {
		return c.helpCache.Get(cacheDir)
	}
	return cache.New[string, model.CapabilityHelpData](cache.Options{Dir: cacheDir, MaxSize: 32})
}

func (c *Collector) readHelpCache(cacheDir, cacheKey, topic, fingerprint, installationID string) (model.CapabilityHelpData, bool, []model.Warning) {
	store, err := c.openHelpCache(cacheDir)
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
	cached = cloneHelpData(cached.Normalize())
	return cached, true, nil
}

func cloneHelpData(src model.CapabilityHelpData) model.CapabilityHelpData {
	src.Capabilities = slices.Clone(src.Capabilities)
	src.Options = slices.Clone(src.Options)
	src.MatchedScopes = slices.Clone(src.MatchedScopes)
	src.Queries = slices.Clone(src.Queries)
	src.Aliases = slices.Clone(src.Aliases)
	src.SupportedPixelFormats = slices.Clone(src.SupportedPixelFormats)
	src.SupportedFramerates = slices.Clone(src.SupportedFramerates)
	src.SupportedHWDevices = slices.Clone(src.SupportedHWDevices)
	src.SupportedSampleRates = slices.Clone(src.SupportedSampleRates)
	src.SupportedSampleFormats = slices.Clone(src.SupportedSampleFormats)
	src.SupportedChannelLayouts = slices.Clone(src.SupportedChannelLayouts)
	src.Warnings = slices.Clone(src.Warnings)
	return src
}

func (c *Collector) writeHelpCache(cacheDir, cacheKey string, value model.CapabilityHelpData) *model.Warning {
	store, err := c.openHelpCache(cacheDir)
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
