// Package engine defines the transport-agnostic OneMoreFFmpeg core engine boundary.
//
// CLI commands, JSON-RPC / Connect-RPC servers, and future MCP adapters all depend
// on these pure-Go typed request/response DTOs and interfaces rather than shelling
// through CLI flags or re-implementing FFmpeg orchestration.
package engine

import (
	"context"
	"io"
	"iter"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight"
)

// TargetSpec identifies a single FFmpeg installation either explicitly
// (at most one of Dir, FFmpegPath, InstallationID) or via auto-discovery.
type TargetSpec struct {
	Dir            string         `json:"dir,omitempty"`
	FFmpegPath     string         `json:"ffmpeg_path,omitempty"`
	InstallationID string         `json:"installation_id,omitempty"`
	Detect         detect.Options `json:"-"`
	RequireUsable  bool           `json:"require_usable,omitempty"`
	CommandLabel   string         `json:"command_label,omitempty"`
	DataRoot       string         `json:"data_root,omitempty"`
}

// ResolvedTarget holds the resolved installation and any validation reports collected.
type ResolvedTarget struct {
	Installation model.Installation            `json:"installation"`
	Reports      map[string]model.ValidateData `json:"reports,omitempty"`
}

// AmbiguousInstallationsError is returned when auto-discovery finds multiple
// usable installations and no explicit selector was provided. Interactive CLI
// callers may catch this error via errors.AsType and prompt the user; headless
// RPC/Connect-RPC/MCP callers convert it directly to an OMF-E7001 error.
type AmbiguousInstallationsError struct {
	CommandLabel string               `json:"command_label,omitempty"`
	Candidates   []model.Installation `json:"candidates"`
}

func (e *AmbiguousInstallationsError) Error() string {
	return "multiple FFmpeg installations found; specify --installation-id, --dir, or --ffmpeg"
}

// DetectRequest configures FFmpeg installation discovery.
type DetectRequest struct {
	Options detect.Options `json:"-"`
}

// ValidateRequest configures validation of a single FFmpeg installation.
type ValidateRequest struct {
	Target       TargetSpec          `json:"target"`
	Installation *model.Installation `json:"installation,omitempty"`
	Reports      map[string]model.ValidateData
}

// ValidateResult pairs the validation report with its installation metadata.
type ValidateResult struct {
	Report       model.ValidateData `json:"report"`
	Installation model.Installation `json:"installation"`
}

// HardwareRequest configures host hardware and acceleration runtime probing.
type HardwareRequest struct {
	IncludeVirtual   bool   `json:"include_virtual,omitempty"`
	SkipRuntimeProbe bool   `json:"skip_runtime_probe,omitempty"`
	DataRoot         string `json:"data_root,omitempty"`
}

// DoctorRequest configures read-only managed installation and PATH diagnostics.
type DoctorRequest struct {
	DataRoot string   `json:"data_root,omitempty"`
	Env      []string `json:"-"`
	Strict   bool     `json:"strict,omitempty"`
}

// EnvStatusRequest configures managed environment status inspection.
type EnvStatusRequest struct {
	DataRoot string   `json:"data_root,omitempty"`
	Env      []string `json:"-"`
}

// CapabilitiesRequest carries shared options for capability queries.
type CapabilitiesRequest struct {
	Target         TargetSpec          `json:"target"`
	Installation   *model.Installation `json:"installation,omitempty"`
	Refresh        bool                `json:"refresh,omitempty"`
	NoCache        bool                `json:"no_cache,omitempty"`
	CacheDir       string              `json:"cache_dir,omitempty"`
	CommandTimeout time.Duration       `json:"command_timeout,omitempty"`
	IncludeRaw     bool                `json:"include_raw,omitempty"`
}

// CapabilitiesListRequest queries a specific FFmpeg capability list kind.
type CapabilitiesListRequest struct {
	Base        CapabilitiesRequest `json:"base"`
	Kind        string              `json:"kind"`
	Match       string              `json:"match,omitempty"`
	FlagsFilter string              `json:"flags_filter,omitempty"`
}

// CapabilitiesHelpRequest queries an FFmpeg help topic (e.g. encoder=libx264, long, full).
type CapabilitiesHelpRequest struct {
	Base  CapabilitiesRequest `json:"base"`
	Topic string              `json:"topic"`
	Match string              `json:"match,omitempty"`
}

// CapabilitiesCommonArgRequest queries common FFmpeg argument documentation.
type CapabilitiesCommonArgRequest struct {
	Base       CapabilitiesRequest `json:"base"`
	RawArg     string              `json:"raw_arg"`
	ScopeTopic string              `json:"scope_topic,omitempty"`
}

// CapabilitiesInspectRequest inspects compound FFmpeg argument and filter chains.
type CapabilitiesInspectRequest struct {
	Base CapabilitiesRequest `json:"base"`
	Args []string            `json:"args"`
}

// CapabilitiesBatchRequest runs multiple capability queries concurrently.
type CapabilitiesBatchRequest struct {
	Base    CapabilitiesRequest      `json:"base"`
	Specs   []capabilities.BatchSpec `json:"specs"`
	Options capabilities.BatchOptions
}

// CapabilitiesCheckArgsRequest validates full or partial FFmpeg commands.
type CapabilitiesCheckArgsRequest struct {
	Base     CapabilitiesRequest `json:"base"`
	Commands []string            `json:"commands"`
	Options  capabilities.CheckArgsOptions
}

// PreflightRequest runs short-chain FFmpeg capability and container format probes.
type PreflightRequest struct {
	Target          TargetSpec                 `json:"target"`
	Installation    *model.Installation        `json:"installation,omitempty"`
	All             bool                       `json:"all,omitempty"`
	Scope           string                     `json:"scope,omitempty"`
	MediaTypes      []string                   `json:"media_types,omitempty"`
	Codec           string                     `json:"codec,omitempty"`
	Codecs          []string                   `json:"codecs,omitempty"`
	Decoders        []string                   `json:"decoders,omitempty"`
	HWAccels        []string                   `json:"hwaccels,omitempty"`
	Filters         []string                   `json:"filters,omitempty"`
	Format          string                     `json:"format,omitempty"`
	SubtitleMode    string                     `json:"subtitle_mode,omitempty"`
	SubtitleFormat  string                     `json:"subtitle_format,omitempty"`
	Input           string                     `json:"input,omitempty"`
	ChunkSizeBytes  int64                      `json:"chunk_size_bytes,omitempty"`
	StatusFilters   []string                   `json:"status_filters,omitempty"`
	TagFilters      []string                   `json:"tag_filters,omitempty"`
	SMBHealthConfig *preflight.SMBHealthConfig `json:"smb_health_config,omitempty"`
	VerifyPlay      bool                       `json:"verify_play,omitempty"`
	Timeout         time.Duration              `json:"timeout,omitempty"`
	Refresh         bool                       `json:"refresh,omitempty"`
	NoCache         bool                       `json:"no_cache,omitempty"`
	CacheDir        string                     `json:"cache_dir,omitempty"`
	DataRoot        string                     `json:"data_root,omitempty"`
	SkipHardware    bool                       `json:"skip_hardware,omitempty"`
	IncludeRaw      bool                       `json:"include_raw,omitempty"`
	ProgressWriter  io.Writer                  `json:"-"`
}

// PreflightEvent represents a single streaming event emitted by PreflightStream.
// Designed for Connect-RPC v2 server-streaming and NDJSON consumers.
type PreflightEvent struct {
	Kind        string                      `json:"kind"` // "check", "format_probe", "summary"
	Check       *model.PreflightCheck       `json:"check,omitempty"`
	FormatProbe *model.PreflightFormatProbe `json:"format_probe,omitempty"`
	Summary     *model.PreflightData        `json:"summary,omitempty"`
}

// TargetResolver locates and validates a single FFmpeg installation.
type TargetResolver interface {
	ResolveInstallation(ctx context.Context, spec TargetSpec) (ResolvedTarget, error)
}

// QueryService exposes transport-agnostic read-only discovery and host inspection.
type QueryService interface {
	Version(ctx context.Context) (model.VersionData, error)
	Detect(ctx context.Context, req DetectRequest) (model.DetectData, error)
	Validate(ctx context.Context, req ValidateRequest) (ValidateResult, error)
	Hardware(ctx context.Context, req HardwareRequest) (model.HardwareData, error)
	Doctor(ctx context.Context, req DoctorRequest) (model.DoctorData, error)
	EnvStatus(ctx context.Context, req EnvStatusRequest) (model.EnvStatusData, error)
}

// CapabilitiesService exposes FFmpeg capability inspection and argument checking.
type CapabilitiesService interface {
	CapabilitiesAll(ctx context.Context, req CapabilitiesRequest) (model.CapabilitySet, error)
	CapabilitiesProfile(ctx context.Context, req CapabilitiesRequest) (model.CapabilityProfileData, error)
	CapabilitiesList(ctx context.Context, req CapabilitiesListRequest) (model.CapabilityListData, error)
	CapabilitiesHelp(ctx context.Context, req CapabilitiesHelpRequest) (model.CapabilityHelpData, error)
	CapabilitiesCommonArg(ctx context.Context, req CapabilitiesCommonArgRequest) (model.CapabilityHelpData, error)
	CapabilitiesInspect(ctx context.Context, req CapabilitiesInspectRequest) (model.CapabilityInspectData, error)
	CapabilitiesBatch(ctx context.Context, req CapabilitiesBatchRequest) (model.CapabilityBatchData, error)
	CapabilitiesCheckArgs(ctx context.Context, req CapabilitiesCheckArgsRequest) (model.CapabilityCheckArgsData, error)
}

// PreflightService exposes short-chain FFmpeg probing in both unary and streaming forms.
type PreflightService interface {
	Preflight(ctx context.Context, req PreflightRequest) (model.PreflightData, error)
	PreflightStream(ctx context.Context, req PreflightRequest) iter.Seq2[PreflightEvent, error]
}

// LifecycleService exposes transactional FFmpeg installation and environment mutations.
type LifecycleService interface {
	Install(ctx context.Context, req app.InstallRequest) (model.InstallData, error)
	OneKeyInstall(ctx context.Context, req app.OneKeyInstallRequest) (app.OneKeyInstallResult, error)
	Upgrade(ctx context.Context, req app.UpgradeRequest) (app.UpgradeResult, error)
	Uninstall(ctx context.Context, req app.UninstallRequest) (model.UninstallData, error)
	WriteEnv(ctx context.Context, req app.EnvWriteRequest) (model.EnvSetData, error)
	RollbackEnv(ctx context.Context, dataRoot, journalID, selfExecutable string, apply bool) (model.EnvSetData, error)
	RollbackJournal(ctx context.Context, dataRoot, journalID string, apply bool) (model.JournalActionData, error)
	ListManaged(ctx context.Context, dataRoot string) ([]app.ManagedInstallation, error)
}

// Service is the unified Core Engine contract implemented by *Core and test stubs.
type Service interface {
	TargetResolver
	QueryService
	CapabilitiesService
	PreflightService
	LifecycleService
	BuildInfo() buildinfo.Info
}
