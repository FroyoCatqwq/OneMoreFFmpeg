package rpcclient

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"sync"

	"github.com/fxamacker/cbor/v2"
)

var (
	cborStrMapDecOnce sync.Once
	cborStrMapDecMode cbor.DecMode
	cborStrMapDecErr  error
)

func getCBORStringMapDecMode() (cbor.DecMode, error) {
	cborStrMapDecOnce.Do(func() {
		opts := cbor.DecOptions{
			DupMapKey:        cbor.DupMapKeyEnforcedAPF,
			MaxNestedLevels:  maxCBORNestedLevels,
			MaxArrayElements: maxCBORArrayElements,
			MaxMapPairs:      maxCBORMapPairs,
			DefaultMapType:   reflect.TypeFor[map[string]any](),
		}
		cborStrMapDecMode, cborStrMapDecErr = opts.DecMode()
	})
	return cborStrMapDecMode, cborStrMapDecErr
}

// RawPayload stores a raw JSON-encoded value (object, array, or scalar) in
// memory while encoding and decoding natively across both Connect-RPC v2 wire
// codecs:
//   - JSON: zero-copy raw JSON passthrough (equivalent to json.RawMessage).
//   - CBOR: native CBOR maps, arrays, and scalars instead of a CBOR byte string
//     (bstr) wrapping JSON text, eliminating secondary JSON parsing for CBOR
//     consumers (Go, Python cbor2, JS, Rust).
type RawPayload []byte

// IsZero reports whether p is empty (for omitzero struct tags).
func (p RawPayload) IsZero() bool {
	return len(p) == 0
}

// MarshalJSON emits the stored raw JSON bytes without re-encoding, or JSON null
// when empty (matching json.RawMessage semantics).
func (p RawPayload) MarshalJSON() ([]byte, error) {
	trimmed := bytes.TrimSpace(p)
	if len(trimmed) == 0 {
		return []byte("null"), nil
	}
	return trimmed, nil
}

// UnmarshalJSON stores a copy of the incoming JSON value bytes.
func (p *RawPayload) UnmarshalJSON(data []byte) error {
	if p == nil {
		return errors.New("rpcclient.RawPayload: UnmarshalJSON on nil pointer")
	}
	trimmed := bytes.TrimSpace(data)
	*p = append((*p)[:0], trimmed...)
	return nil
}

// MarshalCBOR encodes the JSON value stored in p as native deterministic CBOR
// (maps, arrays, exact 64-bit integers, floats, booleans, strings, or null)
// rather than a CBOR byte string.
func (p RawPayload) MarshalCBOR() ([]byte, error) {
	em, err := getCBOREncMode()
	if err != nil {
		return nil, fmt.Errorf("rpcclient.RawPayload: init CBOR encoder: %w", err)
	}
	trimmed := bytes.TrimSpace(p)
	if len(trimmed) == 0 {
		return em.Marshal(nil)
	}
	v, err := decodeJSONForCBOR(trimmed)
	if err != nil {
		return nil, fmt.Errorf("rpcclient.RawPayload: %w", err)
	}
	return em.Marshal(v)
}

// UnmarshalCBOR decodes a native CBOR value (map, array, or scalar) into
// compact JSON bytes stored in p.
func (p *RawPayload) UnmarshalCBOR(data []byte) error {
	if p == nil {
		return errors.New("rpcclient.RawPayload: UnmarshalCBOR on nil pointer")
	}
	if len(data) == 0 {
		*p = nil
		return nil
	}
	dm, err := getCBORStringMapDecMode()
	if err != nil {
		return fmt.Errorf("rpcclient.RawPayload: init CBOR decoder: %w", err)
	}
	var v any
	if err := dm.Unmarshal(data, &v); err != nil {
		var typeErr *cbor.UnmarshalTypeError
		if !errors.As(err, &typeErr) {
			return fmt.Errorf("rpcclient.RawPayload: decode CBOR: %w", err)
		}
		fallbackDM, ferr := getCBORDecMode()
		if ferr != nil {
			return fmt.Errorf("rpcclient.RawPayload: init fallback CBOR decoder: %w", ferr)
		}
		if ferr := fallbackDM.Unmarshal(data, &v); ferr != nil {
			return fmt.Errorf("rpcclient.RawPayload: decode CBOR: %w", ferr)
		}
		v = normalizeDynamicCBOR(v)
	}
	raw, err := jsonv2.Marshal(v)
	if err != nil {
		return fmt.Errorf("rpcclient.RawPayload: encode decoded CBOR as JSON: %w", err)
	}
	*p = append((*p)[:0], raw...)
	return nil
}
