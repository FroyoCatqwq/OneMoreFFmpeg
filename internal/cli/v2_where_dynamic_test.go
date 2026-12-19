package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func sampleHardwareForDynamicWhere() model.HardwareData {
	return model.HardwareData{
		Schema: model.HardwareSchema,
		Host: model.HardwareHost{
			OS:           "windows",
			Arch:         "amd64",
			Platform:     "Microsoft Windows 11 Pro for Workstations",
			X64Level:     4,
			WindowsBuild: 29728,
		},
		CPU: model.HardwareCPU{
			PhysicalCores: 16,
			LogicalCores:  32,
			Brand:         "AMD Ryzen 9 7940HX",
			Vendor:        "AuthenticAMD",
			SIMD:          []string{"AVX2", "AVX-512F", "AES-NI"},
			CacheL2KB:     1024,
			CacheL3KB:     32768,
		},
		Memory: model.HardwareMemory{
			TotalMB:     31967,
			AvailableMB: 18619,
		},
		GPUs: []model.GPUAdapter{
			{Vendor: "nvidia", Name: "GeForce RTX 4060 Laptop GPU", DedicatedVRAMMB: 8188, Kind: "discrete"},
			{Vendor: "amd", Name: "Radeon 610M", DedicatedVRAMMB: 485, Kind: "integrated"},
		},
		CandidateBackends: []string{"cuda", "nvenc", "d3d11va", "vulkan"},
		Runtimes: []model.RuntimeProbe{
			{Name: "cuda", Available: true, Version: "13.5", Library: "nvcuda.dll"},
			{Name: "vulkan", Available: true, Version: "1.4.357", Library: "vulkan-1.dll"},
		},
		CollectedAt: "2026-12-19T05:13:50Z",
	}
}

func TestDynamicWhereHardwareJSONAndNDJSON(t *testing.T) {
	t.Parallel()

	hw := sampleHardwareForDynamicWhere()

	// 1. Omitted --detail with --where defaults to full and evaluates full JSON paths.
	var buf bytes.Buffer
	opts := v2OutputOptions{
		Format: contractv2.FormatJSON,
		Where:  "cpu.physical_cores >= 8 && 'AVX2' in cpu.simd && any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends",
	}
	if err := writeResultV2(&buf, "hardware", hw, opts); err != nil {
		t.Fatalf("writeResultV2 hardware composite failed: %v", err)
	}
	var env map[string]any
	if err := json.Unmarshal(buf.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal envelope: %v\n%s", err, buf.String())
	}
	if env["ok"] != true || env["detail"] != "full" {
		t.Fatalf("expected ok=true detail=full, got ok=%v detail=%v", env["ok"], env["detail"])
	}
	if env["data"] == nil {
		t.Fatalf("expected non-null data for matching composite expression")
	}

	// 2. GPU item shorthand filters data.gpus.
	buf.Reset()
	opts.Where = "dedicated_vram_mib == 485"
	if err := writeResultV2(&buf, "hardware", hw, opts); err != nil {
		t.Fatalf("writeResultV2 hardware gpu shorthand failed: %v", err)
	}
	env = nil
	if err := json.Unmarshal(buf.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal gpu shorthand envelope: %v", err)
	}
	dataMap, ok := env["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %T", env["data"])
	}
	gpus, ok := dataMap["gpus"].([]any)
	if !ok || len(gpus) != 1 {
		t.Fatalf("expected 1 filtered GPU, got %#v", dataMap["gpus"])
	}
	if gpus[0].(map[string]any)["vendor"] != "amd" {
		t.Fatalf("expected amd GPU, got %#v", gpus[0])
	}

	// 3. Unmatched document-level expression returns explicit "data": null in JSON.
	buf.Reset()
	opts.Where = "cpu.physical_cores > 128"
	if err := writeResultV2(&buf, "hardware", hw, opts); err != nil {
		t.Fatalf("writeResultV2 unmatched composite failed: %v", err)
	}
	if !strings.Contains(buf.String(), `"data":null`) && !strings.Contains(buf.String(), `"data": null`) {
		t.Fatalf("expected explicit data:null in envelope, got:\n%s", buf.String())
	}

	// 4. Unmatched document-level expression in NDJSON emits 0 items and count=0.
	buf.Reset()
	ndOpts := v2OutputOptions{
		Format: contractv2.FormatNDJSON,
		Where:  "any(runtimes, .name == 'rocm')",
	}
	if err := writeResultV2(&buf, "hardware", hw, ndOpts); err != nil {
		t.Fatalf("writeResultV2 ndjson unmatched failed: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected meta+end (2 frames) for unmatched ndjson, got %d:\n%s", len(lines), buf.String())
	}
	if !strings.Contains(lines[0], `"detail":"full"`) {
		t.Fatalf("expected detail=full in ndjson meta frame, got %s", lines[0])
	}
	if !strings.Contains(lines[1], `"type":"end"`) || !strings.Contains(lines[1], `"exit_code":0`) {
		t.Fatalf("expected clean end frame with exit_code=0, got %s", lines[1])
	}
}

func TestDynamicWhereRejectsCBORAndNonFullDetail(t *testing.T) {
	t.Parallel()

	hw := sampleHardwareForDynamicWhere()
	cases := []struct {
		name string
		opts v2OutputOptions
	}{
		{
			name: "cbor_rejected",
			opts: v2OutputOptions{Format: contractv2.FormatCBOR, Where: "cpu.physical_cores >= 8"},
		},
		{
			name: "cbor_seq_rejected",
			opts: v2OutputOptions{Format: contractv2.FormatCBORSeq, Where: "cpu.physical_cores >= 8"},
		},
		{
			name: "json_compact_rejected",
			opts: v2OutputOptions{Format: contractv2.FormatJSON, Detail: "compact", DetailSet: true, Where: "cpu.physical_cores >= 8"},
		},
		{
			name: "ndjson_standard_rejected",
			opts: v2OutputOptions{Format: contractv2.FormatNDJSON, Detail: "standard", DetailSet: true, Where: "cpu.physical_cores >= 8"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := writeResultV2(&buf, "hardware", hw, tc.opts)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), "OMF-E1001") {
				t.Fatalf("expected OMF-E1001 for %s, got: %v", tc.name, err)
			}
		})
	}
}
