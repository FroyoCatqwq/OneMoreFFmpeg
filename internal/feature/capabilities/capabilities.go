// Package capabilities runs FFmpeg information commands and parses their output.
package capabilities

import (
	"context"
	stderrors "errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

const (
	shortTimeout     = 5 * time.Second
	listTimeout      = 15 * time.Second
	maxOutput        = 8 << 20
	defaultParallel  = 4
	defaultWaitDelay = 500 * time.Millisecond
	commandSpecVer   = "capability-commands-v9"
)

var topicNamePattern = regexp.MustCompile(`^[A-Za-z0-9._+,-]+$`)

type Options struct {
	Installation model.Installation
	HelpTopic    string
	Refresh      bool
	NoCache      bool
	CacheDir     string
	// CommandTimeout overrides every per-command timeout when > 0.
	// The zero value keeps the per-kind defaults (5s help/version, 15s lists).
	CommandTimeout time.Duration
}

type commandSpec struct {
	Key     string
	Args    []string
	Timeout time.Duration
	Kind    string
}

type Collector struct {
	Runner ffexec.Runner
	// MaxParallel bounds concurrent FFmpeg processes; values <= 0 mean
	// defaultParallel.
	MaxParallel int
}

func New() *Collector {
	return &Collector{
		Runner: ffexec.Runner{
			Timeout:        listTimeout,
			WaitDelay:      500 * time.Millisecond,
			MaxOutputBytes: maxOutput,
		},
		MaxParallel: defaultParallel,
	}
}

// NormalizeHelpTopic normalizes friendly help-topic aliases (such as "common"
// -> "basic", "format" -> "formats", "formats=<name>" -> "format=<name>")
// while preserving `<kind>=<name>` component name casing.
func NormalizeHelpTopic(topic string) string {
	trimmed := strings.TrimSpace(topic)
	switch strings.ToLower(trimmed) {
	case "basic", "common":
		return "basic"
	case "long":
		return "long"
	case "full":
		return "full"
	case "formats", "format":
		return "formats"
	}
	if kind, name, ok := strings.Cut(trimmed, "="); ok {
		k := strings.ToLower(strings.TrimSpace(kind))
		n := strings.TrimSpace(name)
		switch k {
		case "format", "formats":
			return "format=" + n
		}
	}
	return trimmed
}

func ValidateHelpTopic(topic string) error {
	normalized := NormalizeHelpTopic(topic)
	if normalized == "full" || normalized == "long" || normalized == "basic" || normalized == "formats" {
		return nil
	}
	if strings.EqualFold(normalized, "common-args") {
		return apperrors.New(apperrors.E2005,
			"common-args requires a specific FFmpeg argument starting with '-' (e.g. common-args=-bufsize)")
	}
	kind, name, ok := strings.Cut(normalized, "=")
	if !ok || name == "" {
		return apperrors.New(apperrors.E2005, "invalid help topic")
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "common-args":
		if _, err := ParseCommonArgQueries(name); err != nil {
			return apperrors.New(apperrors.E2005, "invalid common-args help topic").WithCause(err.Error())
		}
		return nil
	case "decoder", "encoder", "filter", "format", "muxer", "demuxer", "bsf", "protocol":
	default:
		return apperrors.New(apperrors.E2005, "invalid help topic kind")
	}
	if !topicNamePattern.MatchString(name) {
		return apperrors.New(apperrors.E2005, "invalid help topic name")
	}
	return nil
}

func helpCommandSpec(topic string) commandSpec {
	topic = NormalizeHelpTopic(topic)
	if topic == "basic" {
		return commandSpec{
			Key:     "-h basic",
			Args:    []string{"-hide_banner", "-h"},
			Timeout: shortTimeout,
			Kind:    "help",
		}
	}
	if topic == "formats" {
		return commandSpec{
			Key:     "-h full",
			Args:    []string{"-hide_banner", "-h", "full"},
			Timeout: listTimeout,
			Kind:    "help",
		}
	}
	if kind, name, ok := strings.Cut(topic, "="); ok && kind == "format" && name != "" {
		return commandSpec{
			Key:     "-h muxer=" + name,
			Args:    []string{"-hide_banner", "-h", "muxer=" + name},
			Timeout: shortTimeout,
			Kind:    "help",
		}
	}
	timeout := shortTimeout
	if topic == "full" {
		timeout = listTimeout
	}
	return commandSpec{
		Key:     "-h " + topic,
		Args:    []string{"-hide_banner", "-h", topic},
		Timeout: timeout,
		Kind:    "help",
	}
}

func commandSpecs(topic string) []commandSpec {
	return []commandSpec{
		{Key: "-L", Args: []string{"-hide_banner", "-L"}, Timeout: shortTimeout, Kind: "license"},
		{Key: "-license", Args: []string{"-hide_banner", "-license"}, Timeout: shortTimeout, Kind: "license"},
		helpCommandSpec(topic),
		{Key: "-version", Args: []string{"-hide_banner", "-version"}, Timeout: shortTimeout, Kind: "version"},
		{Key: "-formats", Args: []string{"-hide_banner", "-formats"}, Timeout: listTimeout, Kind: "formats"},
		{Key: "-muxers", Args: []string{"-hide_banner", "-muxers"}, Timeout: listTimeout, Kind: "muxers"},
		{Key: "-demuxers", Args: []string{"-hide_banner", "-demuxers"}, Timeout: listTimeout, Kind: "demuxers"},
		{Key: "-devices", Args: []string{"-hide_banner", "-devices"}, Timeout: listTimeout, Kind: "devices"},
		{Key: "-decoders", Args: []string{"-hide_banner", "-decoders"}, Timeout: listTimeout, Kind: "decoders"},
		{Key: "-encoders", Args: []string{"-hide_banner", "-encoders"}, Timeout: listTimeout, Kind: "encoders"},
		{Key: "-codecs", Args: []string{"-hide_banner", "-codecs"}, Timeout: listTimeout, Kind: "codecs"},
		{Key: "-filters", Args: []string{"-hide_banner", "-filters"}, Timeout: listTimeout, Kind: "filters"},
		{Key: "-hwaccels", Args: []string{"-hide_banner", "-hwaccels"}, Timeout: shortTimeout, Kind: "hwaccels"},
		{Key: "-protocols", Args: []string{"-hide_banner", "-protocols"}, Timeout: listTimeout, Kind: "protocols"},
		{Key: "-bsfs", Args: []string{"-hide_banner", "-bsfs"}, Timeout: listTimeout, Kind: "bsfs"},
		{Key: "-pix_fmts", Args: []string{"-hide_banner", "-pix_fmts"}, Timeout: listTimeout, Kind: "pixel_formats"},
		{Key: "-layouts", Args: []string{"-hide_banner", "-layouts"}, Timeout: listTimeout, Kind: "channel_layouts"},
		{Key: "-sample_fmts", Args: []string{"-hide_banner", "-sample_fmts"}, Timeout: listTimeout, Kind: "sample_formats"},
		{Key: "-buildconf", Args: []string{"-buildconf"}, Timeout: shortTimeout, Kind: "buildconf"},
	}
}

func CommandKeys(topic string) []string {
	return model.CapabilityCommandKeys(topic)
}

func (c *Collector) Collect(ctx context.Context, opts Options) (model.CapabilitySet, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	logger := logging.FromContext(ctx)
	if opts.HelpTopic == "" {
		opts.HelpTopic = "full"
	}
	opts.HelpTopic = NormalizeHelpTopic(opts.HelpTopic)
	if err := ValidateHelpTopic(opts.HelpTopic); err != nil {
		return model.CapabilitySet{}, err
	}
	if opts.Installation.FFmpeg == "" {
		return model.CapabilitySet{}, apperrors.New(apperrors.E1002, "ffmpeg executable is required")
	}
	fi, err := os.Stat(opts.Installation.FFmpeg)
	if err != nil || fi.IsDir() {
		return model.CapabilitySet{}, apperrors.New(apperrors.E1002, "ffmpeg executable not found")
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 == 0 {
		return model.CapabilitySet{}, apperrors.New(apperrors.E1005, "ffmpeg is not executable")
	}

	specs := commandSpecs(opts.HelpTopic)
	fingerprint := c.capabilityFingerprint(opts.Installation, opts.HelpTopic, specs, opts.CommandTimeout)
	logger.Debug("capability fingerprint", "topic", opts.HelpTopic, "fingerprint", fingerprint)

	warnings := []model.Warning{}
	if opts.Installation.FFplay == "" {
		warnings = append(warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
	}

	// --no-cache must stay usable even when no data root can be resolved,
	// so the cache directory is only computed when the cache will be touched.
	cacheDir := ""
	if !opts.NoCache {
		var err error
		cacheDir, err = resolveCacheDir(opts.CacheDir)
		if err != nil {
			return model.CapabilitySet{}, err
		}
	}

	var cacheReadWarnings []model.Warning
	if !opts.NoCache && !opts.Refresh {
		cached, ok, cacheWarnings := readCache(cacheDir, fingerprint, specs, opts.HelpTopic, opts.Installation.ID)
		cacheReadWarnings = cacheWarnings
		if ok {
			logger.Debug("capability cache hit", "dir", cacheDir, "fingerprint", fingerprint)
			cached.CacheHit = true
			for _, spec := range specs {
				if entry, exists := cached.Commands[spec.Key]; exists {
					entry.CommandLine = ffexec.FormatCommand(opts.Installation.FFmpeg, spec.Args)
					cached.Commands[spec.Key] = entry
				}
			}
			if opts.Installation.FFplay == "" {
				cached.Warnings = ensureWarning(cached.Warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
			}
			cached.Warnings = mergeWarnings(cached.Warnings, warnings)
			cached.Warnings = mergeWarnings(cached.Warnings, cacheReadWarnings)
			return cached, nil
		}
	}

	set := newCapabilitySet(opts.Installation, fingerprint)
	results, raw, runWarnings, runErr := c.runCommands(ctx, opts.Installation, specs, opts.CommandTimeout)
	if runErr != nil {
		return model.CapabilitySet{}, runErr
	}
	warnings = mergeWarnings(warnings, runWarnings)
	c.buildSet(&set, specs, results, raw, opts)
	set.Warnings = mergeWarnings(set.Warnings, warnings)

	if err := ctx.Err(); err != nil {
		if stderrors.Is(err, context.DeadlineExceeded) {
			return model.CapabilitySet{}, apperrors.New(apperrors.E1006, "capability collection timed out").WithCause(err.Error())
		}
		return model.CapabilitySet{}, apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
	}

	if failed := failedCommandCount(set.Commands); failed > 0 && failed == len(specs) {
		return model.CapabilitySet{}, apperrors.New(apperrors.E2001, "all capability commands failed").WithDetails(map[string]any{
			"installation_id": opts.Installation.ID,
			"ffmpeg":          opts.Installation.FFmpeg,
			"commands":        failed,
		})
	}

	if !opts.NoCache && isCacheableSet(specs, set.Commands) {
		if writeWarning := writeCache(cacheDir, fingerprint, set); writeWarning != nil {
			set.Warnings = ensureWarning(set.Warnings, *writeWarning)
		}
	}
	set.Warnings = mergeWarnings(set.Warnings, cacheReadWarnings)
	return set, nil
}

func isCacheableSet(specs []commandSpec, commands map[string]model.CapabilityCommand) bool {
	for _, spec := range specs {
		cmd, ok := commands[spec.Key]
		if !ok {
			return false
		}
		if cmd.OK {
			continue
		}
		if spec.Kind == "help" && strings.Contains(strings.ToLower(cmd.Error), "help topic not found") {
			continue
		}
		return false
	}
	return true
}

func failedCommandCount(commands map[string]model.CapabilityCommand) int {
	failed := 0
	for _, cmd := range commands {
		if !cmd.OK {
			failed++
		}
	}
	return failed
}

func (c *Collector) runCommands(ctx context.Context, installation model.Installation, specs []commandSpec, commandTimeout time.Duration) (map[string]model.CapabilityCommand, map[string]ffexec.Result, []model.Warning, error) {
	results := map[string]model.CapabilityCommand{}
	raw := map[string]ffexec.Result{}
	warnings := []model.Warning{}
	var mu sync.Mutex
	var panicErr error
	var group errgroup.Group
	limit := c.MaxParallel
	if limit <= 0 {
		limit = defaultParallel
	}
	group.SetLimit(limit)

	for _, spec := range specs {
		group.Go(func() error {
			defer func() {
				if recovered := recover(); recovered != nil {
					mu.Lock()
					if panicErr == nil {
						// Only the panic type is safe on the wire; payloads may carry paths or tokens.
						panicErr = apperrors.New(apperrors.E9002, "panic recovered during capability collection").WithCause(fmt.Sprintf("panic of type %T", recovered)).WithDetails(map[string]any{"command": spec.Key})
					}
					mu.Unlock()
				}
			}()
			cmd, result, warn := c.runOne(ctx, installation, spec, commandTimeout)
			mu.Lock()
			results[spec.Key] = cmd
			raw[spec.Key] = result
			for _, item := range warn {
				warnings = ensureWarning(warnings, item)
			}
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()
	return results, raw, warnings, panicErr
}

func (c *Collector) runOne(ctx context.Context, installation model.Installation, spec commandSpec, commandTimeout time.Duration) (model.CapabilityCommand, ffexec.Result, []model.Warning) {
	runner := c.Runner
	runner.Timeout = spec.Timeout
	if commandTimeout > 0 {
		runner.Timeout = commandTimeout
	}
	if runner.WaitDelay <= 0 {
		runner.WaitDelay = defaultWaitDelay
	}
	if runner.MaxOutputBytes <= 0 {
		runner.MaxOutputBytes = maxOutput
	}
	result, runErr := runner.Run(ctx, installation.FFmpeg, spec.Args...)
	cmd := model.CapabilityCommand{
		OK:            runErr == nil && result.ExitCode == 0,
		ExitCode:      result.ExitCode,
		CommandLine:   ffexec.FormatCommand(installation.FFmpeg, spec.Args),
		StdoutSHA256:  result.StdoutSHA256,
		StderrSHA256:  result.StderrSHA256,
		DurationMs:    result.DurationMs,
		StdoutBytes:   result.StdoutTotalBytes,
		StderrBytes:   result.StderrTotalBytes,
		Truncated:     result.Truncated,
		StderrSummary: stderrSummary(result.Stderr),
	}
	if runErr != nil {
		cmd.Error = runErr.Error()
	} else if result.ExitCode != 0 {
		cmd.Error = fmt.Sprintf("command exited with code %d", result.ExitCode)
	}
	if spec.Kind == "help" && cmd.OK && helpTopicMissing(result.Stdout, result.Stderr) {
		cmd.OK = false
		cmd.Error = "help topic not found"
	}
	warnings := []model.Warning{}
	if !cmd.OK {
		message := "capability command failed"
		if spec.Kind == "help" && cmd.Error == "help topic not found" {
			message = "help topic not found"
		}
		warnings = append(warnings, newWarning(apperrors.W1002, message, map[string]any{"command": spec.Key, "error": cmd.Error}))
	}
	if cmd.Truncated {
		stream := "stdout"
		if !result.StdoutTruncated && result.StderrTruncated {
			stream = "stderr"
		}
		warnings = append(warnings, newWarning(apperrors.W1002, "capability "+stream+" truncated", map[string]any{"command": spec.Key}))
	}
	return cmd, result, warnings
}

func (c *Collector) buildSet(set *model.CapabilitySet, specs []commandSpec, results map[string]model.CapabilityCommand, raw map[string]ffexec.Result, opts Options) {
	set.Commands = results
	if results["-version"].OK {
		set.Version = parseVersion(raw["-version"].Stdout)
	}
	primaryLicense, fallbackLicense := "", ""
	if results["-L"].OK {
		primaryLicense = raw["-L"].Stdout
	}
	if results["-license"].OK {
		fallbackLicense = raw["-license"].Stdout
	}
	set.License = parseLicense(primaryLicense, fallbackLicense)

	for _, spec := range specs {
		result := raw[spec.Key]
		cmd := results[spec.Key]
		switch spec.Kind {
		case "help":
			summary, caps, options := parseHelpTopic(result.Stdout)
			meta := parseHelpStructuredMeta(caps)
			set.Help[opts.HelpTopic] = model.HelpInfo{
				Topic:                   opts.HelpTopic,
				DocsURL:                 DocsURLForTopic(opts.HelpTopic),
				Raw:                     result.Stdout,
				StdoutSHA256:            result.StdoutSHA256,
				Found:                   cmd.OK,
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
			}
			continue
		case "license", "version":
			continue
		}
		if !cmd.OK {
			assignCapabilityList(set, spec.Kind, []model.CapabilityEntry{})
			continue
		}
		entries, unknown := parseList(spec.Kind, result.Stdout)
		assignCapabilityList(set, spec.Kind, entries)
		if unknown > 0 {
			set.Warnings = ensureWarning(set.Warnings, newWarning(apperrors.W1002, "unparsed capability lines", map[string]any{"command": spec.Key, "count": unknown}))
		}
	}
}

func assignCapabilityList(set *model.CapabilitySet, kind string, entries []model.CapabilityEntry) {
	switch kind {
	case "formats":
		set.Formats = entries
	case "muxers":
		set.Muxers = entries
	case "demuxers":
		set.Demuxers = entries
	case "devices":
		set.Devices = entries
	case "decoders":
		set.Decoders = entries
	case "encoders":
		set.Encoders = entries
	case "codecs":
		set.Codecs = entries
	case "filters":
		set.Filters = entries
	case "hwaccels":
		set.HWAccels = entries
	case "protocols":
		set.Protocols = entries
	case "bsfs":
		set.BSFs = entries
	case "pixel_formats":
		set.PixelFormats = entries
	case "channel_layouts":
		set.ChannelLayouts = entries
	case "sample_formats":
		set.SampleFormats = entries
	case "buildconf":
		set.BuildConf = entries
	}
}

func newCapabilitySet(installation model.Installation, fingerprint string) model.CapabilitySet {
	return model.CapabilitySet{
		Schema:                  model.CapabilitiesSchema,
		InstallationID:          installation.ID,
		Fingerprint:             fingerprint,
		InstallationFingerprint: installation.Fingerprint,
		CreatedAt:               time.Now().UTC().Format(time.RFC3339),
		Commands:                map[string]model.CapabilityCommand{},
		Help:                    map[string]model.HelpInfo{},
		Formats:                 []model.CapabilityEntry{},
		Muxers:                  []model.CapabilityEntry{},
		Demuxers:                []model.CapabilityEntry{},
		Devices:                 []model.CapabilityEntry{},
		Decoders:                []model.CapabilityEntry{},
		Encoders:                []model.CapabilityEntry{},
		Codecs:                  []model.CapabilityEntry{},
		Filters:                 []model.CapabilityEntry{},
		HWAccels:                []model.CapabilityEntry{},
		Protocols:               []model.CapabilityEntry{},
		BSFs:                    []model.CapabilityEntry{},
		PixelFormats:            []model.CapabilityEntry{},
		ChannelLayouts:          []model.CapabilityEntry{},
		SampleFormats:           []model.CapabilityEntry{},
		BuildConf:               []model.CapabilityEntry{},
		Warnings:                []model.Warning{},
	}
}

// capabilityFingerprint bounds the inputs that can change the cached content.
// The effective per-command timeout and output limit are part of the key: a
// short --probe-timeout produces truncated/failed commands and must not be
// served later as if it were a full collection.
func (c *Collector) capabilityFingerprint(installation model.Installation, topic string, specs []commandSpec, commandTimeout time.Duration) string {
	maxOutputBytes := c.Runner.MaxOutputBytes
	if maxOutputBytes <= 0 {
		maxOutputBytes = maxOutput
	}
	waitDelay := c.Runner.WaitDelay
	if waitDelay <= 0 {
		waitDelay = defaultWaitDelay
	}
	timeout := "defaults"
	if commandTimeout > 0 {
		timeout = commandTimeout.String()
	}
	parts := []string{
		model.CapabilitiesSchema,
		"schema-version=" + commandSpecVer,
		"os=" + runtime.GOOS,
		"arch=" + runtime.GOARCH,
		"installation_id=" + installation.ID,
		"installation_fingerprint=" + installation.Fingerprint,
		"version=" + installation.Version,
		"version_stdout_sha256=" + installation.VersionStdoutSHA256,
		"license_stdout_sha256=" + installation.LicenseStdoutSHA256,
		"help_topic=" + topic,
		"command_timeout=" + timeout,
		"max_output_bytes=" + fmt.Sprint(maxOutputBytes),
		"wait_delay=" + waitDelay.String(),
	}
	for _, key := range slices.Sorted(maps.Keys(installation.BinarySHA)) {
		parts = append(parts, "binary_sha256["+key+"]="+installation.BinarySHA[key])
	}
	specKeys := make([]string, 0, len(specs))
	for _, spec := range specs {
		specKeys = append(specKeys, spec.Key)
	}
	parts = append(parts, "commands="+strings.Join(specKeys, "|"))
	return checksum.SumHex([]byte(strings.Join(parts, "\n")))
}
