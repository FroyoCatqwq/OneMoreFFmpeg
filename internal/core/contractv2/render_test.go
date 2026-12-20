package contractv2_test

import (
	"bytes"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/stretchr/testify/require"
)

func TestRenderSingleBytesJSONAndCBORParity(t *testing.T) {
	t.Parallel()

	sample := model.HardwareData{
		Schema: model.HardwareSchema,
		Host:   model.HardwareHost{OS: "linux", Arch: "amd64"},
		CPU:    model.HardwareCPU{Brand: "Ryzen 9", PhysicalCores: 16, LogicalCores: 32},
		GPUs: []model.GPUAdapter{
			{Index: 0, Name: "RTX 4060", Vendor: "nvidia", Kind: "discrete", DedicatedVRAMMB: 8192},
			{Index: 1, Name: "Radeon 610M", Vendor: "amd", Kind: "integrated", DedicatedVRAMMB: 512},
		},
	}

	jsonFiltered, err := contractv2.RenderSingleBytes(contractv2.RenderOptions{
		Command:   "hardware",
		Data:      sample,
		Format:    contractv2.FormatJSON,
		Detail:    "standard",
		DetailSet: true,
		Where:     `vendor == "nvidia"`,
	})
	require.NoError(t, err)
	require.NoError(t, contractv2.ValidateEnvelopeJSON(jsonFiltered))

	var filteredEnv contractv2.Envelope[contractv2.HardwareView]
	require.NoError(t, contractv2.Decode(contractv2.FormatJSON, jsonFiltered, &filteredEnv))
	require.True(t, filteredEnv.OK)
	require.Len(t, filteredEnv.Data.GPUs, 1)
	require.Equal(t, "RTX 4060", filteredEnv.Data.GPUs[0].Name)

	jsonRaw, err := contractv2.RenderSingleBytes(contractv2.RenderOptions{
		Command:   "hardware",
		Data:      sample,
		Format:    contractv2.FormatJSON,
		Detail:    "standard",
		DetailSet: true,
	})
	require.NoError(t, err)
	var jsonEnv contractv2.Envelope[contractv2.HardwareView]
	require.NoError(t, contractv2.Decode(contractv2.FormatJSON, jsonRaw, &jsonEnv))

	cborRaw, err := contractv2.RenderSingleBytes(contractv2.RenderOptions{
		Command:   "hardware",
		Data:      sample,
		Format:    contractv2.FormatCBOR,
		Detail:    "standard",
		DetailSet: true,
	})
	require.NoError(t, err)

	var cborEnv contractv2.Envelope[contractv2.HardwareView]
	require.NoError(t, contractv2.Decode(contractv2.FormatCBOR, cborRaw, &cborEnv))
	require.Equal(t, jsonEnv.Schema, cborEnv.Schema)
	require.Equal(t, jsonEnv.Data.GPUs, cborEnv.Data.GPUs)

	cborFiltered, err := contractv2.RenderSingleBytes(contractv2.RenderOptions{
		Command:   "hardware",
		Data:      sample,
		Format:    contractv2.FormatCBOR,
		Detail:    "standard",
		DetailSet: true,
		Where:     `vendor == "nvidia"`,
	})
	require.NoError(t, err, "--where must work on binary CBOR")

	var cborFilteredEnv contractv2.Envelope[contractv2.HardwareView]
	require.NoError(t, contractv2.Decode(contractv2.FormatCBOR, cborFiltered, &cborFilteredEnv))
	require.True(t, cborFilteredEnv.OK)
	require.Equal(t, filteredEnv.Schema, cborFilteredEnv.Schema)
	require.Equal(t, filteredEnv.Data.GPUs, cborFilteredEnv.Data.GPUs)
}

func TestRenderStreamFramesNDJSONAndCBORSeq(t *testing.T) {
	t.Parallel()

	sample := model.CapabilityListData{
		Schema:         model.CapabilityListSchema,
		InstallationID: "inst-1",
		Kind:           "encoders",
		Entries: []model.CapabilityEntry{
			{Name: "libx264", Flags: "V....D", Description: "H.264"},
			{Name: "h264_nvenc", Flags: "V....D", Description: "NVIDIA NVENC H.264"},
			{Name: "aac", Flags: "A....D", Description: "AAC"},
		},
	}

	for _, tc := range []struct {
		fmtKind contractv2.WireFormat
		where   string
		wantCnt uint64
	}{
		{contractv2.FormatNDJSON, `name contains "264"`, 2},
		{contractv2.FormatCBORSeq, "", 3},
		{contractv2.FormatCBORSeq, `name contains "264"`, 2},
	} {
		frames, err := contractv2.RenderStreamFrames(contractv2.RenderOptions{
			Command:   "capabilities",
			Data:      sample,
			Format:    tc.fmtKind,
			Detail:    "standard",
			DetailSet: true,
			Where:     tc.where,
		})
		require.NoError(t, err)

		var buf bytes.Buffer
		require.NoError(t, contractv2.EncodeStream(&buf, tc.fmtKind, frames))

		var got []contractv2.StreamFrame
		for f, derr := range contractv2.DecodeStream(&buf, tc.fmtKind) {
			require.NoError(t, derr)
			got = append(got, f)
		}
		require.Len(t, got, int(tc.wantCnt)+2, "format=%s expected meta + items + end", tc.fmtKind)
		require.Equal(t, contractv2.FrameMeta, got[0].Type)
		require.Equal(t, contractv2.FrameEnd, got[len(got)-1].Type)
		require.Equal(t, tc.wantCnt, got[len(got)-1].Count)
	}
}

func TestWhereCommandKeyAndSchemaForCommand(t *testing.T) {
	t.Parallel()

	require.Equal(t, "capabilities encoders", contractv2.WhereCommandKey("capabilities", model.CapabilityListData{Kind: "encoders"}))
	require.Equal(t, "capabilities check-args", contractv2.WhereCommandKey("capabilities", model.CapabilityCheckArgsData{}))
	require.Equal(t, "preflight", contractv2.WhereCommandKey("preflight", model.PreflightData{}))
	require.Equal(t, contractv2.SchemaHardware, contractv2.SchemaForCommand("hardware"))
	require.Equal(t, contractv2.SchemaEnv, contractv2.SchemaForCommand("env.status"))
	require.Equal(t, contractv2.SchemaEnvelope, contractv2.SchemaForCommand("unknown"))
	require.LessOrEqual(t, len([]rune(contractv2.CompactWhereErrorMessage("line1\nline2"))), 192)
}
