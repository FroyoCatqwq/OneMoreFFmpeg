package preflight

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func computePreflightFingerprint(opts Options, scope string, hw *model.HardwareData) string {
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
		fmt.Sprintf("verify_play=%t", opts.VerifyPlay),
		"codec=" + opts.Codec,
		"codecs=" + strings.Join(opts.Codecs, ","),
		"decoders=" + strings.Join(opts.Decoders, ","),
		"hwaccels=" + strings.Join(opts.HWAccels, ","),
		"filters=" + strings.Join(opts.Filters, ","),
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
	return checksum.SumHex([]byte(strings.Join(parts, "\n")))
}

func createProbeTempDir(opts Options, prefix string) (string, error) {
	if dir, err := os.MkdirTemp("", prefix); err == nil {
		return dir, nil
	}
	var fallbacks []string
	if strings.TrimSpace(opts.CacheDir) != "" {
		fallbacks = append(fallbacks, opts.CacheDir)
	}
	if strings.TrimSpace(opts.DataRoot) != "" {
		fallbacks = append(fallbacks, filepath.Join(opts.DataRoot, "tmp"))
	}
	if base, err := paths.CacheDir(); err == nil && base != "" {
		fallbacks = append(fallbacks, filepath.Join(base, "tmp"))
	}
	var lastErr error
	for _, base := range fallbacks {
		if err := os.MkdirAll(base, 0o755); err != nil {
			lastErr = err
			continue
		}
		if dir, err := os.MkdirTemp(base, prefix); err == nil {
			return dir, nil
		} else {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no writable temporary directory available")
	}
	return "", apperrors.New(apperrors.E5009, "cannot create temporary directory for preflight probe").WithCause(lastErr.Error())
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

func readPreflightCache(dir, fingerprint, installationID string) (model.PreflightData, bool) {
	store, err := cache.New[string, model.PreflightData](cache.Options{
		Dir:     dir,
		MaxSize: 32,
		TTL:     preflightCacheTTL,
	})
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
	return val.Normalize(), true
}

func writePreflightCache(dir, fingerprint string, data model.PreflightData) *model.Warning {
	store, err := cache.New[string, model.PreflightData](cache.Options{
		Dir:     dir,
		MaxSize: 32,
		TTL:     preflightCacheTTL,
	})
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
