package rpcclient

import (
	"bytes"
	"encoding/json"
	"fmt"

	"connectrpc.com/connect/v2"
)

func decodeCallRawRequest(spec connect.Spec, params any) (any, error) {
	if params == nil {
		if target := newRequestTarget(spec); target != nil {
			return target, nil
		}
		return map[string]any{}, nil
	}
	var raw []byte
	switch v := params.(type) {
	case json.RawMessage:
		raw = bytes.TrimSpace(v)
	case []byte:
		raw = bytes.TrimSpace(v)
	default:
		return params, nil
	}
	if len(raw) == 0 {
		if target := newRequestTarget(spec); target != nil {
			return target, nil
		}
		return map[string]any{}, nil
	}
	// Decode into the strongly-typed request struct when known so integer fields
	// (e.g. limit, timeout_ms) encode as CBOR integers instead of float64.
	if target := newRequestTarget(spec); target != nil {
		if err := json.Unmarshal(raw, target); err != nil {
			return nil, fmt.Errorf("invalid JSON params: %w", err)
		}
		return target, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m any
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("invalid JSON params: %w", err)
	}
	return normalizeJSONNumbersForCBOR(m), nil
}

func newRequestTarget(spec connect.Spec) any {
	switch spec.Procedure {
	case SpecPing.Procedure:
		return &PingRequest{}
	case SpecMethods.Procedure:
		return &MethodsRequest{}
	case SpecVersion.Procedure, SpecHardware.Procedure, SpecDetect.Procedure, SpecDoctor.Procedure:
		return &SimpleQueryParams{}
	case SpecCapabilitiesList.Procedure:
		return &CapabilitiesListParams{}
	case SpecPreflight.Procedure:
		return &PreflightParams{}
	case SpecExec.Procedure:
		return &ExecParams{}
	default:
		return nil
	}
}

func newResponseTarget(spec connect.Spec) any {
	switch spec.Procedure {
	case SpecPing.Procedure:
		return &PingResult{}
	case SpecMethods.Procedure:
		return &MethodsResult{}
	case SpecVersion.Procedure,
		SpecHardware.Procedure,
		SpecDetect.Procedure,
		SpecDoctor.Procedure,
		SpecCapabilitiesList.Procedure,
		SpecPreflight.Procedure,
		SpecExec.Procedure:
		return &ExecResult{}
	default:
		return nil
	}
}

func normalizeJSONNumbersForCBOR(v any) any {
	switch typed := v.(type) {
	case json.Number:
		if i, err := typed.Int64(); err == nil {
			return i
		}
		if f, err := typed.Float64(); err == nil {
			return f
		}
		return typed.String()
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, val := range typed {
			out[k] = normalizeJSONNumbersForCBOR(val)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = normalizeJSONNumbersForCBOR(item)
		}
		return out
	default:
		return v
	}
}

// normalizeDynamicCBOR recursively converts CBOR map[any]any values into JSON-safe
// map[string]any for unknown/custom procedures decoded into interface{}.
func normalizeDynamicCBOR(v any) any {
	switch typed := v.(type) {
	case map[any]any:
		out := make(map[string]any, len(typed))
		for k, val := range typed {
			out[fmt.Sprint(k)] = normalizeDynamicCBOR(val)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, val := range typed {
			out[k] = normalizeDynamicCBOR(val)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = normalizeDynamicCBOR(item)
		}
		return out
	default:
		return v
	}
}
