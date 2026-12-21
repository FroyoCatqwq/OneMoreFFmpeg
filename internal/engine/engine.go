package engine

import (
	"context"
	"strings"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/doctor"
	appenv "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/env"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/hardware"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

const defaultDoctorRunnerTimeout = 15 * time.Second

// Config injects concrete feature implementations and build metadata into Core.
type Config struct {
	Version         buildinfo.Info
	DataRoot        string
	Detector        *detect.Detector
	Collector       *capabilities.Collector
	PreflightRunner *preflight.Runner
	DoctorRunner    *ffexec.Runner
}

// Core is the production implementation of Service.
type Core struct {
	cfg Config
}

var _ Service = (*Core)(nil)

// New constructs a Core engine with the supplied configuration.
func New(cfg Config) *Core {
	return &Core{cfg: cfg}
}

// Default constructs a Core engine wired with default production components.
// Collector is shared with PreflightRunner so daemon sessions (serve / mcp)
// reuse a single L1 otter cache across capabilities and preflight queries.
func Default(version buildinfo.Info) *Core {
	collector := capabilities.New()
	runner := preflight.New()
	runner.Collector = collector
	return New(Config{
		Version:         version,
		Detector:        detect.New(),
		Collector:       collector,
		PreflightRunner: runner,
	})
}

func (c *Core) BuildInfo() buildinfo.Info {
	if c == nil {
		return buildinfo.Info{}
	}
	return c.cfg.Version
}

func (c *Core) detector() *detect.Detector {
	if c != nil && c.cfg.Detector != nil {
		return c.cfg.Detector
	}
	return detect.New()
}

func (c *Core) collector() *capabilities.Collector {
	if c != nil && c.cfg.Collector != nil {
		return c.cfg.Collector
	}
	return capabilities.New()
}

func (c *Core) preflightRunner() *preflight.Runner {
	if c != nil && c.cfg.PreflightRunner != nil {
		return c.cfg.PreflightRunner
	}
	return preflight.New()
}

func (c *Core) doctorRunner() ffexec.Runner {
	if c != nil && c.cfg.DoctorRunner != nil {
		return *c.cfg.DoctorRunner
	}
	return ffexec.Runner{Timeout: defaultDoctorRunnerTimeout}
}

func (c *Core) resolveDataRoot(explicit string) string {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return trimmed
	}
	if c != nil && strings.TrimSpace(c.cfg.DataRoot) != "" {
		return strings.TrimSpace(c.cfg.DataRoot)
	}
	root, _ := paths.DataRoot()
	return root
}

func (c *Core) Version(_ context.Context) (model.VersionData, error) {
	info := c.BuildInfo()
	return model.VersionData{
		Schema:    model.VersionSchema,
		Name:      "OneMoreFFmpeg",
		Version:   info.Version,
		GoVersion: info.GoVersion,
		GitCommit: info.Commit,
		BuildTime: info.BuildTime,
		OS:        info.OS,
		Arch:      info.Arch,
	}, nil
}

func (c *Core) Detect(ctx context.Context, req DetectRequest) (model.DetectData, error) {
	result, err := c.detector().Detect(ctx, req.Options)
	if err != nil {
		return model.DetectData{}, err
	}
	return model.DetectData{
		Schema:        model.DetectSchema,
		Installations: result.Installations,
		Errors:        result.Errors,
	}, nil
}

func (c *Core) Validate(ctx context.Context, req ValidateRequest) (ValidateResult, error) {
	var selected model.Installation
	reports := req.Reports
	if req.Installation != nil {
		selected = *req.Installation
	} else {
		spec := req.Target
		if spec.CommandLabel == "" {
			spec.CommandLabel = "validate"
		}
		// Validate is always real-time and strictly read-only.
		spec.Detect.NoCache = true
		spec.Detect.WriteCache = false
		resolved, err := c.ResolveInstallation(ctx, spec)
		if err != nil {
			return ValidateResult{}, err
		}
		selected = resolved.Installation
		reports = resolved.Reports
	}
	report, ok := reports[selected.ID]
	if !ok {
		return ValidateResult{}, apperrors.New(apperrors.E9001, "validation report missing")
	}
	return ValidateResult{
		Report:       report,
		Installation: selected,
	}, nil
}

func (c *Core) Hardware(ctx context.Context, req HardwareRequest) (model.HardwareData, error) {
	return hardware.Collect(ctx, hardware.Options{
		IncludeVirtual:   req.IncludeVirtual,
		SkipRuntimeProbe: req.SkipRuntimeProbe,
		DataRoot:         c.resolveDataRoot(req.DataRoot),
	})
}

func (c *Core) Doctor(ctx context.Context, req DoctorRequest) (model.DoctorData, error) {
	dataRoot := c.resolveDataRoot(req.DataRoot)
	if dataRoot == "" {
		var err error
		dataRoot, err = paths.DataRoot()
		if err != nil {
			return model.DoctorData{}, err
		}
	}
	report, err := doctor.Run(ctx, doctor.Options{
		DataRoot: dataRoot,
		Env:      req.Env,
		Runner:   c.doctorRunner(),
	})
	if err != nil {
		return model.DoctorData{}, err
	}
	if req.Strict && !report.Healthy {
		failed := make([]string, 0)
		for _, check := range report.Checks {
			if !check.OK {
				detail := truncateRunes(strings.Join(strings.Fields(check.Detail), " "), 80)
				failed = append(failed, check.Name+" ("+detail+")")
			}
		}
		msg := "doctor detected an unhealthy state"
		if len(failed) > 0 {
			msg += ": " + truncateRunes(strings.Join(failed, "; "), 160)
		}
		return report, apperrors.New(apperrors.E6006, msg).WithDetails(map[string]any{"report": report})
	}
	return report, nil
}

func (c *Core) EnvStatus(_ context.Context, req EnvStatusRequest) (model.EnvStatusData, error) {
	dataRoot := c.resolveDataRoot(req.DataRoot)
	if dataRoot == "" {
		var err error
		dataRoot, err = paths.DataRoot()
		if err != nil {
			return model.EnvStatusData{}, err
		}
	}
	return appenv.Status(appenv.Options{DataRoot: dataRoot, Env: req.Env}), nil
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + "..."
}
