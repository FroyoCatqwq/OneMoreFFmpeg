package hardware

import (
	"encoding/json/v2"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

type darwinDisplaysPayload struct {
	Displays []darwinDisplayEntry `json:"SPDisplaysDataType"`
}

type darwinDisplayEntry struct {
	Name        string `json:"_name"`
	Model       string `json:"sppci_model"`
	Vendor      string `json:"spdisplays_vendor"`
	Cores       string `json:"sppci_cores"`
	Metal       string `json:"spdisplays_mtlgfw"`
	MetalLegacy string `json:"spdisplays_metal"`
	Bus         string `json:"sppci_bus"`
	DeviceType  string `json:"sppci_device_type"`
	VRAM        string `json:"spdisplays_vram"`
	VRAMShared  string `json:"spdisplays_vram_shared"`
	VendorIDRaw string `json:"spdisplays_vendor-id"`
	DeviceIDRaw string `json:"spdisplays_device-id"`
}

// ParseDarwinDisplaysJSON extracts Apple Silicon / macOS GPU adapters from
// `system_profiler SPDisplaysDataType -json` output.
func ParseDarwinDisplaysJSON(raw []byte, totalMemMB uint64) []model.GPUAdapter {
	var payload darwinDisplaysPayload
	if err := json.Unmarshal(raw, &payload, json.MatchCaseInsensitiveNames(true)); err != nil || len(payload.Displays) == 0 {
		return nil
	}
	out := make([]model.GPUAdapter, 0, len(payload.Displays))
	for _, entry := range payload.Displays {
		name := strings.TrimSpace(entry.Model)
		if name == "" {
			name = strings.TrimSpace(entry.Name)
		}
		if name == "" {
			continue
		}
		vendorRaw := strings.TrimSpace(entry.Vendor)
		vendor := ClassifyVendor(0, name+" "+vendorRaw)
		if vendor == "other" && strings.Contains(strings.ToLower(entry.Bus), "built-in") {
			vendor = "apple"
		}
		lowerName := strings.ToLower(name)
		isParavirt := strings.Contains(lowerName, "paravirtual")
		var kind, conf, ev string
		if isParavirt {
			kind, conf, ev = "virtual", "high", "apple_paravirtual_display"
		} else {
			kind, conf, ev = ClassifyGPUKindWithEvidence(vendor, name, 0, false)
		}
		sharedMB := uint64(0)
		if vendor == "apple" && kind == "integrated" && totalMemMB > 0 {
			sharedMB = totalMemMB
		}
		metalInfo := strings.TrimSpace(entry.Metal)
		if metalInfo == "" {
			metalInfo = strings.TrimSpace(entry.MetalLegacy)
		}
		driverNote := ""
		if metalInfo != "" {
			driverNote = strings.TrimPrefix(metalInfo, "spdisplays_")
		}
		out = append(out, model.GPUAdapter{
			Name:          name,
			Vendor:        vendor,
			VendorID:      strings.TrimSpace(entry.VendorIDRaw),
			DeviceID:      strings.TrimSpace(entry.DeviceIDRaw),
			Kind:          kind,
			Confidence:    conf,
			Evidence:      ev,
			Source:        "system_profiler",
			SharedMemMB:   sharedMB,
			DriverVersion: driverNote,
			BusInfo:       strings.TrimSpace(entry.Bus),
		})
	}
	return out
}
