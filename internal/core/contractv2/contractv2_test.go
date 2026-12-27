package contractv2_test

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
)

func TestEnvelopeJSONAndCBORRoundTrip(t *testing.T) {
	t.Parallel()

	records := []contractv2.CapabilityRecord{
		{
			Name:        "h264_nvenc",
			Kind:        "encoder",
			MediaType:   "video",
			Hardware:    contractv2.HardwareClassHardware,
			Description: "NVIDIA NVENC H.264 encoder",
			Flags:       "V....D",
			RawLine:     " V....D h264_nvenc           NVIDIA NVENC H.264 encoder",
		},
		{
			Name:        "libx265",
			Kind:        "encoder",
			MediaType:   "video",
			Hardware:    contractv2.HardwareClassSoftware,
			Description: "libx265 H.265 / HEVC",
			Flags:       "V.S..D",
			RawLine:     " V.S..D libx265              libx265 H.265 / HEVC",
		},
		{
			Name:        "mp4",
			Kind:        "formats",
			Hardware:    contractv2.HardwareClassNone,
			Description: "MP4 (MPEG-4 Part 14)",
		},
	}

	sizes := make(map[contractv2.DetailLevel]int, 3)
	for _, level := range []contractv2.DetailLevel{
		contractv2.DetailCompact,
		contractv2.DetailStandard,
		contractv2.DetailFull,
	} {
		var views []contractv2.CapabilityView
		for v, err := range contractv2.ProjectSlice(records, level, contractv2.ProjectCapability, nil) {
			if err != nil {
				t.Fatalf("ProjectSlice(%s): %v", level, err)
			}
			views = append(views, v)
		}

		env, err := contractv2.NewOK(contractv2.SchemaCapabilities, "capabilities", level, views)
		if err != nil {
			t.Fatalf("NewOK(%s): %v", level, err)
		}

		jsonBytes, err := contractv2.Encode(contractv2.FormatJSON, env)
		if err != nil {
			t.Fatalf("Encode JSON(%s): %v", level, err)
		}
		cborBytes, err := contractv2.Encode(contractv2.FormatCBOR, env)
		if err != nil {
			t.Fatalf("Encode CBOR(%s): %v", level, err)
		}
		sizes[level] = len(jsonBytes)

		var fromJSON, fromCBOR contractv2.Envelope[[]contractv2.CapabilityView]
		if err := contractv2.Decode(contractv2.FormatJSON, jsonBytes, &fromJSON); err != nil {
			t.Fatalf("Decode JSON(%s): %v", level, err)
		}
		if err := contractv2.Decode(contractv2.FormatCBOR, cborBytes, &fromCBOR); err != nil {
			t.Fatalf("Decode CBOR(%s): %v", level, err)
		}

		if fromJSON.Schema != contractv2.SchemaCapabilities || fromCBOR.Schema != contractv2.SchemaCapabilities {
			t.Fatalf("schema mismatch: json=%q cbor=%q", fromJSON.Schema, fromCBOR.Schema)
		}
		if len(fromJSON.Data) != 3 || len(fromCBOR.Data) != 3 {
			t.Fatalf("unexpected item counts: json=%d cbor=%d", len(fromJSON.Data), len(fromCBOR.Data))
		}

		// Verify strict quad-state / tri-state semantics: untested must remain nil (null), never false.
		if fromJSON.Data[0].HWAccel == nil || !*fromJSON.Data[0].HWAccel {
			t.Fatalf("expected h264_nvenc hwaccel=true, got %v", fromJSON.Data[0].HWAccel)
		}
		if fromJSON.Data[1].HWAccel == nil || *fromJSON.Data[1].HWAccel {
			t.Fatalf("expected libx265 hwaccel=false, got %v", fromJSON.Data[1].HWAccel)
		}
		if fromJSON.Data[2].HWAccel != nil {
			t.Fatalf("expected av1_amf untested hwaccel=nil, got %v", *fromJSON.Data[2].HWAccel)
		}
		if fromCBOR.Data[2].HWAccel != nil {
			t.Fatalf("expected CBOR av1_amf untested hwaccel=nil, got %v", *fromCBOR.Data[2].HWAccel)
		}
	}

	if sizes[contractv2.DetailCompact] >= sizes[contractv2.DetailStandard] ||
		sizes[contractv2.DetailStandard] >= sizes[contractv2.DetailFull] {
		t.Fatalf("expected compact < standard < full sizes, got %+v", sizes)
	}
}

func TestStreamNDJSONAndCBORSeqWithExprFilter(t *testing.T) {
	t.Parallel()

	records := []contractv2.CapabilityRecord{
		{Name: "h264_nvenc", Kind: "encoder", MediaType: "video", Hardware: contractv2.HardwareClassHardware},
		{Name: "libx264", Kind: "encoder", MediaType: "video", Hardware: contractv2.HardwareClassSoftware},
		{Name: "hevc_qsv", Kind: "encoder", MediaType: "video", Hardware: contractv2.HardwareClassHardware},
	}

	filter, err := contractv2.CompileFilter(`hardware == "hardware" && hwaccel == true`)
	if err != nil {
		t.Fatalf("CompileFilter: %v", err)
	}

	for _, format := range []contractv2.WireFormat{contractv2.FormatNDJSON, contractv2.FormatCBORSeq} {
		items := contractv2.ProjectSlice(records, contractv2.DetailStandard, contractv2.ProjectCapability, filter)
		frames := contractv2.BuildStreamFrames(contractv2.SchemaCapabilities, "capabilities", contractv2.DetailStandard, items, "cursor-next-1")

		var buf bytes.Buffer
		if err := contractv2.EncodeStream(&buf, format, frames); err != nil {
			t.Fatalf("EncodeStream(%s): %v", format, err)
		}

		var decoded []contractv2.StreamFrame
		for frame, err := range contractv2.DecodeStream(&buf, format) {
			if err != nil {
				t.Fatalf("DecodeStream(%s): %v", format, err)
			}
			decoded = append(decoded, frame)
		}

		// Expect: 1 meta + 2 matching items + 1 end = 4 frames.
		if len(decoded) != 4 {
			t.Fatalf("format %s: expected 4 frames, got %d", format, len(decoded))
		}
		if decoded[0].Type != contractv2.FrameMeta || decoded[0].Seq != 1 {
			t.Fatalf("format %s: unexpected meta frame %+v", format, decoded[0])
		}
		if decoded[1].Type != contractv2.FrameItem || decoded[2].Type != contractv2.FrameItem {
			t.Fatalf("format %s: unexpected item frames %+v %+v", format, decoded[1], decoded[2])
		}
		end := decoded[3]
		if end.Type != contractv2.FrameEnd || end.Count != 2 || end.Cursor != "cursor-next-1" || end.ExitCode == nil || *end.ExitCode != 0 {
			t.Fatalf("format %s: unexpected end frame %+v", format, end)
		}
	}
}

func TestDecodeStreamNDJSONIsTrulyIncremental(t *testing.T) {
	t.Parallel()

	pr, pw := io.Pipe()
	defer func() { _ = pr.Close() }()

	gotFirst := make(chan contractv2.StreamFrame, 1)
	done := make(chan error, 1)
	go func() {
		var count int
		for frame, err := range contractv2.DecodeStream(pr, contractv2.FormatNDJSON) {
			if err != nil {
				done <- err
				return
			}
			count++
			if count == 1 {
				gotFirst <- frame
			}
		}
		if count != 2 {
			done <- io.ErrUnexpectedEOF
			return
		}
		done <- nil
	}()

	// Write frame 1 WITHOUT closing the pipe; incremental DecodeStream must yield immediately.
	if _, err := io.WriteString(pw, `{"type":"meta","seq":1,"schema":"omf.version/v2","command":"version","detail":"compact"}`+"\n"); err != nil {
		t.Fatalf("write frame 1: %v", err)
	}
	select {
	case f := <-gotFirst:
		if f.Type != contractv2.FrameMeta || f.Seq != 1 {
			t.Fatalf("unexpected first incremental frame: %+v", f)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("DecodeStream(FormatNDJSON) blocked waiting for EOF instead of yielding frame 1 incrementally")
	}

	if _, err := io.WriteString(pw, `{"type":"end","seq":2,"count":0,"exit_code":0}`+"\n"); err != nil {
		t.Fatalf("write frame 2: %v", err)
	}
	_ = pw.Close()
	if err := <-done; err != nil {
		t.Fatalf("incremental DecodeStream finished with error: %v", err)
	}
}

func TestEnvelopeNoDuplicateSchemaInPayload(t *testing.T) {
	t.Parallel()

	env, err := contractv2.NewOK(contractv2.SchemaVersion, "version", contractv2.DetailCompact, map[string]string{
		"version": "1.4.0-pre1",
	})
	if err != nil {
		t.Fatalf("NewOK: %v", err)
	}
	raw, err := contractv2.Encode(contractv2.FormatJSON, env)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	dataObj, _ := obj["data"].(map[string]any)
	if _, dup := dataObj["schema"]; dup {
		t.Fatalf("v2 payload must not duplicate top-level schema field: %s", raw)
	}
}

func BenchmarkEncodeContractV2(b *testing.B) {
	records := make([]contractv2.CapabilityView, 0, 200)
	for range 200 {
		records = append(records, contractv2.ProjectCapability(contractv2.CapabilityRecord{
			Name:        "h264_nvenc",
			Kind:        "encoder",
			MediaType:   "video",
			Hardware:    contractv2.HardwareClassHardware,
			Description: "NVIDIA NVENC H.264 encoder",
		}, contractv2.DetailCompact))
	}
	env, err := contractv2.NewOK(contractv2.SchemaCapabilities, "capabilities", contractv2.DetailCompact, records)
	if err != nil {
		b.Fatalf("NewOK: %v", err)
	}

	b.Run("json", func(b *testing.B) {
		for b.Loop() {
			if _, err := contractv2.Encode(contractv2.FormatJSON, env); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("cbor", func(b *testing.B) {
		for b.Loop() {
			if _, err := contractv2.Encode(contractv2.FormatCBOR, env); err != nil {
				b.Fatal(err)
			}
		}
	})
}
