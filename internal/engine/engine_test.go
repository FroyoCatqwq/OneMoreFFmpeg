package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
)

func setFakeEnv(t *testing.T, pairs []string) {
	t.Helper()
	for _, kv := range pairs {
		k, v, ok := strings.Cut(kv, "=")
		if ok {
			t.Setenv(k, v)
		}
	}
}

func TestCoreEngineVersionHardwareDetectAndDoctor(t *testing.T) {
	dataRoot := t.TempDir()
	eng := engine.New(engine.Config{
		Version:  buildinfo.New("v1.4.0-engine-test", "abc1234", "2026-12-20T00:00:00Z"),
		DataRoot: dataRoot,
	})

	ver, err := eng.Version(t.Context())
	require.NoError(t, err)
	require.Equal(t, model.VersionSchema, ver.Schema)
	require.Equal(t, "v1.4.0-engine-test", ver.Version)
	require.Equal(t, "abc1234", ver.GitCommit)

	hw, err := eng.Hardware(t.Context(), engine.HardwareRequest{SkipRuntimeProbe: true})
	require.NoError(t, err)
	require.Equal(t, model.HardwareSchema, hw.Schema)
	require.NotEmpty(t, hw.Host.OS)
	require.NotEmpty(t, hw.Host.Arch)

	det, err := eng.Detect(t.Context(), engine.DetectRequest{
		Options: detect.Options{Dir: t.TempDir(), NoPath: true, NoEnv: true, NoCommon: true, NoManaged: true},
	})
	require.NoError(t, err)
	require.Equal(t, model.DetectSchema, det.Schema)
	require.Empty(t, det.Installations)

	doc, err := eng.Doctor(t.Context(), engine.DoctorRequest{DataRoot: dataRoot})
	require.NoError(t, err)
	require.Equal(t, model.DoctorSchema, doc.Schema)

	_, strictErr := eng.Doctor(t.Context(), engine.DoctorRequest{DataRoot: dataRoot, Strict: true})
	if !doc.Healthy {
		require.Error(t, strictErr)
		require.Equal(t, apperrors.E6006, apperrors.From(strictErr).Code)
	}

	envStatus, err := eng.EnvStatus(t.Context(), engine.EnvStatusRequest{DataRoot: dataRoot})
	require.NoError(t, err)
	require.Equal(t, model.EnvStatusSchema, envStatus.Schema)
}

func TestCoreEngineResolveInstallationAndAmbiguousError(t *testing.T) {
	fake1 := testutil.NewFakeFFmpeg(t)
	fake2 := testutil.NewFakeFFmpeg(t)
	setFakeEnv(t, fake1.CapabilityEnv())

	eng := engine.Default(buildinfo.New("v1.4.0-test", "", ""))

	// Conflicting selectors fail with OMF-E7001.
	_, err := eng.ResolveInstallation(t.Context(), engine.TargetSpec{
		Dir:        fake1.Dir,
		FFmpegPath: fake1.FFmpegPath,
	})
	require.Error(t, err)
	require.Equal(t, apperrors.E7001, apperrors.From(err).Code)

	// Explicit dir resolves cleanly and populates validation reports.
	res, err := eng.ResolveInstallation(t.Context(), engine.TargetSpec{
		Dir:           fake1.Dir,
		RequireUsable: true,
	})
	require.NoError(t, err)
	require.NotEmpty(t, res.Installation.ID)
	require.Contains(t, res.Reports, res.Installation.ID)

	// Validate consumes the target cleanly.
	val, err := eng.Validate(t.Context(), engine.ValidateRequest{
		Target: engine.TargetSpec{Dir: fake1.Dir},
	})
	require.NoError(t, err)
	require.Equal(t, res.Installation.ID, val.Report.InstallationID)

	// Auto-discovery across two roots yields typed *AmbiguousInstallationsError (no TTY coupling).
	_, ambigErr := eng.ResolveInstallation(t.Context(), engine.TargetSpec{
		RequireUsable: true,
		CommandLabel:  "capabilities",
		Detect: detect.Options{
			Roots:     []string{fake1.Dir, fake2.Dir},
			Scan:      true,
			Recursive: true,
			NoPath:    true,
			NoEnv:     true,
			NoCommon:  true,
			NoManaged: true,
		},
	})
	ambig, ok := errors.AsType[*engine.AmbiguousInstallationsError](ambigErr)
	require.True(t, ok, "expected AmbiguousInstallationsError, got %v", ambigErr)
	require.Len(t, ambig.Candidates, 2)
}

func TestCoreEngineCapabilitiesAndPreflightStream(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setFakeEnv(t, fake.CapabilityEnv())

	eng := engine.New(engine.Config{
		Version:  buildinfo.New("v1.4.0-test", "", ""),
		DataRoot: t.TempDir(),
	})
	target := engine.TargetSpec{Dir: fake.Dir, RequireUsable: true}

	list, err := eng.CapabilitiesList(t.Context(), engine.CapabilitiesListRequest{
		Base: engine.CapabilitiesRequest{Target: target, NoCache: true},
		Kind: "encoders",
	})
	require.NoError(t, err)
	require.Equal(t, "encoders", list.Kind)
	require.NotEmpty(t, list.Entries)

	helpData, err := eng.CapabilitiesHelp(t.Context(), engine.CapabilitiesHelpRequest{
		Base:  engine.CapabilitiesRequest{Target: target, NoCache: true},
		Topic: "encoder=libx264",
	})
	require.NoError(t, err)
	require.Equal(t, "encoder=libx264", helpData.Topic)

	insp, err := eng.CapabilitiesInspect(t.Context(), engine.CapabilitiesInspectRequest{
		Base: engine.CapabilitiesRequest{Target: target, NoCache: true},
		Args: []string{"-c:v", "libx264"},
	})
	require.NoError(t, err)
	require.Equal(t, model.CapabilityInspectSchema, insp.Schema)

	chk, err := eng.CapabilitiesCheckArgs(t.Context(), engine.CapabilitiesCheckArgsRequest{
		Base:     engine.CapabilitiesRequest{Target: target, NoCache: true},
		Commands: []string{"ffmpeg -i in.mp4 -c:v libx264 out.mp4"},
		Options:  capabilities.CheckArgsOptions{StaticOnly: true},
	})
	require.NoError(t, err)
	require.Len(t, chk.Results, 1)

	var events []engine.PreflightEvent
	for ev, serr := range eng.PreflightStream(t.Context(), engine.PreflightRequest{
		Target:       target,
		Codecs:       []string{"libx264"},
		NoCache:      true,
		SkipHardware: true,
	}) {
		require.NoError(t, serr)
		events = append(events, ev)
	}
	require.GreaterOrEqual(t, len(events), 2)
	require.Equal(t, "summary", events[len(events)-1].Kind)
	require.NotNil(t, events[len(events)-1].Summary)

	// Verify early break on PreflightStream iterator does not panic.
	var brokenCount int
	for _, serr := range eng.PreflightStream(t.Context(), engine.PreflightRequest{
		Target:       target,
		Codecs:       []string{"libx264"},
		NoCache:      true,
		SkipHardware: true,
	}) {
		require.NoError(t, serr)
		brokenCount++
		break
	}
	require.Equal(t, 1, brokenCount)
}
