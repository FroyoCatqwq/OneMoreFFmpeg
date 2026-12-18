package contractv2

import (
	"bytes"
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schema/envelope_v2.schema.json
var envelopeV2SchemaRaw []byte

//go:embed schema/stream_frame_v2.schema.json
var streamFrameV2SchemaRaw []byte

var (
	validatorOnce     sync.Once
	envelopeSchema    *jsonschema.Schema
	streamFrameSchema *jsonschema.Schema
	validatorInitErr  error
)

func initValidators() error {
	validatorOnce.Do(func() {
		compiler := jsonschema.NewCompiler()

		envDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(envelopeV2SchemaRaw))
		if err != nil {
			validatorInitErr = fmt.Errorf("parse envelope v2 schema: %w", err)
			return
		}
		if err := compiler.AddResource("omf.envelope/v2", envDoc); err != nil {
			validatorInitErr = fmt.Errorf("register envelope v2 schema: %w", err)
			return
		}
		envelopeSchema, err = compiler.Compile("omf.envelope/v2")
		if err != nil {
			validatorInitErr = fmt.Errorf("compile envelope v2 schema: %w", err)
			return
		}

		frameDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(streamFrameV2SchemaRaw))
		if err != nil {
			validatorInitErr = fmt.Errorf("parse stream frame v2 schema: %w", err)
			return
		}
		if err := compiler.AddResource("omf.stream/v2", frameDoc); err != nil {
			validatorInitErr = fmt.Errorf("register stream frame v2 schema: %w", err)
			return
		}
		streamFrameSchema, err = compiler.Compile("omf.stream/v2")
		if err != nil {
			validatorInitErr = fmt.Errorf("compile stream frame v2 schema: %w", err)
			return
		}
	})
	return validatorInitErr
}

// ValidateEnvelopeJSON validates a serialized JSON envelope against omf.envelope/v2 JSON Schema.
func ValidateEnvelopeJSON(raw []byte) error {
	if err := initValidators(); err != nil {
		return err
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("unmarshal envelope json: %w", err)
	}
	if err := envelopeSchema.Validate(doc); err != nil {
		return fmt.Errorf("envelope v2 schema validation failed: %w", err)
	}
	return nil
}

// ValidateStreamFrameJSON validates a single serialized NDJSON frame against omf.stream/v2 JSON Schema.
func ValidateStreamFrameJSON(raw []byte) error {
	if err := initValidators(); err != nil {
		return err
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("unmarshal stream frame json: %w", err)
	}
	if err := streamFrameSchema.Validate(doc); err != nil {
		return fmt.Errorf("stream frame v2 schema validation failed: %w", err)
	}
	return nil
}
