package contractv2_test

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestValidateWhereFormatAndDetail(t *testing.T) {
	t.Parallel()

	// Without --where, compact/standard/full and cbor/cbor-seq all work normally.
	if got, err := contractv2.ValidateWhereFormatAndDetail(contractv2.FormatCBOR, "", false, ""); err != nil || got != contractv2.DetailCompact {
		t.Fatalf("expected compact without --where, got (%q, %v)", got, err)
	}

	// With --where on json, ndjson, cbor, and cbor-seq: omitted --detail defaults to compact, and compact/standard/full are all supported.
	for _, fmtKind := range []contractv2.WireFormat{
		contractv2.FormatJSON,
		contractv2.FormatNDJSON,
		contractv2.FormatCBOR,
		contractv2.FormatCBORSeq,
	} {
		got, err := contractv2.ValidateWhereFormatAndDetail(fmtKind, "", false, "vendor == 'nvidia'")
		if err != nil || got != contractv2.DetailCompact {
			t.Fatalf("format %s: expected DetailCompact default with --where, got (%q, %v)", fmtKind, got, err)
		}
		for _, want := range []contractv2.DetailLevel{contractv2.DetailCompact, contractv2.DetailStandard, contractv2.DetailFull} {
			got, err = contractv2.ValidateWhereFormatAndDetail(fmtKind, string(want), true, "vendor == 'nvidia'")
			if err != nil || got != want {
				t.Fatalf("format %s detail %s: expected (%q, nil), got (%q, %v)", fmtKind, want, want, got, err)
			}
		}
	}

	// Plain text / unknown formats must still reject --where, and oversized expressions must fail.
	if _, err := contractv2.ValidateWhereFormatAndDetail(contractv2.WireFormat("text"), "full", true, "vendor == 'nvidia'"); err == nil || !strings.Contains(err.Error(), "json, ndjson, cbor, or cbor-seq") {
		t.Fatalf("expected text rejection for --where, got %v", err)
	}
	if _, err := contractv2.ValidateWhereFormatAndDetail(contractv2.FormatJSON, "full", true, strings.Repeat("a", 2048)); err == nil || !strings.Contains(err.Error(), "maximum length") {
		t.Fatalf("expected oversized --where rejection, got %v", err)
	}
}

func TestDynamicWhereHardwareCompositeAndGPUItemShorthand(t *testing.T) {
	t.Parallel()

	sample := model.HardwareData{
		Host: model.HardwareHost{
			OS:           "windows",
			Arch:         "amd64",
			X64Level:     4,
			WindowsBuild: 29728,
		},
		CPU: model.HardwareCPU{
			PhysicalCores: 16,
			LogicalCores:  32,
			Brand:         "AMD Ryzen 9 7940HX with Radeon Graphics",
			Vendor:        "AuthenticAMD",
			SIMD:          []string{"SSE4.2", "AVX2", "AVX-512F"},
		},
		Memory: model.HardwareMemory{
			TotalMB:     31967,
			AvailableMB: 18619,
		},
		GPUs: []model.GPUAdapter{
			{Index: 0, Name: "NVIDIA GeForce RTX 4060 Laptop GPU", Vendor: "nvidia", Kind: "discrete", DedicatedVRAMMB: 8188},
			{Index: 1, Name: "AMD Radeon(TM) 610M", Vendor: "amd", Kind: "integrated", DedicatedVRAMMB: 485},
		},
		CandidateBackends: []string{"cuda", "nvenc", "d3d11va", "amf", "vulkan"},
		Runtimes: []model.RuntimeProbe{
			{Name: "nvml", Available: true, Version: "621.47", Library: "nvml.dll"},
			{Name: "cuda", Available: true, Version: "13.5", Library: "nvcuda.dll"},
		},
	}

	fullView := contractv2.ProjectHardware(sample, contractv2.DetailFull)

	// 1) Composite document expression querying nested gpus + candidate_backends + cpu + runtimes + truthy selectors.
	docCases := []struct {
		expr string
		want bool
	}{
		{`any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends`, true},
		{`any(gpus, .vendor == 'nvidia') && 'videotoolbox' in candidate_backends`, false},
		{`host.os == 'windows' && cpu.physical_cores == 16 && 'AVX2' in cpu.simd`, true},
		{`any(runtimes, .name == 'cuda' && .state == 'supported') && memory.total_mib > 16000`, true},
		{`any(gpus, .dedicated_vram_mib == 400)`, false},
		{`any(gpus, .dedicated_vram_mib == 485)`, true},
		{`gpus`, true},
		{`cpu.simd`, true},
	}
	for _, tc := range docCases {
		dw := contractv2.NewDynamicWhere("hardware", tc.expr)
		matched, compiled, _, err := dw.EvalDocument(fullView)
		if err != nil || !compiled {
			t.Fatalf("EvalDocument(%q) failed: compiled=%v err=%v", tc.expr, compiled, err)
		}
		if matched != tc.want {
			t.Fatalf("EvalDocument(%q) = %v, want %v", tc.expr, matched, tc.want)
		}
	}

	// 2) GPU item-level shorthand expression filters GPUs dynamically across all detail levels.
	guide, _ := contractv2.WhereFieldGuide("hardware")
	for _, detail := range []contractv2.DetailLevel{contractv2.DetailCompact, contractv2.DetailStandard, contractv2.DetailFull} {
		dwGPU := contractv2.NewDynamicWhere("hardware", "dedicated_vram_mib == 485")
		gpus, _, total, compiled, _, err := contractv2.FilterDynamicSlice(sample.GPUs, detail, contractv2.ProjectGPU, guide.Schema, dwGPU, 0, "")
		if err != nil || !compiled || total != 1 || len(gpus) != 1 || gpus[0].Vendor != "amd" {
			t.Fatalf("detail=%s FilterDynamicSlice GPU shorthand failed: compiled=%v total=%d gpus=%+v err=%v", detail, compiled, total, gpus, err)
		}
	}

	// 3) NullJSONData marshals as explicit `"data":null` and passes v2 envelope JSON Schema validation.
	env, err := contractv2.NewOK(contractv2.SchemaHardware, "hardware", contractv2.DetailFull, contractv2.NullJSONData)
	if err != nil {
		t.Fatalf("NewOK NullJSONData: %v", err)
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal NullJSONData envelope: %v", err)
	}
	if !strings.Contains(string(raw), `"data":null`) {
		t.Fatalf("expected explicit data:null in JSON envelope, got: %s", string(raw))
	}
	if err := contractv2.ValidateEnvelopeJSON(raw); err != nil {
		t.Fatalf("ValidateEnvelopeJSON failed for data:null envelope: %v\nraw=%s", err, string(raw))
	}
}
