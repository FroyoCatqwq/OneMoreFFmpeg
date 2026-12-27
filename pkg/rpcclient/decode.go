package rpcclient

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
)

// ErrorPayload mirrors the Data Contract v2 omf.error/v2 error object for
// external pkg/rpcclient consumers without importing internal packages.
type ErrorPayload struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
	Cause   string         `json:"cause,omitempty"`
}

func (e *ErrorPayload) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause != "" {
		return fmt.Sprintf("%s: %s (%s)", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// WarningPayload mirrors a Data Contract v2 non-fatal warning entry.
type WarningPayload struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// Envelope mirrors the Data Contract v2 top-level envelope (omf.<domain>/v2 or omf.error/v2).
type Envelope[T any] struct {
	Schema   string           `json:"schema"`
	OK       bool             `json:"ok"`
	Command  string           `json:"command,omitempty"`
	Detail   string           `json:"detail,omitempty"`
	Cursor   string           `json:"cursor,omitempty"`
	Warnings []WarningPayload `json:"warnings,omitempty"`
	Data     T                `json:"data,omitempty"`
	Error    *ErrorPayload    `json:"error,omitempty"`
}

// DecodedResult holds the typed payload together with top-level Data Contract v2
// envelope metadata (pagination cursor, detail level, schema, command, warnings).
type DecodedResult[T any] struct {
	Schema   string
	Command  string
	Detail   string
	Cursor   string
	Warnings []WarningPayload
	Data     T
}

// StreamFrame mirrors a single omf.stream/v2 frame emitted by ExecStream,
// PreflightStream, unary output_format="ndjson", or StreamRawNDJSON.
type StreamFrame struct {
	Type     string        `json:"type"` // "meta" | "item" | "end" | "error"
	Seq      uint64        `json:"seq"`
	Schema   string        `json:"schema,omitempty"`
	Command  string        `json:"command,omitempty"`
	Detail   string        `json:"detail,omitempty"`
	Item     RawPayload    `json:"item,omitempty"`
	Count    int           `json:"count,omitempty"`
	Cursor   string        `json:"cursor,omitempty"`
	ExitCode *int          `json:"exit_code,omitempty"`
	Error    *ErrorPayload `json:"error,omitempty"`
}

// DecodeEnvelope unmarshals a v2 JSON envelope payload into Envelope[T].
func DecodeEnvelope[T any](payload RawPayload) (Envelope[T], error) {
	var env Envelope[T]
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 {
		return env, errors.New("empty RPC payload")
	}
	if err := jsonv2.Unmarshal(trimmed, &env); err != nil {
		return env, fmt.Errorf("decode v2 envelope: %w", err)
	}
	return env, nil
}

// DecodeDataWithMeta unmarshals res.Payload into Envelope[T], surfacing any
// omf.error/v2 payload as a structured *ErrorPayload error while preserving
// top-level metadata such as pagination Cursor, Detail, Schema, and Warnings.
func DecodeDataWithMeta[T any](res *ExecResult) (DecodedResult[T], error) {
	var zero DecodedResult[T]
	if res == nil {
		return zero, errors.New("nil RPC ExecResult")
	}
	env, err := DecodeEnvelope[T](res.Payload)
	if err != nil {
		return zero, err
	}
	if !env.OK {
		if env.Error != nil {
			return zero, env.Error
		}
		return zero, fmt.Errorf("RPC command %q returned ok=false (exit_code=%d)", env.Command, res.ExitCode)
	}
	return DecodedResult[T]{
		Schema:   env.Schema,
		Command:  env.Command,
		Detail:   env.Detail,
		Cursor:   env.Cursor,
		Warnings: env.Warnings,
		Data:     env.Data,
	}, nil
}

// DecodeData unmarshals res.Payload into Envelope[T], surfacing any omf.error/v2
// payload as a structured *ErrorPayload error. For paginated queries or callers
// that inspect envelope warnings/detail/cursor, use DecodeDataWithMeta[T].
func DecodeData[T any](res *ExecResult) (T, error) {
	decoded, err := DecodeDataWithMeta[T](res)
	if err != nil {
		var zero T
		return zero, err
	}
	return decoded.Data, nil
}

// DecodeStreamFrame unmarshals one NDJSON/Connect stream frame line into StreamFrame.
func DecodeStreamFrame(line []byte) (StreamFrame, error) {
	var frame StreamFrame
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return frame, errors.New("empty stream frame")
	}
	if err := jsonv2.Unmarshal(trimmed, &frame); err != nil {
		return frame, fmt.Errorf("decode v2 stream frame: %w", err)
	}
	return frame, nil
}
