//go:build windows

package hardware

import (
	"context"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

const (
	dxgiErrorNotFound       = uintptr(0x887A0002)
	dxgiAdapterFlagSoftware = uint32(2)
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

func probePlatform(_ context.Context, _ Options) platformProbeResult {
	gpus := enumerateDXGIAdapters()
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
	adapters := make([]model.GPUAdapter, 0, 4)
	for i := uintptr(0); i < 32; i++ {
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
		vendor := ClassifyVendor(desc.VendorID, name)
		dedMB := uint64(desc.DedicatedVideoMemory) / mib
		sharedMB := uint64(desc.SharedSystemMemory) / mib
		software := (desc.Flags & dxgiAdapterFlagSoftware) != 0
		kind := ClassifyGPUKind(vendor, name, dedMB, software)

		adapters = append(adapters, model.GPUAdapter{
			Index:           len(adapters),
			Name:            name,
			Vendor:          vendor,
			VendorID:        fmt.Sprintf("0x%04x", desc.VendorID),
			DeviceID:        fmt.Sprintf("0x%04x", desc.DeviceID),
			Kind:            kind,
			DedicatedVRAMMB: dedMB,
			SharedMemMB:     sharedMB,
			BusInfo:         fmt.Sprintf("luid:%08x:%08x", uint32(desc.AdapterLuid.HighPart), desc.AdapterLuid.LowPart),
		})
	}
	return adapters
}

func probeRuntimes(_ context.Context, _ Options) runtimeProbeResult {
	var res runtimeProbeResult

	// 1. NVML (nvml.dll) via purego — driver version & NVIDIA GPU metadata.
	nvmlProbe, driverVer, devs := probeWindowsNVML()
	res.Runtimes = append(res.Runtimes, nvmlProbe)
	res.NVMLDriver = driverVer
	res.NVMLDevices = devs

	// 2. CUDA Driver API (nvcuda.dll) via purego.
	res.Runtimes = append(res.Runtimes, probeWindowsCUDA())

	// 3. Vulkan loader (vulkan-1.dll) via purego.
	res.Runtimes = append(res.Runtimes, probeWindowsVulkan())

	return res
}

type nvmlMemory struct {
	Total uint64
	Free  uint64
	Used  uint64
}

func probeWindowsNVML() (model.RuntimeProbe, string, []nvmlDeviceInfo) {
	probe := model.RuntimeProbe{Name: "nvml", Library: "nvml.dll"}
	handle, err := windows.LoadLibrary("nvml.dll")
	if err != nil {
		probe.Detail = "library not found"
		return probe, "", nil
	}
	defer func() { _ = windows.FreeLibrary(handle) }()

	initProc, err := windows.GetProcAddress(handle, "nvmlInit_v2")
	if err != nil {
		probe.Detail = "nvmlInit_v2 symbol missing"
		return probe, "", nil
	}
	var nvmlInit func() uint32
	purego.RegisterFunc(&nvmlInit, initProc)
	if nvmlInit() != 0 {
		probe.Detail = "library loaded but nvmlInit_v2 failed (no active NVIDIA GPU or insufficient permission)"
		return probe, "", nil
	}
	probe.Available = true
	if shutProc, err := windows.GetProcAddress(handle, "nvmlShutdown"); err == nil {
		var nvmlShutdown func() uint32
		purego.RegisterFunc(&nvmlShutdown, shutProc)
		defer func() { _ = nvmlShutdown() }()
	}

	driverVer := ""
	if verProc, err := windows.GetProcAddress(handle, "nvmlSystemGetDriverVersion"); err == nil {
		var getVer func(*byte, uint32) uint32
		purego.RegisterFunc(&getVer, verProc)
		buf := make([]byte, 96)
		if getVer(&buf[0], uint32(len(buf))) == 0 {
			driverVer = cString(buf)
			probe.Version = driverVer
		}
	}

	var devs []nvmlDeviceInfo
	countProc, err1 := windows.GetProcAddress(handle, "nvmlDeviceGetCount_v2")
	getDevProc, err2 := windows.GetProcAddress(handle, "nvmlDeviceGetHandleByIndex_v2")
	nameProc, err3 := windows.GetProcAddress(handle, "nvmlDeviceGetName")
	memProc, err4 := windows.GetProcAddress(handle, "nvmlDeviceGetMemoryInfo")
	if err1 == nil && err2 == nil && err3 == nil {
		var getCount func(*uint32) uint32
		var getByIdx func(uint32, *uintptr) uint32
		var getName func(uintptr, *byte, uint32) uint32
		var getMem func(uintptr, *nvmlMemory) uint32
		purego.RegisterFunc(&getCount, countProc)
		purego.RegisterFunc(&getByIdx, getDevProc)
		purego.RegisterFunc(&getName, nameProc)
		if err4 == nil {
			purego.RegisterFunc(&getMem, memProc)
		}
		var count uint32
		if getCount(&count) == 0 && count > 0 && count <= 16 {
			for i := uint32(0); i < count; i++ {
				var devHandle uintptr
				if getByIdx(i, &devHandle) != 0 {
					continue
				}
				nameBuf := make([]byte, 128)
				name := ""
				if getName(devHandle, &nameBuf[0], uint32(len(nameBuf))) == 0 {
					name = cString(nameBuf)
				}
				var vramMB uint64
				if getMem != nil {
					var m nvmlMemory
					if getMem(devHandle, &m) == 0 {
						vramMB = m.Total / (1024 * 1024)
					}
				}
				if name != "" {
					devs = append(devs, nvmlDeviceInfo{
						Name:          name,
						VRAMMB:        vramMB,
						DriverVersion: driverVer,
					})
				}
			}
		}
	}
	return probe, driverVer, devs
}

func probeWindowsCUDA() model.RuntimeProbe {
	probe := model.RuntimeProbe{Name: "cuda", Library: "nvcuda.dll"}
	handle, err := windows.LoadLibrary("nvcuda.dll")
	if err != nil {
		probe.Detail = "library not found"
		return probe
	}
	defer func() { _ = windows.FreeLibrary(handle) }()
	probe.Available = true
	if proc, err := windows.GetProcAddress(handle, "cuDriverGetVersion"); err == nil {
		var getVer func(*int32) uint32
		purego.RegisterFunc(&getVer, proc)
		var ver int32
		if getVer(&ver) == 0 && ver > 0 {
			probe.Version = fmt.Sprintf("%d.%d", ver/1000, (ver%1000)/10)
		}
	}
	return probe
}

func probeWindowsVulkan() model.RuntimeProbe {
	probe := model.RuntimeProbe{Name: "vulkan", Library: "vulkan-1.dll"}
	handle, err := windows.LoadLibrary("vulkan-1.dll")
	if err != nil {
		probe.Detail = "library not found"
		return probe
	}
	defer func() { _ = windows.FreeLibrary(handle) }()
	probe.Available = true
	if proc, err := windows.GetProcAddress(handle, "vkEnumerateInstanceVersion"); err == nil {
		var getVer func(*uint32) int32
		purego.RegisterFunc(&getVer, proc)
		var ver uint32
		if getVer(&ver) == 0 && ver > 0 {
			probe.Version = fmt.Sprintf("%d.%d.%d", (ver>>22)&0x7f, (ver>>12)&0x3ff, ver&0xfff)
		}
	}
	return probe
}

func cString(buf []byte) string {
	for i, b := range buf {
		if b == 0 {
			return strings.TrimSpace(string(buf[:i]))
		}
	}
	return strings.TrimSpace(string(buf))
}
