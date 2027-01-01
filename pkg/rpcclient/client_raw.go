package rpcclient

import (
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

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
	case jsontext.Value:
		raw = bytes.TrimSpace(v)
	case RawPayload:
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
		if err := jsonv2.Unmarshal(raw, target); err != nil {
			return nil, fmt.Errorf("invalid JSON params: %w", err)
		}
		return target, nil
	}
	v, err := decodeJSONForCBOR(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid JSON params: %w", err)
	}
	return v, nil
}

func newRequestTarget(spec connect.Spec) any {
	switch spec.Procedure {
	case SpecPing.Procedure:
		return &PingRequest{}
	case SpecMethods.Procedure:
		return &MethodsRequest{}
	case SpecVersion.Procedure, SpecHardware.Procedure, SpecDoctor.Procedure:
		return &SimpleQueryParams{}
	case SpecDetect.Procedure:
		return &DetectParams{}
	case SpecValidate.Procedure:
		return &ValidateParams{}
	case SpecCapabilitiesList.Procedure:
		return &CapabilitiesListParams{}
	case SpecCapabilitiesTopic.Procedure:
		return &CapabilitiesTopicParams{}
	case SpecCapabilitiesOptions.Procedure:
		return &CapabilitiesOptionsParams{}
	case SpecCapabilitiesProfile.Procedure:
		return &CapabilitiesProfileParams{}
	case SpecCapabilitiesCommonArgs.Procedure:
		return &CapabilitiesCommonArgsParams{}
	case SpecCapabilitiesInspect.Procedure:
		return &CapabilitiesInspectParams{}
	case SpecCapabilitiesBatch.Procedure:
		return &CapabilitiesBatchParams{}
	case SpecCapabilitiesCheckArgs.Procedure:
		return &CapabilitiesCheckArgsParams{}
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
		SpecValidate.Procedure,
		SpecCapabilitiesList.Procedure,
		SpecCapabilitiesTopic.Procedure,
		SpecCapabilitiesOptions.Procedure,
		SpecCapabilitiesProfile.Procedure,
		SpecCapabilitiesCommonArgs.Procedure,
		SpecCapabilitiesInspect.Procedure,
		SpecCapabilitiesBatch.Procedure,
		SpecCapabilitiesCheckArgs.Procedure,
		SpecPreflight.Procedure,
		SpecExec.Procedure:
		return &ExecResult{}
	default:
		return nil
	}
}

func decodeJSONForCBOR(raw []byte) (any, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(raw))
	val, err := readJSONValueForCBOR(dec, 0)
	if err != nil {
		return nil, fmt.Errorf("invalid JSON for CBOR encoding: %w", err)
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing data after JSON value")
	}
	return val, nil
}

func readJSONValueForCBOR(dec *jsontext.Decoder, depth int) (any, error) {
	if depth > maxCBORNestedLevels {
		return nil, fmt.Errorf("JSON nesting exceeds maximum depth %d", maxCBORNestedLevels)
	}
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	switch tok.Kind() {
	case 'n':
		return nil, nil
	case 't', 'f':
		return tok.Bool(), nil
	case '"':
		return tok.String(), nil
	case '0':
		s := tok.String()
		if !strings.ContainsAny(s, ".eE") {
			if i, err := strconv.ParseInt(s, 10, 64); err == nil {
				return i, nil
			}
			if u, err := strconv.ParseUint(s, 10, 64); err == nil {
				return u, nil
			}
		}
		return tok.Float()
	case '{':
		obj := make(map[string]any)
		for dec.PeekKind() != '}' {
			kTok, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			key := kTok.String()
			if _, dup := obj[key]; dup {
				return nil, fmt.Errorf("duplicate JSON object key %q", key)
			}
			val, err := readJSONValueForCBOR(dec, depth+1)
			if err != nil {
				return nil, err
			}
			obj[key] = val
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return obj, nil
	case '[':
		arr := make([]any, 0)
		for dec.PeekKind() != ']' {
			val, err := readJSONValueForCBOR(dec, depth+1)
			if err != nil {
				return nil, err
			}
			arr = append(arr, val)
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return arr, nil
	default:
		return nil, fmt.Errorf("unexpected JSON token %q", tok.Kind().String())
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
