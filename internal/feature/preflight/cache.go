package preflight

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

const (
	// Fingerprint strength labels surfaced in PreflightData so callers know
	// whether input identity used a full content hash, sampled head/mid/tail
	// hash, metadata-only fallback, or parameter-only fingerprint (no --input).
	FingerprintStrengthParamsOnly    = "params_only"
	FingerprintStrengthFullSHA256    = "full_sha256"
	FingerprintStrengthSampledSHA256 = "sampled_sha256"
	FingerprintStrengthStatOnly      = "stat_only"

	smallInputFullHashMaxBytes int64 = 4 << 20  // 4 MiB: full SHA-256
	sampledInputChunkBytes     int64 = 64 << 10 // 64 KiB per head/mid/tail sample
)

func computePreflightFingerprint(opts Options, scope string, hw *model.HardwareData) string {
	fp, _ := computePreflightFingerprintWithStrength(opts, scope, hw)
	return fp
}

func computePreflightFingerprintWithStrength(opts Options, scope string, hw *model.HardwareData) (string, string) {
	strength := FingerprintStrengthParamsOnly
	parts := []string{
		model.PreflightSchema,
		"ver=" + preflightCacheVer,
		"os=" + runtime.GOOS,
		"arch=" + runtime.GOARCH,
		"inst=" + opts.Installation.ID,
		"inst_fp=" + opts.Installation.Fingerprint,
		"ver_sha=" + opts.Installation.VersionStdoutSHA256,
		"scope=" + scope,
		fmt.Sprintf("all=%t", opts.All),
		"media_types=" + strings.Join(normalizeMediaTypes(opts.MediaTypes), ","),
		"timeout=" + opts.Timeout.String(),
		"format=" + opts.Format,
		"subtitle_mode=" + normalizeSubtitleMode(opts.SubtitleMode),
		"subtitle_format=" + normalizeSubtitleFormat(opts.SubtitleFormat),
		fmt.Sprintf("verify_play=%t", opts.VerifyPlay),
		"input=" + strings.TrimSpace(opts.Input),
		"codec=" + opts.Codec,
		"codecs=" + strings.Join(opts.Codecs, ","),
		"decoders=" + strings.Join(opts.Decoders, ","),
		"hwaccels=" + strings.Join(opts.HWAccels, ","),
		"filters=" + strings.Join(opts.Filters, ","),
	}
	if rawIn := strings.TrimSpace(opts.Input); rawIn != "" {
		tag, inputStrength := fingerprintInputFile(rawIn)
		strength = inputStrength
		if tag != "" {
			parts = append(parts, tag)
		}
	}
	if hw != nil {
		parts = append(parts, "backends="+strings.Join(hw.CandidateBackends, ","))
		for _, g := range hw.GPUs {
			parts = append(parts, fmt.Sprintf("gpu=%s|%s|%s|%s", g.Vendor, g.Kind, g.Name, g.DriverVersion))
		}
		for _, rt := range hw.Runtimes {
			parts = append(parts, fmt.Sprintf("rt=%s|%t|%s", rt.Name, rt.Available, rt.Version))
		}
	}
	return checksum.SumHex([]byte(strings.Join(parts, "\n"))), strength
}

// fingerprintInputFile computes a tiered content fingerprint for --input:
//   - files <= 4 MiB: full SHA-256 (strength="full_sha256")
//   - files >  4 MiB: size + mtime + 64 KiB head/middle/tail SHA-256 (strength="sampled_sha256")
//   - unreadable fallback: size + mtime (strength="stat_only")
func fingerprintInputFile(path string) (string, string) {
	st, err := os.Stat(path)
	if err != nil {
		return "", FingerprintStrengthStatOnly
	}
	size := st.Size()
	mtime := st.ModTime().UnixNano()
	if st.IsDir() {
		return fmt.Sprintf("input_stat=%d|%d", size, mtime), FingerprintStrengthStatOnly
	}

	// #nosec G304 -- reads user-supplied media file header for preflight cache fingerprint
	f, err := os.Open(path)
	if err != nil {
		return fmt.Sprintf("input_stat=%d|%d", size, mtime), FingerprintStrengthStatOnly
	}
	defer f.Close()

	if size <= smallInputFullHashMaxBytes {
		h := sha256.New()
		if _, err := io.Copy(h, io.LimitReader(f, smallInputFullHashMaxBytes+1)); err == nil {
			return fmt.Sprintf("input_full_sha256=%d|%s", size, hex.EncodeToString(h.Sum(nil))), FingerprintStrengthFullSHA256
		}
		return fmt.Sprintf("input_stat=%d|%d", size, mtime), FingerprintStrengthStatOnly
	}

	// Large/network file: hash head, middle, and tail 64 KiB windows so content
	// replacements with preserved size/mtime still invalidate the cache without
	// scanning multi-gigabyte SMB media files.
	h := sha256.New()
	buf := make([]byte, sampledInputChunkBytes)
	offsets := []int64{0}
	if mid := (size / 2) - (sampledInputChunkBytes / 2); mid > sampledInputChunkBytes {
		offsets = append(offsets, mid)
	}
	if tail := size - sampledInputChunkBytes; tail > offsets[len(offsets)-1] {
		offsets = append(offsets, tail)
	}
	for _, off := range offsets {
		n, readErr := f.ReadAt(buf, off)
		if readErr != nil && readErr != io.EOF {
			return fmt.Sprintf("input_stat=%d|%d", size, mtime), FingerprintStrengthStatOnly
		}
		_, _ = fmt.Fprintf(h, "@%d:", off)
		_, _ = h.Write(buf[:n])
	}
	return fmt.Sprintf("input_sampled_sha256=%d|%d|%s", size, mtime, hex.EncodeToString(h.Sum(nil))), FingerprintStrengthSampledSHA256
}

func resolvePreflightCacheDir(explicit string) (string, error) {
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", apperrors.New(apperrors.E7001, "--cache-dir must be an absolute path").WithDetails(map[string]any{"dir": explicit})
		}
		return filepath.Join(explicit, "preflight"), nil
	}
	base, err := paths.CacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "preflight"), nil
}

func (r *Runner) openPreflightCache(dir string) (*cache.Store[string, model.PreflightData], error) {
	if r != nil && r.preflightCache != nil {
		return r.preflightCache.Get(dir)
	}
	return cache.New[string, model.PreflightData](cache.Options{
		Dir:     dir,
		MaxSize: 32,
		TTL:     preflightCacheTTL,
	})
}

func (r *Runner) readPreflightCache(dir, fingerprint, installationID string) (model.PreflightData, bool) {
	store, err := r.openPreflightCache(dir)
	if err != nil {
		return model.PreflightData{}, false
	}
	val, ok, err := store.GetErr(preflightCacheVer + ":" + fingerprint)
	if err != nil || !ok {
		return model.PreflightData{}, false
	}
	if val.Schema != model.PreflightSchema || val.Fingerprint != fingerprint || val.InstallationID != installationID {
		return model.PreflightData{}, false
	}
	val = val.Normalize()
	val.Warnings = slices.Clone(val.Warnings)
	val.FormatProbes = slices.Clone(val.FormatProbes)
	return val, true
}

func (r *Runner) writePreflightCache(dir, fingerprint string, data model.PreflightData) *model.Warning {
	store, err := r.openPreflightCache(dir)
	if err != nil {
		return new(model.Warning{
			Code:    string(apperrors.W1007),
			Message: "cannot open preflight cache store",
			Details: map[string]any{"dir": dir, "cause": err.Error()},
		})
	}
	if err := store.Set(preflightCacheVer+":"+fingerprint, data.Normalize()); err != nil {
		return new(model.Warning{
			Code:    string(apperrors.W1007),
			Message: "cannot write preflight cache",
			Details: map[string]any{"dir": dir, "cause": err.Error()},
		})
	}
	return nil
}

func (r *Runner) tryLoadPreflightCache(
	ctx context.Context,
	opts Options,
	effectiveScope, fingerprint string,
	validatedInput *validatedInput,
) (string, model.PreflightData, bool, error) {
	if opts.NoCache {
		return "", model.PreflightData{}, false, nil
	}
	cacheDir, err := resolvePreflightCacheDir(opts.CacheDir)
	if err != nil {
		return "", model.PreflightData{}, false, err
	}
	if opts.Refresh {
		return cacheDir, model.PreflightData{}, false, nil
	}
	cached, ok := r.readPreflightCache(cacheDir, fingerprint, opts.Installation.ID)
	if !ok {
		return cacheDir, model.PreflightData{}, false, nil
	}
	cached.CacheHit = true
	if validatedInput != nil && cached.InputSource != nil && validatedInput.SMBHealth != nil {
		// Copy InputSource before attaching per-request SMB health so shared L1
		// cache entries are never mutated across concurrent readers.
		inCopy := *cached.InputSource
		cp := *validatedInput.SMBHealth
		inCopy.SMBHealth = &cp
		cached.InputSource = &inCopy
	}
	logging.LogProbe(ctx, "preflight cache hit (skipping input clip staging)",
		"tool", "preflight", "phase", "cache",
		"scope", effectiveScope, "cache_hit", true,
		"verify_play", opts.VerifyPlay,
		"checks", len(cached.Checks), "format_probes", len(cached.FormatProbes))
	return cacheDir, cached, true, nil
}

func readPreflightCache(dir, fingerprint, installationID string) (model.PreflightData, bool) {
	var r Runner
	return r.readPreflightCache(dir, fingerprint, installationID)
}

func writePreflightCache(dir, fingerprint string, data model.PreflightData) *model.Warning {
	var r Runner
	return r.writePreflightCache(dir, fingerprint, data)
}
