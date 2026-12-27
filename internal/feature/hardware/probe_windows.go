//go:build windows

package hardware

import (
	"context"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

const (
	dxgiErrorNotFound     = uintptr(0x887A0002)
	kmtQAITypeAdapterAddr = uint32(6)
	kmtQAITypeAdapterType = uint32(15)
)

// guid matches Win32 GUID layout.
type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// IID_IDXGIFactory1 = {770aae78-f26f-4dba-a829-253c83d1b387}.
var iidIDXGIFactory1 = guid{
	Data1: 0x770aae78,
	Data2: 0xf26f,
	Data3: 0x4dba,
	Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87},
}

type luid struct {
	LowPart  uint32
	HighPart int32
}

// dxgiAdapterDesc1 matches Win32 DXGI_ADAPTER_DESC1 on 64-bit Windows.
type dxgiAdapterDesc1 struct {
	Description           [128]uint16
	VendorID              uint32
	DeviceID              uint32
	SubSysID              uint32
	Revision              uint32
	DedicatedVideoMemory  uintptr
	DedicatedSystemMemory uintptr
	SharedSystemMemory    uintptr
	AdapterLuid           luid
	Flags                 uint32
}

type comObject struct {
	vtbl *comVtbl
}

type comVtbl struct {
	// vtable slots 0..13 cover IUnknown, IDXGIObject, IDXGIFactory,
	// IDXGIFactory1 (slot 12 = EnumAdapters1) and IDXGIAdapter1 (slot 10 = GetDesc1).
	slots [14]uintptr
}

type d3dkmtOpenAdapterFromLuid struct {
	AdapterLuid luid
	hAdapter    uint32
}

type d3dkmtCloseAdapter struct {
	hAdapter uint32
}

type d3dkmtQueryAdapterInfo struct {
	hAdapter              uint32
	Type                  uint32
	pPrivateDriverData    uintptr
	PrivateDriverDataSize uint32
}

type d3dkmtProcs struct {
	openFromLuid *windows.LazyProc
	queryInfo    *windows.LazyProc
	closeAdapter *windows.LazyProc
	available    bool
}

func loadD3DKMTProcs() d3dkmtProcs {
	gdi32 := windows.NewLazySystemDLL("gdi32.dll")
	openFromLuid := gdi32.NewProc("D3DKMTOpenAdapterFromLuid")
	queryInfo := gdi32.NewProc("D3DKMTQueryAdapterInfo")
	closeAdapter := gdi32.NewProc("D3DKMTCloseAdapter")
	avail := openFromLuid.Find() == nil && queryInfo.Find() == nil && closeAdapter.Find() == nil
	return d3dkmtProcs{
		openFromLuid: openFromLuid,
		queryInfo:    queryInfo,
		closeAdapter: closeAdapter,
		available:    avail,
	}
}

func (p d3dkmtProcs) query(adapterLuid luid) (flags wddmAdapterFlags, hasFlags bool, addr wddmPCIAddress, hasAddr bool) {
	if !p.available {
		return flags, false, addr, false
	}
	oa := d3dkmtOpenAdapterFromLuid{AdapterLuid: adapterLuid}
	st, _, _ := p.openFromLuid.Call(uintptr(unsafe.Pointer(&oa)))
	if st != 0 || oa.hAdapter == 0 {
		return flags, false, addr, false
	}
	defer func() {
		ca := d3dkmtCloseAdapter{hAdapter: oa.hAdapter}
		_, _, _ = p.closeAdapter.Call(uintptr(unsafe.Pointer(&ca)))
	}()

	var rawType uint32
	qiType := d3dkmtQueryAdapterInfo{
		hAdapter:              oa.hAdapter,
		Type:                  kmtQAITypeAdapterType,
		pPrivateDriverData:    uintptr(unsafe.Pointer(&rawType)),
		PrivateDriverDataSize: uint32(unsafe.Sizeof(rawType)),
	}
	if stType, _, _ := p.queryInfo.Call(uintptr(unsafe.Pointer(&qiType))); stType == 0 {
		flags = parseWDDMAdapterFlags(rawType)
		hasFlags = true
	}
	runtime.KeepAlive(&rawType)
	runtime.KeepAlive(&qiType)

	var rawAddr wddmPCIAddress
	qiAddr := d3dkmtQueryAdapterInfo{
		hAdapter:              oa.hAdapter,
		Type:                  kmtQAITypeAdapterAddr,
		pPrivateDriverData:    uintptr(unsafe.Pointer(&rawAddr)),
		PrivateDriverDataSize: uint32(unsafe.Sizeof(rawAddr)),
	}
	if stAddr, _, _ := p.queryInfo.Call(uintptr(unsafe.Pointer(&qiAddr))); stAddr == 0 {
		addr = rawAddr
		hasAddr = true
	}
	runtime.KeepAlive(&rawAddr)
	runtime.KeepAlive(&qiAddr)
	return flags, hasFlags, addr, hasAddr
}

func probePlatform(ctx context.Context, _ Options) platformProbeResult {
	gpus := enumerateDXGIAdapters()
	logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "dxgi.dll:CreateDXGIFactory1/EnumAdapters1", "adapters", len(gpus))
	return platformProbeResult{GPUs: gpus}
}

func enumerateDXGIAdapters() []model.GPUAdapter {
	dxgi := windows.NewLazySystemDLL("dxgi.dll")
	createFactory := dxgi.NewProc("CreateDXGIFactory1")
	if err := createFactory.Find(); err != nil {
		return nil
	}

	var factory *comObject
	hr, _, _ := createFactory.Call(
		uintptr(unsafe.Pointer(&iidIDXGIFactory1)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if hr != 0 || factory == nil {
		return nil
	}
	defer func() {
		_, _, _ = syscall.SyscallN(factory.vtbl.slots[2], uintptr(unsafe.Pointer(factory)))
	}()

	const mib = 1024 * 1024
	kmt := loadD3DKMTProcs()
	adapters := make([]model.GPUAdapter, 0, 4)
	for i := range uintptr(32) {
		var adapter *comObject
		hr, _, _ := syscall.SyscallN(
			factory.vtbl.slots[12], // IDXGIFactory1::EnumAdapters1
			uintptr(unsafe.Pointer(factory)),
			i,
			uintptr(unsafe.Pointer(&adapter)),
		)
		if hr == dxgiErrorNotFound || hr != 0 || adapter == nil {
			break
		}

		var desc dxgiAdapterDesc1
		descHR, _, _ := syscall.SyscallN(
			adapter.vtbl.slots[10], // IDXGIAdapter1::GetDesc1
			uintptr(unsafe.Pointer(adapter)),
			uintptr(unsafe.Pointer(&desc)),
		)
		_, _, _ = syscall.SyscallN(adapter.vtbl.slots[2], uintptr(unsafe.Pointer(adapter))) // Release
		if descHR != 0 {
			continue
		}

		name := strings.TrimSpace(windows.UTF16ToString(desc.Description[:]))
		dedMB := uint64(desc.DedicatedVideoMemory) / mib
		sharedMB := uint64(desc.SharedSystemMemory) / mib
		wddmFlags, hasFlags, pciAddr, hasAddr := kmt.query(desc.AdapterLuid)

		gpu := classifyWindowsDXGIAdapter(windowsDXGIAdapterInput{
			Name:        name,
			VendorID:    desc.VendorID,
			DeviceID:    desc.DeviceID,
			DedicatedMB: dedMB,
			SharedMB:    sharedMB,
			DXGIFlags:   desc.Flags,
			// #nosec G115 -- Win32 LUID.HighPart bit-pattern reinterpretation as uint32
			LUIDHigh:     uint32(desc.AdapterLuid.HighPart),
			LUIDLow:      desc.AdapterLuid.LowPart,
			WDDMFlags:    wddmFlags,
			HasWDDMFlags: hasFlags,
			PCIAddr:      pciAddr,
			HasPCIAddr:   hasAddr,
		})
		gpu.Index = len(adapters)
		adapters = append(adapters, gpu)
	}
	return adapters
}

func probeRuntimes(ctx context.Context, _ Options) runtimeProbeResult {
	var res runtimeProbeResult

	nvmlProbe, driverVer, devs := probeWindowsNVML()
	res.Runtimes = append(res.Runtimes, nvmlProbe)
	res.NVMLDriver = driverVer
	res.NVMLDevices = devs

	res.Runtimes = append(res.Runtimes, probeWindowsCUDA(), probeWindowsVulkan())
	for _, rt := range res.Runtimes {
		logging.LogProbe(ctx, "hardware runtime probe", "tool", "system", "phase", "hardware", "probe", "LoadLibrary:"+rt.Library, "runtime", rt.Name, "available", rt.Available, "version", rt.Version)
	}
	return res
}

func winLookup(handle windows.Handle) symbolLookup {
	return func(symbol string) (uintptr, error) {
		return windows.GetProcAddress(handle, symbol)
	}
}

func probeWindowsNVML() (model.RuntimeProbe, string, []nvmlDeviceInfo) {
	handle, err := windows.LoadLibrary("nvml.dll")
	if err != nil {
		return model.RuntimeProbe{Name: "nvml", Library: "nvml.dll", Detail: "library not found"}, "", nil
	}
	defer func() { _ = windows.FreeLibrary(handle) }()
	return probeNVMLWithLookup("nvml.dll", winLookup(handle))
}

func probeWindowsCUDA() model.RuntimeProbe {
	handle, err := windows.LoadLibrary("nvcuda.dll")
	if err != nil {
		return model.RuntimeProbe{Name: "cuda", Library: "nvcuda.dll", Detail: "library not found"}
	}
	defer func() { _ = windows.FreeLibrary(handle) }()
	return probeCUDAWithLookup("nvcuda.dll", winLookup(handle))
}

func probeWindowsVulkan() model.RuntimeProbe {
	handle, err := windows.LoadLibrary("vulkan-1.dll")
	if err != nil {
		return model.RuntimeProbe{Name: "vulkan", Library: "vulkan-1.dll", Detail: "library not found"}
	}
	defer func() { _ = windows.FreeLibrary(handle) }()
	return probeVulkanWithLookup("vulkan-1.dll", winLookup(handle))
}
