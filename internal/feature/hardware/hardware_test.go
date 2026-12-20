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

func TestClassifyWindowsDXGIAdapterWDDMAndDeduplication(t *testing.T) {
	// Reproduces a hybrid laptop with GameViewer IDDCX virtual display mirroring
	// the RTX 4060 under a second DXGI LUID (RenderSupported=0, IndirectDisplayDevice=1).
	rtxReal := classifyWindowsDXGIAdapter(windowsDXGIAdapterInput{
		Name:         "NVIDIA GeForce RTX 4060 Laptop GPU",
		VendorID:     0x10DE,
		DeviceID:     0x28E0,
		DedicatedMB:  7956,
		SharedMB:     15975,
		LUIDLow:      0x000112b7,
		WDDMFlags:    parseWDDMAdapterFlags(0x0000231b),
		HasWDDMFlags: true,
		PCIAddr:      wddmPCIAddress{BusNumber: 1, DeviceNumber: 0, FunctionNumber: 0},
		HasPCIAddr:   true,
	})
	require.Equal(t, "nvidia", rtxReal.Vendor)
	require.Equal(t, "discrete", rtxReal.Kind)
	require.Equal(t, "wddm_hybrid_discrete", rtxReal.Evidence)
	require.Equal(t, "pci:0000:01:00.0", rtxReal.BusInfo)
	require.Equal(t, uint64(7956), rtxReal.DedicatedVRAMMB)

	amdIGPU := classifyWindowsDXGIAdapter(windowsDXGIAdapterInput{
		Name:         "AMD Radeon(TM) 610M",
		VendorID:     0x1002,
		DeviceID:     0x164E,
		DedicatedMB:  485,
		SharedMB:     15975,
		LUIDLow:      0x00014a34,
		WDDMFlags:    parseWDDMAdapterFlags(0x00002323),
		HasWDDMFlags: true,
		PCIAddr:      wddmPCIAddress{BusNumber: 5, DeviceNumber: 0, FunctionNumber: 0},
		HasPCIAddr:   true,
	})
	require.Equal(t, "amd", amdIGPU.Vendor)
	require.Equal(t, "integrated", amdIGPU.Kind)
	require.Equal(t, "wddm_hybrid_integrated", amdIGPU.Evidence)
	require.Equal(t, "pci:0000:05:00.0", amdIGPU.BusInfo)

	rtxIndirect := classifyWindowsDXGIAdapter(windowsDXGIAdapterInput{
		Name:         "NVIDIA GeForce RTX 4060 Laptop GPU",
		VendorID:     0x10DE,
		DeviceID:     0x28E0,
		DedicatedMB:  7956,
		SharedMB:     15975,
		LUIDLow:      0x0001eed6,
		WDDMFlags:    parseWDDMAdapterFlags(0x00000342),
		HasWDDMFlags: true,
		PCIAddr:      wddmPCIAddress{BusNumber: 0xFFFFFFFF, DeviceNumber: 0xFFFF, FunctionNumber: 0xFFFF},
		HasPCIAddr:   true,
	})
	require.Equal(t, "virtual", rtxIndirect.Kind)
	require.Equal(t, "wddm_indirect_display", rtxIndirect.Evidence)
	require.Equal(t, uint64(0), rtxIndirect.DedicatedVRAMMB)
	require.Contains(t, rtxIndirect.Name, "(indirect display)")
	require.Equal(t, "luid:00000000:0001eed6", rtxIndirect.BusInfo)

	warp := classifyWindowsDXGIAdapter(windowsDXGIAdapterInput{
		Name:         "Microsoft Basic Render Driver",
		VendorID:     0x1414,
		DeviceID:     0x008C,
		SharedMB:     15975,
		DXGIFlags:    dxgiAdapterFlagSoftwareBit,
		LUIDLow:      0x0001498a,
		WDDMFlags:    parseWDDMAdapterFlags(0x00000105),
		HasWDDMFlags: true,
		PCIAddr:      wddmPCIAddress{BusNumber: 0xFFFFFFFF, DeviceNumber: 0xFFFF, FunctionNumber: 0xFFFF},
		HasPCIAddr:   true,
	})
	require.Equal(t, "virtual", warp.Kind)

	// Display-only adapter (RenderSupported=0, ComputeOnly=0, IndirectDisplay=0) is also virtual.
	displayOnly := classifyWindowsDXGIAdapter(windowsDXGIAdapterInput{
		Name:         "USB DisplayLink Adapter",
		VendorID:     0x17E9,
		DeviceID:     0x4300,
		LUIDLow:      0x00019999,
		WDDMFlags:    wddmAdapterFlags{DisplaySupported: true},
		HasWDDMFlags: true,
		PCIAddr:      wddmPCIAddress{BusNumber: 0xFFFFFFFF, DeviceNumber: 0xFFFF, FunctionNumber: 0xFFFF},
		HasPCIAddr:   true,
	})
	require.Equal(t, "virtual", displayOnly.Kind)
	require.Equal(t, "wddm_display_only", displayOnly.Evidence)

	// Merge NVML: must enrich real RTX 4060, NOT the virtual indirect display mirror.
	merged := mergeGPUsWithNVML(
		[]model.GPUAdapter{rtxReal, amdIGPU, rtxIndirect, warp},
		"621.47",
		[]nvmlDeviceInfo{{Name: "NVIDIA GeForce RTX 4060 Laptop GPU", VRAMMB: 8188, DriverVersion: "621.47"}},
		false,
	)
	require.Equal(t, "621.47", merged[0].DriverVersion)
	require.Empty(t, merged[2].DriverVersion)

	deduped := deduplicateGPUs(merged)
	filtered := filterVirtualGPUs(deduped)
	require.Len(t, filtered, 2)
	require.Equal(t, "NVIDIA GeForce RTX 4060 Laptop GPU", filtered[0].Name)
	require.Equal(t, "AMD Radeon(TM) 610M", filtered[1].Name)

	// Identical PCI BDF entries collapse to one (keeping the richer non-virtual entry),
	// while genuine dual discrete GPUs on distinct PCI slots are preserved.
	busDedup := deduplicateGPUs([]model.GPUAdapter{
		{Name: "NVIDIA RTX 4090", Vendor: "nvidia", Kind: "discrete", DedicatedVRAMMB: 24576, BusInfo: "0000:01:00.0"},
		{Name: "NVIDIA RTX 4090", Vendor: "nvidia", Kind: "discrete", DedicatedVRAMMB: 24576, DriverVersion: "566.14", BusInfo: "pci:0000:01:00.0"},
		{Name: "NVIDIA RTX 4090", Vendor: "nvidia", Kind: "discrete", DedicatedVRAMMB: 24576, BusInfo: "0000:02:00.0"},
	})
	require.Len(t, busDedup, 2)
	require.Equal(t, "566.14", busDedup[0].DriverVersion)

	// Generic macOS bus strings like "spdisplays_pci" must NOT collapse distinct discrete GPUs.
	macDual := deduplicateGPUs([]model.GPUAdapter{
		{Name: "AMD Radeon Pro W6800X", Vendor: "amd", Kind: "discrete", BusInfo: "spdisplays_pci"},
		{Name: "AMD Radeon Pro W6800X", Vendor: "amd", Kind: "discrete", BusInfo: "spdisplays_pci"},
	})
	require.Len(t, macDual, 2)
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
