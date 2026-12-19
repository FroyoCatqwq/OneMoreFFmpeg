package contractv2

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// PreflightCheckView is the v2 projected view of a single preflight check.
// Preserves declared/verified/status distinctions and omits heavy diagnostics by default.
type PreflightCheckView struct {
	Kind              string                      `json:"kind" cbor:"kind"`
	Name              string                      `json:"name" cbor:"name"`
	Backend           string                      `json:"backend,omitzero" cbor:"backend,omitempty"`
	Declared          bool                        `json:"declared" cbor:"declared"`
	Verified          bool                        `json:"verified" cbor:"verified"`
	Status            string                      `json:"status" cbor:"status"`
	FailureReason     string                      `json:"failure_reason,omitzero" cbor:"failure_reason,omitempty"`
	VerificationStage string                      `json:"verification_stage,omitzero" cbor:"verification_stage,omitempty"`
	VerifyStages      []string                    `json:"verify_stages,omitzero" cbor:"verify_stages,omitempty"`
	ExitCode          *int                        `json:"exit_code,omitzero" cbor:"exit_code,omitempty"`
	DurationMs        int64                       `json:"duration_ms,omitzero" cbor:"duration_ms,omitempty"`
	StderrSummary     string                      `json:"stderr_summary,omitzero" cbor:"stderr_summary,omitempty"`
	Hint              string                      `json:"hint,omitzero" cbor:"hint,omitempty"`
	CommandLine       string                      `json:"command_line,omitzero" cbor:"command_line,omitempty"`
	VerifyCommands    []model.PreflightVerifyStep `json:"verify_commands,omitzero" cbor:"verify_commands,omitempty"`
	RawStderr         string                      `json:"raw_stderr,omitzero" cbor:"raw_stderr,omitempty"`
}

// FilterEnv exposes canonical wire field names for --where filtering on preflight checks.
func (v PreflightCheckView) FilterEnv() map[string]any {
	return map[string]any{
		"kind":           v.Kind,
		"name":           v.Name,
		"backend":        v.Backend,
		"declared":       v.Declared,
		"verified":       v.Verified,
		"status":         v.Status,
		"failure_reason": v.FailureReason,
		"format":         "",
		"encoders":       []string{},
		"media_types":    []string{},
		"codec_key":      "",
	}
}

// PreflightFormatProbeView is the v2 projected item for a single format probe.
type PreflightFormatProbeView struct {
	Format            string                      `json:"format" cbor:"format"`
	Encoders          []string                    `json:"encoders" cbor:"encoders"`
	MediaTypes        []string                    `json:"media_types,omitzero" cbor:"media_types,omitempty"`
	CodecKey          string                      `json:"codec_key,omitzero" cbor:"codec_key,omitempty"`
	Declared          bool                        `json:"declared" cbor:"declared"`
	Verified          bool                        `json:"verified" cbor:"verified"`
	Status            string                      `json:"status" cbor:"status"`
	VerificationStage string                      `json:"verification_stage,omitzero" cbor:"verification_stage,omitempty"`
	VerifyStages      []string                    `json:"verify_stages,omitzero" cbor:"verify_stages,omitempty"`
	FailureReason     string                      `json:"failure_reason,omitzero" cbor:"failure_reason,omitempty"`
	Hint              string                      `json:"hint,omitzero" cbor:"hint,omitempty"`
	DurationMs        int64                       `json:"duration_ms,omitzero" cbor:"duration_ms,omitempty"`
	ExitCode          *int                        `json:"exit_code,omitzero" cbor:"exit_code,omitempty"`
	StderrSummary     string                      `json:"stderr_summary,omitzero" cbor:"stderr_summary,omitempty"`
	CommandLine       string                      `json:"command_line,omitzero" cbor:"command_line,omitempty"`
	VerifyCommands    []model.PreflightVerifyStep `json:"verify_commands,omitzero" cbor:"verify_commands,omitempty"`
	RawStderr         string                      `json:"raw_stderr,omitzero" cbor:"raw_stderr,omitempty"`
}

// FilterEnv exposes canonical wire-named fields for --where evaluation on format probes.
func (v PreflightFormatProbeView) FilterEnv() map[string]any {
	encoders := v.Encoders
	if encoders == nil {
		encoders = []string{}
	}
	mediaTypes := v.MediaTypes
	if mediaTypes == nil {
		mediaTypes = []string{}
	}
	return map[string]any{
		"kind":           "format",
		"name":           v.Format,
		"backend":        "",
		"declared":       v.Declared,
		"verified":       v.Verified,
		"status":         v.Status,
		"failure_reason": v.FailureReason,
		"format":         v.Format,
		"encoders":       encoders,
		"media_types":    mediaTypes,
		"codec_key":      v.CodecKey,
	}
}

// PreflightView is the v2 projected payload for `preflight`.
// Does NOT duplicate full hardware blobs; references installation_id / fingerprint instead.
type PreflightView struct {
	InstallationID string                     `json:"installation_id" cbor:"installation_id"`
	Scope          string                     `json:"scope" cbor:"scope"`
	Summary        model.PreflightSummary     `json:"summary" cbor:"summary"`
	Checks         []PreflightCheckView       `json:"checks" cbor:"checks"`
	FormatProbes   []PreflightFormatProbeView `json:"format_probes,omitzero" cbor:"format_probes,omitempty"`
	Fingerprint    string                     `json:"fingerprint,omitzero" cbor:"fingerprint,omitempty"`
	CollectedAt    string                     `json:"collected_at,omitzero" cbor:"collected_at,omitempty"`
	CacheHit       *bool                      `json:"cache_hit,omitzero" cbor:"cache_hit,omitempty"`
	Warnings       []Warning                  `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// ProjectPreflightFormatProbe projects a single PreflightFormatProbe according to DetailLevel.
func ProjectPreflightFormatProbe(src model.PreflightFormatProbe, level DetailLevel) PreflightFormatProbeView {
	failed := src.Status != model.PreflightStatusSupported
	view := PreflightFormatProbeView{
		Format:     src.Format,
		Encoders:   slices.Clone(src.Encoders),
		MediaTypes: slices.Clone(src.MediaTypes),
		CodecKey:   src.CodecKey,
		Declared:   src.Declared,
		Verified:   src.Verified,
		Status:     src.Status,
	}
	if view.Encoders == nil {
		view.Encoders = []string{}
	}
	if failed {
		view.FailureReason = src.FailureReason
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.FailureReason = src.FailureReason
	view.VerificationStage = src.VerificationStage
	view.VerifyStages = slices.Clone(src.VerifyStages)
	view.DurationMs = src.DurationMs
	view.Hint = src.Hint
	if failed || src.ExitCode != 0 {
		code := src.ExitCode
		view.ExitCode = &code
		view.StderrSummary = src.StderrSummary
	}
	if level == DetailStandard {
		return view
	}
	code := src.ExitCode
	view.ExitCode = &code
	view.StderrSummary = src.StderrSummary
	view.CommandLine = src.CommandLine
	view.VerifyCommands = slices.Clone(src.VerifyCommands)
	view.RawStderr = truncateString(src.RawStderr, MaxFullRawStderrBytes)
	return view
}

// ProjectPreflightCheck projects a single PreflightCheck according to DetailLevel.
func ProjectPreflightCheck(src model.PreflightCheck, level DetailLevel) PreflightCheckView {
	failed := src.Status != model.PreflightStatusSupported
	view := PreflightCheckView{
		Kind:     src.Kind,
		Name:     src.Name,
		Backend:  src.Backend,
		Declared: src.Declared,
		Verified: src.Verified,
		Status:   src.Status,
	}
	if failed {
		view.FailureReason = src.FailureReason
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.FailureReason = src.FailureReason
	view.VerificationStage = src.VerificationStage
	view.VerifyStages = slices.Clone(src.VerifyStages)
	view.DurationMs = src.DurationMs
	view.Hint = src.Hint
	if failed || src.ExitCode != 0 {
		code := src.ExitCode
		view.ExitCode = &code
		view.StderrSummary = src.StderrSummary
	}
	if level == DetailStandard {
		return view
	}
	code := src.ExitCode
	view.ExitCode = &code
	view.StderrSummary = src.StderrSummary
	view.CommandLine = src.CommandLine
	view.VerifyCommands = slices.Clone(src.VerifyCommands)
	view.RawStderr = truncateString(src.RawStderr, MaxFullRawStderrBytes)
	return view
}

// ProjectPreflight projects model.PreflightData according to DetailLevel.
func ProjectPreflight(src model.PreflightData, level DetailLevel) PreflightView {
	checks := make([]PreflightCheckView, 0, len(src.Checks))
	for _, c := range src.Checks {
		checks = append(checks, ProjectPreflightCheck(c, level))
	}
	var formatProbes []PreflightFormatProbeView
	if len(src.FormatProbes) > 0 {
		formatProbes = make([]PreflightFormatProbeView, 0, len(src.FormatProbes))
		for _, p := range src.FormatProbes {
			formatProbes = append(formatProbes, ProjectPreflightFormatProbe(p, level))
		}
	}
	view := PreflightView{
		InstallationID: src.InstallationID,
		Scope:          src.Scope,
		Summary:        src.Summary,
		Checks:         checks,
		FormatProbes:   formatProbes,
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.Fingerprint = src.Fingerprint
	view.CollectedAt = src.CollectedAt
	hit := src.CacheHit
	view.CacheHit = &hit
	view.Warnings = convertWarnings(src.Warnings)
	return view
}

// DoctorView is the v2 projected payload for `doctor`.
type DoctorView struct {
	Healthy        bool          `json:"healthy" cbor:"healthy"`
	CheckCount     int           `json:"check_count" cbor:"check_count"`
	FailedChecks   []model.Check `json:"failed_checks,omitzero" cbor:"failed_checks,omitempty"`
	Checks         []model.Check `json:"checks,omitzero" cbor:"checks,omitempty"`
	Warnings       []Warning     `json:"warnings,omitzero" cbor:"warnings,omitempty"`
	JournalPending []string      `json:"journal_pending,omitzero" cbor:"journal_pending,omitempty"`
}

// ProjectDoctor projects model.DoctorData according to DetailLevel.
func ProjectDoctor(src model.DoctorData, level DetailLevel) DoctorView {
	view := DoctorView{
		Healthy:    src.Healthy,
		CheckCount: len(src.Checks),
	}
	for _, c := range src.Checks {
		if !c.OK {
			view.FailedChecks = append(view.FailedChecks, c)
		}
	}
	if len(src.JournalPending) > 0 {
		view.JournalPending = slices.Clone(src.JournalPending)
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.Checks = slices.Clone(src.Checks)
	view.Warnings = convertWarnings(src.Warnings)
	return view
}

// FilterAndPaginate projects items, applies an optional expr Filter, and slices by cursor/limit.
// Cursor is an opaque base-10 offset string ("0", "20", ...).
func FilterAndPaginate[T any, V any](
	items []T,
	level DetailLevel,
	projector Projector[T, V],
	filter *Filter,
	limit int,
	cursor string,
) ([]V, string, int, error) {
	offset := 0
	if strings.TrimSpace(cursor) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(cursor))
		if err != nil || parsed < 0 {
			return nil, "", 0, fmt.Errorf("invalid cursor %q: expected non-negative integer offset", cursor)
		}
		offset = parsed
	}
	if limit < 0 {
		return nil, "", 0, fmt.Errorf("invalid limit %d: must be >= 0", limit)
	}

	matched := make([]V, 0, len(items))
	for view, err := range ProjectSlice(items, level, projector, filter) {
		if err != nil {
			return nil, "", 0, err
		}
		matched = append(matched, view)
	}
	totalMatched := len(matched)
	if offset >= totalMatched {
		return []V{}, "", totalMatched, nil
	}
	page := matched[offset:]
	nextCursor := ""
	if limit > 0 && len(page) > limit {
		page = page[:limit]
		nextCursor = strconv.Itoa(offset + limit)
	}
	return page, nextCursor, totalMatched, nil
}

// FilterSliceIndices returns the paginated original indices of items matching filter,
// always evaluating predicates against DetailFull views so compact projection never hides fields.
func FilterSliceIndices[T any, V any](
	items []T,
	projector Projector[T, V],
	filter *Filter,
	limit int,
	cursor string,
) ([]int, string, int, error) {
	offset := 0
	if strings.TrimSpace(cursor) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(cursor))
		if err != nil || parsed < 0 {
			return nil, "", 0, fmt.Errorf("invalid cursor %q: expected non-negative integer offset", cursor)
		}
		offset = parsed
	}
	if limit < 0 {
		return nil, "", 0, fmt.Errorf("invalid limit %d: must be >= 0", limit)
	}

	matched := make([]int, 0, len(items))
	for i, item := range items {
		if filter != nil {
			ok, err := filter.Match(projector(item, DetailFull))
			if err != nil {
				return nil, "", 0, err
			}
			if !ok {
				continue
			}
		}
		matched = append(matched, i)
	}
	totalMatched := len(matched)
	if offset >= totalMatched {
		return []int{}, "", totalMatched, nil
	}
	page := matched[offset:]
	nextCursor := ""
	if limit > 0 && len(page) > limit {
		page = page[:limit]
		nextCursor = strconv.Itoa(offset + limit)
	}
	return page, nextCursor, totalMatched, nil
}

func convertWarnings(src []model.Warning) []Warning {
	if len(src) == 0 {
		return nil
	}
	out := make([]Warning, 0, len(src))
	for _, w := range src {
		out = append(out, Warning{
			Code:    w.Code,
			Message: w.Message,
			Details: maps.Clone(w.Details),
		})
	}
	return out
}
