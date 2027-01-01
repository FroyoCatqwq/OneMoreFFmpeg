// Package capabilities runs FFmpeg information commands and parses their output.
package capabilities

import (
	"regexp"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

const (
	shortTimeout     = 5 * time.Second
	listTimeout      = 15 * time.Second
	maxOutput        = 8 << 20
	defaultParallel  = 4
	defaultWaitDelay = 500 * time.Millisecond
	commandSpecVer   = "capability-commands-v10"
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

	setCache  *cache.Pool[string, model.CapabilitySet]
	listCache *cache.Pool[string, cachedListData]
	helpCache *cache.Pool[string, model.CapabilityHelpData]
}

func New() *Collector {
	return &Collector{
		Runner: ffexec.Runner{
			Timeout:        listTimeout,
			WaitDelay:      500 * time.Millisecond,
			MaxOutputBytes: maxOutput,
		},
		MaxParallel: defaultParallel,
		setCache:    cache.NewPool[string, model.CapabilitySet](cache.Options{MaxSize: 16}, 16),
		listCache:   cache.NewPool[string, cachedListData](cache.Options{MaxSize: 16}, 16),
		helpCache:   cache.NewPool[string, model.CapabilityHelpData](cache.Options{MaxSize: 32}, 16),
	}
}

// CacheStats returns the combined L1/disk hit and miss counters across all
// capability cache pools owned by this Collector.
func (c *Collector) CacheStats() cache.Stats {
	var total cache.Stats
	if c == nil {
		return total
	}
	if c.setCache != nil {
		st := c.setCache.Stats()
		total.MemHits += st.MemHits
		total.DiskHits += st.DiskHits
		total.Misses += st.Misses
	}
	if c.listCache != nil {
		st := c.listCache.Stats()
		total.MemHits += st.MemHits
		total.DiskHits += st.DiskHits
		total.Misses += st.Misses
	}
	if c.helpCache != nil {
		st := c.helpCache.Stats()
		total.MemHits += st.MemHits
		total.DiskHits += st.DiskHits
		total.Misses += st.Misses
	}
	return total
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
	if strings.HasPrefix(trimmed, "-") {
		if _, err := ParseCommonArgQueries(trimmed); err == nil {
			return "common-args=" + trimmed
		}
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
