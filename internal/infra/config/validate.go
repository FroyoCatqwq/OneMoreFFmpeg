package config

import (
	"math"
	"path/filepath"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

func (c Config) validate() error {
	if err := c.validateLog(); err != nil {
		return err
	}
	if err := c.validateNetwork(); err != nil {
		return err
	}
	if err := c.validateDownload(); err != nil {
		return err
	}
	if err := c.validateCache(); err != nil {
		return err
	}
	if err := c.validateCapabilities(); err != nil {
		return err
	}
	if err := c.validatePreflight(); err != nil {
		return err
	}
	return c.validateUpdate()
}

func (c Config) validateLog() error {
	switch c.Log.Level {
	case "error", "warn", "info", "debug", "trace":
	default:
		return apperrors.New(apperrors.E7005, "invalid log level")
	}
	switch c.Log.Color {
	case "auto", "always", "never":
	default:
		return apperrors.New(apperrors.E7005, "invalid color mode")
	}
	return nil
}

func (c Config) validateNetwork() error {
	if timeout, err := time.ParseDuration(c.Network.Timeout); err != nil || timeout <= 0 || timeout > 5*time.Minute {
		return apperrors.New(apperrors.E7005, "invalid network timeout")
	}
	if c.Network.MaxAttempts < 1 || c.Network.MaxAttempts > 10 {
		return apperrors.New(apperrors.E7005, "network max_attempts must be 1..10")
	}
	if !netpolicy.IsStrictURL(c.Network.GitHubAPI) {
		return apperrors.New(apperrors.E7005, "network github_api must be an https URL")
	}
	if _, err := netpolicy.ValidateProxyURL(c.Network.Proxy); err != nil {
		return err
	}
	if err := netpolicy.ValidateGitHubMirror(c.Network.GitHubMirror); err != nil {
		return err
	}
	return nil
}

func (c Config) validateDownload() error {
	if c.Download.MaxBytes <= 0 || c.Download.MaxBytes > 8<<30 {
		return apperrors.New(apperrors.E7005, "download max_bytes must be within 1..8589934592")
	}
	if c.Download.MaxRedirects < 0 || c.Download.MaxRedirects > 20 {
		return apperrors.New(apperrors.E7005, "download max_redirects must be 0..20")
	}
	if c.Download.Dir != "" && !filepath.IsAbs(c.Download.Dir) {
		return apperrors.New(apperrors.E7005, "download dir must be absolute")
	}
	if c.Download.MinSpeedKiB != nil && (*c.Download.MinSpeedKiB < 0 || *c.Download.MinSpeedKiB > 1048576) {
		return apperrors.New(apperrors.E7005, "download min_speed_kib must be within 0..1048576")
	}
	return nil
}

func (c Config) validateCache() error {
	if dir := strings.TrimSpace(c.Cache.Dir); dir != "" && !filepath.IsAbs(dir) {
		return apperrors.New(apperrors.E7005, "cache dir must be absolute")
	}
	return nil
}

func (c Config) validateCapabilities() error {
	if raw := strings.TrimSpace(c.Capabilities.ProbeTimeout); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < time.Second || d > 5*time.Minute {
			return apperrors.New(apperrors.E7005, "capabilities probe_timeout must be within 1s..5m")
		}
	}
	if c.Capabilities.Concurrency < 0 || c.Capabilities.Concurrency > 32 {
		return apperrors.New(apperrors.E7005, "capabilities concurrency must be 0..32")
	}
	return nil
}

func (c Config) validatePreflight() error {
	if raw := strings.TrimSpace(c.Preflight.Timeout); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < time.Second || d > 2*time.Minute {
			return apperrors.New(apperrors.E7005, "preflight timeout must be within 1s..2m")
		}
	}
	if c.Preflight.MaxParallel < 0 || c.Preflight.MaxParallel > 32 {
		return apperrors.New(apperrors.E7005, "preflight max_parallel must be 0..32")
	}
	switch strings.ToLower(strings.TrimSpace(c.Preflight.SubtitleMode)) {
	case "", "soft", "burn", "both", "none":
	default:
		return apperrors.New(apperrors.E7005, "preflight subtitle_mode must be soft, burn, both, or none")
	}
	switch strings.ToLower(strings.TrimSpace(c.Preflight.SubtitleFormat)) {
	case "", "auto", "srt", "ass", "vtt", "pgs", "dvdsub", "dvbsub":
	default:
		return apperrors.New(apperrors.E7005, "preflight subtitle_format must be auto, srt, ass, vtt, pgs, dvdsub, or dvbsub")
	}
	if c.Preflight.ChunkSizeMiB < 1 || c.Preflight.ChunkSizeMiB > 64 {
		return apperrors.New(apperrors.E7005, "preflight chunk_size_mib must be 1..64")
	}
	if err := validateNonNegativeFloat("preflight smb.max_rtt_ms", c.Preflight.SMB.MaxRTTMs); err != nil {
		return err
	}
	if err := validateNonNegativeFloat("preflight smb.max_jitter_ms", c.Preflight.SMB.MaxJitterMs); err != nil {
		return err
	}
	if err := validateNonNegativeFloat("preflight smb.min_mbps", c.Preflight.SMB.MinMBps); err != nil {
		return err
	}
	return nil
}

func (c Config) validateUpdate() error {
	switch strings.ToLower(strings.TrimSpace(c.Update.Channel)) {
	case "", "stable", "prerelease":
	default:
		return apperrors.New(apperrors.E7005, "update channel must be empty (auto), stable, or prerelease")
	}
	return nil
}

func validateNonNegativeFloat(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return apperrors.New(apperrors.E7005, name+" must be a finite number >= 0")
	}
	return nil
}
