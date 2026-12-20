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

	// 1. Explicit --detail full evaluates full JSON paths including cpu.simd and runtimes.
	var buf bytes.Buffer
	opts := v2OutputOptions{
		Format:    contractv2.FormatJSON,
		Detail:    "full",
		DetailSet: true,
		Where:     "cpu.physical_cores >= 8 && 'AVX2' in cpu.simd && any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends",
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

	// 2. Omitted --detail defaults to compact and supports dynamic filtering on compact fields.
	buf.Reset()
	compactOpts := v2OutputOptions{
		Format: contractv2.FormatJSON,
		Where:  "dedicated_vram_mib == 485",
	}
	if err := writeResultV2(&buf, "hardware", hw, compactOpts); err != nil {
		t.Fatalf("writeResultV2 hardware compact gpu shorthand failed: %v", err)
	}
	env = nil
	if err := json.Unmarshal(buf.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal gpu shorthand envelope: %v", err)
	}
	if env["detail"] != "compact" {
		t.Fatalf("expected detail=compact when --detail omitted, got %v", env["detail"])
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

	// 3. Standard detail level also works with --where on both JSON and NDJSON.
	buf.Reset()
	stdOpts := v2OutputOptions{
		Format:    contractv2.FormatNDJSON,
		Detail:    "standard",
		DetailSet: true,
		Where:     "vendor == 'nvidia'",
	}
	if err := writeResultV2(&buf, "hardware", hw, stdOpts); err != nil {
		t.Fatalf("writeResultV2 hardware standard ndjson failed: %v", err)
	}
	if !strings.Contains(buf.String(), `"detail":"standard"`) || !strings.Contains(buf.String(), `"nvidia"`) {
		t.Fatalf("expected detail=standard and nvidia GPU in ndjson, got:\n%s", buf.String())
	}

	// 4. Unmatched document-level expression returns explicit "data": null in JSON.
	buf.Reset()
	opts.Where = "cpu.physical_cores > 128"
	if err := writeResultV2(&buf, "hardware", hw, opts); err != nil {
		t.Fatalf("writeResultV2 unmatched composite failed: %v", err)
	}
	if !strings.Contains(buf.String(), `"data":null`) && !strings.Contains(buf.String(), `"data": null`) {
		t.Fatalf("expected explicit data:null in envelope, got:\n%s", buf.String())
	}

	// 5. Unmatched document-level expression in NDJSON emits 0 items and count=0.
	buf.Reset()
	ndOpts := v2OutputOptions{
		Format:    contractv2.FormatNDJSON,
		Detail:    "full",
		DetailSet: true,
		Where:     "any(runtimes, .name == 'rocm')",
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

func TestDynamicWherePreflightVerifyCommandsTruthyAndSubfields(t *testing.T) {
	t.Parallel()

	sample := model.PreflightData{
		InstallationID: "inst-test",
		Scope:          "format",
		FormatProbes: []model.PreflightFormatProbe{
			{
				Format:     "avi",
				Encoders:   []string{"h263p", "libmp3lame"},
				MediaTypes: []string{"video", "audio"},
				Declared:   true,
				Verified:   true,
				Status:     model.PreflightStatusSupported,
				VerifyCommands: []model.PreflightVerifyStep{
					{Phase: "probe", Tool: "ffprobe", CommandLine: "ffprobe out.avi"},
					{Phase: "decode", Tool: "ffmpeg", CommandLine: "ffmpeg -i out.avi -f null -"},
				},
			},
		},
	}

	// Truthy subfield selector `--where "verify_commands"` must succeed at detail=full!
	var buf bytes.Buffer
	err := writeResultV2(&buf, "preflight", sample, v2OutputOptions{
		Format:    contractv2.FormatJSON,
		Detail:    "full",
		DetailSet: true,
		Where:     "verify_commands",
	})
	if err != nil {
		t.Fatalf("preflight --where verify_commands failed: %v", err)
	}
	if !strings.Contains(buf.String(), `"format":"avi"`) || !strings.Contains(buf.String(), `"verify_commands"`) {
		t.Fatalf("expected avi format probe with verify_commands, got:\n%s", buf.String())
	}

	// Same expression at detail=compact fails cleanly with dynamic hint recommending --detail full.
	buf.Reset()
	err = writeResultV2(&buf, "preflight", sample, v2OutputOptions{
		Format:    contractv2.FormatJSON,
		Detail:    "compact",
		DetailSet: true,
		Where:     "verify_commands",
	})
	if err == nil || !strings.Contains(err.Error(), "OMF-E1001") {
		t.Fatalf("expected OMF-E1001 for verify_commands at detail=compact, got: %v", err)
	}
}

func TestDynamicWhereSupportsCBORAndCBORSeq(t *testing.T) {
	t.Parallel()

	hw := sampleHardwareForDynamicWhere()

	var cborBuf bytes.Buffer
	if err := writeResultV2(&cborBuf, "hardware", hw, v2OutputOptions{
		Format:    contractv2.FormatCBOR,
		Detail:    "standard",
		DetailSet: true,
		Where:     "vendor == 'nvidia'",
	}); err != nil {
		t.Fatalf("expected --where on cbor to succeed, got: %v", err)
	}
	var env contractv2.Envelope[contractv2.HardwareView]
	if err := contractv2.Decode(contractv2.FormatCBOR, cborBuf.Bytes(), &env); err != nil {
		t.Fatalf("decode filtered cbor envelope: %v", err)
	}
	if !env.OK || len(env.Data.GPUs) != 1 || env.Data.GPUs[0].Vendor != "nvidia" {
		t.Fatalf("unexpected filtered cbor hardware view: %+v", env.Data)
	}

	var seqBuf bytes.Buffer
	if err := writeResultV2(&seqBuf, "hardware", hw, v2OutputOptions{
		Format:    contractv2.FormatCBORSeq,
		Detail:    "standard",
		DetailSet: true,
		Where:     "vendor == 'nvidia'",
	}); err != nil {
		t.Fatalf("expected --where on cbor-seq to succeed, got: %v", err)
	}
	var frames []contractv2.StreamFrame
	for f, derr := range contractv2.DecodeStream(&seqBuf, contractv2.FormatCBORSeq) {
		if derr != nil {
			t.Fatalf("decode cbor-seq frame: %v", derr)
		}
		frames = append(frames, f)
	}
	if len(frames) != 3 || frames[0].Type != contractv2.FrameMeta || frames[1].Type != contractv2.FrameItem || frames[2].Type != contractv2.FrameEnd {
		t.Fatalf("unexpected filtered cbor-seq frames: %+v", frames)
	}
}

func TestDynamicWhereLongCompileErrorNeverDegradesToE9001(t *testing.T) {
	t.Parallel()

	sample := model.CapabilityListData{
		Schema: model.CapabilityListSchema,
		Kind:   "encoders",
		Entries: []model.CapabilityEntry{
			{Name: "aac", Description: "AAC (Advanced Audio Coding)", Flags: "A....D"},
			{Name: "libx264", Description: "H.264", Flags: "V....D"},
		},
	}

	// 1. Invalid pipe into infix operator `contains` must return OMF-E1001 (not OMF-E9001)
	// even when expr-lang's raw multi-line caret diagnostic exceeds 200 runes.
	var out bytes.Buffer
	err := writeResultV2(&out, "capabilities", sample, v2OutputOptions{
		Format:    contractv2.FormatJSON,
		Detail:    "standard",
		DetailSet: true,
		Where:     "media_type == 'audio' && (name | lower() | contains('aac'))",
		Limit:     5,
	})
	if err == nil {
		t.Fatal("expected compile error for piped contains()")
	}
	var errOut bytes.Buffer
	writeFailureV2(&errOut, &bytes.Buffer{}, contractv2.FormatJSON, "capabilities", err)
	var env map[string]any
	if decErr := json.Unmarshal(errOut.Bytes(), &env); decErr != nil {
		t.Fatalf("unmarshal error envelope: %v", decErr)
	}
	errObj, _ := env["error"].(map[string]any)
	if got := errObj["code"]; got != "OMF-E1001" {
		t.Fatalf("expected OMF-E1001 (not OMF-E9001), got %v: %s", got, errOut.String())
	}

	// 2. Valid infix form `(name | lower()) contains 'aac'` succeeds.
	out.Reset()
	err = writeResultV2(&out, "capabilities", sample, v2OutputOptions{
		Format:    contractv2.FormatJSON,
		Detail:    "standard",
		DetailSet: true,
		Where:     "media_type == 'audio' && (name | lower()) contains 'aac'",
		Limit:     5,
	})
	if err != nil {
		t.Fatalf("expected valid infix contains after pipe to succeed, got: %v", err)
	}
	if !strings.Contains(out.String(), `"name":"aac"`) {
		t.Fatalf("expected aac match in output: %s", out.String())
	}
}
