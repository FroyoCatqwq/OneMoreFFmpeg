package capabilities

import (
	"context"
	stderrors "errors"
	"os"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

// IsCapabilityKind reports whether kind is a supported single-list query.
func IsCapabilityKind(kind string) bool { return model.IsCapabilityKind(kind) }

// ResolveCapabilityKind normalizes a kind name or CLI alias.
func ResolveCapabilityKind(raw string) (string, bool) { return model.ResolveCapabilityKind(raw) }

// CapabilityKinds returns the supported --only values in a stable order.
func CapabilityKinds() []string { return model.CapabilityKinds() }

// FilterList narrows entries by optional case-insensitive match (name or
// description) and flags substring without mutating the caller's slice.
func FilterList(list model.CapabilityListData, match, flagsFilter string) model.CapabilityListData {
	match = strings.TrimSpace(match)
	flagsFilter = strings.TrimSpace(flagsFilter)
	if match == "" && flagsFilter == "" {
		return list.Normalize()
	}
	list.TotalEntries = len(list.Entries)
	list.Match = match
	list.FlagsFilter = flagsFilter
	lowerMatch := strings.ToLower(match)
	filtered := make([]model.CapabilityEntry, 0, len(list.Entries))
	for _, entry := range list.Entries {
		if lowerMatch != "" &&
			!strings.Contains(strings.ToLower(entry.Name), lowerMatch) &&
			!strings.Contains(strings.ToLower(entry.Description), lowerMatch) {
			continue
		}
		if !matchesFlagFilter(list.Kind, entry.Flags, flagsFilter) {
			continue
		}
		filtered = append(filtered, entry)
	}
	list.Entries = filtered
	return list.Normalize()
}

// CollectList runs only the FFmpeg command needed for one capability kind.
func (c *Collector) CollectList(ctx context.Context, opts Options, kind string) (model.CapabilityListData, error) {
	if !IsCapabilityKind(kind) {
		return model.CapabilityListData{}, apperrors.New(apperrors.E7005, "unsupported capability kind").WithDetails(map[string]any{"kind": kind, "allowed": CapabilityKinds()})
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Installation.FFmpeg == "" {
		return model.CapabilityListData{}, apperrors.New(apperrors.E1002, "ffmpeg executable is required")
	}
	info, err := os.Stat(opts.Installation.FFmpeg)
	if err != nil || info.IsDir() {
		return model.CapabilityListData{}, apperrors.New(apperrors.E1002, "ffmpeg executable not found")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return model.CapabilityListData{}, apperrors.New(apperrors.E1005, "ffmpeg is not executable")
	}

	var spec commandSpec
	for _, candidate := range commandSpecs("full") {
		if candidate.Kind == kind {
			spec = candidate
			break
		}
	}
	if spec.Key == "" {
		return model.CapabilityListData{}, apperrors.New(apperrors.E9001, "capability spec is missing").WithDetails(map[string]any{"kind": kind})
	}
	fingerprint := c.capabilityFingerprint(opts.Installation, kind, []commandSpec{spec}, opts.CommandTimeout)
	cacheDir := ""
	cacheKey := "list:" + kind + ":" + fingerprint
	warnings := []model.Warning{}
	var cacheReadWarnings []model.Warning
	if !opts.NoCache {
		var cacheErr error
		cacheDir, cacheErr = resolveCacheDir(opts.CacheDir)
		if cacheErr != nil {
			return model.CapabilityListData{}, cacheErr
		}
		if !opts.Refresh {
			if cached, ok, cacheWarnings := readListCache(cacheDir, cacheKey, kind, fingerprint, opts.Installation.ID); ok {
				cached.CacheHit = true
				cached.CommandLine = ffexec.FormatCommand(opts.Installation.FFmpeg, spec.Args)
				// A cached list must reflect the CURRENT trio state: ffplay may
				// have gone missing after this list was cached. The full
				// collector adds the same W1001 on a cache hit (see collect()).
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
	warnings = append(warnings, runWarnings...)
	if runErr != nil {
		return model.CapabilityListData{}, runErr
	}
	if err := ctx.Err(); err != nil {
		if stderrors.Is(err, context.DeadlineExceeded) {
			return model.CapabilityListData{}, apperrors.New(apperrors.E1006, "capability collection timed out").WithCause(err.Error())
		}
		return model.CapabilityListData{}, apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
	}
	command := commands[spec.Key]
	if !command.OK {
		return model.CapabilityListData{}, apperrors.New(apperrors.E2001, "capability command failed").WithDetails(map[string]any{
			"command": spec.Key,
			"error":   command.Error,
		})
	}
	entries, unknown := parseList(kind, raw[spec.Key].Stdout)
	if unknown > 0 {
		warnings = append(warnings, newWarning(apperrors.W1002, "some output lines could not be parsed", map[string]any{"kind": kind, "lines": unknown}))
	}
	if opts.Installation.FFplay == "" {
		warnings = append(warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
	}
	result := model.CapabilityListData{
		Schema:         model.CapabilityListSchema,
		InstallationID: opts.Installation.ID,
		Fingerprint:    fingerprint,
		Kind:           kind,
		Entries:        entries,
		Command:        strings.Join(spec.Args, " "),
		CommandLine:    ffexec.FormatCommand(opts.Installation.FFmpeg, spec.Args),
		DocsURL:        DocsURLForKind(kind),
		Warnings:       warnings,
	}
	if cacheDir != "" {
		if warning := writeListCache(cacheDir, cacheKey, result); warning != nil {
			result.Warnings = ensureWarning(result.Warnings, *warning)
		}
	}
	result.Warnings = mergeWarnings(result.Warnings, cacheReadWarnings)
	return result, nil
}

func readListCache(cacheDir, cacheKey, kind, fingerprint, installationID string) (model.CapabilityListData, bool, []model.Warning) {
	store, err := cache.New[string, model.CapabilityListData](cache.Options{Dir: cacheDir, MaxSize: 16})
	if err != nil {
		return model.CapabilityListData{}, false, []model.Warning{newWarning(apperrors.W1003, "capability list cache store cannot be opened", map[string]any{"dir": cacheDir, "cause": err.Error()})}
	}
	cached, ok, err := store.GetErr(cacheKey)
	if err != nil {
		return model.CapabilityListData{}, false, []model.Warning{newWarning(apperrors.W1003, "capability list cache is unreadable", map[string]any{"dir": cacheDir, "cause": err.Error()})}
	}
	if !ok {
		return model.CapabilityListData{}, false, nil
	}
	if cached.Schema != model.CapabilityListSchema || cached.Kind != kind || cached.Fingerprint != fingerprint || cached.InstallationID != installationID {
		return model.CapabilityListData{}, false, []model.Warning{newWarning(apperrors.W1003, "capability list cache is stale or corrupt", map[string]any{"dir": cacheDir})}
	}
	return cached, true, nil
}

func writeListCache(cacheDir, cacheKey string, value model.CapabilityListData) *model.Warning {
	store, err := cache.New[string, model.CapabilityListData](cache.Options{Dir: cacheDir, MaxSize: 16})
	if err != nil {
		return new(newWarning(apperrors.W1007, "cannot write capability list cache", map[string]any{"dir": cacheDir, "cause": err.Error()}))
	}
	if err := store.Set(cacheKey, value); err != nil {
		return new(newWarning(apperrors.W1007, "cannot write capability list cache", map[string]any{"dir": cacheDir, "cause": err.Error()}))
	}
	return nil
}
