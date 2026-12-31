package cli

import (
	"iter"
	"slices"
	"strings"

	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	urfave "github.com/urfave/cli/v3"
)

// FlagGroup represents a reusable, self-describing category of CLI flags.
// Concrete groups compose via FlagSet so commands declare capabilities by
// composition rather than duplicating raw []urfave.Flag slices.
type FlagGroup interface {
	GroupID() string
	Category() string
	Flags() iter.Seq[urfave.Flag]
}

// baseFlagGroup provides common identity, category stamping, and lazy
// flag instantiation so each command receives independent flag instances.
type baseFlagGroup struct {
	id       string
	category string
	factory  func() []urfave.Flag
}

func (g baseFlagGroup) GroupID() string  { return g.id }
func (g baseFlagGroup) Category() string { return g.category }

func (g baseFlagGroup) Flags() iter.Seq[urfave.Flag] {
	return func(yield func(urfave.Flag) bool) {
		for _, f := range g.factory() {
			stampFlagCategory(f, g.category)
			if !yield(f) {
				return
			}
		}
	}
}

// FlagSet composes FlagGroups and ad-hoc flags with exclusion and
// automatic primary-name deduplication.
type FlagSet struct {
	groups   []FlagGroup
	extras   []urfave.Flag
	excluded map[string]struct{}
}

// NewFlagSet creates a composable FlagSet from zero or more FlagGroups.
func NewFlagSet(groups ...FlagGroup) *FlagSet {
	return &FlagSet{
		groups: slices.Clone(groups),
	}
}

// With appends command-specific flags to the set.
func (fs *FlagSet) With(flags ...urfave.Flag) *FlagSet {
	fs.extras = append(fs.extras, flags...)
	return fs
}

// WithCategory stamps category on flags (when empty) and appends them to the set.
func (fs *FlagSet) WithCategory(category string, flags ...urfave.Flag) *FlagSet {
	for _, f := range flags {
		stampFlagCategory(f, category)
	}
	fs.extras = append(fs.extras, flags...)
	return fs
}

// Exclude omits flags whose primary name matches any of names.
func (fs *FlagSet) Exclude(names ...string) *FlagSet {
	if fs.excluded == nil {
		fs.excluded = make(map[string]struct{}, len(names))
	}
	for _, name := range names {
		fs.excluded[name] = struct{}{}
	}
	return fs
}

// All yields deduplicated, non-excluded flags in composition order.
func (fs *FlagSet) All() iter.Seq[urfave.Flag] {
	return func(yield func(urfave.Flag) bool) {
		seen := make(map[string]struct{}, 16)
		emit := func(f urfave.Flag) bool {
			name := primaryFlagName(f)
			if name != "" {
				if _, skip := fs.excluded[name]; skip {
					return true
				}
				if _, dup := seen[name]; dup {
					return true
				}
				seen[name] = struct{}{}
			}
			return yield(f)
		}
		for _, g := range fs.groups {
			for f := range g.Flags() {
				if !emit(f) {
					return
				}
			}
		}
		for _, f := range fs.extras {
			if !emit(f) {
				return
			}
		}
	}
}

// Build materializes the composed FlagSet into a deduplicated []urfave.Flag slice.
func (fs *FlagSet) Build() []urfave.Flag {
	return slices.Collect(fs.All())
}

// GlobalOutputFlags defines root-level v2 output, projection, filtering, and cache bypass flags.
func GlobalOutputFlags() FlagGroup {
	return baseFlagGroup{
		id:       "global-output",
		category: "Output & Filtering",
		factory: func() []urfave.Flag {
			return []urfave.Flag{
				&urfave.StringFlag{Name: "output-format", Usage: "output format: text (default human) | json|ndjson (compact machine JSON for jq, jid, fx, scripts & CI) | cbor|cbor-seq (binary); --where requires json|ndjson|cbor|cbor-seq"},
				&urfave.StringFlag{Name: "detail", Usage: "field richness level: compact|standard|full (default: compact; controls which fields are returned, distinct from --compact)"},
				&urfave.StringFlag{Name: "where", Usage: "[EXPERIMENTAL, LOCAL-ONLY] expr-lang predicate filter over structured output (json|ndjson|cbor|cbor-seq; for RPC use the request payload \"where\" field)"},
				&urfave.IntFlag{Name: "limit", Usage: "maximum items to return for list/stream outputs"},
				&urfave.StringFlag{Name: "cursor", Usage: "pagination cursor for list/stream outputs"},
				&urfave.StringFlag{Name: "output-file", Usage: "write local CLI output atomically to file (recommended for binary cbor/cbor-seq; local-only)"},
				&urfave.BoolFlag{Name: "no-cache", Usage: "bypass local probe and capability caches (do not read or write cache)"},
				&urfave.BoolFlag{Name: "compact", Usage: "text-only: strip blank lines & extra indentation for line-oriented text tools (rg, grep, awk, cut, head, less); no-op on json/ndjson/cbor (for jq/jid use --output-format json|ndjson)"},
				&urfave.BoolFlag{Name: "raw", Usage: "include raw FFmpeg output fields (omitted by default)"},
			}
		},
	}
}

// GlobalNetworkFlags defines root-level proxy and GitHub mirror acceleration flags.
func GlobalNetworkFlags() FlagGroup {
	return baseFlagGroup{
		id:       "global-network",
		category: "Network & Mirror",
		factory: func() []urfave.Flag {
			return []urfave.Flag{
				&urfave.StringFlag{Name: "proxy", Usage: "HTTP/HTTPS/SOCKS5 proxy URL (auto-detects OS system proxy on Windows/macOS and HTTP_PROXY/HTTPS_PROXY/ALL_PROXY on Linux)"},
				&urfave.StringFlag{Name: "github-mirror", Usage: "GitHub download acceleration: auto (default: direct + dynamic mirror pool), fast (probe mirror pool first), off, or https:// mirror URL(s)"},
			}
		},
	}
}

// GlobalLoggingFlags defines root-level logging and detailed usage guide flags.
func GlobalLoggingFlags() FlagGroup {
	return baseFlagGroup{
		id:       "global-logging",
		category: "Logging & Help",
		factory: func() []urfave.Flag {
			return []urfave.Flag{
				&urfave.StringFlag{Name: "log-level", Usage: "error|warn|info|debug|trace"},
				&urfave.BoolFlag{Name: "quiet", Usage: "only log errors"},
				&urfave.BoolFlag{Name: "in-detail-usage", Aliases: []string{"usage"}, Usage: "print the detailed usage guide (global, or scoped to a top-level command)"},
			}
		},
	}
}

// TargetSelectFlags defines the focused FFmpeg target-selection flags shared by
// validate, capabilities, and preflight.
func TargetSelectFlags(idUsage string) FlagGroup {
	if strings.TrimSpace(idUsage) == "" {
		idUsage = "target a previously detected installation id"
	}
	return baseFlagGroup{
		id:       "target-select",
		category: "Target Selection",
		factory: func() []urfave.Flag {
			return []urfave.Flag{
				&urfave.StringFlag{Name: "dir", Usage: "explicit FFmpeg trio directory or executable path"},
				&urfave.StringFlag{Name: "ffmpeg", Usage: "explicit ffmpeg executable path (alternative to --dir)"},
				&urfave.StringFlag{Name: "installation-id", Usage: idUsage},
				&urfave.StringFlag{Name: "probe-timeout", Value: "5", Usage: "per-process probe timeout in seconds"},
			}
		},
	}
}

// DiscoverySourceFlags controls which default auto-discovery sources are skipped.
func DiscoverySourceFlags() FlagGroup {
	return baseFlagGroup{
		id:       "discovery-sources",
		category: "Discovery Sources",
		factory: func() []urfave.Flag {
			return []urfave.Flag{
				&urfave.BoolFlag{Name: "no-path", Usage: "skip PATH discovery"},
				&urfave.BoolFlag{Name: "no-env", Usage: "skip environment variable discovery"},
				&urfave.BoolFlag{Name: "no-common", Usage: "skip common directory discovery"},
				&urfave.BoolFlag{Name: "no-managed", Usage: "skip OneMoreFFmpeg managed installation discovery"},
				&urfave.BoolFlag{Name: "isolated", Usage: "portable isolation mode: skip host ONE_MORE_FFMPEG_DIR/FFMPEG_DIR and OS common directories (also enabled by OMF_ISOLATED=1)"},
			}
		},
	}
}

// DeepScanFlags defines heavy filesystem-scanning flags exclusive to `detect`.
func DeepScanFlags() FlagGroup {
	return baseFlagGroup{
		id:       "deep-scan",
		category: "Deep Filesystem Scan",
		factory: func() []urfave.Flag {
			return []urfave.Flag{
				&urfave.BoolFlag{Name: "recursive", Usage: "recursively scan --dir for ffmpeg-like binaries"},
				&urfave.BoolFlag{Name: "scan", Usage: "explicitly scan configured/default roots"},
				&urfave.StringFlag{Name: "roots", Usage: "comma-separated scan roots; requires --scan"},
				&urfave.StringFlag{Name: "max-depth", Value: "8", Usage: "maximum scan depth"},
				&urfave.StringFlag{Name: "max-files", Value: "200000", Usage: "maximum files visited per scan"},
				&urfave.StringFlag{Name: "timeout", Value: "10", Usage: "discovery/scan budget in seconds (detect only requires >= --probe-timeout)"},
				&urfave.BoolFlag{Name: "include-removable", Usage: "include removable Windows drives in default roots (requires --scan)"},
				&urfave.BoolFlag{Name: "include-network", Usage: "include network Windows drives in default roots (requires --scan)"},
				&urfave.BoolFlag{Name: "no-validate", Usage: "skip running ffmpeg validation commands"},
			}
		},
	}
}

// CacheControlFlags defines local capability/preflight cache overrides.
// Note: --no-cache is intentionally omitted here because it is a global flag
// in GlobalOutputFlags and inherited across all commands.
func CacheControlFlags() FlagGroup {
	return baseFlagGroup{
		id:       "cache-control",
		category: "Cache Control",
		factory: func() []urfave.Flag {
			return []urfave.Flag{
				&urfave.StringFlag{Name: "cache-dir", Usage: "capability cache directory"},
				&urfave.BoolFlag{Name: "refresh", Usage: "ignore existing capability cache"},
			}
		},
	}
}

// CapabilityRootExtraFlags defines flags exclusive to the top-level `capabilities` command.
func CapabilityRootExtraFlags() FlagGroup {
	return baseFlagGroup{
		id:       "capabilities-root",
		category: "Query Mode",
		factory: func() []urfave.Flag {
			return []urfave.Flag{
				&urfave.StringFlag{Name: "help-topic", Usage: "query only one FFmpeg help topic: basic|common|long|full|formats|format=<name>|decoder=<name>|encoder=<name>|filter=<name>|muxer=<name>|demuxer=<name>|bsf=<name>|protocol=<name>|common-args=-<arg>|common-args=[-<arg1>|-<arg2>]"},
				&urfave.StringFlag{Name: "only", Usage: "run and output only one list: " + strings.Join(appcaps.CapabilityKinds(), "|")},
			}
		},
	}
}

// CapabilityFilterFlags defines text/flag filtering flags for capability lists.
func CapabilityFilterFlags(matchUsage string) FlagGroup {
	if strings.TrimSpace(matchUsage) == "" {
		matchUsage = "filter entries by case-insensitive substring (name or description)"
	}
	return baseFlagGroup{
		id:       "capabilities-filter",
		category: "Filtering",
		factory: func() []urfave.Flag {
			return []urfave.Flag{
				&urfave.StringFlag{Name: "match", Usage: matchUsage},
				&urfave.StringFlag{Name: "flags", Usage: "filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)"},
			}
		},
	}
}

func primaryFlagName(f urfave.Flag) string {
	if f == nil {
		return ""
	}
	names := f.Names()
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func stampFlagCategory(f urfave.Flag, category string) {
	if category == "" || f == nil {
		return
	}
	switch typed := f.(type) {
	case *urfave.StringFlag:
		if typed.Category == "" {
			typed.Category = category
		}
	case *urfave.BoolFlag:
		if typed.Category == "" {
			typed.Category = category
		}
	case *urfave.IntFlag:
		if typed.Category == "" {
			typed.Category = category
		}
	case *urfave.Int64Flag:
		if typed.Category == "" {
			typed.Category = category
		}
	case *urfave.Float64Flag:
		if typed.Category == "" {
			typed.Category = category
		}
	case *urfave.StringSliceFlag:
		if typed.Category == "" {
			typed.Category = category
		}
	case *urfave.DurationFlag:
		if typed.Category == "" {
			typed.Category = category
		}
	}
}
