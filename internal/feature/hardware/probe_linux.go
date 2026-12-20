//go:build linux

package hardware

import (
	"context"
	"fmt"
	"log/slog"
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
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

func probePlatform(ctx context.Context, _ Options) platformProbeResult {
	var res platformProbeResult

	var uts unix.Utsname
	if err := unix.Uname(&uts); err == nil {
		release := cString(uts.Release[:])
		res.KernelVersion = release
		lower := strings.ToLower(release)
		if strings.Contains(lower, "microsoft") || strings.Contains(lower, "wsl") {
			res.WSL = true
		}
		logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "unix.Uname", "kernel", release, "wsl", res.WSL)
	}

	// Optional offline PCI product name lookup via jaypipes/ghw (Linux-only;
	// topology/tools/slog warnings disabled so VMs without NUMA nodes stay silent).
	pciNames, pciDrivers := lookupLinuxPCIGPUs(ctx)

	// Enumerate /sys/class/drm/card* adapters.
	cards, _ := filepath.Glob("/sys/class/drm/card[0-9]*")
	slices.Sort(cards)
	logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "glob:/sys/class/drm/card[0-9]*", "entries", len(cards))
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
		vramMB := readUint64(filepath.Join(devDir, "mem_info_vram_total")) / (1024 * 1024)
		kind, conf, ev := ClassifyGPUKindWithEvidence(vendor, name, vramMB, isVirtualVendorID(vendorNum))

		renderNode := findRenderNode(devDir)
		var accessible *bool
		accessNote := ""
		if renderNode != "" {
			ok := unix.Access(renderNode, unix.R_OK|unix.W_OK) == nil
			accessible = &ok
			if !ok {
				accessNote = buildDRMAccessNote(renderNode, userGroups)
			}
			logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "unix.Access(R_OK|W_OK)", "node", renderNode, "accessible", ok)
		}

		res.GPUs = append(res.GPUs, model.GPUAdapter{
			Index:           len(res.GPUs),
			Name:            name,
			Vendor:          vendor,
			VendorID:        strings.ToLower(vendorRaw),
			DeviceID:        strings.ToLower(deviceRaw),
			Kind:            kind,
			Confidence:      conf,
			Evidence:        ev,
			Source:          "drm_sysfs",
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
		logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "stat:/dev/dxg", "found", true)
	}

	return res
}

func lookupLinuxPCIGPUs(ctx context.Context) (names map[string]string, drivers map[string]string) {
	names = make(map[string]string)
	drivers = make(map[string]string)
	gpuInfo, err := ghw.GPU(
		ghw.WithDisableWarnings(),
		ghw.WithDisableTopology(),
		ghw.WithDisableTools(),
		ghw.WithLogger(slog.New(slog.DiscardHandler)),
	)
	if err != nil || gpuInfo == nil {
		logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "ghw.GPU(sysfs)", "found", 0)
		return names, drivers
	}
	logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "ghw.GPU(sysfs)", "found", len(gpuInfo.GraphicsCards))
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

func probeRuntimes(ctx context.Context, _ Options) runtimeProbeResult {
	var res runtimeProbeResult

	nvmlProbe, driverVer, devs := probeLinuxNVML()
	res.Runtimes = append(res.Runtimes, nvmlProbe)
	res.NVMLDriver = driverVer
	res.NVMLDevices = devs

	cudaProbe := probeLinuxCUDA()
	vaapiProbe := probeLinuxVAAPI()
	vulkanProbe := probeLinuxVulkan()
	res.Runtimes = append(res.Runtimes, cudaProbe, vaapiProbe, vulkanProbe)
	for _, rt := range res.Runtimes {
		logging.LogProbe(ctx, "hardware runtime probe", "tool", "system", "phase", "hardware", "probe", "dlopen:"+rt.Library, "runtime", rt.Name, "available", rt.Available, "version", rt.Version)
	}
	return res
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

func dlLookup(handle uintptr) symbolLookup {
	return func(symbol string) (uintptr, error) {
		return purego.Dlsym(handle, symbol)
	}
}

func probeLinuxNVML() (model.RuntimeProbe, string, []nvmlDeviceInfo) {
	handle, libName, err := dlopenFirst([]string{"libnvidia-ml.so.1", "/usr/lib/wsl/lib/libnvidia-ml.so.1"})
	if err != nil {
		return model.RuntimeProbe{Name: "nvml", Library: libName, Detail: "library not found"}, "", nil
	}
	defer func() { _ = purego.Dlclose(handle) }()
	return probeNVMLWithLookup(libName, dlLookup(handle))
}

func probeLinuxCUDA() model.RuntimeProbe {
	handle, libName, err := dlopenFirst([]string{"libcuda.so.1", "/usr/lib/wsl/lib/libcuda.so.1"})
	if err != nil {
		return model.RuntimeProbe{Name: "cuda", Library: libName, Detail: "library not found"}
	}
	defer func() { _ = purego.Dlclose(handle) }()
	return probeCUDAWithLookup(libName, dlLookup(handle))
}

func probeLinuxVAAPI() model.RuntimeProbe {
	handle, libName, err := dlopenFirst([]string{"libva.so.2", "libva.so.1"})
	if err != nil {
		return model.RuntimeProbe{Name: "vaapi", Library: libName, Detail: "library not found"}
	}
	defer func() { _ = purego.Dlclose(handle) }()
	return model.RuntimeProbe{Name: "vaapi", Library: libName, Available: true}
}

func probeLinuxVulkan() model.RuntimeProbe {
	handle, libName, err := dlopenFirst([]string{"libvulkan.so.1"})
	if err != nil {
		return model.RuntimeProbe{Name: "vulkan", Library: libName, Detail: "library not found"}
	}
	defer func() { _ = purego.Dlclose(handle) }()
	return probeVulkanWithLookup(libName, dlLookup(handle))
}

func readTrimmed(path string) string {
	// #nosec G304 -- reads Linux sysfs/procfs hardware attribute under /sys or /proc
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
