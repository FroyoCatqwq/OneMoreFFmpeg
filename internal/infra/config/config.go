// Package config loads the strict TOML 1.1 config schema.
package config

const SchemaVersion = "onemoreffmpeg.config/v1"

// Config represents the strict onemoreffmpeg.config/v1 TOML schema.
// All v1.3 sections ([output], [cache], [capabilities], [preflight], [update])
// are optional so older v1 configs remain 100% backward compatible.
// Security-sensitive flags such as --allow-nonfree intentionally remain
// CLI-only and are never accepted via config.toml.
type Config struct {
	Schema       string             `toml:"schema"`
	Log          LogConfig          `toml:"log"`
	Output       OutputConfig       `toml:"output"`
	Network      NetworkConfig      `toml:"network"`
	Download     DownloadConfig     `toml:"download"`
	Cache        CacheConfig        `toml:"cache"`
	Capabilities CapabilitiesConfig `toml:"capabilities"`
	Preflight    PreflightConfig    `toml:"preflight"`
	Update       UpdateConfig       `toml:"update"`
}

type LogConfig struct {
	Level string `toml:"level"`
	JSON  bool   `toml:"json"`
	Color string `toml:"color"`
}

type OutputConfig struct {
	// Compact enables dense, grep-friendly human output by default (equivalent
	// to global --compact). CLI --compact overrides this setting.
	Compact bool `toml:"compact"`
}

type NetworkConfig struct {
	Timeout     string `toml:"timeout"`
	MaxAttempts int    `toml:"max_attempts"`
	GitHubAPI   string `toml:"github_api"`
	// Proxy is an optional http(s):// or socks5(h):// proxy URL. When empty,
	// HTTP_PROXY, HTTPS_PROXY, ALL_PROXY and NO_PROXY environment variables apply.
	Proxy string `toml:"proxy"`
	// GitHubMirror controls gh-proxy acceleration for public GitHub downloads:
	// "auto" (default: direct then gh-proxy fallback), "gh-proxy" (gh-proxy first),
	// "off" (direct only), or comma-separated https:// mirror prefixes.
	GitHubMirror string `toml:"github_mirror"`
	// CAPath is an optional PEM bundle for a private CA (custom-URL downloads).
	CAPath string `toml:"ca_path"`
	// HTTP3 controls opportunistic HTTP/3 (QUIC) with automatic HTTP/2 / HTTP/1.1
	// fallback. Defaults to true; OMF_DISABLE_HTTP3=1 always disables HTTP/3.
	HTTP3 *bool `toml:"http3"`
}

// HTTP3Enabled returns the effective HTTP/3 toggle (defaults to true when unset).
func (n NetworkConfig) HTTP3Enabled() bool {
	return BoolValue(n.HTTP3, true)
}

type DownloadConfig struct {
	MaxBytes     int64 `toml:"max_bytes"`
	MaxRedirects int   `toml:"max_redirects"`
	// Dir overrides the default downloads directory when non-empty.
	Dir string `toml:"dir"`
	// MinSpeedKiB sets the sustained minimum download speed in KiB/s before
	// switching to the next mirror (default 512; 0 disables slow-speed switching).
	MinSpeedKiB *int64 `toml:"min_speed_kib"`
}

// MinSpeedBytesPerSec returns the effective minimum download speed in bytes/s
// (-1 when explicitly disabled via 0, default 512 KiB/s when unset).
func (d DownloadConfig) MinSpeedBytesPerSec() int64 {
	if d.MinSpeedKiB == nil {
		return 512 * 1024
	}
	if *d.MinSpeedKiB <= 0 {
		return -1
	}
	return *d.MinSpeedKiB * 1024
}

type CacheConfig struct {
	// Dir overrides the default capability/preflight cache root when non-empty.
	Dir string `toml:"dir"`
	// Enabled controls capability & preflight disk caching (default: true).
	Enabled *bool `toml:"enabled"`
}

// IsEnabled returns whether disk caching is enabled (defaults to true).
func (c CacheConfig) IsEnabled() bool {
	return BoolValue(c.Enabled, true)
}

type CapabilitiesConfig struct {
	// ProbeTimeout overrides the default per-command FFmpeg probe timeout when
	// non-empty (e.g. "15s", range 1s..5m).
	ProbeTimeout string `toml:"probe_timeout"`
	// Concurrency caps concurrent workers for capabilities check-args (0 = auto,
	// range 0..32).
	Concurrency int `toml:"concurrency"`
}

type PreflightConfig struct {
	// Timeout overrides the per-probe FFmpeg execution timeout (default "8s",
	// range 1s..2m).
	Timeout string `toml:"timeout"`
	// MaxParallel caps concurrent preflight probes (0 = auto, range 0..32).
	MaxParallel int `toml:"max_parallel"`
	// VerifyPlay enables headless ffplay verification by default for preflight.
	VerifyPlay bool `toml:"verify_play"`
	// SubtitleMode sets default subtitle verification: soft | burn | both | none.
	SubtitleMode string `toml:"subtitle_mode"`
	// SubtitleFormat sets default synthetic subtitle fixture: auto | srt | ass | vtt | pgs | dvdsub | dvbsub.
	SubtitleFormat string `toml:"subtitle_format"`
	// ChunkSizeMiB sets chunked read size in MiB for SMB/large --input files (1..64, default 4).
	ChunkSizeMiB int `toml:"chunk_size_mib"`
	// NoHardware skips host hardware profiling before preflight probes when true.
	NoHardware bool `toml:"no_hardware"`
	// SMB configures pre-transfer SMB2/SMB3 network health thresholds.
	SMB PreflightSMBConfig `toml:"smb"`
}

type PreflightSMBConfig struct {
	// MaxRTTMs is the maximum allowed P95 probe latency in ms (default 150).
	MaxRTTMs float64 `toml:"max_rtt_ms"`
	// MaxJitterMs is the maximum allowed inter-sample jitter in ms (default 80).
	MaxJitterMs float64 `toml:"max_jitter_ms"`
	// MinMBps is the minimum required read throughput in MiB/s (default 5).
	MinMBps float64 `toml:"min_mbps"`
}

type UpdateConfig struct {
	// Channel selects the default self-update channel: "" (auto), "stable", or "prerelease".
	Channel string `toml:"channel"`
	// RefreshCompletions automatically refreshes installed shell completions after
	// `update --apply` (default: true).
	RefreshCompletions *bool `toml:"refresh_completions"`
}

// ShouldRefreshCompletions returns whether shell completions refresh after update --apply.
func (u UpdateConfig) ShouldRefreshCompletions() bool {
	return BoolValue(u.RefreshCompletions, true)
}

// BoolPtr returns a pointer to v for optional TOML boolean fields.
func BoolPtr(v bool) *bool { return &v }

func int64Ptr(v int64) *int64 { return &v }

// BoolValue dereferences p or returns fallback when p is nil.
func BoolValue(p *bool, fallback bool) bool {
	if p == nil {
		return fallback
	}
	return *p
}

func Default() Config {
	return Config{
		Schema: SchemaVersion,
		Log: LogConfig{
			Level: "info",
			JSON:  false,
			Color: "auto",
		},
		Output: OutputConfig{
			Compact: false,
		},
		Network: NetworkConfig{
			Timeout:      "30s",
			MaxAttempts:  3,
			GitHubAPI:    "https://api.github.com",
			Proxy:        "",
			GitHubMirror: "auto",
			HTTP3:        BoolPtr(true),
		},
		Download: DownloadConfig{
			MaxBytes:     512 << 20,
			MaxRedirects: 5,
			Dir:          "",
			MinSpeedKiB:  int64Ptr(512),
		},
		Cache: CacheConfig{
			Dir:     "",
			Enabled: BoolPtr(true),
		},
		Capabilities: CapabilitiesConfig{
			ProbeTimeout: "",
			Concurrency:  0,
		},
		Preflight: PreflightConfig{
			Timeout:        "8s",
			MaxParallel:    0,
			VerifyPlay:     false,
			SubtitleMode:   "soft",
			SubtitleFormat: "auto",
			ChunkSizeMiB:   4,
			NoHardware:     false,
			SMB: PreflightSMBConfig{
				MaxRTTMs:    150,
				MaxJitterMs: 80,
				MinMBps:     5,
			},
		},
		Update: UpdateConfig{
			Channel:            "",
			RefreshCompletions: BoolPtr(true),
		},
	}
}
