package contractv2

import (
	"bytes"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestCBORDecoderRejectsDuplicateMapKeys(t *testing.T) {
	// Hand-crafted CBOR map with 2 pairs sharing the same text key "a":
	// 0xa2 (map of 2 pairs), 0x61 'a', 0x01 (1), 0x61 'a', 0x02 (2)
	dupKeyCBOR := []byte{0xa2, 0x61, 'a', 0x01, 0x61, 'a', 0x02}
	var dst map[string]int
	err := Decode(FormatCBOR, dupKeyCBOR, &dst)
	if err == nil {
		t.Fatalf("expected duplicate map key error, got nil (decoded=%v)", dst)
	}
}

func TestCBORDecoderRejectsOversizedInput(t *testing.T) {
	oversized := make([]byte, MaxCBORInputBytes+1)
	var dst any
	err := Decode(FormatCBOR, oversized, &dst)
	if err == nil || !strings.Contains(err.Error(), "exceeds maximum") {
		t.Fatalf("expected oversized input error, got %v", err)
	}
}

func TestProjectVersionMonotonicity(t *testing.T) {
	src := model.VersionData{
		Schema:    model.VersionSchema,
		Name:      "OneMoreFFmpeg",
		Version:   "v1.4.0-pre1",
		GoVersion: "go1.27.5",
		GitCommit: "abcdef123456",
		BuildTime: "2026-12-18T12:00:00Z",
		OS:        "windows",
		Arch:      "amd64",
	}

	cJSON, err := Encode(FormatJSON, ProjectVersion(src, DetailCompact))
	if err != nil {
		t.Fatalf("encode compact: %v", err)
	}
	sJSON, err := Encode(FormatJSON, ProjectVersion(src, DetailStandard))
	if err != nil {
		t.Fatalf("encode standard: %v", err)
	}
	fJSON, err := Encode(FormatJSON, ProjectVersion(src, DetailFull))
	if err != nil {
		t.Fatalf("encode full: %v", err)
	}
	if len(cJSON) >= len(sJSON) || len(sJSON) >= len(fJSON) {
		t.Fatalf("expected compact(%d) < standard(%d) < full(%d)", len(cJSON), len(sJSON), len(fJSON))
	}
	if bytes.Contains(cJSON, []byte("build_time")) || bytes.Contains(cJSON, []byte("go_version")) {
		t.Fatalf("compact version leaked standard/full fields: %s", cJSON)
	}
}

func TestProjectDetectAndHardwareMonotonicity(t *testing.T) {
	detectSrc := model.DetectData{
		Schema: model.DetectSchema,
		Installations: []model.Installation{
			{
				ID:                  "inst-1",
				RootDir:             `C:\ffmpeg`,
				FFmpeg:              `C:\ffmpeg\bin\ffmpeg.exe`,
				FFprobe:             `C:\ffmpeg\bin\ffprobe.exe`,
				FFplay:              `C:\ffmpeg\bin\ffplay.exe`,
				Sources:             []string{"path"},
				Status:              "valid",
				Version:             "7.1",
				Fingerprint:         "fp-123",
				VersionStdoutSHA256: "aaa",
				LicenseStdoutSHA256: "bbb",
				BinarySHA:           map[string]string{"ffmpeg": "ccc"},
				Warnings:            []model.Warning{{Code: "W1", Message: "test warning"}},
			},
		},
	}

	dc, _ := Encode(FormatJSON, ProjectDetect(detectSrc, DetailCompact))
	ds, _ := Encode(FormatJSON, ProjectDetect(detectSrc, DetailStandard))
	df, _ := Encode(FormatJSON, ProjectDetect(detectSrc, DetailFull))
	if len(dc) >= len(ds) || len(ds) >= len(df) {
		t.Fatalf("detect size monotonicity violated: compact=%d standard=%d full=%d", len(dc), len(ds), len(df))
	}

	accessible := true
	hwSrc := model.HardwareData{
		Schema:      model.HardwareSchema,
		CollectedAt: "2026-12-18T12:00:00Z",
		Host: model.HardwareHost{
			OS:            "windows",
			Arch:          "amd64",
			Platform:      "Windows 11",
			KernelVersion: "10.0.26100",
			X64Level:      4,
			WindowsBuild:  26100,
			MountFS:       "NTFS",
		},
		CPU: model.HardwareCPU{
			Vendor:        "AMD",
			Brand:         "AMD Ryzen 9 7940HX",
			PhysicalCores: 16,
			LogicalCores:  32,
			CacheL2KB:     16384,
			CacheL3KB:     65536,
			SIMD:          []string{"AVX2", "AVX512"},
		},
		Memory: model.HardwareMemory{TotalMB: 32768, AvailableMB: 16384},
		GPUs: []model.GPUAdapter{
			{
				Index:           0,
				Name:            "NVIDIA GeForce RTX 4070",
				Vendor:          "nvidia",
				VendorID:        "0x10de",
				DeviceID:        "0x2820",
				Kind:            "discrete",
				Confidence:      "high",
				Evidence:        "dxgi",
				Source:          "dxgi",
				DedicatedVRAMMB: 8192,
				SharedMemMB:     16384,
				DriverVersion:   "566.14",
				Accessible:      &accessible,
			},
		},
		Runtimes: []model.RuntimeProbe{
			{Name: "cuda", Library: "nvcuda.dll", Available: true, Version: "12.6", Detail: "loaded"},
		},
		CandidateBackends: []string{"nvenc", "cuda"},
	}

	hc, _ := Encode(FormatJSON, ProjectHardware(hwSrc, DetailCompact))
	hs, _ := Encode(FormatJSON, ProjectHardware(hwSrc, DetailStandard))
	hf, _ := Encode(FormatJSON, ProjectHardware(hwSrc, DetailFull))
	if len(hc) >= len(hs) || len(hs) >= len(hf) {
		t.Fatalf("hardware size monotonicity violated: compact=%d standard=%d full=%d", len(hc), len(hs), len(hf))
	}
	if bytes.Contains(hc, []byte("collected_at")) || bytes.Contains(hc, []byte("vendor_id")) {
		t.Fatalf("compact hardware leaked full fields: %s", hc)
	}
}

func TestProjectPreflightCapsRawStderrAndPreservesSemantics(t *testing.T) {
	hugeStderr := strings.Repeat("E", MaxFullRawStderrBytes+500)
	src := model.PreflightData{
		Schema:         model.PreflightSchema,
		InstallationID: "inst-1",
		Fingerprint:    "fp-1",
		Scope:          "encoders",
		CollectedAt:    "2026-12-18T12:00:00Z",
		Summary:        model.PreflightSummary{Total: 2, Supported: 1, DeclaredButFailed: 1},
		Checks: []model.PreflightCheck{
			{
				Kind:          "encoder",
				Name:          "h264_nvenc",
				Backend:       "nvenc",
				Declared:      true,
				Verified:      true,
				Status:        model.PreflightStatusSupported,
				CommandLine:   "ffmpeg -f lavfi ...",
				DurationMs:    42,
				StderrSummary: "ok",
				RawStderr:     hugeStderr,
			},
			{
				Kind:          "encoder",
				Name:          "hevc_qsv",
				Backend:       "qsv",
				Declared:      true,
				Verified:      false,
				Status:        model.PreflightStatusDeclaredButFailed,
				FailureReason: "no qsv device",
				ExitCode:      1,
				DurationMs:    15,
				StderrSummary: "init failed",
				RawStderr:     hugeStderr,
			},
		},
	}

	compact := ProjectPreflight(src, DetailCompact)
	if compact.Checks[0].CommandLine != "" || compact.Checks[0].RawStderr != "" {
		t.Fatalf("compact preflight must omit command_line and raw_stderr")
	}
	if !compact.Checks[1].Declared || compact.Checks[1].Verified || compact.Checks[1].FailureReason != "no qsv device" {
		t.Fatalf("compact preflight lost declared/verified/failure_reason semantics: %+v", compact.Checks[1])
	}

	full := ProjectPreflight(src, DetailFull)
	if len(full.Checks[0].RawStderr) != MaxFullRawStderrBytes {
		t.Fatalf("expected full raw_stderr capped at %d bytes, got %d", MaxFullRawStderrBytes, len(full.Checks[0].RawStderr))
	}
}

func TestProjectCapabilityListFilterAndPagination(t *testing.T) {
	src := model.CapabilityListData{
		Schema:         model.CapabilityListSchema,
		InstallationID: "inst-1",
		Kind:           "encoders",
		Entries: []model.CapabilityEntry{
			{Name: "libx264", Flags: "V....D", Description: "H.264 software"},
			{Name: "h264_nvenc", Flags: "V....D", Description: "NVIDIA NVENC H.264"},
			{Name: "hevc_nvenc", Flags: "V....D", Description: "NVIDIA NVENC HEVC"},
			{Name: "av1_nvenc", Flags: "V....D", Description: "NVIDIA NVENC AV1"},
		},
	}

	flt, err := CompileFilter(`hwaccel == true`)
	if err != nil {
		t.Fatalf("compile filter: %v", err)
	}
	page1, cursor1, err := ProjectCapabilityList(src, DetailCompact, flt, 2, "")
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if page1.Count != 2 || page1.Total != 3 || cursor1 != "2" {
		t.Fatalf("unexpected page1: count=%d total=%d cursor=%q", page1.Count, page1.Total, cursor1)
	}
	page2, cursor2, err := ProjectCapabilityList(src, DetailCompact, flt, 2, cursor1)
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if page2.Count != 1 || cursor2 != "" || page2.Items[0].Name != "av1_nvenc" {
		t.Fatalf("unexpected page2: count=%d cursor=%q items=%+v", page2.Count, cursor2, page2.Items)
	}
}

func TestProjectDoctor(t *testing.T) {
	src := model.DoctorData{
		Schema:  model.DoctorSchema,
		Healthy: false,
		Checks: []model.Check{
			{Name: "path", OK: true, Detail: "ok"},
			{Name: "ffmpeg", OK: false, Detail: "missing"},
		},
	}
	compact := ProjectDoctor(src, DetailCompact)
	if compact.Healthy || compact.CheckCount != 2 || len(compact.FailedChecks) != 1 || len(compact.Checks) != 0 {
		t.Fatalf("unexpected compact doctor: %+v", compact)
	}
	std := ProjectDoctor(src, DetailStandard)
	if len(std.Checks) != 2 {
		t.Fatalf("expected standard doctor to include all checks, got %+v", std)
	}
}
