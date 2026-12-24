package rpcclient

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"sync"

	"connectrpc.com/connect/v2"
	"github.com/fxamacker/cbor/v2"
)

const (
	// CodecJSON selects JSON wire encoding via Go encoding/json/v2.
	CodecJSON = "json"
	// CodecCBOR selects deterministic binary CBOR wire encoding.
	CodecCBOR = "cbor"
	// CodecNDJSON selects newline-delimited JSON wire encoding via Go encoding/json/v2.
	CodecNDJSON = "ndjson"

	maxCodecReadBytes    = 32 * 1024 * 1024 // 32 MiB
	maxCBORNestedLevels  = 32
	maxCBORArrayElements = 65536
	maxCBORMapPairs      = 65536
)

var (
	cborEncOnce sync.Once
	cborEncMode cbor.EncMode
	cborEncErr  error

	cborDecOnce sync.Once
	cborDecMode cbor.DecMode
	cborDecErr  error
)

func getCBOREncMode() (cbor.EncMode, error) {
	cborEncOnce.Do(func() {
		cborEncMode, cborEncErr = cbor.CoreDetEncOptions().EncMode()
	})
	return cborEncMode, cborEncErr
}

func getCBORDecMode() (cbor.DecMode, error) {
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

// JSONCodec implements connect.Codec using Go's encoding/json/v2 for pure-Go DTOs.
type JSONCodec struct{}

func (JSONCodec) Name() string { return CodecJSON }

func (JSONCodec) MarshalWrite(_ context.Context, dst io.Writer, msg any) error {
	raw, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal connect json: %w", err)
	}
	_, err = dst.Write(raw)
	return err
}

func (JSONCodec) UnmarshalRead(_ context.Context, src io.Reader, msg any) error {
	raw, err := io.ReadAll(io.LimitReader(src, maxCodecReadBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxCodecReadBytes {
		return fmt.Errorf("connect json payload exceeds %d bytes", maxCodecReadBytes)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	if err := json.Unmarshal(trimmed, msg); err != nil {
		return fmt.Errorf("unmarshal connect json: %w", err)
	}
	return nil
}

// CBORCodec implements connect.Codec using deterministic, bounded CBOR encoding.
type CBORCodec struct{}

func (CBORCodec) Name() string { return CodecCBOR }

func (CBORCodec) MarshalWrite(_ context.Context, dst io.Writer, msg any) error {
	em, err := getCBOREncMode()
	if err != nil {
		return fmt.Errorf("init connect cbor encoder: %w", err)
	}
	raw, err := em.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal connect cbor: %w", err)
	}
	_, err = dst.Write(raw)
	return err
}

func (CBORCodec) UnmarshalRead(_ context.Context, src io.Reader, msg any) error {
	raw, err := io.ReadAll(io.LimitReader(src, maxCodecReadBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxCodecReadBytes {
		return fmt.Errorf("connect cbor payload exceeds %d bytes", maxCodecReadBytes)
	}
	if len(raw) == 0 {
		return nil
	}
	dm, err := getCBORDecMode()
	if err != nil {
		return fmt.Errorf("init connect cbor decoder: %w", err)
	}
	if err := dm.Unmarshal(raw, msg); err != nil {
		if errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
		return fmt.Errorf("unmarshal connect cbor: %w", err)
	}
	return nil
}

// NDJSONCodec implements connect.Codec using newline-delimited JSON (application/ndjson
// and application/connect+ndjson) via Go's encoding/json/v2.
type NDJSONCodec struct{}

func (NDJSONCodec) Name() string { return CodecNDJSON }

func (NDJSONCodec) MarshalWrite(_ context.Context, dst io.Writer, msg any) error {
	raw, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal connect ndjson: %w", err)
	}
	out := make([]byte, 0, len(raw)+1)
	out = append(out, raw...)
	out = append(out, '\n')
	_, err = dst.Write(out)
	return err
}

func (NDJSONCodec) UnmarshalRead(_ context.Context, src io.Reader, msg any) error {
	raw, err := io.ReadAll(io.LimitReader(src, maxCodecReadBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxCodecReadBytes {
		return fmt.Errorf("connect ndjson payload exceeds %d bytes", maxCodecReadBytes)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	if err := json.Unmarshal(trimmed, msg); err != nil {
		return fmt.Errorf("unmarshal connect ndjson: %w", err)
	}
	return nil
}

// ConnectCodecs returns the built-in pure-Go Connect-RPC v2 codecs (JSON + CBOR + NDJSON).
func ConnectCodecs() []connect.Codec {
	return []connect.Codec{JSONCodec{}, CBORCodec{}, NDJSONCodec{}}
}

// JSONCopy copies a pure-Go Connect-RPC v2 message via encoding/json/v2 for
// use with connectinprocess.WithCopyFunc in zero-network tests.
func JSONCopy(dst, src any) error {
	raw, err := json.Marshal(src)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}
