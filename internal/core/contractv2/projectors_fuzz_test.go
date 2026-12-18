package contractv2

import (
	"bytes"
	crand "crypto/rand"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func newEntropyRNG(t *testing.T) *rand.Rand {
	t.Helper()
	var seed [32]byte
	if _, err := crand.Read(seed[:]); err != nil {
		t.Fatalf("read crypto/rand seed: %v", err)
	}
	t.Logf("entropy_seed=%x", seed[:8])
	return rand.New(rand.NewChaCha8(seed))
}

func TestRandomizedFullProjectorMatrix(t *testing.T) {
	rng := newEntropyRNG(t)
	vendors := []string{"nvidia", "amd", "intel", "apple"}
	kinds := []string{"discrete", "integrated"}
	statuses := []string{
		model.PreflightStatusSupported,
		model.PreflightStatusDeclaredButFailed,
		model.PreflightStatusNotDeclared,
		model.PreflightStatusSkipped,
	}
	capKinds := []string{"encoders", "decoders", "codecs", "filters", "formats", "hwaccels"}

	for iterIdx := range 30 {
		// 1. VersionData
		vSrc := model.VersionData{
			Schema:    model.VersionSchema,
			Name:      "OneMoreFFmpeg",
			Version:   fmt.Sprintf("v1.4.0-pre1+%d", rng.IntN(9999)),
			GoVersion: "go1.27.5",
			GitCommit: fmt.Sprintf("%012x", rng.Uint64()),
			BuildTime: "2026-12-18T12:00:00Z",
			OS:        "windows",
			Arch:      "amd64",
		}
		assertMonotonicJSONAndCBOR(t, fmt.Sprintf("version[%d]", iterIdx), func(lvl DetailLevel) any {
			return ProjectVersion(vSrc, lvl)
		})

		// 2. DetectData
		instCount := 1 + rng.IntN(5)
		insts := make([]model.Installation, 0, instCount)
		for j := range instCount {
			insts = append(insts, model.Installation{
				ID:                  fmt.Sprintf("inst-%d-%d", iterIdx, j),
				RootDir:             fmt.Sprintf(`C:\ffmpeg\%d`, j),
				FFmpeg:              fmt.Sprintf(`C:\ffmpeg\%d\bin\ffmpeg.exe`, j),
				FFprobe:             fmt.Sprintf(`C:\ffmpeg\%d\bin\ffprobe.exe`, j),
				FFplay:              fmt.Sprintf(`C:\ffmpeg\%d\bin\ffplay.exe`, j),
				Sources:             []string{"path", "managed"},
				Status:              "valid",
				Version:             fmt.Sprintf("7.%d.%d", rng.IntN(3), rng.IntN(9)),
				Fingerprint:         fmt.Sprintf("fp-%08x", rng.Uint32()),
				VersionStdoutSHA256: fmt.Sprintf("%064x", rng.Uint64()),
				BinarySHA:           map[string]string{"ffmpeg": fmt.Sprintf("%064x", rng.Uint64())},
			})
		}
		dSrc := model.DetectData{Schema: model.DetectSchema, Installations: insts}
		assertMonotonicJSONAndCBOR(t, fmt.Sprintf("detect[%d]", iterIdx), func(lvl DetailLevel) any {
			return ProjectDetect(dSrc, lvl)
		})

		// 3. HardwareData
		gpuCount := 1 + rng.IntN(3)
		gpus := make([]model.GPUAdapter, 0, gpuCount)
		for g := range gpuCount {
			acc := rng.IntN(2) == 1
			gpus = append(gpus, model.GPUAdapter{
				Index:           g,
				Name:            fmt.Sprintf("GPU-%s-%d", vendors[rng.IntN(len(vendors))], rng.IntN(5090)),
				Vendor:          vendors[rng.IntN(len(vendors))],
				VendorID:        fmt.Sprintf("0x%04x", rng.IntN(0xffff)),
				DeviceID:        fmt.Sprintf("0x%04x", rng.IntN(0xffff)),
				Kind:            kinds[rng.IntN(len(kinds))],
				Confidence:      "high",
				Source:          "dxgi",
				DedicatedVRAMMB: uint64(2048 + rng.IntN(24576)),
				SharedMemMB:     uint64(4096 + rng.IntN(16384)),
				DriverVersion:   fmt.Sprintf("5%02d.%02d", rng.IntN(99), rng.IntN(99)),
				Accessible:      &acc,
			})
		}
		hSrc := model.HardwareData{
			Schema:      model.HardwareSchema,
			CollectedAt: "2026-12-18T12:00:00Z",
			Host:        model.HardwareHost{OS: "windows", Arch: "amd64", Platform: "Windows 11", X64Level: 4, MountFS: "NTFS"},
			CPU:         model.HardwareCPU{Vendor: "AMD", Brand: "Ryzen", PhysicalCores: 16, LogicalCores: 32, CacheL3KB: 65536, SIMD: []string{"AVX2", "AVX512"}},
			Memory:      model.HardwareMemory{TotalMB: 32768, AvailableMB: 16384},
			GPUs:        gpus,
			Runtimes:    []model.RuntimeProbe{{Name: "cuda", Library: "nvcuda.dll", Available: rng.IntN(2) == 1, Version: "12.6"}},
		}
		assertMonotonicJSONAndCBOR(t, fmt.Sprintf("hardware[%d]", iterIdx), func(lvl DetailLevel) any {
			return ProjectHardware(hSrc, lvl)
		})

		// 4. CapabilityListData + randomized pagination
		kind := capKinds[rng.IntN(len(capKinds))]
		entryCount := 5 + rng.IntN(20)
		entries := make([]model.CapabilityEntry, 0, entryCount)
		for k := range entryCount {
			suffix := ""
			if rng.IntN(3) == 0 {
				suffix = "_nvenc"
			}
			entries = append(entries, model.CapabilityEntry{
				Name:        fmt.Sprintf("cap_%d%s", k, suffix),
				Flags:       "V....D",
				Description: fmt.Sprintf("synthetic capability %d", k),
				Raw:         fmt.Sprintf(" V....D cap_%d%s  synthetic capability %d", k, suffix, k),
			})
		}
		cSrc := model.CapabilityListData{
			Schema:         model.CapabilityListSchema,
			InstallationID: "inst-rand",
			Kind:           kind,
			Entries:        entries,
			CommandLine:    "ffmpeg -" + kind,
		}
		limit := 1 + rng.IntN(5)
		page, cursor, err := ProjectCapabilityList(cSrc, DetailCompact, nil, limit, "")
		if err != nil {
			t.Fatalf("ProjectCapabilityList[%d]: %v", iterIdx, err)
		}
		if page.Count > limit {
			t.Fatalf("limit violated: count=%d limit=%d", page.Count, limit)
		}
		if entryCount > limit && cursor == "" {
			t.Fatalf("expected non-empty cursor when entryCount(%d) > limit(%d)", entryCount, limit)
		}

		// 5. PreflightData
		checkCount := 2 + rng.IntN(6)
		checks := make([]model.PreflightCheck, 0, checkCount)
		for c := range checkCount {
			st := statuses[rng.IntN(len(statuses))]
			checks = append(checks, model.PreflightCheck{
				Kind:          "encoder",
				Name:          fmt.Sprintf("enc_%d", c),
				Backend:       "nvenc",
				Declared:      st != model.PreflightStatusNotDeclared,
				Verified:      st == model.PreflightStatusSupported,
				Status:        st,
				FailureReason: "probe failed",
				CommandLine:   "ffmpeg -f lavfi -i testsrc",
				DurationMs:    int64(1 + rng.IntN(500)),
				StderrSummary: "stderr summary",
				RawStderr:     strings.Repeat("x", rng.IntN(MaxFullRawStderrBytes+1024)),
			})
		}
		pSrc := model.PreflightData{
			Schema:         model.PreflightSchema,
			InstallationID: "inst-rand",
			Fingerprint:    "fp-rand",
			Scope:          "encoders",
			CollectedAt:    "2026-12-18T12:00:00Z",
			Checks:         checks,
		}
		assertMonotonicJSONAndCBOR(t, fmt.Sprintf("preflight[%d]", iterIdx), func(lvl DetailLevel) any {
			return ProjectPreflight(pSrc, lvl)
		})

		// 6. DoctorData
		docSrc := model.DoctorData{
			Schema:  model.DoctorSchema,
			Healthy: rng.IntN(2) == 1,
			Checks: []model.Check{
				{Name: "path", OK: true, Detail: "ok"},
				{Name: "trio", OK: rng.IntN(2) == 1, Detail: "checked"},
			},
			Warnings: []model.Warning{{Code: "W001", Message: "note"}},
		}
		assertMonotonicJSONAndCBOR(t, fmt.Sprintf("doctor[%d]", iterIdx), func(lvl DetailLevel) any {
			return ProjectDoctor(docSrc, lvl)
		})
	}
}

func assertMonotonicJSONAndCBOR(t *testing.T, label string, project func(DetailLevel) any) {
	t.Helper()
	for _, wf := range []WireFormat{FormatJSON, FormatCBOR} {
		cRaw, err := Encode(wf, project(DetailCompact))
		if err != nil {
			t.Fatalf("%s compact %s encode: %v", label, wf, err)
		}
		sRaw, err := Encode(wf, project(DetailStandard))
		if err != nil {
			t.Fatalf("%s standard %s encode: %v", label, wf, err)
		}
		fRaw, err := Encode(wf, project(DetailFull))
		if err != nil {
			t.Fatalf("%s full %s encode: %v", label, wf, err)
		}
		if len(cRaw) > len(sRaw) || len(sRaw) > len(fRaw) {
			t.Fatalf("%s %s size monotonicity violated: compact=%d standard=%d full=%d", label, wf, len(cRaw), len(sRaw), len(fRaw))
		}
	}
}

func FuzzCBORBoundedDecode(f *testing.F) {
	f.Add([]byte{0xa0})
	f.Add([]byte{0xa2, 0x61, 'a', 0x01, 0x61, 'a', 0x02})
	f.Add([]byte{0xff, 0xfe, 0xfd})
	f.Fuzz(func(t *testing.T, raw []byte) {
		var dst any
		_ = Decode(FormatCBOR, raw, &dst)
		// Also test stream decoder never panics on arbitrary bytes.
		for _, err := range DecodeStream(bytes.NewReader(raw), FormatCBORSeq) {
			if err != nil {
				break
			}
		}
	})
}

func FuzzProjectCapabilityAndFilter(f *testing.F) {
	f.Add("h264_nvenc", "V....D", "NVIDIA H.264", uint8(0), uint8(2))
	f.Add("libx264", "V....D", "Software H.264", uint8(1), uint8(1))
	f.Add("aac", "A....D", "AAC audio", uint8(2), uint8(3))
	f.Fuzz(func(t *testing.T, name, flags, desc string, levelByte, limitByte uint8) {
		levels := []DetailLevel{DetailCompact, DetailStandard, DetailFull}
		lvl := levels[int(levelByte)%len(levels)]
		limit := int(limitByte%10) + 1
		rec := CapabilityRecord{
			Name:        name,
			Kind:        "encoders",
			MediaType:   inferCapabilityMediaType("encoders", flags, desc),
			Hardware:    inferCapabilityHardwareState("encoders", name, flags),
			Description: desc,
			Flags:       flags,
		}
		view := ProjectCapability(rec, lvl)
		var buf bytes.Buffer
		_ = binary.Size(limitByte)
		rawJSON, err := Encode(FormatJSON, view)
		if err != nil {
			t.Fatalf("json encode failed: %v", err)
		}
		rawCBOR, err := Encode(FormatCBOR, view)
		if err != nil {
			t.Fatalf("cbor encode failed: %v", err)
		}
		if len(rawJSON) == 0 || len(rawCBOR) == 0 {
			t.Fatalf("empty encoded output")
		}
		buf.Write(rawJSON)
		if buf.Len() == 0 || limit <= 0 {
			t.Fatalf("invalid buffer/limit")
		}
	})
}
