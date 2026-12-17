package hardware

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestClassifyVendorAndKind(t *testing.T) {
	require.Equal(t, "nvidia", ClassifyVendor(0x10DE, "NVIDIA GeForce RTX 4060 Laptop GPU"))
	require.Equal(t, "amd", ClassifyVendor(0x1002, "AMD Radeon(TM) 610M"))
	require.Equal(t, "intel", ClassifyVendor(0x8086, "Intel(R) UHD Graphics 770"))
	require.Equal(t, "microsoft", ClassifyVendor(0x1414, "Microsoft Basic Render Driver"))

	require.Equal(t, "discrete", ClassifyGPUKind("nvidia", "NVIDIA GeForce RTX 4060 Laptop GPU", 7957, false))
	require.Equal(t, "integrated", ClassifyGPUKind("amd", "AMD Radeon(TM) 610M", 512, false))
	require.Equal(t, "discrete", ClassifyGPUKind("amd", "AMD Radeon RX 7900 XTX", 24576, false))
	require.Equal(t, "integrated", ClassifyGPUKind("intel", "Intel(R) Iris(R) Xe Graphics", 128, false))
	require.Equal(t, "discrete", ClassifyGPUKind("intel", "Intel(R) Arc(TM) A770 Graphics", 16384, false))
	require.Equal(t, "virtual", ClassifyGPUKind("microsoft", "Microsoft Basic Render Driver", 0, true))
	require.Equal(t, "virtual", ClassifyGPUKind("other", "llvmpipe (LLVM 19.1, 256 bits)", 0, false))
	require.Equal(t, "virtual", ClassifyGPUKind("other", "PCI GPU 0x1af4:0x0010", 0, isVirtualVendorID(0x1AF4)))
	require.True(t, isVirtualVendorID(0x1AF4))
	require.True(t, isVirtualVendorID(0x1B36))
	require.True(t, isVirtualVendorID(0x1234))
	require.False(t, isVirtualVendorID(0x10DE))
}

func TestMergeNVMLAndFilterVirtualGPUs(t *testing.T) {
	gpus := []model.GPUAdapter{
		{Name: "NVIDIA GeForce RTX 4060 Laptop GPU", Vendor: "nvidia", Kind: "discrete", DedicatedVRAMMB: 7957},
		{Name: "AMD Radeon(TM) 610M", Vendor: "amd", Kind: "integrated", DedicatedVRAMMB: 512},
		{Name: "Microsoft Basic Render Driver", Vendor: "microsoft", Kind: "virtual"},
	}
	merged := mergeGPUsWithNVML(gpus, "566.14", []nvmlDeviceInfo{{Name: "RTX 4060", VRAMMB: 8188, DriverVersion: "566.14"}}, false)
	require.Equal(t, "566.14", merged[0].DriverVersion)

	filtered := filterVirtualGPUs(merged)
	require.Len(t, filtered, 2)
	for _, g := range filtered {
		require.NotEqual(t, "virtual", g.Kind)
	}

	// WSL2 case: no DRM card, NVML supplies passthrough GPU.
	wslMerged := mergeGPUsWithNVML(nil, "566.14", []nvmlDeviceInfo{{Name: "NVIDIA GeForce RTX 4060 Laptop GPU", VRAMMB: 8188, DriverVersion: "566.14"}}, true)
	require.Len(t, wslMerged, 1)
	require.Equal(t, "/dev/dxg", wslMerged[0].RenderNode)
	require.NotNil(t, wslMerged[0].Accessible)
	require.True(t, *wslMerged[0].Accessible)

	// Integrated duplicate from IDDCX virtual display is deduplicated, while dual discrete GPUs are preserved.
	duped := deduplicateIntegratedGPUs([]model.GPUAdapter{
		{Name: "AMD Radeon(TM) 610M", Vendor: "amd", VendorID: "0x1002", DeviceID: "0x164e", Kind: "integrated"},
		{Name: "AMD Radeon(TM) 610M", Vendor: "amd", VendorID: "0x1002", DeviceID: "0x164e", Kind: "integrated"},
		{Name: "NVIDIA RTX 4090", Vendor: "nvidia", VendorID: "0x10de", DeviceID: "0x2684", Kind: "discrete"},
		{Name: "NVIDIA RTX 4090", Vendor: "nvidia", VendorID: "0x10de", DeviceID: "0x2684", Kind: "discrete"},
	})
	require.Len(t, duped, 3)
}

func TestDeriveCandidateBackends(t *testing.T) {
	winBackends := deriveCandidateBackends("windows", []model.GPUAdapter{
		{Vendor: "nvidia", Kind: "discrete"},
		{Vendor: "amd", Kind: "integrated"},
	}, []model.RuntimeProbe{
		{Name: "cuda", Available: true},
		{Name: "vulkan", Available: true},
	})
	require.Equal(t, []string{"cuda", "nvenc", "d3d11va", "amf", "dxva2", "vulkan"}, winBackends)

	linuxBackends := deriveCandidateBackends("linux", []model.GPUAdapter{
		{Vendor: "intel", Kind: "integrated"},
	}, []model.RuntimeProbe{
		{Name: "vaapi", Available: true},
	})
	require.Equal(t, []string{"qsv", "vaapi"}, linuxBackends)

	virtualOnly := deriveCandidateBackends("linux", []model.GPUAdapter{
		{Vendor: "other", Kind: "virtual"},
	}, []model.RuntimeProbe{{Name: "vulkan", Available: true}})
	require.Empty(t, virtualOnly)
}

func TestCollectSmoke(t *testing.T) {
	fixed := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	data, err := Collect(t.Context(), Options{
		DataRoot: t.TempDir(),
		Now:      func() time.Time { return fixed },
	})
	require.NoError(t, err)
	require.Equal(t, model.HardwareSchema, data.Schema)
	require.False(t, data.Experimental)
	require.Equal(t, "2026-12-15T01:00:00Z", data.CollectedAt)
	require.NotEmpty(t, data.Host.OS)
	require.NotEmpty(t, data.Host.Arch)
	require.Greater(t, data.CPU.LogicalCores, 0)
	require.Greater(t, data.Memory.TotalMB, uint64(0))
	require.NotNil(t, data.GPUs)
	require.NotNil(t, data.Runtimes)
	require.NotNil(t, data.CandidateBackends)
	require.NotNil(t, data.Warnings)
}
