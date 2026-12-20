package rpcclient_test

import (
	"bytes"
	stdjson "encoding/json"
	jsonv2 "encoding/json/v2"
	"math"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/require"
)

func TestRawPayloadNativeCBORWireStructure(t *testing.T) {
	cborCodec := rpcclient.CBORCodec{}
	jsonCodec := rpcclient.JSONCodec{}

	t.Run("ExecResult.Payload encodes as native CBOR map not bstr", func(t *testing.T) {
		in := rpcclient.ExecResult{
			ExitCode: 0,
			Format:   "json",
			Payload: rpcclient.RawPayload(
				`{"schema":"omf.version/v2","ok":true,"data":{"count":42,"tags":["h264","av1"],"nested":{"flag":false,"nilval":null}}}`,
			),
			DurationMS: 12,
		}

		var cborBuf bytes.Buffer
		require.NoError(t, cborCodec.MarshalWrite(t.Context(), &cborBuf, &in))

		// Inspect raw CBOR wire bytes like a non-Go CBOR consumer (Python cbor2, JS, Rust).
		var wire map[string]any
		require.NoError(t, cbor.Unmarshal(cborBuf.Bytes(), &wire))
		_, isBytes := wire["payload"].([]byte)
		require.False(t, isBytes, "CBOR payload must NOT be encoded as a byte string (bstr)")

		payloadMap, isMap := wire["payload"].(map[any]any)
		require.True(t, isMap, "CBOR payload must be a native CBOR map, got %T", wire["payload"])
		require.Equal(t, "omf.version/v2", payloadMap["schema"])
		require.Equal(t, true, payloadMap["ok"])
		_, hasFrames := wire["frames"]
		require.False(t, hasFrames, "empty Frames must be omitted on CBOR wire")

		// Round-trip back into ExecResult via CBORCodec.
		var out rpcclient.ExecResult
		require.NoError(t, cborCodec.UnmarshalRead(t.Context(), bytes.NewReader(cborBuf.Bytes()), &out))
		require.Equal(t, in.ExitCode, out.ExitCode)
		require.Equal(t, in.Format, out.Format)
		require.Equal(t, in.DurationMS, out.DurationMS)
		require.JSONEq(t, string(in.Payload), string(out.Payload))
		require.Empty(t, out.Frames)

		// Verify JSONCodec passthrough produces identical semantics and omits Frames.
		var jsonBuf bytes.Buffer
		require.NoError(t, jsonCodec.MarshalWrite(t.Context(), &jsonBuf, &in))
		var jsonWire map[string]any
		require.NoError(t, stdjson.Unmarshal(jsonBuf.Bytes(), &jsonWire))
		_, hasJSONFrames := jsonWire["frames"]
		require.False(t, hasJSONFrames)
		var jsonOut rpcclient.ExecResult
		require.NoError(t, jsonCodec.UnmarshalRead(t.Context(), &jsonBuf, &jsonOut))
		require.JSONEq(t, string(in.Payload), string(jsonOut.Payload))
	})

	t.Run("ExecResult.Frames encodes as native CBOR array of maps", func(t *testing.T) {
		in := rpcclient.ExecResult{
			ExitCode: 0,
			Format:   "ndjson",
			Frames: []rpcclient.RawPayload{
				rpcclient.RawPayload(`{"type":"meta","seq":1,"schema":"omf.doctor/v2"}`),
				rpcclient.RawPayload(`{"type":"end","seq":2,"exit_code":0}`),
			},
			DurationMS: 5,
		}

		var cborBuf bytes.Buffer
		require.NoError(t, cborCodec.MarshalWrite(t.Context(), &cborBuf, &in))

		var wire map[string]any
		require.NoError(t, cbor.Unmarshal(cborBuf.Bytes(), &wire))
		_, hasPayload := wire["payload"]
		require.False(t, hasPayload, "empty Payload must be omitted on CBOR wire")

		frames, ok := wire["frames"].([]any)
		require.True(t, ok, "CBOR frames must be a native CBOR array, got %T", wire["frames"])
		require.Len(t, frames, 2)
		f0, ok := frames[0].(map[any]any)
		require.True(t, ok, "frame[0] must be native CBOR map, got %T", frames[0])
		require.Equal(t, "meta", f0["type"])
		f1, ok := frames[1].(map[any]any)
		require.True(t, ok, "frame[1] must be native CBOR map, got %T", frames[1])
		require.Equal(t, "end", f1["type"])

		var out rpcclient.ExecResult
		require.NoError(t, cborCodec.UnmarshalRead(t.Context(), bytes.NewReader(cborBuf.Bytes()), &out))
		require.Empty(t, out.Payload)
		require.Len(t, out.Frames, 2)
		require.JSONEq(t, string(in.Frames[0]), string(out.Frames[0]))
		require.JSONEq(t, string(in.Frames[1]), string(out.Frames[1]))
	})

	t.Run("StreamFrameMessage.Frame encodes as native CBOR map", func(t *testing.T) {
		in := rpcclient.StreamFrameMessage{
			Frame: rpcclient.RawPayload(`{"type":"item","seq":3,"data":{"name":"libx264"}}`),
		}

		var cborBuf bytes.Buffer
		require.NoError(t, cborCodec.MarshalWrite(t.Context(), &cborBuf, &in))

		var wire map[string]any
		require.NoError(t, cbor.Unmarshal(cborBuf.Bytes(), &wire))
		frameMap, ok := wire["frame"].(map[any]any)
		require.True(t, ok, "StreamFrameMessage.frame must be native CBOR map, got %T", wire["frame"])
		require.Equal(t, "item", frameMap["type"])

		var out rpcclient.StreamFrameMessage
		require.NoError(t, cborCodec.UnmarshalRead(t.Context(), bytes.NewReader(cborBuf.Bytes()), &out))
		require.JSONEq(t, string(in.Frame), string(out.Frame))
	})
}

func TestRawPayloadNumericHTMLAndEdgeFidelity(t *testing.T) {
	cborCodec := rpcclient.CBORCodec{}

	// Exact 64-bit int/uint precision (including > 2^53), floats, HTML chars, Unicode, nested containers.
	richJSON := `{
		"zero": 0,
		"neg": -42,
		"above_2_53": 9007199254740993,
		"min_int64": -9223372036854775808,
		"max_int64": 9223372036854775807,
		"max_uint64": 18446744073709551615,
		"pi": 3.141592653589793,
		"neg_half": -0.5,
		"html": "a < b && c > d",
		"unicode": "中文编码测试",
		"empty_obj": {},
		"empty_arr": [],
		"bool_t": true,
		"bool_f": false,
		"null_val": null
	}`
	in := rpcclient.ExecResult{
		ExitCode: 0,
		Format:   "json",
		Payload:  rpcclient.RawPayload(richJSON),
	}

	var buf bytes.Buffer
	require.NoError(t, cborCodec.MarshalWrite(t.Context(), &buf, &in))

	// Confirm exact 64-bit integer types on raw CBOR wire.
	var wire map[string]any
	require.NoError(t, cbor.Unmarshal(buf.Bytes(), &wire))
	pm := wire["payload"].(map[any]any)
	require.Equal(t, uint64(9007199254740993), pm["above_2_53"])
	require.Equal(t, int64(math.MinInt64), pm["min_int64"])
	require.Equal(t, uint64(math.MaxInt64), pm["max_int64"])
	require.Equal(t, uint64(math.MaxUint64), pm["max_uint64"])

	// Confirm round-tripped JSON preserves exact big integers and does not HTML-escape <, >, &.
	var out rpcclient.ExecResult
	require.NoError(t, cborCodec.UnmarshalRead(t.Context(), bytes.NewReader(buf.Bytes()), &out))
	require.Contains(t, string(out.Payload), `"above_2_53":9007199254740993`)
	require.Contains(t, string(out.Payload), `"min_int64":-9223372036854775808`)
	require.Contains(t, string(out.Payload), `"max_uint64":18446744073709551615`)
	require.Contains(t, string(out.Payload), `"html":"a < b && c > d"`)
	require.JSONEq(t, richJSON, string(out.Payload))
}

func TestRawPayloadEmptyOmitAndNonEmptyPreservationAcrossEncoders(t *testing.T) {
	// 1. Empty Payload (nil) is omitted in encoding/json v1, encoding/json/v2, and CBOR.
	emptyRes := rpcclient.ExecResult{ExitCode: 0, Format: "text", Text: "ok"}

	v1Empty, err := stdjson.Marshal(emptyRes)
	require.NoError(t, err)
	require.NotContains(t, string(v1Empty), `"payload"`)

	v2Empty, err := jsonv2.Marshal(emptyRes)
	require.NoError(t, err)
	require.NotContains(t, string(v2Empty), `"payload"`)

	cborEmpty, err := cbor.Marshal(emptyRes)
	require.NoError(t, err)
	var cborEmptyMap map[string]any
	require.NoError(t, cbor.Unmarshal(cborEmpty, &cborEmptyMap))
	_, hasPayload := cborEmptyMap["payload"]
	require.False(t, hasPayload)

	// 2. Explicit empty JSON object "{}" and empty array "[]" are preserved in all 3 encoders.
	for _, literal := range []string{`{}`, `[]`, `null`} {
		res := rpcclient.ExecResult{ExitCode: 0, Format: "json", Payload: rpcclient.RawPayload(literal)}

		v1Raw, err := stdjson.Marshal(res)
		require.NoError(t, err)
		require.Contains(t, string(v1Raw), `"payload":`+literal, "encoding/json v1 must preserve %s", literal)

		v2Raw, err := jsonv2.Marshal(res)
		require.NoError(t, err)
		require.Contains(t, string(v2Raw), `"payload":`+literal, "encoding/json/v2 must preserve %s", literal)

		var cborBuf bytes.Buffer
		require.NoError(t, (rpcclient.CBORCodec{}).MarshalWrite(t.Context(), &cborBuf, &res))
		var cborMap map[string]any
		require.NoError(t, cbor.Unmarshal(cborBuf.Bytes(), &cborMap))
		_, present := cborMap["payload"]
		require.True(t, present, "CBOR must preserve explicit %s payload", literal)

		var roundTripped rpcclient.ExecResult
		require.NoError(t, (rpcclient.CBORCodec{}).UnmarshalRead(t.Context(), &cborBuf, &roundTripped))
		require.Equal(t, literal, string(roundTripped.Payload))
	}
}

func TestRawPayloadCBORNonStringKeysAndErrorHandling(t *testing.T) {
	// Non-string map keys sent by a foreign CBOR peer fall back cleanly to stringified JSON keys.
	foreignCBOR, err := cbor.Marshal(map[int]string{1: "one", 2: "two"})
	require.NoError(t, err)
	var p rpcclient.RawPayload
	require.NoError(t, p.UnmarshalCBOR(foreignCBOR))
	require.JSONEq(t, `{"1":"one","2":"two"}`, string(p))

	// Invalid JSON and trailing garbage fail MarshalCBOR cleanly.
	_, err = rpcclient.RawPayload(`{not-json`).MarshalCBOR()
	require.Error(t, err)
	_, err = rpcclient.RawPayload(`{"a":1}{"b":2}`).MarshalCBOR()
	require.Error(t, err)

	// Corrupt CBOR fails UnmarshalCBOR cleanly.
	var bad rpcclient.RawPayload
	require.Error(t, bad.UnmarshalCBOR([]byte{0xff, 0xff}))

	// Nil receiver guards.
	var nilPtr *rpcclient.RawPayload
	require.Error(t, nilPtr.UnmarshalJSON([]byte(`{}`)))
	require.Error(t, nilPtr.UnmarshalCBOR([]byte{0xa0}))
}
