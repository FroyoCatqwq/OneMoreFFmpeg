//go:build linux || windows

package hardware

import (
	"fmt"
	"strings"

	"github.com/ebitengine/purego"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

type nvmlMemory struct {
	Total uint64
	Free  uint64
	Used  uint64
}

type symbolLookup func(symbol string) (uintptr, error)

func probeNVMLWithLookup(libName string, lookup symbolLookup) (model.RuntimeProbe, string, []nvmlDeviceInfo) {
	probe := model.RuntimeProbe{Name: "nvml", Library: libName}
	initSym, err := lookup("nvmlInit_v2")
	if err != nil {
		probe.Detail = "nvmlInit_v2 symbol missing"
		return probe, "", nil
	}
	var nvmlInit func() uint32
	purego.RegisterFunc(&nvmlInit, initSym)
	if nvmlInit() != 0 {
		probe.Detail = "library loaded but nvmlInit_v2 failed (no active NVIDIA GPU or insufficient permission)"
		return probe, "", nil
	}
	probe.Available = true
	if shutSym, err := lookup("nvmlShutdown"); err == nil {
		var nvmlShutdown func() uint32
		purego.RegisterFunc(&nvmlShutdown, shutSym)
		defer func() { _ = nvmlShutdown() }()
	}

	driverVer := ""
	if verSym, err := lookup("nvmlSystemGetDriverVersion"); err == nil {
		var getVer func(*byte, uint32) uint32
		purego.RegisterFunc(&getVer, verSym)
		const driverBufLen uint32 = 96
		buf := make([]byte, driverBufLen)
		if getVer(&buf[0], driverBufLen) == 0 {
			driverVer = cString(buf)
			probe.Version = driverVer
		}
	}

	var devs []nvmlDeviceInfo
	countSym, err1 := lookup("nvmlDeviceGetCount_v2")
	getDevSym, err2 := lookup("nvmlDeviceGetHandleByIndex_v2")
	nameSym, err3 := lookup("nvmlDeviceGetName")
	memSym, err4 := lookup("nvmlDeviceGetMemoryInfo")
	if err1 == nil && err2 == nil && err3 == nil {
		var getCount func(*uint32) uint32
		var getByIdx func(uint32, *uintptr) uint32
		var getName func(uintptr, *byte, uint32) uint32
		var getMem func(uintptr, *nvmlMemory) uint32
		purego.RegisterFunc(&getCount, countSym)
		purego.RegisterFunc(&getByIdx, getDevSym)
		purego.RegisterFunc(&getName, nameSym)
		if err4 == nil {
			purego.RegisterFunc(&getMem, memSym)
		}
		var count uint32
		if getCount(&count) == 0 && count > 0 && count <= 16 {
			for i := range count {
				var devHandle uintptr
				if getByIdx(i, &devHandle) != 0 {
					continue
				}
				const nameBufLen uint32 = 128
				nameBuf := make([]byte, nameBufLen)
				name := ""
				if getName(devHandle, &nameBuf[0], nameBufLen) == 0 {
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

func probeCUDAWithLookup(libName string, lookup symbolLookup) model.RuntimeProbe {
	probe := model.RuntimeProbe{Name: "cuda", Library: libName, Available: true}
	if sym, err := lookup("cuDriverGetVersion"); err == nil {
		var getVer func(*int32) uint32
		purego.RegisterFunc(&getVer, sym)
		var ver int32
		if getVer(&ver) == 0 && ver > 0 {
			probe.Version = fmt.Sprintf("%d.%d", ver/1000, (ver%1000)/10)
		}
	}
	return probe
}

func probeVulkanWithLookup(libName string, lookup symbolLookup) model.RuntimeProbe {
	probe := model.RuntimeProbe{Name: "vulkan", Library: libName, Available: true}
	if sym, err := lookup("vkEnumerateInstanceVersion"); err == nil {
		var getVer func(*uint32) int32
		purego.RegisterFunc(&getVer, sym)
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
