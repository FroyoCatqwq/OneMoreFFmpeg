package capabilities

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func resolveCacheDir(explicit string) (string, error) {
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", apperrors.New(apperrors.E7001, "--cache-dir must be an absolute path").WithDetails(map[string]any{"dir": explicit})
		}
		return explicit, nil
	}
	base, err := paths.CacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "capabilities"), nil
}

func readCache(cacheDir, fingerprint string, specs []commandSpec, topic, installationID string) (model.CapabilitySet, bool, []model.Warning) {
	store, err := cache.New[string, model.CapabilitySet](cache.Options{Dir: cacheDir, MaxSize: 16})
	if err != nil {
		return model.CapabilitySet{}, false, []model.Warning{newWarning(apperrors.W1003, "capability cache store cannot be opened", map[string]any{"dir": cacheDir, "cause": err.Error()})}
	}
	cached, ok, err := store.GetErr(fingerprint)
	if err != nil {
		return model.CapabilitySet{}, false, []model.Warning{newWarning(apperrors.W1003, "capability cache is unreadable or corrupt", map[string]any{"dir": cacheDir, "cause": err.Error()})}
	}
	if !ok {
		return model.CapabilitySet{}, false, nil
	}
	if cached.Schema != model.CapabilitiesSchema || cached.Fingerprint != fingerprint {
		return model.CapabilitySet{}, false, []model.Warning{newWarning(apperrors.W1003, "capability cache is stale", map[string]any{"dir": cacheDir})}
	}
	if cached.InstallationID != installationID {
		return model.CapabilitySet{}, false, []model.Warning{newWarning(apperrors.W1003, "capability cache targets another installation", map[string]any{"dir": cacheDir})}
	}
	for _, spec := range specs {
		if _, ok := cached.Commands[spec.Key]; !ok {
			return model.CapabilitySet{}, false, []model.Warning{newWarning(apperrors.W1003, "capability cache is incomplete", map[string]any{"dir": cacheDir, "command": spec.Key})}
		}
	}
	if _, ok := cached.Help[topic]; !ok {
		return model.CapabilitySet{}, false, []model.Warning{newWarning(apperrors.W1003, "capability cache is incomplete", map[string]any{"dir": cacheDir, "help_topic": topic})}
	}
	return cached.Normalize(), true, nil
}

func writeCache(cacheDir, fingerprint string, set model.CapabilitySet) *model.Warning {
	store, err := cache.New[string, model.CapabilitySet](cache.Options{Dir: cacheDir, MaxSize: 16})
	if err != nil {
		return warningPtr(apperrors.W1007, "cannot write capability cache", map[string]any{"dir": cacheDir, "cause": err.Error()})
	}
	if err := store.Set(fingerprint, set); err != nil {
		return warningPtr(apperrors.W1007, "cannot write capability cache", map[string]any{"dir": cacheDir, "cause": err.Error()})
	}
	return nil
}

func stderrSummary(value string) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) > 200 {
		return string(runes[:200]) + "..."
	}
	return string(runes)
}

func newWarning(code apperrors.Code, message string, details map[string]any) model.Warning {
	if details == nil {
		details = map[string]any{}
	}
	return model.Warning{Code: string(code), Message: message, Details: details}
}

func warningPtr(code apperrors.Code, message string, details map[string]any) *model.Warning {
	warning := newWarning(code, message, details)
	return &warning
}

func ensureWarning(warnings []model.Warning, warning model.Warning) []model.Warning {
	key := warningKey(warning)
	for _, existing := range warnings {
		if warningKey(existing) == key {
			return warnings
		}
	}
	return append(warnings, warning)
}

func warningKey(warning model.Warning) string {
	details, _ := json.Marshal(warning.Details)
	return warning.Code + "|" + warning.Message + "|" + string(details)
}

func mergeWarnings(base, extra []model.Warning) []model.Warning {
	out := append([]model.Warning{}, base...)
	for _, warning := range extra {
		out = ensureWarning(out, warning)
	}
	return out
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
