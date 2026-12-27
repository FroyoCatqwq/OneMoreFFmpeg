// Package contractv2 defines OneMoreFFmpeg v1.4 Data Contract v2 (omf.*/v2),
// canonical projection levels (compact/standard/full), strict probe-state
// semantics, and multi-format deterministic codecs (JSON, NDJSON, CBOR, CBOR-Seq).
package contractv2

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// Schema identifiers for OneMoreFFmpeg v1.4 Data Contract v2.
// Breaking change from v1 (onemoreffmpeg.*/v1): v2 uses concise omf.*/v2
// identifiers and removes duplicate schema/ok fields inside payload bodies.
const (
	SchemaEnvelope     = "omf.envelope/v2"
	SchemaError        = "omf.error/v2"
	SchemaStream       = "omf.stream/v2"
	SchemaVersion      = "omf.version/v2"
	SchemaDetect       = "omf.detect/v2"
	SchemaValidate     = "omf.validate/v2"
	SchemaCapabilities = "omf.capabilities/v2"
	SchemaHardware     = "omf.hardware/v2"
	SchemaPreflight    = "omf.preflight/v2"
	SchemaDoctor       = "omf.doctor/v2"
	SchemaProvider     = "omf.provider/v2"
	SchemaRelease      = "omf.release/v2"
	SchemaArtifact     = "omf.artifact/v2"
	SchemaInstall      = "omf.install/v2"
	SchemaUninstall    = "omf.uninstall/v2"
	SchemaUpgrade      = "omf.upgrade/v2"
	SchemaEnv          = "omf.env/v2"
	SchemaJournal      = "omf.journal/v2"
	SchemaUpdate       = "omf.update/v2"
	SchemaServer       = "omf.server/v2"
)

var knownSchemas = map[string]struct{}{
	SchemaEnvelope:     {},
	SchemaError:        {},
	SchemaStream:       {},
	SchemaVersion:      {},
	SchemaDetect:       {},
	SchemaValidate:     {},
	SchemaCapabilities: {},
	SchemaHardware:     {},
	SchemaPreflight:    {},
	SchemaDoctor:       {},
	SchemaProvider:     {},
	SchemaRelease:      {},
	SchemaArtifact:     {},
	SchemaInstall:      {},
	SchemaUninstall:    {},
	SchemaUpgrade:      {},
	SchemaEnv:          {},
	SchemaJournal:      {},
	SchemaUpdate:       {},
	SchemaServer:       {},
}

// IsKnownSchema reports whether schema is registered in Data Contract v2.
func IsKnownSchema(schema string) bool {
	_, ok := knownSchemas[schema]
	return ok
}

// KnownSchemas returns a sorted slice of all registered v2 schema identifiers.
func KnownSchemas() []string {
	return slices.Sorted(maps.Keys(knownSchemas))
}

// DetailLevel controls the projection verbosity of v2 responses.
// Default is DetailCompact for low-token, high-signal machine consumption.
type DetailLevel string

const (
	DetailCompact  DetailLevel = "compact"
	DetailStandard DetailLevel = "standard"
	DetailFull     DetailLevel = "full"
)

// ParseDetailLevel parses a user-supplied detail level string.
// Empty input defaults to DetailCompact.
func ParseDetailLevel(raw string) (DetailLevel, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(DetailCompact):
		return DetailCompact, nil
	case string(DetailStandard):
		return DetailStandard, nil
	case string(DetailFull):
		return DetailFull, nil
	default:
		return "", fmt.Errorf("invalid detail level %q: expected compact, standard, or full", raw)
	}
}

// WireFormat identifies the serialization format for v2 responses and streams.
type WireFormat string

const (
	FormatJSON    WireFormat = "json"
	FormatNDJSON  WireFormat = "ndjson"
	FormatCBOR    WireFormat = "cbor"
	FormatCBORSeq WireFormat = "cbor-seq"
)

// ParseWireFormat parses a wire format identifier. Empty input defaults to FormatJSON.
func ParseWireFormat(raw string) (WireFormat, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(FormatJSON):
		return FormatJSON, nil
	case string(FormatNDJSON):
		return FormatNDJSON, nil
	case string(FormatCBOR):
		return FormatCBOR, nil
	case string(FormatCBORSeq), "cborseq":
		return FormatCBORSeq, nil
	default:
		return "", fmt.Errorf("invalid wire format %q: expected json, ndjson, cbor, or cbor-seq", raw)
	}
}

// MediaType returns the canonical IANA MIME type for the wire format.
func (f WireFormat) MediaType() string {
	switch f {
	case FormatJSON:
		return "application/json"
	case FormatNDJSON:
		return "application/x-ndjson"
	case FormatCBOR:
		return "application/cbor"
	case FormatCBORSeq:
		return "application/cbor-seq"
	default:
		return "application/octet-stream"
	}
}

// IsStreaming reports whether the wire format emits a sequence of frames.
func (f WireFormat) IsStreaming() bool {
	return f == FormatNDJSON || f == FormatCBORSeq
}

// CapabilityHardwareClass classifies the static hardware-acceleration nature
// of an FFmpeg capability item ("hardware" | "software" | "none"), keeping
// static capability classification distinct from runtime preflight ProbeState.
type CapabilityHardwareClass = model.CapabilityHardwareClass

const (
	HardwareClassHardware = model.HardwareClassHardware
	HardwareClassSoftware = model.HardwareClassSoftware
	HardwareClassNone     = model.HardwareClassNone
)

// ProbeState represents strict quad-state runtime probe semantics.
// Unlike boolean flags, Untested and Unknown are never collapsed into false.
type ProbeState string

const (
	ProbeSupported   ProbeState = "supported"
	ProbeUnsupported ProbeState = "unsupported"
	ProbeUnknown     ProbeState = "unknown"
	ProbeUntested    ProbeState = "untested"
)

// BoolPtr converts a ProbeState to a tri-state *bool where only Supported/Unsupported
// yield a non-nil boolean; Unknown and Untested serialize as JSON/CBOR null.
func (s ProbeState) BoolPtr() *bool {
	switch s {
	case ProbeSupported:
		v := true
		return &v
	case ProbeUnsupported:
		v := false
		return &v
	default:
		return nil
	}
}

// Validate checks that s is one of the four canonical probe states.
func (s ProbeState) Validate() error {
	switch s {
	case ProbeSupported, ProbeUnsupported, ProbeUnknown, ProbeUntested:
		return nil
	default:
		return fmt.Errorf("invalid probe state %q", s)
	}
}

// ErrorPayload is the unified v2 structured error body.
type ErrorPayload struct {
	Code    string         `json:"code" cbor:"code"`
	Message string         `json:"message" cbor:"message"`
	Details map[string]any `json:"details,omitzero" cbor:"details,omitempty"`
	Cause   string         `json:"cause,omitzero" cbor:"cause,omitempty"`
}

// Warning represents a non-fatal structured diagnostic attached to a v2 envelope.
type Warning struct {
	Code    string         `json:"code" cbor:"code"`
	Message string         `json:"message" cbor:"message"`
	Details map[string]any `json:"details,omitzero" cbor:"details,omitempty"`
}

// Envelope is the single top-level v2 response container.
// Data payloads no longer repeat schema or ok fields.
type Envelope[T any] struct {
	Schema   string        `json:"schema" cbor:"schema"`
	OK       bool          `json:"ok" cbor:"ok"`
	Command  string        `json:"command" cbor:"command"`
	Detail   DetailLevel   `json:"detail,omitzero" cbor:"detail,omitempty"`
	Data     T             `json:"data,omitzero" cbor:"data,omitempty"`
	Error    *ErrorPayload `json:"error,omitzero" cbor:"error,omitempty"`
	Warnings []Warning     `json:"warnings,omitzero" cbor:"warnings,omitempty"`
	Cursor   string        `json:"cursor,omitzero" cbor:"cursor,omitempty"`
}

// NewOK builds a successful v2 envelope with validated schema and detail level.
func NewOK[T any](schema, command string, detail DetailLevel, data T) (Envelope[T], error) {
	if !IsKnownSchema(schema) {
		return Envelope[T]{}, fmt.Errorf("unknown v2 schema %q", schema)
	}
	if strings.TrimSpace(command) == "" {
		return Envelope[T]{}, errors.New("command is required")
	}
	if detail == "" {
		detail = DetailCompact
	}
	return Envelope[T]{
		Schema:  schema,
		OK:      true,
		Command: command,
		Detail:  detail,
		Data:    data,
	}, nil
}

// NewError builds a failed v2 envelope using omf.error/v2.
func NewError(command, code, message string, details map[string]any, cause string) Envelope[struct{}] {
	return Envelope[struct{}]{
		Schema:  SchemaError,
		OK:      false,
		Command: command,
		Error: &ErrorPayload{
			Code:    code,
			Message: message,
			Details: details,
			Cause:   cause,
		},
	}
}

// FrameType discriminates frames in NDJSON / CBOR-Seq streams.
type FrameType string

const (
	FrameMeta  FrameType = "meta"
	FrameItem  FrameType = "item"
	FrameEnd   FrameType = "end"
	FrameError FrameType = "error"
)

// StreamFrame is one atomic record in an NDJSON or CBOR Sequence stream.
type StreamFrame struct {
	Type     FrameType     `json:"type" cbor:"type"`
	Seq      uint64        `json:"seq" cbor:"seq"`
	Schema   string        `json:"schema,omitzero" cbor:"schema,omitempty"`
	Command  string        `json:"command,omitzero" cbor:"command,omitempty"`
	Detail   DetailLevel   `json:"detail,omitzero" cbor:"detail,omitempty"`
	Item     any           `json:"item,omitzero" cbor:"item,omitempty"`
	Count    uint64        `json:"count,omitzero" cbor:"count,omitempty"`
	Cursor   string        `json:"cursor,omitzero" cbor:"cursor,omitempty"`
	ExitCode *int          `json:"exit_code,omitzero" cbor:"exit_code,omitempty"`
	Error    *ErrorPayload `json:"error,omitzero" cbor:"error,omitempty"`
}
