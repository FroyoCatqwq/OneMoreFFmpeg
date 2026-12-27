package contractv2

import (
	"iter"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// Projector transforms a canonical domain model into a wire view according to DetailLevel.
type Projector[T any, V any] func(src T, level DetailLevel) V

// ProjectSlice projects all items in items using projector and optional filter,
// yielding matching projected views lazily via Go 1.27 iter.Seq2.
//
// Filtering always evaluates against DetailFull so compact/standard output
// projection never strips fields referenced by --where predicates.
func ProjectSlice[T any, V any](
	items []T,
	level DetailLevel,
	projector Projector[T, V],
	filter *Filter,
) iter.Seq2[V, error] {
	return func(yield func(V, error) bool) {
		for _, item := range items {
			if filter != nil {
				matchTarget := projector(item, DetailFull)
				ok, err := filter.Match(matchTarget)
				if err != nil {
					var zero V
					yield(zero, err)
					return
				}
				if !ok {
					continue
				}
			}
			view := projector(item, level)
			if !yield(view, nil) {
				return
			}
		}
	}
}

// CapabilityRecord is the canonical v2 representation of one FFmpeg codec/encoder/decoder/filter item.
// It is projected into compact, standard, or full views without duplicating envelope metadata.
type CapabilityRecord struct {
	Name        string                      `json:"name" cbor:"name"`
	Kind        string                      `json:"kind" cbor:"kind"`
	MediaType   string                      `json:"media_type,omitzero" cbor:"media_type,omitempty"`
	Hardware    CapabilityHardwareClass     `json:"hardware" cbor:"hardware"`
	Description string                      `json:"description,omitzero" cbor:"description,omitempty"`
	Explained   string                      `json:"explained,omitzero" cbor:"explained,omitempty"`
	Attributes  *model.CapabilityAttributes `json:"attributes,omitzero" cbor:"attributes,omitempty"`
	Flags       string                      `json:"flags,omitzero" cbor:"flags,omitempty"`
	RawLine     string                      `json:"raw_line,omitzero" cbor:"raw_line,omitempty"`
}

// CapabilityView is the projected wire payload for CapabilityRecord.
type CapabilityView struct {
	Name        string                      `json:"name" cbor:"name"`
	Kind        string                      `json:"kind" cbor:"kind"`
	MediaType   string                      `json:"media_type,omitzero" cbor:"media_type,omitempty"`
	Hardware    CapabilityHardwareClass     `json:"hardware,omitzero" cbor:"hardware,omitempty"`
	HWAccel     *bool                       `json:"hwaccel" cbor:"hwaccel"`
	Description string                      `json:"description,omitzero" cbor:"description,omitempty"`
	Explained   string                      `json:"explained,omitzero" cbor:"explained,omitempty"`
	Attributes  *model.CapabilityAttributes `json:"attributes,omitzero" cbor:"attributes,omitempty"`
	Flags       string                      `json:"flags,omitzero" cbor:"flags,omitempty"`
	RawLine     string                      `json:"raw_line,omitzero" cbor:"raw_line,omitempty"`
}

// FilterEnv exposes canonical wire field names and primitive values for --where filtering.
func (v CapabilityView) FilterEnv() map[string]any {
	var hwaccel any
	if v.HWAccel != nil {
		hwaccel = *v.HWAccel
	}
	return map[string]any{
		"name":        v.Name,
		"kind":        v.Kind,
		"media_type":  v.MediaType,
		"hardware":    string(v.Hardware),
		"hwaccel":     hwaccel,
		"description": v.Description,
		"explained":   v.Explained,
		"attributes":  v.Attributes,
		"flags":       v.Flags,
		"raw_line":    v.RawLine,
	}
}

// ProjectCapability projects a canonical CapabilityRecord into compact, standard, or full detail.
//   - compact:  name, kind, hwaccel (tri-state *bool)
//   - standard: compact + media_type, hardware (hardware|software|none), description, explained, attributes
//   - full:     standard + flags, raw_line
func ProjectCapability(rec CapabilityRecord, level DetailLevel) CapabilityView {
	view := CapabilityView{
		Name:    rec.Name,
		Kind:    rec.Kind,
		HWAccel: rec.Hardware.BoolPtr(),
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.MediaType = rec.MediaType
	view.Hardware = rec.Hardware
	view.Description = rec.Description
	view.Explained = rec.Explained
	view.Attributes = rec.Attributes
	if level == DetailStandard {
		return view
	}
	view.Flags = rec.Flags
	view.RawLine = rec.RawLine
	return view
}

// BuildStreamFrames wraps an item sequence with canonical meta -> item* -> end/error frames.
func BuildStreamFrames[V any](
	schema, command string,
	detail DetailLevel,
	items iter.Seq2[V, error],
	nextCursor string,
) iter.Seq2[StreamFrame, error] {
	return func(yield func(StreamFrame, error) bool) {
		var seq uint64 = 1
		if !yield(StreamFrame{
			Type:    FrameMeta,
			Seq:     seq,
			Schema:  schema,
			Command: command,
			Detail:  detail,
		}, nil) {
			return
		}

		var count uint64
		for item, err := range items {
			seq++
			if err != nil {
				exitCode := 1
				yield(StreamFrame{
					Type:     FrameError,
					Seq:      seq,
					ExitCode: &exitCode,
					Error: &ErrorPayload{
						Code:    "OMF-E7004",
						Message: err.Error(),
					},
				}, nil)
				return
			}
			count++
			if !yield(StreamFrame{
				Type: FrameItem,
				Seq:  seq,
				Item: item,
			}, nil) {
				return
			}
		}

		seq++
		exitOK := 0
		yield(StreamFrame{
			Type:     FrameEnd,
			Seq:      seq,
			Count:    count,
			Cursor:   nextCursor,
			ExitCode: &exitOK,
		}, nil)
	}
}
