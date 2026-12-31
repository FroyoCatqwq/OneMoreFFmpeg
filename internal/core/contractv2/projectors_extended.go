package contractv2

import (
	"maps"
	"slices"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// ValidateView is the v2 projected payload for `validate`.
type ValidateView struct {
	InstallationID string        `json:"installation_id" cbor:"installation_id"`
	Status         string        `json:"status" cbor:"status"`
	Usable         bool          `json:"usable" cbor:"usable"`
	CheckCount     int           `json:"check_count" cbor:"check_count"`
	FailedChecks   []model.Check `json:"failed_checks,omitzero" cbor:"failed_checks,omitempty"`
	Checks         []model.Check `json:"checks,omitzero" cbor:"checks,omitempty"`
	Warnings       []Warning     `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// ProjectValidate projects model.ValidateData according to DetailLevel.
func ProjectValidate(src model.ValidateData, level DetailLevel) ValidateView {
	view := ValidateView{
		InstallationID: src.InstallationID,
		Status:         src.Status,
		Usable:         model.IsUsableStatus(src.Status),
		CheckCount:     len(src.Checks),
	}
	for _, c := range src.Checks {
		if !c.OK {
			view.FailedChecks = append(view.FailedChecks, c)
		}
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.Checks = slices.Clone(src.Checks)
	view.Warnings = convertWarnings(src.Warnings)
	return view
}

// ProviderSummaryView is the v2 projected view of one provider entry.
type ProviderSummaryView struct {
	ID              string   `json:"id" cbor:"id"`
	Repository      string   `json:"repository,omitzero" cbor:"repository,omitempty"`
	Channels        []string `json:"channels,omitzero" cbor:"channels,omitempty"`
	Variants        []string `json:"variants,omitzero" cbor:"variants,omitempty"`
	Linkages        []string `json:"linkages,omitzero" cbor:"linkages,omitempty"`
	Redistributable *bool    `json:"redistributable,omitzero" cbor:"redistributable,omitempty"`
}

// FilterEnv exposes canonical wire field names for --where filtering on provider entries.
func (v ProviderSummaryView) FilterEnv() map[string]any {
	redist := false
	if v.Redistributable != nil {
		redist = *v.Redistributable
	}
	return map[string]any{
		"id":              v.ID,
		"repository":      v.Repository,
		"channels":        v.Channels,
		"variants":        v.Variants,
		"linkages":        v.Linkages,
		"redistributable": redist,
	}
}

// ProjectProviderSummary projects a single model.ProviderSummary according to DetailLevel.
func ProjectProviderSummary(p model.ProviderSummary, level DetailLevel) ProviderSummaryView {
	pv := ProviderSummaryView{
		ID:         p.ID,
		Repository: p.Repository,
	}
	if level != DetailCompact && level != "" {
		pv.Channels = slices.Clone(p.Channels)
		pv.Variants = slices.Clone(p.Variants)
		pv.Linkages = slices.Clone(p.Linkages)
	}
	if level == DetailFull {
		r := p.Redistributable
		pv.Redistributable = &r
	}
	return pv
}

// ProviderListView is the v2 projected payload for `provider list`.
type ProviderListView struct {
	Count     int                   `json:"count" cbor:"count"`
	Providers []ProviderSummaryView `json:"providers" cbor:"providers"`
}

// ProjectProviderList projects model.ProviderListData according to DetailLevel.
func ProjectProviderList(src model.ProviderListData, level DetailLevel) ProviderListView {
	items := make([]ProviderSummaryView, 0, len(src.Providers))
	for _, p := range src.Providers {
		items = append(items, ProjectProviderSummary(p, level))
	}
	return ProviderListView{
		Count:     len(items),
		Providers: items,
	}
}

// CheckView wraps model.Check with FilterEnv for --where filtering on validate/doctor checks.
type CheckView struct {
	Name   string `json:"name" cbor:"name"`
	OK     bool   `json:"ok" cbor:"ok"`
	Detail string `json:"detail,omitzero" cbor:"detail,omitempty"`
}

// FilterEnv exposes canonical wire field names for --where filtering on checks.
func (v CheckView) FilterEnv() map[string]any {
	return map[string]any{
		"name":   v.Name,
		"ok":     v.OK,
		"detail": v.Detail,
	}
}

// ProjectCheck projects model.Check into CheckView.
func ProjectCheck(c model.Check, _ DetailLevel) CheckView {
	return CheckView{Name: c.Name, OK: c.OK, Detail: c.Detail}
}

// JournalEntryView wraps model.JournalEntry with FilterEnv for --where filtering.
type JournalEntryView struct {
	ID        string `json:"id" cbor:"id"`
	Action    string `json:"action" cbor:"action"`
	Status    string `json:"status" cbor:"status"`
	Target    string `json:"target,omitzero" cbor:"target,omitempty"`
	CreatedAt string `json:"created_at" cbor:"created_at"`
	UpdatedAt string `json:"updated_at,omitzero" cbor:"updated_at,omitempty"`
}

// FilterEnv exposes canonical wire field names for --where filtering on journal records.
func (v JournalEntryView) FilterEnv() map[string]any {
	return map[string]any{
		"id":         v.ID,
		"action":     v.Action,
		"status":     v.Status,
		"target":     v.Target,
		"created_at": v.CreatedAt,
		"updated_at": v.UpdatedAt,
	}
}

// ProjectJournalEntry projects model.JournalEntry into JournalEntryView.
func ProjectJournalEntry(e model.JournalEntry, _ DetailLevel) JournalEntryView {
	return JournalEntryView{
		ID:        e.ID,
		Action:    e.Action,
		Status:    e.Status,
		Target:    e.Target,
		CreatedAt: e.CreatedAt,
		UpdatedAt: e.UpdatedAt,
	}
}

// ProviderAddView is the v2 projected payload for `provider add`.
type ProviderAddView struct {
	ID     string `json:"id" cbor:"id"`
	Status string `json:"status" cbor:"status"`
	URL    string `json:"url,omitzero" cbor:"url,omitempty"`
	SHA256 string `json:"sha256,omitzero" cbor:"sha256,omitempty"`
}

// ProjectProviderAdd projects model.ProviderAddData according to DetailLevel.
func ProjectProviderAdd(src model.ProviderAddData, level DetailLevel) ProviderAddView {
	view := ProviderAddView{
		ID:     src.ID,
		Status: src.Status,
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.URL = src.URL
	if level == DetailFull {
		view.SHA256 = src.SHA256
	}
	return view
}

// EnvStatusView is the v2 projected payload for `env status`.
type EnvStatusView struct {
	CurrentType         string             `json:"current_type" cbor:"current_type"`
	CurrentTarget       string             `json:"current_target,omitzero" cbor:"current_target,omitempty"`
	PathContainsCurrent bool               `json:"path_contains_current" cbor:"path_contains_current"`
	ResolvedFFmpeg      string             `json:"resolved_ffmpeg,omitzero" cbor:"resolved_ffmpeg,omitempty"`
	Variables           map[string]*string `json:"variables,omitzero" cbor:"variables,omitempty"`
	Warnings            []Warning          `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// ProjectEnvStatus projects model.EnvStatusData according to DetailLevel.
func ProjectEnvStatus(src model.EnvStatusData, level DetailLevel) EnvStatusView {
	view := EnvStatusView{
		CurrentType:         src.CurrentType,
		CurrentTarget:       src.CurrentTarget,
		PathContainsCurrent: src.PathContainsCurrent,
		ResolvedFFmpeg:      src.ResolvedFFmpeg,
	}
	if level == DetailCompact || level == "" {
		return view
	}
	if len(src.Variables) > 0 {
		view.Variables = maps.Clone(src.Variables)
	}
	view.Warnings = convertWarnings(src.Warnings)
	return view
}

// EnvSetView is the v2 projected payload for `env set/unset/rollback`.
type EnvSetView struct {
	DryRun            bool      `json:"dry_run" cbor:"dry_run"`
	Applied           bool      `json:"applied" cbor:"applied"`
	OperationCount    int       `json:"operation_count" cbor:"operation_count"`
	Operations        []string  `json:"operations,omitzero" cbor:"operations,omitempty"`
	JournalID         string    `json:"journal_id,omitzero" cbor:"journal_id,omitempty"`
	RollbackSupported *bool     `json:"rollback_supported,omitzero" cbor:"rollback_supported,omitempty"`
	Warnings          []Warning `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// ProjectEnvSet projects model.EnvSetData according to DetailLevel.
func ProjectEnvSet(src model.EnvSetData, level DetailLevel) EnvSetView {
	view := EnvSetView{
		DryRun:         src.DryRun,
		Applied:        src.Applied,
		OperationCount: len(src.Operations),
		JournalID:      src.JournalID,
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.Operations = slices.Clone(src.Operations)
	rb := src.RollbackSupported
	view.RollbackSupported = &rb
	view.Warnings = convertWarnings(src.Warnings)
	return view
}

// JournalListView is the v2 projected payload for `journal list`.
type JournalListView struct {
	Count        int                  `json:"count" cbor:"count"`
	PendingCount int                  `json:"pending_count" cbor:"pending_count"`
	Pending      []string             `json:"pending,omitzero" cbor:"pending,omitempty"`
	Records      []model.JournalEntry `json:"records,omitzero" cbor:"records,omitempty"`
}

// ProjectJournalList projects model.JournalListData according to DetailLevel.
func ProjectJournalList(src model.JournalListData, level DetailLevel) JournalListView {
	view := JournalListView{
		Count:        len(src.Records),
		PendingCount: len(src.Pending),
		Pending:      slices.Clone(src.Pending),
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.Records = slices.Clone(src.Records)
	return view
}

// CheckArgsResultView is the v2 projected view of one FFmpeg command validation result.
type CheckArgsResultView struct {
	Index            int                         `json:"index" cbor:"index"`
	Command          string                      `json:"command" cbor:"command"`
	Valid            bool                        `json:"valid" cbor:"valid"`
	StaticValid      bool                        `json:"static_valid" cbor:"static_valid"`
	ProbeStatus      string                      `json:"probe_status" cbor:"probe_status"`
	ProbeInputMode   string                      `json:"probe_input_mode,omitzero" cbor:"probe_input_mode,omitempty"`
	DecodeStatus     string                      `json:"decode_status,omitzero" cbor:"decode_status,omitempty"`
	Diagnostics      []model.CheckArgsDiagnostic `json:"diagnostics,omitzero" cbor:"diagnostics,omitempty"`
	Mode             string                      `json:"mode,omitzero" cbor:"mode,omitempty"`
	SuggestedCommand string                      `json:"suggested_command,omitzero" cbor:"suggested_command,omitempty"`
	ProbeDurationMs  int64                       `json:"probe_duration_ms,omitzero" cbor:"probe_duration_ms,omitempty"`
	ProbeStderr      string                      `json:"probe_stderr,omitzero" cbor:"probe_stderr,omitempty"`
	ProbeCommand     string                      `json:"probe_command,omitzero" cbor:"probe_command,omitempty"`
	RawProbeStderr   string                      `json:"raw_probe_stderr,omitzero" cbor:"raw_probe_stderr,omitempty"`
	DecodeDurationMs int64                       `json:"decode_duration_ms,omitzero" cbor:"decode_duration_ms,omitempty"`
	DecodeStderr     string                      `json:"decode_stderr,omitzero" cbor:"decode_stderr,omitempty"`
	DecodeCommand    string                      `json:"decode_command,omitzero" cbor:"decode_command,omitempty"`
	RawDecodeStderr  string                      `json:"raw_decode_stderr,omitzero" cbor:"raw_decode_stderr,omitempty"`
}

// FilterEnv exposes canonical wire field names for --where filtering on check-args results.
func (v CheckArgsResultView) FilterEnv() map[string]any {
	return map[string]any{
		"index":              v.Index,
		"command":            v.Command,
		"valid":              v.Valid,
		"static_valid":       v.StaticValid,
		"probe_status":       v.ProbeStatus,
		"probe_input_mode":   v.ProbeInputMode,
		"decode_status":      v.DecodeStatus,
		"mode":               v.Mode,
		"probe_duration_ms":  v.ProbeDurationMs,
		"decode_duration_ms": v.DecodeDurationMs,
	}
}

// ProjectCheckArgsResult projects one CheckArgsCommandResult according to DetailLevel.
func ProjectCheckArgsResult(r model.CheckArgsCommandResult, level DetailLevel) CheckArgsResultView {
	rv := CheckArgsResultView{
		Index:          r.Index,
		Command:        r.Command,
		Valid:          r.Valid,
		StaticValid:    r.StaticValid,
		ProbeStatus:    r.ProbeStatus,
		ProbeInputMode: r.ProbeInputMode,
		DecodeStatus:   r.DecodeStatus,
		Diagnostics:    slices.Clone(r.Diagnostics),
	}
	if level != DetailCompact && level != "" {
		rv.Mode = r.Mode
		rv.SuggestedCommand = r.SuggestedCommand
		rv.ProbeDurationMs = r.ProbeDurationMs
		rv.ProbeStderr = r.ProbeStderr
		rv.DecodeDurationMs = r.DecodeDurationMs
		rv.DecodeStderr = r.DecodeStderr
	}
	if level == DetailFull {
		rv.ProbeCommand = r.ProbeCommand
		rv.RawProbeStderr = truncateString(r.RawProbeStderr, MaxFullRawStderrBytes)
		rv.DecodeCommand = r.DecodeCommand
		rv.RawDecodeStderr = truncateString(r.RawDecodeStderr, MaxFullRawStderrBytes)
	}
	return rv
}

// CapabilityCheckArgsView is the v2 projected payload for `capabilities check-args`.
type CapabilityCheckArgsView struct {
	Total          int                   `json:"total" cbor:"total"`
	Valid          int                   `json:"valid" cbor:"valid"`
	Invalid        int                   `json:"invalid" cbor:"invalid"`
	NextCursor     string                `json:"next_cursor,omitzero" cbor:"next_cursor,omitempty"`
	VerifyDecode   bool                  `json:"verify_decode,omitzero" cbor:"verify_decode,omitempty"`
	Results        []CheckArgsResultView `json:"results" cbor:"results"`
	InstallationID string                `json:"installation_id,omitzero" cbor:"installation_id,omitempty"`
	Fingerprint    string                `json:"fingerprint,omitzero" cbor:"fingerprint,omitempty"`
	Concurrency    int                   `json:"concurrency,omitzero" cbor:"concurrency,omitempty"`
	Warnings       []Warning             `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// ProjectCapabilityCheckArgs projects model.CapabilityCheckArgsData according to DetailLevel.
func ProjectCapabilityCheckArgs(src model.CapabilityCheckArgsData, level DetailLevel) CapabilityCheckArgsView {
	results := make([]CheckArgsResultView, 0, len(src.Results))
	for _, r := range src.Results {
		results = append(results, ProjectCheckArgsResult(r, level))
	}
	view := CapabilityCheckArgsView{
		Total:          src.Total,
		Valid:          src.Valid,
		Invalid:        src.Invalid,
		VerifyDecode:   src.VerifyDecode,
		Results:        results,
		InstallationID: src.InstallationID,
		Fingerprint:    src.Fingerprint,
	}
	if level != DetailCompact && level != "" {
		view.Concurrency = src.Concurrency
		view.Warnings = convertWarnings(src.Warnings)
	}
	return view
}

// UpdateView is the v2 projected payload for `update`.
type UpdateView struct {
	CurrentVersion  string   `json:"current_version" cbor:"current_version"`
	LatestVersion   string   `json:"latest_version" cbor:"latest_version"`
	UpdateAvailable bool     `json:"update_available" cbor:"update_available"`
	Applied         bool     `json:"applied" cbor:"applied"`
	Channel         string   `json:"channel,omitzero" cbor:"channel,omitempty"`
	Prerelease      bool     `json:"prerelease,omitzero" cbor:"prerelease,omitempty"`
	AssetName       string   `json:"asset_name,omitzero" cbor:"asset_name,omitempty"`
	ReleaseURL      string   `json:"release_url,omitzero" cbor:"release_url,omitempty"`
	ChangelogURL    string   `json:"changelog_url,omitzero" cbor:"changelog_url,omitempty"`
	Operations      []string `json:"operations,omitzero" cbor:"operations,omitempty"`
}

// ProjectUpdate projects model.UpdateData according to DetailLevel.
func ProjectUpdate(src model.UpdateData, level DetailLevel) UpdateView {
	view := UpdateView{
		CurrentVersion:  src.CurrentVersion,
		LatestVersion:   src.LatestVersion,
		UpdateAvailable: src.UpdateAvailable,
		Applied:         src.Applied,
		Channel:         src.Channel,
		Prerelease:      src.Prerelease,
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.AssetName = src.AssetName
	view.ReleaseURL = src.ReleaseURL
	view.ChangelogURL = src.ChangelogURL
	if level == DetailFull {
		view.Operations = slices.Clone(src.Operations)
	}
	return view
}
