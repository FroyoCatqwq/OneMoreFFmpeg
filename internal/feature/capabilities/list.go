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

// IsCapabilityKind reports whether kind is a supported single-list query.
func IsCapabilityKind(kind string) bool { return model.IsCapabilityKind(kind) }

// ResolveCapabilityKind normalizes a kind name or CLI alias.
func ResolveCapabilityKind(raw string) (string, bool) { return model.ResolveCapabilityKind(raw) }

// CapabilityKinds returns the supported --only values in a stable order.
func CapabilityKinds() []string { return model.CapabilityKinds() }

// FilterList narrows entries by optional case-insensitive match (name,
// description, or common container/image/media format aliases for formats,
// muxers, and demuxers) and --flags filter without mutating the caller's slice.
func FilterList(list model.CapabilityListData, match, flagsFilter string) model.CapabilityListData {
	match = strings.TrimSpace(match)
	flagsFilter = strings.TrimSpace(flagsFilter)
	if match == "" && flagsFilter == "" {
		if list.TotalEntries == 0 && !list.CountOnly {
			list.TotalEntries = len(list.Entries)
		}
		return list.Normalize()
	}
	unfiltered := list.UnfilteredTotal
	if unfiltered == 0 {
		unfiltered = len(list.Entries)
	}
	list.UnfilteredTotal = unfiltered
	list.Match = match
	list.FlagsFilter = flagsFilter
	lowerMatch := strings.ToLower(match)
	var aliasTargets []string
	if match != "" && isFormatAliasKind(list.Kind) {
		if alias, key, ok := lookupFormatAlias(match); ok {
			aliasTargets = alias.matchTargets(list.Kind)
			list.MatchHints = []string{key + " -> " + alias.Hint}
		}
	}
	filtered := make([]model.CapabilityEntry, 0, len(list.Entries))
	for _, entry := range list.Entries {
		if lowerMatch != "" &&
			!strings.Contains(strings.ToLower(entry.Name), lowerMatch) &&
			!strings.Contains(strings.ToLower(entry.Description), lowerMatch) &&
			!formatEntryMatchesAlias(entry.Name, aliasTargets) {
			continue
		}
		if !matchesEntryFlagFilter(list.Kind, entry, flagsFilter) {
			continue
		}
		filtered = append(filtered, entry)
	}
	list.Entries = filtered
	list.TotalEntries = len(filtered)
	return list.Normalize()
}

// kindsWithNativeTable lists capability kinds whose FFmpeg output contains a
// real column header. Their --raw human output prints the complete original
// table instead of reconstructed per-entry lines.
var kindsWithNativeTable = map[string]bool{
	"pixel_formats":   true,
	"channel_layouts": true,
	"sample_formats":  true,
}

// HasNativeTable reports whether kind has an FFmpeg-native column header.
func HasNativeTable(kind string) bool {
	canonical, ok := ResolveCapabilityKind(kind)
	return ok && kindsWithNativeTable[canonical]
}

// FormatNativeTableRaw formats the --raw human table for capability kinds that
// have a genuine FFmpeg column header (pixel_formats, sample_formats,
// channel_layouts). When no --match / --flags filter is active, it returns the
// complete original FFmpeg table (with any leaked leading version banner
// stripped). When a filter is active, it preserves the native legend and column
// header while emitting only the matching raw rows.
func FormatNativeTableRaw(list model.CapabilityListData) string {
	if !HasNativeTable(list.Kind) {
		return ""
	}
	cleaned := stripLeadingBannerLines(list.NativeRaw())
	trimmed := strings.TrimRight(cleaned, "\r\n")
	if strings.TrimSpace(trimmed) == "" {
		return ""
	}
	if list.Match == "" && list.FlagsFilter == "" {
		return trimmed
	}
	header := extractNativeTableHeader(list.Kind, trimmed)
	var b strings.Builder
	if header != "" {
		b.WriteString(header)
	}
	for _, entry := range list.Entries {
		row := strings.TrimRight(entry.Raw, "\r\n")
		if strings.TrimSpace(row) == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(row)
	}
	return b.String()
}

func stripLeadingBannerLines(raw string) string {
	lines := strings.Split(raw, "\n")
	start := 0
	for start < len(lines) {
		trimmed := strings.TrimSpace(lines[start])
		if trimmed == "" || isBannerLine(trimmed) {
			start++
			continue
		}
		break
	}
	if start == 0 {
		return raw
	}
	return strings.Join(lines[start:], "\n")
}

func extractNativeTableHeader(kind, raw string) string {
	canonical, _ := ResolveCapabilityKind(kind)
	lines := strings.Split(raw, "\n")
	switch canonical {
	case "channel_layouts":
		stdIdx := -1
		for i, line := range lines {
			if strings.EqualFold(strings.Join(strings.Fields(line), " "), "standard channel layouts:") {
				stdIdx = i
				break
			}
		}
		if stdIdx >= 0 {
			end := stdIdx + 1
			for end < len(lines) {
				trimmed := strings.TrimSpace(lines[end])
				if trimmed == "" || skipCapabilityLine(trimmed) {
					end++
					continue
				}
				break
			}
			return joinTrimmedCR(lines[stdIdx:end])
		}
	}
	end := 0
	for end < len(lines) {
		trimmed := strings.TrimSpace(lines[end])
		if trimmed == "" || skipCapabilityLine(trimmed) || isColumnHeader(strings.Fields(trimmed)) {
			end++
			continue
		}
		break
	}
	return joinTrimmedCR(lines[:end])
}

func joinTrimmedCR(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.TrimRight(line, "\r"))
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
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
	cacheKey := "list-v2:" + kind + ":" + fingerprint
	warnings := []model.Warning{}
	var cacheReadWarnings []model.Warning
	if !opts.NoCache {
		var cacheErr error
		cacheDir, cacheErr = resolveCacheDir(opts.CacheDir)
		if cacheErr != nil {
			return model.CapabilityListData{}, cacheErr
		}
		if !opts.Refresh {
			if cached, ok, cacheWarnings := c.readListCache(cacheDir, cacheKey, kind, fingerprint, opts.Installation.ID); ok {
				cached.CacheHit = true
				cached.CommandLine = ffexec.FormatCommand(opts.Installation.FFmpeg, spec.Args)
				// A cached list must reflect the CURRENT trio state: ffplay may
				// have gone missing after this list was cached. The full
				// collector adds the same W1001 on a cache hit (see collect()).
				if opts.Installation.FFplay == "" {
					cached.Warnings = ensureWarning(cached.Warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
				}
				if cached.TotalEntries == 0 && !cached.CountOnly {
					cached.TotalEntries = len(cached.Entries)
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
		TotalEntries:   len(entries),
		Command:        strings.Join(spec.Args, " "),
		CommandLine:    ffexec.FormatCommand(opts.Installation.FFmpeg, spec.Args),
		DocsURL:        DocsURLForKind(kind),
		Warnings:       warnings,
	}.Normalize()
	result.SetNativeRaw(raw[spec.Key].Stdout)
	if cacheDir != "" {
		if warning := c.writeListCache(cacheDir, cacheKey, result); warning != nil {
			result.Warnings = ensureWarning(result.Warnings, *warning)
		}
	}
	result.Warnings = mergeWarnings(result.Warnings, cacheReadWarnings)
	return result, nil
}

// cachedListData keeps the full FFmpeg stdout alongside the public DTO. The
// stdout is cache-internal only and never appears in the CLI JSON contract.
type cachedListData struct {
	Data      model.CapabilityListData `json:"data"`
	RawStdout string                   `json:"raw_stdout,omitempty"`
}

func (c *Collector) openListCache(cacheDir string) (*cache.Store[string, cachedListData], error) {
	if c != nil && c.listCache != nil {
		return c.listCache.Get(cacheDir)
	}
	return cache.New[string, cachedListData](cache.Options{Dir: cacheDir, MaxSize: 16})
}

func (c *Collector) readListCache(cacheDir, cacheKey, kind, fingerprint, installationID string) (model.CapabilityListData, bool, []model.Warning) {
	store, err := c.openListCache(cacheDir)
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
	if cached.Data.Schema != model.CapabilityListSchema || cached.Data.Kind != kind || cached.Data.Fingerprint != fingerprint || cached.Data.InstallationID != installationID {
		return model.CapabilityListData{}, false, []model.Warning{newWarning(apperrors.W1003, "capability list cache is stale or corrupt", map[string]any{"dir": cacheDir})}
	}
	data := cached.Data.Normalize()
	if data.TotalEntries == 0 && !data.CountOnly {
		data.TotalEntries = len(data.Entries)
	}
	if HasNativeTable(kind) && len(data.Entries) > 0 && strings.TrimSpace(cached.RawStdout) == "" {
		return model.CapabilityListData{}, false, []model.Warning{newWarning(apperrors.W1003, "capability list cache is missing native raw output", map[string]any{"dir": cacheDir})}
	}
	data.Warnings = slices.Clone(data.Warnings)
	data.SetNativeRaw(cached.RawStdout)
	return data, true, nil
}

func (c *Collector) writeListCache(cacheDir, cacheKey string, value model.CapabilityListData) *model.Warning {
	store, err := c.openListCache(cacheDir)
	if err != nil {
		return new(newWarning(apperrors.W1007, "cannot write capability list cache", map[string]any{"dir": cacheDir, "cause": err.Error()}))
	}
	entry := cachedListData{Data: value.Normalize(), RawStdout: value.NativeRaw()}
	if err := store.Set(cacheKey, entry); err != nil {
		return new(newWarning(apperrors.W1007, "cannot write capability list cache", map[string]any{"dir": cacheDir, "cause": err.Error()}))
	}
	return nil
}
