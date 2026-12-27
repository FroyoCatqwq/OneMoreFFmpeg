package contractv2

import (
	"errors"
	"iter"
	"strings"
	"unicode/utf8"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// RenderOptions configures single-document or streaming v2 rendering for any model payload.
type RenderOptions struct {
	Command   string
	Data      any
	Format    WireFormat
	Detail    string
	DetailSet bool
	Where     string
	Limit     int
	Cursor    string
}

// WhereCommandKey resolves the canonical command key used for --where metadata
// and completion hints, disambiguating capabilities subcommands by payload type.
func WhereCommandKey(command string, data any) string {
	switch typed := data.(type) {
	case model.CapabilityListData:
		if typed.Kind != "" {
			return "capabilities " + typed.Kind
		}
		return "capabilities list"
	case model.CapabilityCheckArgsData:
		return "capabilities check-args"
	case model.CapabilitySet:
		return "capabilities all"
	case model.CapabilityHelpData:
		return "capabilities topic"
	case model.CapabilityInspectData:
		return "capabilities inspect"
	case model.CapabilityBatchData:
		return "capabilities batch"
	case model.CapabilityProfileData:
		return "capabilities profile"
	default:
		return command
	}
}

// SchemaForCommand returns the default omf.*/v2 schema identifier for a command name.
func SchemaForCommand(command string) string {
	fields := strings.FieldsFunc(strings.TrimSpace(command), func(r rune) bool {
		return r == ' ' || r == '.' || r == '\t'
	})
	if len(fields) == 0 {
		return SchemaEnvelope
	}
	switch fields[0] {
	case "version":
		return SchemaVersion
	case "detect":
		return SchemaDetect
	case "validate":
		return SchemaValidate
	case "capabilities":
		return SchemaCapabilities
	case "hardware":
		return SchemaHardware
	case "preflight":
		return SchemaPreflight
	case "doctor":
		return SchemaDoctor
	case "provider":
		return SchemaProvider
	case "resolve":
		return SchemaRelease
	case "download":
		return SchemaArtifact
	case "install", "one-key-install":
		return SchemaInstall
	case "uninstall", "one-key-uninstall":
		return SchemaUninstall
	case "upgrade":
		return SchemaUpgrade
	case "env":
		return SchemaEnv
	case "journal":
		return SchemaJournal
	case "update":
		return SchemaUpdate
	default:
		return SchemaEnvelope
	}
}

// WhereErrorCause extracts the human-readable field hint from a WhereError or
// falls back to the static command hint table.
func WhereErrorCause(err error, whereKey string) string {
	if we, ok := errors.AsType[*WhereError](err); ok && strings.TrimSpace(we.Hint) != "" {
		return we.Hint
	}
	return FormatWhereHint(whereKey)
}

// CompactWhereErrorMessage keeps expr-lang compile/eval diagnostics within the
// published 200-rune error.message contract bound.
func CompactWhereErrorMessage(raw string) string {
	msg := strings.TrimSpace(raw)
	if idx := strings.IndexByte(msg, '\n'); idx >= 0 {
		msg = strings.TrimSpace(msg[:idx])
	}
	const maxRunes = 192
	if utf8.RuneCountInString(msg) <= maxRunes {
		return msg
	}
	runes := []rune(msg)
	return strings.TrimSpace(string(runes[:maxRunes-3])) + "..."
}

// RenderSingleEnvelope validates options, projects data, and returns an omf.envelope/v2 Envelope.
func RenderSingleEnvelope(opts RenderOptions) (Envelope[any], error) {
	format := opts.Format
	if format == "" {
		format = FormatJSON
	}
	detail, err := ValidateWhereFormatAndDetail(format, opts.Detail, opts.DetailSet, opts.Where)
	if err != nil {
		return Envelope[any]{}, err
	}
	whereKey := WhereCommandKey(opts.Command, opts.Data)
	var where *DynamicWhere
	if strings.TrimSpace(opts.Where) != "" {
		where = NewDynamicWhere(whereKey, opts.Where)
	}
	schema, projected, nextCursor, err := ProjectSingleData(opts.Command, whereKey, opts.Data, detail, where, opts.Limit, opts.Cursor)
	if err != nil {
		return Envelope[any]{}, err
	}
	env, err := NewOK(schema, opts.Command, detail, projected)
	if err != nil {
		return Envelope[any]{}, err
	}
	env.Cursor = nextCursor
	return env, nil
}

// RenderSingleBytes renders a domain payload into a serialized JSON or CBOR v2 envelope.
func RenderSingleBytes(opts RenderOptions) ([]byte, error) {
	format := opts.Format
	if format == "" {
		format = FormatJSON
	}
	env, err := RenderSingleEnvelope(opts)
	if err != nil {
		return nil, err
	}
	return Encode(format, env)
}

// RenderStreamFrames validates options, projects items, and returns an iter.Seq2
// stream of contractv2 StreamFrame values ready for EncodeStream.
func RenderStreamFrames(opts RenderOptions) (iter.Seq2[StreamFrame, error], error) {
	format := opts.Format
	if format == "" {
		format = FormatNDJSON
	}
	detail, err := ValidateWhereFormatAndDetail(format, opts.Detail, opts.DetailSet, opts.Where)
	if err != nil {
		return nil, err
	}
	whereKey := WhereCommandKey(opts.Command, opts.Data)
	var where *DynamicWhere
	if strings.TrimSpace(opts.Where) != "" {
		where = NewDynamicWhere(whereKey, opts.Where)
	}
	schema, items, nextCursor, err := ProjectStreamItems(opts.Command, whereKey, opts.Data, detail, where, opts.Limit, opts.Cursor)
	if err != nil {
		return nil, err
	}
	return BuildStreamFrames(schema, opts.Command, detail, sliceToSeq2(items), nextCursor), nil
}
