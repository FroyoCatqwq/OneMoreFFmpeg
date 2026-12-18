package contractv2_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
)

type goldenVector struct {
	Name    string         `json:"name"`
	Payload map[string]any `json:"payload"`
}

type goldenVectorSet struct {
	Envelopes    []goldenVector `json:"envelopes"`
	StreamFrames []goldenVector `json:"stream_frames"`
}

func TestGoldenVectorsValidateAndRoundTripCBOR(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("testdata", "vectors_v2.json"))
	if err != nil {
		t.Fatalf("read vectors_v2.json: %v", err)
	}
	var set goldenVectorSet
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatalf("unmarshal vectors_v2.json: %v", err)
	}

	for _, vec := range set.Envelopes {
		t.Run("envelope/"+vec.Name, func(t *testing.T) {
			t.Parallel()
			jsonBytes, err := json.Marshal(vec.Payload)
			if err != nil {
				t.Fatalf("marshal json: %v", err)
			}
			if err := contractv2.ValidateEnvelopeJSON(jsonBytes); err != nil {
				t.Fatalf("ValidateEnvelopeJSON(%s) failed: %v", vec.Name, err)
			}

			cborBytes, err := contractv2.Encode(contractv2.FormatCBOR, vec.Payload)
			if err != nil {
				t.Fatalf("encode CBOR: %v", err)
			}
			var decoded map[string]any
			if err := contractv2.Decode(contractv2.FormatCBOR, cborBytes, &decoded); err != nil {
				t.Fatalf("decode CBOR: %v", err)
			}
			if decoded["schema"] != vec.Payload["schema"] {
				t.Fatalf("schema mismatch: got %v want %v", decoded["schema"], vec.Payload["schema"])
			}
		})
	}

	for _, vec := range set.StreamFrames {
		t.Run("frame/"+vec.Name, func(t *testing.T) {
			t.Parallel()
			jsonBytes, err := json.Marshal(vec.Payload)
			if err != nil {
				t.Fatalf("marshal json: %v", err)
			}
			if err := contractv2.ValidateStreamFrameJSON(jsonBytes); err != nil {
				t.Fatalf("ValidateStreamFrameJSON(%s) failed: %v", vec.Name, err)
			}

			cborBytes, err := contractv2.Encode(contractv2.FormatCBOR, vec.Payload)
			if err != nil {
				t.Fatalf("encode CBOR frame: %v", err)
			}
			var decoded map[string]any
			if err := contractv2.Decode(contractv2.FormatCBOR, cborBytes, &decoded); err != nil {
				t.Fatalf("decode CBOR frame: %v", err)
			}
			if decoded["type"] != vec.Payload["type"] {
				t.Fatalf("frame type mismatch: got %v want %v", decoded["type"], vec.Payload["type"])
			}
		})
	}
}

func TestValidateEnvelopeJSON_RejectsInvalidPayloads(t *testing.T) {
	t.Parallel()

	invalidCases := []struct {
		name string
		raw  string
	}{
		{
			name: "missing_schema",
			raw:  `{"ok":true,"command":"version","timestamp":"2026-12-18T00:00:00Z","data":{}}`,
		},
		{
			name: "wrong_schema_version",
			raw:  `{"schema":"onemoreffmpeg.result/v1","ok":true,"command":"version","timestamp":"2026-12-18T00:00:00Z","data":{}}`,
		},
		{
			name: "ok_true_without_data",
			raw:  `{"schema":"omf.version/v2","ok":true,"command":"version","timestamp":"2026-12-18T00:00:00Z"}`,
		},
		{
			name: "ok_false_without_error",
			raw:  `{"schema":"omf.error/v2","ok":false,"command":"version","timestamp":"2026-12-18T00:00:00Z"}`,
		},
		{
			name: "invalid_detail",
			raw:  `{"schema":"omf.version/v2","ok":true,"command":"version","detail":"verbose","timestamp":"2026-12-18T00:00:00Z","data":{}}`,
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := contractv2.ValidateEnvelopeJSON([]byte(tc.raw)); err == nil {
				t.Fatalf("expected ValidateEnvelopeJSON(%s) to fail", tc.name)
			}
		})
	}
}

func TestValidateStreamFrameJSON_RejectsInvalidFrames(t *testing.T) {
	t.Parallel()

	invalidCases := []struct {
		name string
		raw  string
	}{
		{name: "unknown_type", raw: `{"type":"ping","seq":1}`},
		{name: "seq_zero", raw: `{"type":"meta","seq":0,"schema":"omf.version/v2","command":"version"}`},
		{name: "meta_missing_schema", raw: `{"type":"meta","seq":1,"command":"version"}`},
		{name: "item_missing_item", raw: `{"type":"item","seq":2}`},
		{name: "end_missing_exit_code", raw: `{"type":"end","seq":3,"count":1}`},
		{name: "error_missing_payload", raw: `{"type":"error","seq":1,"exit_code":1}`},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := contractv2.ValidateStreamFrameJSON([]byte(tc.raw)); err == nil {
				t.Fatalf("expected ValidateStreamFrameJSON(%s) to fail", tc.name)
			}
		})
	}
}
