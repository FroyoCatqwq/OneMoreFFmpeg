package model_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestDetectDataNilSlicesMarshalAsArrays(t *testing.T) {
	raw, err := json.Marshal(model.DetectData{Schema: model.DetectSchema})
	require.NoError(t, err)
	text := string(raw)
	require.Contains(t, text, `"installations":[]`)
	require.Contains(t, text, `"errors":[]`)
}

func TestInstallationNilSlicesMarshalAsArrays(t *testing.T) {
	raw, err := json.Marshal(model.Installation{ID: "inst"})
	require.NoError(t, err)
	text := string(raw)
	require.Contains(t, text, `"sources":[]`)
	require.Contains(t, text, `"warnings":[]`)
}

func TestValidateDataNilSlicesMarshalAsArrays(t *testing.T) {
	raw, err := json.Marshal(model.ValidateData{Schema: model.ValidateSchema})
	require.NoError(t, err)
	text := string(raw)
	require.Contains(t, text, `"checks":[]`)
	require.Contains(t, text, `"warnings":[]`)
}

func TestCapabilitySetNilSlicesMarshalAsArrays(t *testing.T) {
	raw, err := json.Marshal(model.CapabilitySet{Schema: model.CapabilitiesSchema})
	require.NoError(t, err)
	text := string(raw)
	require.Contains(t, text, `"commands":{}`)
	require.Contains(t, text, `"muxers":[]`)
	require.Contains(t, text, `"decoders":[]`)
	require.Contains(t, text, `"warnings":[]`)
}

func TestKnownDataSchemasReturnsDefensiveCopy(t *testing.T) {
	schemas := model.KnownDataSchemas()
	require.True(t, model.IsKnownDataSchema(model.VersionSchema))
	delete(schemas, model.VersionSchema)
	schemas["onemoreffmpeg.tampered/v1"] = struct{}{}

	require.True(t, model.IsKnownDataSchema(model.VersionSchema))
	require.False(t, model.IsKnownDataSchema("onemoreffmpeg.tampered/v1"))
}
