package contracts_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestValidateCommandDataRejectsMismatch(t *testing.T) {
	data := map[string]any{"schema": model.DoctorSchema}
	require.NoError(t, contracts.ValidateCommandData("doctor", data))
	err := contracts.ValidateCommandData("version", data)
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)
	require.Equal(t, "version", typed.Details["command"])
}

func TestValidateCommandDataRejectsUnknownCommand(t *testing.T) {
	err := contracts.ValidateCommandData("not-a-command", map[string]any{"schema": model.VersionSchema})
	require.Error(t, err)
}

func TestCommandDataSchemasCoverAllFrozenCommands(t *testing.T) {
	schemas := contracts.CommandDataSchemas()
	require.Len(t, schemas, 23)
	require.Contains(t, schemas["hardware"], model.HardwareSchema)
	require.Contains(t, schemas["preflight"], model.PreflightSchema)
	for _, schema := range []string{model.CapabilitiesSchema, model.CapabilityListSchema, model.CapabilityHelpSchema, model.CapabilityInspectSchema, model.CapabilityBatchSchema, model.CapabilityCheckArgsSchema} {
		require.Contains(t, schemas["capabilities"], schema)
	}

	// Mutating returned maps and slices must never alter internal contract state.
	schemas["capabilities"][0] = "onemoreffmpeg.tampered/v1"
	delete(schemas, "version")
	schemas["injected"] = []string{model.VersionSchema}

	fresh, ok := contracts.AllowedDataSchemas("capabilities")
	require.True(t, ok)
	require.Equal(t, []string{model.CapabilitiesSchema, model.CapabilityListSchema, model.CapabilityHelpSchema, model.CapabilityInspectSchema, model.CapabilityBatchSchema, model.CapabilityCheckArgsSchema}, fresh)
	require.NoError(t, contracts.ValidateCommandData("version", map[string]any{"schema": model.VersionSchema}))
	require.NoError(t, contracts.ValidateResult("version", model.VersionData{
		Schema: model.VersionSchema, Name: "one-more-ffmpeg", Version: "1.3.0-pre1",
		GoVersion: "go1.27.5", OS: "windows", Arch: "amd64",
	}))
	require.Error(t, contracts.ValidateResult("version", map[string]any{"schema": model.DoctorSchema}))
}

func TestErrorObjectFieldsAreValid(t *testing.T) {
	require.NoError(t, contracts.ErrorObjectFieldsAreValid("OMF-E7001", "bad usage", map[string]any{}, ""))
	require.Error(t, contracts.ErrorObjectFieldsAreValid("OMF-X9999", "x", map[string]any{}, ""))
	require.Error(t, contracts.ErrorObjectFieldsAreValid("OMF-E7001", "", map[string]any{}, ""))
	require.Error(t, contracts.ErrorObjectFieldsAreValid("OMF-E7001", "ok", nil, ""))
	long := make([]byte, 501)
	for i := range long {
		long[i] = 'a'
	}
	require.Error(t, contracts.ErrorObjectFieldsAreValid("OMF-E7001", "ok", map[string]any{}, string(long)))
	require.Error(t, contracts.ErrorObjectFieldsAreValid("OMF-E7001", "ok", map[string]any{}, "token ghp_abcdefghijklmnopqrstuvwxyz"))
}
