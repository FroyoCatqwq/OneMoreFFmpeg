package app

import (
	"context"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/doctor"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/hardware"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight"
)

// QueryService is the unified read-only application service boundary shared by
// the CLI today and by the v1.4 Local Server and MCP stdio adapter.
type QueryService struct {
	Detector        *detect.Detector
	Collector       *capabilities.Collector
	PreflightRunner *preflight.Runner
}

// DefaultQueryService returns a QueryService wired with production feature implementations.
func DefaultQueryService() *QueryService {
	return &QueryService{
		Detector:        detect.New(),
		Collector:       capabilities.New(),
		PreflightRunner: preflight.New(),
	}
}

func (s *QueryService) detector() *detect.Detector {
	if s != nil && s.Detector != nil {
		return s.Detector
	}
	return detect.New()
}

func (s *QueryService) collector() *capabilities.Collector {
	if s != nil && s.Collector != nil {
		return s.Collector
	}
	return capabilities.New()
}

func (s *QueryService) preflightRunner() *preflight.Runner {
	if s != nil && s.PreflightRunner != nil {
		return s.PreflightRunner
	}
	return preflight.New()
}

// Detect discovers FFmpeg installations and returns the canonical DetectData payload.
func (s *QueryService) Detect(ctx context.Context, opts detect.Options) (model.DetectData, error) {
	result, err := s.detector().Detect(ctx, opts)
	if err != nil {
		return model.DetectData{}, err
	}
	return model.DetectData{
		Schema:        model.DetectSchema,
		Installations: result.Installations,
		Errors:        result.Errors,
	}, nil
}

// Hardware collects host CPU, GPU, memory, and acceleration runtime details.
func (s *QueryService) Hardware(ctx context.Context, opts hardware.Options) (model.HardwareData, error) {
	return hardware.Collect(ctx, opts)
}

// Capabilities collects the full FFmpeg capability set for a validated installation.
func (s *QueryService) Capabilities(ctx context.Context, opts capabilities.Options) (model.CapabilitySet, error) {
	return s.collector().Collect(ctx, opts)
}

// Preflight runs short-chain FFmpeg capability and output-format probes.
func (s *QueryService) Preflight(ctx context.Context, opts preflight.Options) (model.PreflightData, error) {
	return s.preflightRunner().Run(ctx, opts)
}

// Doctor evaluates the local installation and PATH environment health.
func (s *QueryService) Doctor(ctx context.Context, opts doctor.Options) (model.DoctorData, error) {
	return doctor.Run(ctx, opts)
}
