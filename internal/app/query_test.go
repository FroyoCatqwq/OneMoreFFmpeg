package app_test

import (
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/hardware"
	"github.com/stretchr/testify/require"
)

func TestQueryServiceDetectAndHardware(t *testing.T) {
	t.Parallel()

	svc := app.DefaultQueryService()

	emptyDir := t.TempDir()
	detectData, err := svc.Detect(t.Context(), detect.Options{
		Dir:       emptyDir,
		NoPath:    true,
		NoEnv:     true,
		NoCommon:  true,
		NoManaged: true,
	})
	require.NoError(t, err)
	require.Equal(t, model.DetectSchema, detectData.Schema)
	require.Empty(t, detectData.Installations)

	hw, err := svc.Hardware(t.Context(), hardware.Options{
		SkipRuntimeProbe: true,
		DataRoot:         t.TempDir(),
	})
	require.NoError(t, err)
	require.Equal(t, model.HardwareSchema, hw.Schema)
	require.NotEmpty(t, hw.Host.OS)
	require.NotEmpty(t, hw.Host.Arch)
}
