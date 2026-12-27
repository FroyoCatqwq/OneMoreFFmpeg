package contractv2

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"iter"
	"sync"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
	"github.com/fxamacker/cbor/v2"
)

const (
	maxCBORNestedLevels  = 32
	maxCBORArrayElements = 65536
	maxCBORMapPairs      = 65536
	// MaxCBORInputBytes caps a single CBOR document decoded by Decode to guard
	// against unbounded allocation from untrusted files or IPC frames.
	MaxCBORInputBytes = 16 * 1024 * 1024
	// MaxNDJSONLineBytes caps a single NDJSON stream frame decoded by DecodeStream.
	MaxNDJSONLineBytes = 32 * 1024 * 1024
)

var (
	cborEncOnce sync.Once
	cborEncMode cbor.EncMode
	cborEncErr  error

	cborDecOnce sync.Once
	cborDecMode cbor.DecMode
	cborDecErr  error
)

func deterministicCBOREncMode() (cbor.EncMode, error) {
	cborEncOnce.Do(func() {
		cborEncMode, cborEncErr = cbor.CoreDetEncOptions().EncMode()
	})
	return cborEncMode, cborEncErr
}

func boundedCBORDecMode() (cbor.DecMode, error) {
	cborDecOnce.Do(func() {
		opts := cbor.DecOptions{
			DupMapKey:        cbor.DupMapKeyEnforcedAPF,
			MaxNestedLevels:  maxCBORNestedLevels,
			MaxArrayElements: maxCBORArrayElements,
			MaxMapPairs:      maxCBORMapPairs,
		}
		cborDecMode, cborDecErr = opts.DecMode()
	})
	return cborDecMode, cborDecErr
}

// Encode serializes v into a single JSON or deterministic CBOR document.
// JSON output terminates with a single newline matching CLI stdout rules.
func Encode(format WireFormat, v any) ([]byte, error) {
	switch format {
	case FormatJSON:
		raw, err := json.Marshal(v, jsontext.AllowInvalidUTF8(true))
		if err != nil {
			return nil, fmt.Errorf("encode json: %w", err)
		}
		out := make([]byte, 0, len(raw)+1)
		out = append(out, raw...)
		out = append(out, '\n')
		return out, nil
	case FormatCBOR:
		em, err := deterministicCBOREncMode()
		if err != nil {
			return nil, fmt.Errorf("init cbor encoder: %w", err)
		}
		raw, err := em.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("encode cbor: %w", err)
		}
		return raw, nil
	default:
		return nil, fmt.Errorf("Encode supports single-document formats (json, cbor), got %q", format)
	}
}

// Decode deserializes a single JSON or bounded CBOR document into dst.
func Decode(format WireFormat, data []byte, dst any) error {
	switch format {
	case FormatJSON:
		if err := json.Unmarshal(data, dst); err != nil {
			return fmt.Errorf("decode json: %w", err)
		}
		return nil
	case FormatCBOR:
		if len(data) > MaxCBORInputBytes {
			return fmt.Errorf("decode cbor: input size %d exceeds maximum %d bytes", len(data), MaxCBORInputBytes)
		}
		dm, err := boundedCBORDecMode()
		if err != nil {
			return fmt.Errorf("init cbor decoder: %w", err)
		}
		if err := dm.Unmarshal(data, dst); err != nil {
			return fmt.Errorf("decode cbor: %w", err)
		}
		return nil
	default:
		return fmt.Errorf("Decode supports single-document formats (json, cbor), got %q", format)
	}
}

// EncodeStream writes frames yielded by seq to w in NDJSON or RFC 8742 CBOR Sequence format.
// Sequence numbers are validated to be strictly increasing starting at 1.
func EncodeStream(w io.Writer, format WireFormat, seq iter.Seq2[StreamFrame, error]) error {
	if !format.IsStreaming() {
		return fmt.Errorf("EncodeStream requires streaming format (ndjson, cbor-seq), got %q", format)
	}

	var cborEnc *cbor.Encoder
	if format == FormatCBORSeq {
		em, err := deterministicCBOREncMode()
		if err != nil {
			return fmt.Errorf("init cbor-seq encoder: %w", err)
		}
		cborEnc = em.NewEncoder(w)
	}

	var prevSeq uint64
	for frame, err := range seq {
		if err != nil {
			return err
		}
		if frame.Seq == 0 || frame.Seq <= prevSeq {
			return fmt.Errorf("stream frame seq must be strictly increasing (prev=%d, got=%d)", prevSeq, frame.Seq)
		}
		prevSeq = frame.Seq

		switch format {
		case FormatNDJSON:
			raw, err := json.Marshal(frame, jsontext.AllowInvalidUTF8(true))
			if err != nil {
				return fmt.Errorf("encode ndjson frame %d: %w", frame.Seq, err)
			}
			if _, err := w.Write(append(raw, '\n')); err != nil {
				return err
			}
		case FormatCBORSeq:
			if err := cborEnc.Encode(frame); err != nil {
				return fmt.Errorf("encode cbor-seq frame %d: %w", frame.Seq, err)
			}
		}
	}
	return nil
}

// DecodeStream returns a Go 1.27 iter.Seq2 iterator over NDJSON or CBOR-Seq frames.
func DecodeStream(r io.Reader, format WireFormat) iter.Seq2[StreamFrame, error] {
	return func(yield func(StreamFrame, error) bool) {
		switch format {
		case FormatNDJSON:
			br := bufio.NewReaderSize(r, 64*1024)
			for {
				line, err := readBoundedNDJSONLine(br, MaxNDJSONLineBytes)
				if err != nil && !errors.Is(err, io.EOF) {
					yield(StreamFrame{}, fmt.Errorf("read ndjson stream: %w", err))
					return
				}
				trimmed := bytes.TrimSpace(line)
				if len(trimmed) > 0 {
					if !simd.ValidJSON(trimmed) {
						yield(StreamFrame{}, fmt.Errorf("decode ndjson frame: invalid json syntax"))
						return
					}
					var frame StreamFrame
					if uerr := json.Unmarshal(trimmed, &frame); uerr != nil {
						yield(StreamFrame{}, fmt.Errorf("decode ndjson frame: %w", uerr))
						return
					}
					if !yield(frame, nil) {
						return
					}
				}
				if errors.Is(err, io.EOF) {
					return
				}
			}
		case FormatCBORSeq:
			dm, err := boundedCBORDecMode()
			if err != nil {
				yield(StreamFrame{}, fmt.Errorf("init cbor-seq decoder: %w", err))
				return
			}
			dec := dm.NewDecoder(r)
			for {
				var frame StreamFrame
				err := dec.Decode(&frame)
				if errors.Is(err, io.EOF) {
					return
				}
				if err != nil {
					yield(StreamFrame{}, fmt.Errorf("decode cbor-seq frame: %w", err))
					return
				}
				if !yield(frame, nil) {
					return
				}
			}
		default:
			yield(StreamFrame{}, fmt.Errorf("DecodeStream requires streaming format, got %q", format))
		}
	}
}

func readBoundedNDJSONLine(br *bufio.Reader, maxBytes int) ([]byte, error) {
	var line []byte
	for {
		frag, err := br.ReadSlice('\n')
		if len(line)+len(frag) > maxBytes {
			return nil, fmt.Errorf("ndjson frame exceeds maximum size (%d bytes)", maxBytes)
		}
		line = append(line, frag...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return line, err
	}
}

// Filter wraps a precompiled expr-lang boolean predicate for v1.4 --where filtering.
type Filter struct {
	source  string
	program *vm.Program
}

// CompileFilter compiles a boolean expression for filtering capability/media records.
func CompileFilter(source string) (*Filter, error) {
	program, err := expr.Compile(source, expr.AsBool())
	if err != nil {
		return nil, fmt.Errorf("compile filter %q: %w", source, err)
	}
	return &Filter{source: source, program: program}, nil
}

// CompileFilterForCommand compiles a boolean --where expression with strict field
// validation against the canonical wire schema for command (when known).
func CompileFilterForCommand(command, source string) (*Filter, error) {
	guide, ok := WhereFieldGuide(command)
	if !ok || len(guide.Schema) == 0 {
		return CompileFilter(source)
	}
	program, err := expr.Compile(source, expr.Env(guide.Schema), expr.AsBool())
	if err != nil {
		return nil, fmt.Errorf("compile filter %q: %w", source, err)
	}
	return &Filter{source: source, program: program}, nil
}

// FilterEnvProvider allows projected views to expose a JSON-keyed primitive
// map for --where expression evaluation.
type FilterEnvProvider interface {
	FilterEnv() map[string]any
}

// Match evaluates the compiled filter against record. If record implements
// FilterEnvProvider, its JSON-keyed primitive map is used so users can write
// expressions with canonical wire field names (e.g. `hardware == "hardware"`).
func (f *Filter) Match(record any) (bool, error) {
	if f == nil || f.program == nil {
		return true, nil
	}
	env := record
	if provider, ok := record.(FilterEnvProvider); ok {
		env = provider.FilterEnv()
	}
	out, err := expr.Run(f.program, env)
	if err != nil {
		return false, fmt.Errorf("eval filter %q: %w", f.source, err)
	}
	matched, ok := out.(bool)
	if !ok {
		return false, fmt.Errorf("filter %q returned non-bool %T", f.source, out)
	}
	return matched, nil
}
