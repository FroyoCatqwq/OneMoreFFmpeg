//go:build goexperiment.simd

package simd

import "github.com/bytedance/sonic"

var sonicFast = sonic.ConfigStd

// ValidJSON reports whether raw is syntactically valid JSON using bytedance/sonic's
// SIMD-accelerated JSON structural validator.
func ValidJSON(raw []byte) bool {
	return sonicFast.Valid(raw)
}

// MarshalJSON encodes v to JSON using bytedance/sonic's SIMD-accelerated encoder.
func MarshalJSON(v any) ([]byte, error) {
	return sonicFast.Marshal(v)
}

// UnmarshalJSON decodes JSON raw into dst using bytedance/sonic's SIMD-accelerated decoder.
func UnmarshalJSON(raw []byte, dst any) error {
	return sonicFast.Unmarshal(raw, dst)
}
