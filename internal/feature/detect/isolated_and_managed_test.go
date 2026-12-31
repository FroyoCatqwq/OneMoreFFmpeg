package detect_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	appdetect "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestDetectManagedSourceDecoupledFromCommonAndIsolatedMode(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("ONE_MORE_FFMPEG_HOME", dataRoot)

	managedBin := filepath.Join(dataRoot, "apps", "official", "latest", "deadbeef01234567", "bin")
	managedFake := testutil.NewFakeFFmpegAt(t, managedBin)
	envFake := testutil.NewFakeFFmpeg(t)
	pathFake := testutil.NewFakeFFmpeg(t)

	t.Setenv("ONE_MORE_FFMPEG_DIR", envFake.Dir)
	t.Setenv("FFMPEG_DIR", "")
	t.Setenv("PATH", pathFake.Dir)

	// 1. NoCommon=true still discovers managed installations as source "managed".
	opts := appdetect.DefaultOptions()
	opts.NoPath = true
	opts.NoEnv = true
	opts.NoCommon = true
	opts.NoManaged = false
	opts.NoValidate = true
	res, err := appdetect.New().Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Len(t, res.Installations, 1)
	require.Equal(t, normalizeTestPath(managedFake.Dir), normalizeTestPath(res.Installations[0].RootDir))
	require.Equal(t, []string{"managed"}, res.Installations[0].Sources)

	// 2. NoManaged=true suppresses managed installations cleanly.
	opts.NoManaged = true
	resNone, err := appdetect.New().Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Empty(t, resNone.Installations)

	// 3. Isolated=true skips host env (ONE_MORE_FFMPEG_DIR) & common_dir while keeping managed + PATH.
	isoOpts := appdetect.DefaultOptions()
	isoOpts.Isolated = true
	isoOpts.NoValidate = true
	isoRes, err := appdetect.New().Detect(t.Context(), isoOpts)
	require.NoError(t, err)
	roots := make([]string, 0, len(isoRes.Installations))
	for _, inst := range isoRes.Installations {
		roots = append(roots, normalizeTestPath(inst.RootDir))
		require.NotContains(t, inst.Sources, "env")
		require.NotContains(t, inst.Sources, "common_dir")
	}
	require.Contains(t, roots, normalizeTestPath(managedFake.Dir))
	require.Contains(t, roots, normalizeTestPath(pathFake.Dir))
	require.NotContains(t, roots, normalizeTestPath(envFake.Dir))

	// 4. OMF_ISOLATED=1 enables isolation automatically across transports,
	//    while explicit IsolatedExplicit=true + Isolated=false overrides it.
	t.Setenv("OMF_ISOLATED", "1")
	envIsoOpts := appdetect.DefaultOptions()
	envIsoOpts.NoPath = true
	envIsoOpts.NoManaged = true
	envIsoOpts.NoValidate = true
	envIsoRes, err := appdetect.New().Detect(t.Context(), envIsoOpts)
	require.NoError(t, err)
	require.Empty(t, envIsoRes.Installations, "OMF_ISOLATED=1 must skip ONE_MORE_FFMPEG_DIR")

	overrideOpts := envIsoOpts
	overrideOpts.NoCommon = true
	overrideOpts.Isolated = false
	overrideOpts.IsolatedExplicit = true
	overrideRes, err := appdetect.New().Detect(t.Context(), overrideOpts)
	require.NoError(t, err)
	require.Len(t, overrideRes.Installations, 1)
	require.Equal(t, normalizeTestPath(envFake.Dir), normalizeTestPath(overrideRes.Installations[0].RootDir))

	// 5. ResolveInstallation and ValidateDir with empty --dir must NOT be hijacked by managed installs.
	emptyDir := t.TempDir()
	_, valErr := appdetect.New().ValidateDir(t.Context(), emptyDir, appdetect.DefaultOptions())
	require.Error(t, valErr)
	require.Equal(t, apperrors.E1002, apperrors.From(valErr).Code)

	eng := engine.New(engine.Config{Version: buildinfo.New("v1.4.12-test", "", ""), DataRoot: dataRoot})
	_, resErr := eng.ResolveInstallation(t.Context(), engine.TargetSpec{Dir: emptyDir, RequireUsable: true})
	require.Error(t, resErr)
	require.Equal(t, apperrors.E1002, apperrors.From(resErr).Code)

	// 6. DefaultTarget.FromEnv honors OMF_ISOLATED=1 by skipping ONE_MORE_FFMPEG_DIR.
	dt := engine.DefaultTarget{FromEnv: true}
	applied := dt.ApplyTo(engine.TargetSpec{}, dataRoot, []string{
		"OMF_ISOLATED=1",
		"ONE_MORE_FFMPEG_DIR=" + envFake.Dir,
		"FFMPEG_DIR=" + envFake.Dir,
	})
	require.NotEqual(t, envFake.Dir, applied.Dir)
}
