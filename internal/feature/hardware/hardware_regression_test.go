package hardware

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestClassifyVendorAndKindMatrix(t *testing.T) {
	vendorCases := []struct {
		vendorID uint32
		name     string
		want     string
	}{
		{0x10DE, "NVIDIA RTX 4090", "nvidia"},
		{0x1002, "AMD Radeon RX 7800 XT", "amd"},
		{0x8086, "Intel Arc A750", "intel"},
		{0x1414, "Microsoft Basic Render Driver", "microsoft"},
		{0x1AF4, "VirtIO GPU", "other"},
		{0x1B36, "Red Hat QXL paravirtual graphic card", "other"},
		{0x0000, "Unknown Display Adapter", "other"},
	}
	for _, tc := range vendorCases {
		assert.Equal(t, tc.want, ClassifyVendor(tc.vendorID, tc.name), "vendorID=0x%04x name=%s", tc.vendorID, tc.name)
	}

	kindCases := []struct {
		vendor   string
		name     string
		vramMB   uint64
		software bool
		want     string
	}{
		{"nvidia", "NVIDIA GeForce RTX 4060 Laptop GPU", 8192, false, "discrete"},
		{"amd", "AMD Radeon(TM) Graphics", 512, false, "integrated"},
		{"intel", "Intel(R) UHD Graphics 770", 128, false, "integrated"},
		{"intel", "Intel(R) Arc(TM) B580", 12288, false, "discrete"},
		{"other", "lavapipe (LLVM 18.1)", 0, false, "virtual"},
		{"other", "PCI GPU 0x1b36:0x0100", 0, true, "virtual"},
		{"other", "Mystery Device", 0, false, "unknown"},
	}
	for _, tc := range kindCases {
		kind, conf, ev := ClassifyGPUKindWithEvidence(tc.vendor, tc.name, tc.vramMB, tc.software)
		assert.Equal(t, tc.want, kind, "case=%+v", tc)
		assert.Contains(t, []string{"high", "medium", "low"}, conf, "case=%+v", tc)
		assert.NotEmpty(t, ev, "case=%+v", tc)
	}
	// Ambiguous unknown device must report low confidence rather than guessing.
	kind, conf, ev := ClassifyGPUKindWithEvidence("other", "Mystery Device", 0, false)
	assert.Equal(t, "unknown", kind)
	assert.Equal(t, "low", conf)
	assert.Equal(t, "insufficient_adapter_metadata", ev)
}

func TestHardwareCollectHostInvariants(t *testing.T) {
	data, err := Collect(t.Context(), Options{DataRoot: t.TempDir()})
	require.NoError(t, err)
	assert.Equal(t, model.HardwareSchema, data.Schema)
	assert.NotEmpty(t, data.Host.OS)
	assert.NotEmpty(t, data.Host.Arch)
	assert.GreaterOrEqual(t, data.CPU.LogicalCores, 1)
	assert.Greater(t, data.Memory.TotalMB, uint64(0))
	assert.NotNil(t, data.GPUs)
	assert.NotNil(t, data.Runtimes)
	assert.NotNil(t, data.CandidateBackends)
}
