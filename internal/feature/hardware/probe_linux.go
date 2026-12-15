//go:build linux

package hardware

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ebitengine/purego"
	"github.com/jaypipes/ghw"
	"github.com/moby/sys/user"
	"golang.org/x/sys/unix"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func probePlatform(_ context.Context, _ Options) platformProbeResult {
	var res platformProbeResult

	var uts unix.Utsname
	if err := unix.Uname(&uts); err == nil {
		release := charsToString(uts.Release[:])
		res.KernelVersion = release
		lower := strings.ToLower(release)
		if strings.Contains(lower, "microsoft") || strings.Contains(lower, "wsl") {
			res.WSL = true
		}
	}

	// Optional offline PCI product name lookup via jaypipes/ghw (Linux-only;
	// warnings suppressed and pcidb network fetch stays disabled by default).
	pciNames, pciDrivers := lookupLinuxPCIGPUs()

	// Enumerate /sys/class/drm/card* adapters.
	cards, _ := filepath.Glob("/sys/class/drm/card[0-9]*")
	slices.Sort(cards)
	userGroups := currentUserGroupNames()

	for _, cardPath := range cards {
		base := filepath.Base(cardPath)
		if strings.Contains(base, "-") {
			// Skip connector sub-entries such as card0-HDMI-A-1.
			continue
		}
		devDir := filepath.Join(cardPath, "device")
		vendorRaw := readTrimmed(filepath.Join(devDir, "vendor"))
		deviceRaw := readTrimmed(filepath.Join(devDir, "device"))
		if vendorRaw == "" && deviceRaw == "" {
			continue
		}

		vendorNum := parseHexUint32(vendorRaw)
		pciSlot := extractPCISlot(devDir)
		name := pciNames[pciSlot]
		if name == "" {
			name = fmt.Sprintf("PCI GPU %s:%s", vendorRaw, deviceRaw)
		}
		vendor := ClassifyVendor(vendorNum, name)
		vramBytes := readUint64(filepath.Join(devDir, "mem_info_vram_total"))
		vramMB := vramBytes / (1024 * 1024)
		kind := ClassifyGPUKind(vendor, name, vramMB, false)

		renderNode := findRenderNode(devDir)
		var accessible *bool
		accessNote := ""
		if renderNode != "" {
			ok := unix.Access(renderNode, unix.R_OK|unix.W_OK) == nil
			accessible = &ok
			if !ok {
				accessNote = buildDRMAccessNote(renderNode, userGroups)
			}
		}

		res.GPUs = append(res.GPUs, model.GPUAdapter{
			Index:           len(res.GPUs),
			Name:            name,
			Vendor:          vendor,
			VendorID:        strings.ToLower(vendorRaw),
			DeviceID:        strings.ToLower(deviceRaw),
			Kind:            kind,
			DedicatedVRAMMB: vramMB,
			DriverVersion:   pciDrivers[pciSlot],
			RenderNode:      renderNode,
			BusInfo:         pciSlot,
			Accessible:      accessible,
			AccessNote:      accessNote,
		})
	}

	// WSL2 GPU-PV (/dev/dxg) check: if no DRM cards exist but /dev/dxg exists,
	// mark WSL=true so NVML enrichment can attach the exact passthrough GPU.
	if _, err := os.Stat("/dev/dxg"); err == nil {
		res.WSL = true
	}

	return res
}

func lookupLinuxPCIGPUs() (names map[string]string, drivers map[string]string) {
	names = make(map[string]string)
	drivers = make(map[string]string)
	gpuInfo, err := ghw.GPU(ghw.WithDisableWarnings())
	if err != nil || gpuInfo == nil {
		return names, drivers
	}
	for _, card := range gpuInfo.GraphicsCards {
		if card == nil || card.DeviceInfo == nil {
			continue
		}
		addr := strings.TrimSpace(card.Address)
		if addr == "" {
			addr = strings.TrimSpace(card.DeviceInfo.Address)
		}
		if addr == "" {
			continue
		}
		var parts []string
		if card.DeviceInfo.Vendor != nil && card.DeviceInfo.Vendor.Name != "" && card.DeviceInfo.Vendor.Name != "unknown" {
			parts = append(parts, card.DeviceInfo.Vendor.Name)
		}
		if card.DeviceInfo.Product != nil && card.DeviceInfo.Product.Name != "" && card.DeviceInfo.Product.Name != "unknown" {
			parts = append(parts, card.DeviceInfo.Product.Name)
		}
		if len(parts) > 0 {
			names[addr] = strings.Join(parts, " ")
		}
		if drv := strings.TrimSpace(card.DeviceInfo.Driver); drv != "" {
			drivers[addr] = drv
		}
	}
	return names, drivers
}

func currentUserGroupNames() []string {
	uid := os.Getuid()
	gids, err := os.Getgroups()
	if err != nil {
		return nil
	}
	gids = append(gids, os.Getgid())
	groups, err := user.ParseGroupFile("/etc/group")
	if err != nil {
		return nil
	}
	var names []string
	for _, g := range groups {
		if slices.Contains(gids, g.Gid) {
			names = append(names, g.Name)
		}
	}
	if uid == 0 {
		names = append(names, "root")
	}
	return names
}

func buildDRMAccessNote(renderNode string, groups []string) string {
	missing := make([]string, 0, 2)
	if !slices.Contains(groups, "render") {
		missing = append(missing, "render")
	}
	if !slices.Contains(groups, "video") {
		missing = append(missing, "video")
	}
	if len(missing) > 0 {
		return fmt.Sprintf("cannot rw %s; user not in %s group (try: sudo usermod -aG %s $USER)",
			renderNode, strings.Join(missing, "/"), strings.Join(missing, ","))
	}
	return fmt.Sprintf("cannot rw %s; check device permissions", renderNode)
}

func probeRuntimes(_ context.Context, _ Options) runtimeProbeResult {
	var res runtimeProbeResult

	nvmlProbe, driverVer, devs := probeLinuxNVML()
	res.Runtimes = append(res.Runtimes, nvmlProbe)
	res.NVMLDriver = driverVer
	res.NVMLDevices = devs

	res.Runtimes = append(res.Runtimes, probeLinuxCUDA())
	res.Runtimes = append(res.Runtimes, probeLinuxVAAPI())
	res.Runtimes = append(res.Runtimes, probeLinuxVulkan())
	return res
}

type nvmlMemory struct {
	Total uint64
	Free  uint64
	Used  uint64
}

func dlopenFirst(candidates []string) (uintptr, string, error) {
	var lastErr error
	for _, path := range candidates {
		h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err == nil && h != 0 {
			return h, path, nil
		}
		lastErr = err
	}
	return 0, candidates[0], lastErr
}

func probeLinuxNVML() (model.RuntimeProbe, string, []nvmlDeviceInfo) {
	candidates := []string{"libnvidia-ml.so.1", "/usr/lib/wsl/lib/libnvidia-ml.so.1"}
	handle, libName, err := dlopenFirst(candidates)
	probe := model.RuntimeProbe{Name: "nvml", Library: libName}
	if err != nil {
		probe.Detail = "library not found"
		return probe, "", nil
	}
	defer func() { _ = purego.Dlclose(handle) }()
	initSym, err := purego.Dlsym(handle, "nvmlInit_v2")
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
	if shutSym, err := purego.Dlsym(handle, "nvmlShutdown"); err == nil {
		var nvmlShutdown func() uint32
		purego.RegisterFunc(&nvmlShutdown, shutSym)
		defer func() { _ = nvmlShutdown() }()
	}

	driverVer := ""
	if verSym, err := purego.Dlsym(handle, "nvmlSystemGetDriverVersion"); err == nil {
		var getVer func(*byte, uint32) uint32
		purego.RegisterFunc(&getVer, verSym)
		buf := make([]byte, 96)
		if getVer(&buf[0], uint32(len(buf))) == 0 {
			driverVer = cString(buf)
			probe.Version = driverVer
		}
	}

	var devs []nvmlDeviceInfo
	countSym, err1 := purego.Dlsym(handle, "nvmlDeviceGetCount_v2")
	getDevSym, err2 := purego.Dlsym(handle, "nvmlDeviceGetHandleByIndex_v2")
	nameSym, err3 := purego.Dlsym(handle, "nvmlDeviceGetName")
	memSym, err4 := purego.Dlsym(handle, "nvmlDeviceGetMemoryInfo")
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

func probeLinuxCUDA() model.RuntimeProbe {
	candidates := []string{"libcuda.so.1", "/usr/lib/wsl/lib/libcuda.so.1"}
	handle, libName, err := dlopenFirst(candidates)
	probe := model.RuntimeProbe{Name: "cuda", Library: libName}
	if err != nil {
		probe.Detail = "library not found"
		return probe
	}
	defer func() { _ = purego.Dlclose(handle) }()
	probe.Available = true
	if sym, err := purego.Dlsym(handle, "cuDriverGetVersion"); err == nil {
		var getVer func(*int32) uint32
		purego.RegisterFunc(&getVer, sym)
		var ver int32
		if getVer(&ver) == 0 && ver > 0 {
			probe.Version = fmt.Sprintf("%d.%d", ver/1000, (ver%1000)/10)
		}
	}
	return probe
}

func probeLinuxVAAPI() model.RuntimeProbe {
	handle, libName, err := dlopenFirst([]string{"libva.so.2", "libva.so.1"})
	probe := model.RuntimeProbe{Name: "vaapi", Library: libName}
	if err != nil {
		probe.Detail = "library not found"
		return probe
	}
	defer func() { _ = purego.Dlclose(handle) }()
	probe.Available = true
	return probe
}

func probeLinuxVulkan() model.RuntimeProbe {
	handle, libName, err := dlopenFirst([]string{"libvulkan.so.1"})
	probe := model.RuntimeProbe{Name: "vulkan", Library: libName}
	if err != nil {
		probe.Detail = "library not found"
		return probe
	}
	defer func() { _ = purego.Dlclose(handle) }()
	probe.Available = true
	if sym, err := purego.Dlsym(handle, "vkEnumerateInstanceVersion"); err == nil {
		var getVer func(*uint32) int32
		purego.RegisterFunc(&getVer, sym)
		var ver uint32
		if getVer(&ver) == 0 && ver > 0 {
			probe.Version = fmt.Sprintf("%d.%d.%d", (ver>>22)&0x7f, (ver>>12)&0x3ff, ver&0xfff)
		}
	}
	return probe
}

func readTrimmed(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readUint64(path string) uint64 {
	raw := readTrimmed(path)
	if raw == "" {
		return 0
	}
	v, _ := strconv.ParseUint(raw, 10, 64)
	return v
}

func parseHexUint32(raw string) uint32 {
	raw = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "0x")
	if raw == "" {
		return 0
	}
	v, _ := strconv.ParseUint(raw, 16, 32)
	return uint32(v)
}

func extractPCISlot(devDir string) string {
	uevent := readTrimmed(filepath.Join(devDir, "uevent"))
	for line := range strings.SplitSeq(uevent, "\n") {
		if val, ok := strings.CutPrefix(strings.TrimSpace(line), "PCI_SLOT_NAME="); ok {
			return strings.TrimSpace(val)
		}
	}
	if target, err := filepath.EvalSymlinks(devDir); err == nil {
		return filepath.Base(target)
	}
	return ""
}

func findRenderNode(devDir string) string {
	entries, err := os.ReadDir(filepath.Join(devDir, "drm"))
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "renderD") {
			return filepath.Join("/dev/dri", e.Name())
		}
	}
	return ""
}

func charsToString(arr []byte) string {
	for i, b := range arr {
		if b == 0 {
			return strings.TrimSpace(string(arr[:i]))
		}
	}
	return strings.TrimSpace(string(arr))
}

func cString(buf []byte) string {
	for i, b := range buf {
		if b == 0 {
			return strings.TrimSpace(string(buf[:i]))
		}
	}
	return strings.TrimSpace(string(buf))
}
