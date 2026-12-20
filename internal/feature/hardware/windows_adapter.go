package hardware

import (
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

const dxgiAdapterFlagSoftwareBit = uint32(2)

// wddmAdapterFlags decodes Win32 D3DKMT_ADAPTERTYPE (KMTQAITYPE_ADAPTERTYPE = 15)
// bitfields returned by gdi32.dll!D3DKMTQueryAdapterInfo.
type wddmAdapterFlags struct {
	RenderSupported       bool
	DisplaySupported      bool
	SoftwareDevice        bool
	PostDevice            bool
	HybridDiscrete        bool
	HybridIntegrated      bool
	IndirectDisplayDevice bool
	Paravirtualized       bool
	ComputeOnly           bool
}

func parseWDDMAdapterFlags(val uint32) wddmAdapterFlags {
	return wddmAdapterFlags{
		RenderSupported:       (val & (1 << 0)) != 0,
		DisplaySupported:      (val & (1 << 1)) != 0,
		SoftwareDevice:        (val & (1 << 2)) != 0,
		PostDevice:            (val & (1 << 3)) != 0,
		HybridDiscrete:        (val & (1 << 4)) != 0,
		HybridIntegrated:      (val & (1 << 5)) != 0,
		IndirectDisplayDevice: (val & (1 << 6)) != 0,
		Paravirtualized:       (val & (1 << 7)) != 0,
		ComputeOnly:           (val & (1 << 11)) != 0,
	}
}

// wddmPCIAddress holds the PCI bus/device/function triplet from
// D3DKMT_ADAPTERADDRESS (KMTQAITYPE_ADAPTERADDRESS = 6).
type wddmPCIAddress struct {
	BusNumber      uint32
	DeviceNumber   uint32
	FunctionNumber uint32
}

// Valid reports whether the WDDM PCI address represents a real PCI function
// rather than the sentinel values (0xFFFFFFFF / 0xFFFF) returned for software
// and indirect display adapters.
func (a wddmPCIAddress) Valid() bool {
	return a.BusNumber != 0xFFFFFFFF &&
		a.DeviceNumber != 0xFFFF &&
		a.FunctionNumber != 0xFFFF &&
		a.DeviceNumber <= 31 &&
		a.FunctionNumber <= 7
}

func (a wddmPCIAddress) Format() string {
	return fmt.Sprintf("pci:0000:%02x:%02x.%x", a.BusNumber, a.DeviceNumber, a.FunctionNumber)
}

// windowsDXGIAdapterInput bundles DXGI_ADAPTER_DESC1 and WDDM D3DKMT metadata
// for classifyWindowsDXGIAdapter.
type windowsDXGIAdapterInput struct {
	Name         string
	VendorID     uint32
	DeviceID     uint32
	DedicatedMB  uint64
	SharedMB     uint64
	DXGIFlags    uint32
	LUIDHigh     uint32
	LUIDLow      uint32
	WDDMFlags    wddmAdapterFlags
	HasWDDMFlags bool
	PCIAddr      wddmPCIAddress
	HasPCIAddr   bool
}

// classifyWindowsDXGIAdapter merges DXGI_ADAPTER_DESC1 metadata with WDDM
// D3DKMT adapter type flags and PCI address so indirect display mirrors
// (IDDCX such as GameViewer/Parsec/Sunshine), display-only adapters, software
// renderers, and hybrid discrete/integrated GPUs are classified accurately
// without duplicating physical GPUs.
func classifyWindowsDXGIAdapter(in windowsDXGIAdapterInput) model.GPUAdapter {
	name := strings.TrimSpace(in.Name)
	vendor := ClassifyVendor(in.VendorID, name)
	lower := strings.ToLower(name)

	var kind, conf, ev string
	effectiveDedMB := in.DedicatedMB

	switch {
	case in.HasWDDMFlags && in.WDDMFlags.IndirectDisplayDevice:
		// Windows IDDCX indirect display drivers mirror the bound render GPU's
		// Description, VendorID, DeviceID, and DedicatedVideoMemory onto a
		// display-only LUID with RenderSupported=0. Treat it as virtual and do
		// not attribute the render GPU's VRAM to it.
		kind, conf, ev = "virtual", "high", "wddm_indirect_display"
		effectiveDedMB = 0
		if name != "" && !strings.Contains(lower, "indirect display") {
			name += " (indirect display)"
		}
	case in.HasWDDMFlags && !in.WDDMFlags.RenderSupported && !in.WDDMFlags.ComputeOnly:
		kind, conf, ev = "virtual", "high", "wddm_display_only"
		effectiveDedMB = 0
	case (in.DXGIFlags&dxgiAdapterFlagSoftwareBit) != 0 || (in.HasWDDMFlags && in.WDDMFlags.SoftwareDevice) || isVirtualVendorID(in.VendorID):
		kind, conf, ev = "virtual", "high", "software_or_virtual_pci_flag"
	case vendor == "microsoft" || isVirtualGPUName(lower):
		kind, conf, ev = ClassifyGPUKindWithEvidence(vendor, name, in.DedicatedMB, false)
	case in.HasWDDMFlags && in.WDDMFlags.HybridDiscrete:
		kind, conf, ev = "discrete", "high", "wddm_hybrid_discrete"
	case in.HasWDDMFlags && in.WDDMFlags.HybridIntegrated:
		kind, conf, ev = "integrated", "high", "wddm_hybrid_integrated"
	default:
		kind, conf, ev = ClassifyGPUKindWithEvidence(vendor, name, in.DedicatedMB, false)
	}

	busInfo := fmt.Sprintf("luid:%08x:%08x", in.LUIDHigh, in.LUIDLow)
	if in.HasPCIAddr && in.PCIAddr.Valid() {
		busInfo = in.PCIAddr.Format()
	}

	return model.GPUAdapter{
		Name:            name,
		Vendor:          vendor,
		VendorID:        fmt.Sprintf("0x%04x", in.VendorID),
		DeviceID:        fmt.Sprintf("0x%04x", in.DeviceID),
		Kind:            kind,
		Confidence:      conf,
		Evidence:        ev,
		Source:          "dxgi",
		DedicatedVRAMMB: effectiveDedMB,
		SharedMemMB:     in.SharedMB,
		BusInfo:         busInfo,
	}
}
