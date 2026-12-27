package rpcclient

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"fmt"
	"strings"
)

// StringList is a []string wire type that serializes canonically as a JSON/CBOR
// string array while accepting both string arrays (["libx264","aac"]) and legacy
// comma-separated strings ("libx264,aac") on deserialization.
type StringList []string

// UnmarshalJSON accepts either a JSON array of strings or a legacy comma-separated
// JSON string (e.g. "libx264,aac").
func (s *StringList) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*s = nil
		return nil
	}
	if trimmed[0] == '"' {
		var single string
		if err := jsonv2.Unmarshal(trimmed, &single); err != nil {
			return err
		}
		*s = splitCommaStringList(single)
		return nil
	}
	var items []string
	if err := jsonv2.Unmarshal(trimmed, &items); err != nil {
		return fmt.Errorf("expected string array or comma-separated string: %w", err)
	}
	*s = cleanStringList(items)
	return nil
}

// MarshalJSON always emits a canonical JSON string array.
func (s StringList) MarshalJSON() ([]byte, error) {
	return jsonv2.Marshal([]string(s))
}

// UnmarshalCBOR accepts either a CBOR array of text strings or a legacy
// comma-separated CBOR text string.
func (s *StringList) UnmarshalCBOR(data []byte) error {
	if len(data) == 0 {
		*s = nil
		return nil
	}
	dm, err := getCBORDecMode()
	if err != nil {
		return err
	}
	// Major type 3 (0x60..0x7f) is a CBOR text string; major type 7 0xf6 is null.
	major := data[0] >> 5
	if data[0] == 0xf6 {
		*s = nil
		return nil
	}
	if major == 3 {
		var single string
		if err := dm.Unmarshal(data, &single); err != nil {
			return err
		}
		*s = splitCommaStringList(single)
		return nil
	}
	var items []string
	if err := dm.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("expected CBOR string array or comma-separated string: %w", err)
	}
	*s = cleanStringList(items)
	return nil
}

// MarshalCBOR always emits a canonical deterministic CBOR string array.
func (s StringList) MarshalCBOR() ([]byte, error) {
	em, err := getCBOREncMode()
	if err != nil {
		return nil, err
	}
	return em.Marshal([]string(s))
}

// Slice returns a defensive copy of the underlying string slice.
func (s StringList) Slice() []string {
	if len(s) == 0 {
		return nil
	}
	out := make([]string, len(s))
	copy(out, s)
	return out
}

// Joined returns the comma-joined representation for CLI flag forwarding.
func (s StringList) Joined() string {
	return strings.Join(s, ",")
}

func splitCommaStringList(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func cleanStringList(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
