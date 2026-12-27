// Package enginetest provides deterministic test doubles for internal/engine.Service
// so RPC, CLI, Connect-RPC, and MCP adapter tests stay decoupled from FFmpeg binaries.
package enginetest

import (
	"context"
	"iter"
	"sync/atomic"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
)

// StubEngine is a deterministic, zero-subprocess engine.Service double.
type StubEngine struct {
	Info buildinfo.Info

	Calls atomic.Int64

	OnResolveInstallation   func(ctx context.Context, spec engine.TargetSpec) (engine.ResolvedTarget, error)
	OnVersion               func(ctx context.Context) (model.VersionData, error)
	OnDetect                func(ctx context.Context, req engine.DetectRequest) (model.DetectData, error)
	OnValidate              func(ctx context.Context, req engine.ValidateRequest) (engine.ValidateResult, error)
	OnHardware              func(ctx context.Context, req engine.HardwareRequest) (model.HardwareData, error)
	OnDoctor                func(ctx context.Context, req engine.DoctorRequest) (model.DoctorData, error)
	OnEnvStatus             func(ctx context.Context, req engine.EnvStatusRequest) (model.EnvStatusData, error)
	OnCapabilitiesAll       func(ctx context.Context, req engine.CapabilitiesRequest) (model.CapabilitySet, error)
	OnCapabilitiesProfile   func(ctx context.Context, req engine.CapabilitiesRequest) (model.CapabilityProfileData, error)
	OnCapabilitiesList      func(ctx context.Context, req engine.CapabilitiesListRequest) (model.CapabilityListData, error)
	OnCapabilitiesHelp      func(ctx context.Context, req engine.CapabilitiesHelpRequest) (model.CapabilityHelpData, error)
	OnCapabilitiesCommonArg func(ctx context.Context, req engine.CapabilitiesCommonArgRequest) (model.CapabilityHelpData, error)
	OnCapabilitiesInspect   func(ctx context.Context, req engine.CapabilitiesInspectRequest) (model.CapabilityInspectData, error)
	OnCapabilitiesBatch     func(ctx context.Context, req engine.CapabilitiesBatchRequest) (model.CapabilityBatchData, error)
	OnCapabilitiesCheckArgs func(ctx context.Context, req engine.CapabilitiesCheckArgsRequest) (model.CapabilityCheckArgsData, error)
	OnPreflight             func(ctx context.Context, req engine.PreflightRequest) (model.PreflightData, error)
	OnPreflightStream       func(ctx context.Context, req engine.PreflightRequest) iter.Seq2[engine.PreflightEvent, error]
}

var _ engine.Service = (*StubEngine)(nil)

func NewStub() *StubEngine {
	return &StubEngine{
		Info: buildinfo.New("v1.4.0-stub", "deadbeef", "2026-12-20T00:00:00Z"),
	}
}

func (s *StubEngine) BuildInfo() buildinfo.Info {
	return s.Info
}

func (s *StubEngine) ResolveInstallation(ctx context.Context, spec engine.TargetSpec) (engine.ResolvedTarget, error) {
	s.Calls.Add(1)
	if s.OnResolveInstallation != nil {
		return s.OnResolveInstallation(ctx, spec)
	}
	inst := model.Installation{
		ID:      "inst-stub-1",
		Status:  "healthy",
		Version: "n9.0.2",
		RootDir: "/stub/ffmpeg",
		FFmpeg:  "/stub/ffmpeg/ffmpeg",
	}
	return engine.ResolvedTarget{
		Installation: inst,
		Reports: map[string]model.ValidateData{
			inst.ID: {Schema: model.ValidateSchema, InstallationID: inst.ID, Status: "healthy"},
		},
	}, nil
}

func (s *StubEngine) Version(ctx context.Context) (model.VersionData, error) {
	s.Calls.Add(1)
	if s.OnVersion != nil {
		return s.OnVersion(ctx)
	}
	return model.VersionData{
		Schema:    model.VersionSchema,
		Name:      "OneMoreFFmpeg",
		Version:   s.Info.Version,
		GoVersion: s.Info.GoVersion,
		GitCommit: s.Info.Commit,
		BuildTime: s.Info.BuildTime,
		OS:        s.Info.OS,
		Arch:      s.Info.Arch,
	}, nil
}

func (s *StubEngine) Detect(ctx context.Context, req engine.DetectRequest) (model.DetectData, error) {
	s.Calls.Add(1)
	if s.OnDetect != nil {
		return s.OnDetect(ctx, req)
	}
	return model.DetectData{
		Schema: model.DetectSchema,
		Installations: []model.Installation{
			{ID: "inst-stub-1", Status: "healthy", Version: "n9.0.2", RootDir: "/stub/ffmpeg", FFmpeg: "/stub/ffmpeg/ffmpeg"},
		},
	}, nil
}

func (s *StubEngine) Validate(ctx context.Context, req engine.ValidateRequest) (engine.ValidateResult, error) {
	s.Calls.Add(1)
	if s.OnValidate != nil {
		return s.OnValidate(ctx, req)
	}
	inst := model.Installation{ID: "inst-stub-1", Status: "healthy", Version: "n9.0.2"}
	return engine.ValidateResult{
		Installation: inst,
		Report:       model.ValidateData{Schema: model.ValidateSchema, InstallationID: inst.ID, Status: "healthy"},
	}, nil
}

func (s *StubEngine) Hardware(ctx context.Context, req engine.HardwareRequest) (model.HardwareData, error) {
	s.Calls.Add(1)
	if s.OnHardware != nil {
		return s.OnHardware(ctx, req)
	}
	return model.HardwareData{
		Schema: model.HardwareSchema,
		Host:   model.HardwareHost{OS: s.Info.OS, Arch: s.Info.Arch},
		CPU:    model.HardwareCPU{Brand: "Stub CPU", PhysicalCores: 8, LogicalCores: 16},
		GPUs: []model.GPUAdapter{
			{Index: 0, Name: "Stub RTX", Vendor: "nvidia", Kind: "discrete", DedicatedVRAMMB: 8192},
		},
	}, nil
}

func (s *StubEngine) Doctor(ctx context.Context, req engine.DoctorRequest) (model.DoctorData, error) {
	s.Calls.Add(1)
	if s.OnDoctor != nil {
		return s.OnDoctor(ctx, req)
	}
	return model.DoctorData{
		Schema:  model.DoctorSchema,
		Healthy: true,
		Checks:  []model.Check{{Name: "runtime_baseline", OK: true, Detail: "stub ok"}},
	}, nil
}

func (s *StubEngine) EnvStatus(ctx context.Context, req engine.EnvStatusRequest) (model.EnvStatusData, error) {
	s.Calls.Add(1)
	if s.OnEnvStatus != nil {
		return s.OnEnvStatus(ctx, req)
	}
	return model.EnvStatusData{Schema: model.EnvStatusSchema, CurrentType: "symlink"}, nil
}

func (s *StubEngine) CapabilitiesAll(ctx context.Context, req engine.CapabilitiesRequest) (model.CapabilitySet, error) {
	s.Calls.Add(1)
	if s.OnCapabilitiesAll != nil {
		return s.OnCapabilitiesAll(ctx, req)
	}
	return model.CapabilitySet{Schema: model.CapabilitiesSchema, InstallationID: "inst-stub-1"}, nil
}

func (s *StubEngine) CapabilitiesProfile(ctx context.Context, req engine.CapabilitiesRequest) (model.CapabilityProfileData, error) {
	s.Calls.Add(1)
	if s.OnCapabilitiesProfile != nil {
		return s.OnCapabilitiesProfile(ctx, req)
	}
	return model.CapabilityProfileData{
		InstallationID: "inst-stub-1",
		Fingerprint:    "fp-stub-profile",
		Version:        "n9.0.2",
		Status:         "healthy",
		Usable:         true,
		Counts:         map[string]int{"encoders": 2, "filters": 2, "hwaccels": 1},
		HasHWEncoders:  true,
		HWAccels:       []string{"cuda"},
		HWEncoders:     []string{"h264_nvenc"},
		Kinds: []model.CapabilityKindSummary{
			{Kind: "encoders", Count: 2, HardwareCount: 1, Available: true, Samples: []string{"libx264", "h264_nvenc"}},
			{Kind: "filters", Count: 2, HardwareCount: 0, Available: true, Samples: []string{"scale", "yadif"}},
		},
	}.Normalize(), nil
}

func (s *StubEngine) CapabilitiesList(ctx context.Context, req engine.CapabilitiesListRequest) (model.CapabilityListData, error) {
	s.Calls.Add(1)
	if s.OnCapabilitiesList != nil {
		return s.OnCapabilitiesList(ctx, req)
	}
	return model.CapabilityListData{
		Schema:         model.CapabilityListSchema,
		InstallationID: "inst-stub-1",
		Kind:           req.Kind,
		Entries: []model.CapabilityEntry{
			{Name: "libx264", Flags: "V....D", Description: "H.264 encoder"},
		},
	}, nil
}

func (s *StubEngine) CapabilitiesHelp(ctx context.Context, req engine.CapabilitiesHelpRequest) (model.CapabilityHelpData, error) {
	s.Calls.Add(1)
	if s.OnCapabilitiesHelp != nil {
		return s.OnCapabilitiesHelp(ctx, req)
	}
	return model.CapabilityHelpData{Schema: model.CapabilityHelpSchema, InstallationID: "inst-stub-1", Topic: req.Topic}, nil
}

func (s *StubEngine) CapabilitiesCommonArg(ctx context.Context, req engine.CapabilitiesCommonArgRequest) (model.CapabilityHelpData, error) {
	s.Calls.Add(1)
	if s.OnCapabilitiesCommonArg != nil {
		return s.OnCapabilitiesCommonArg(ctx, req)
	}
	return model.CapabilityHelpData{Schema: model.CapabilityHelpSchema, InstallationID: "inst-stub-1", Topic: req.RawArg}, nil
}

func (s *StubEngine) CapabilitiesInspect(ctx context.Context, req engine.CapabilitiesInspectRequest) (model.CapabilityInspectData, error) {
	s.Calls.Add(1)
	if s.OnCapabilitiesInspect != nil {
		return s.OnCapabilitiesInspect(ctx, req)
	}
	return model.CapabilityInspectData{Schema: model.CapabilityInspectSchema, InstallationID: "inst-stub-1"}, nil
}

func (s *StubEngine) CapabilitiesBatch(ctx context.Context, req engine.CapabilitiesBatchRequest) (model.CapabilityBatchData, error) {
	s.Calls.Add(1)
	if s.OnCapabilitiesBatch != nil {
		return s.OnCapabilitiesBatch(ctx, req)
	}
	return model.CapabilityBatchData{Schema: model.CapabilityBatchSchema, InstallationID: "inst-stub-1"}, nil
}

func (s *StubEngine) CapabilitiesCheckArgs(ctx context.Context, req engine.CapabilitiesCheckArgsRequest) (model.CapabilityCheckArgsData, error) {
	s.Calls.Add(1)
	if s.OnCapabilitiesCheckArgs != nil {
		return s.OnCapabilitiesCheckArgs(ctx, req)
	}
	return model.CapabilityCheckArgsData{Schema: model.CapabilityCheckArgsSchema, InstallationID: "inst-stub-1"}, nil
}

func (s *StubEngine) Preflight(ctx context.Context, req engine.PreflightRequest) (model.PreflightData, error) {
	s.Calls.Add(1)
	if s.OnPreflight != nil {
		return s.OnPreflight(ctx, req)
	}
	return model.PreflightData{
		Schema:         model.PreflightSchema,
		InstallationID: "inst-stub-1",
		Scope:          "targeted",
		Checks: []model.PreflightCheck{
			{Kind: "encoder", Name: "libx264", MediaType: "video", Status: model.PreflightStatusSupported, DurationMs: 5},
		},
	}, nil
}

func (s *StubEngine) PreflightStream(ctx context.Context, req engine.PreflightRequest) iter.Seq2[engine.PreflightEvent, error] {
	s.Calls.Add(1)
	if s.OnPreflightStream != nil {
		return s.OnPreflightStream(ctx, req)
	}
	return func(yield func(engine.PreflightEvent, error) bool) {
		data, err := s.Preflight(ctx, req)
		if err != nil {
			yield(engine.PreflightEvent{}, err)
			return
		}
		for i := range data.Checks {
			chk := data.Checks[i]
			if !yield(engine.PreflightEvent{Kind: "check", Check: &chk}, nil) {
				return
			}
		}
		yield(engine.PreflightEvent{Kind: "summary", Summary: &data}, nil)
	}
}

func (s *StubEngine) Install(_ context.Context, _ app.InstallRequest) (model.InstallData, error) {
	return model.InstallData{}, apperrors.New(apperrors.E1001, "stub install not configured")
}

func (s *StubEngine) OneKeyInstall(_ context.Context, _ app.OneKeyInstallRequest) (app.OneKeyInstallResult, error) {
	return app.OneKeyInstallResult{}, apperrors.New(apperrors.E1001, "stub one-key-install not configured")
}

func (s *StubEngine) Upgrade(_ context.Context, _ app.UpgradeRequest) (app.UpgradeResult, error) {
	return app.UpgradeResult{}, apperrors.New(apperrors.E1001, "stub upgrade not configured")
}

func (s *StubEngine) Uninstall(_ context.Context, _ app.UninstallRequest) (model.UninstallData, error) {
	return model.UninstallData{}, apperrors.New(apperrors.E1001, "stub uninstall not configured")
}

func (s *StubEngine) WriteEnv(_ context.Context, _ app.EnvWriteRequest) (model.EnvSetData, error) {
	return model.EnvSetData{}, apperrors.New(apperrors.E1001, "stub write-env not configured")
}

func (s *StubEngine) RollbackEnv(_ context.Context, _, _, _ string, _ bool) (model.EnvSetData, error) {
	return model.EnvSetData{}, apperrors.New(apperrors.E1001, "stub rollback-env not configured")
}

func (s *StubEngine) RollbackJournal(_ context.Context, _, _ string, _ bool) (model.JournalActionData, error) {
	return model.JournalActionData{}, apperrors.New(apperrors.E1001, "stub rollback-journal not configured")
}

func (s *StubEngine) ListManaged(_ context.Context, _ string) ([]app.ManagedInstallation, error) {
	return nil, nil
}
