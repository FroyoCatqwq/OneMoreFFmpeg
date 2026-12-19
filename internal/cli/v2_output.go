package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
)

type v2OutputOptions struct {
	Format     contractv2.WireFormat
	Detail     string
	DetailSet  bool
	Where      string
	Limit      int
	Cursor     string
	OutputPath string
}

// wantsV2OutputFormat scans raw argv for `--output-format <fmt>` before `--`.
// Returns ("", false) when not set or explicitly "text".
func wantsV2OutputFormat(args []string) (contractv2.WireFormat, bool) {
	var raw string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		name, val, hasEquals := strings.Cut(arg, "=")
		if name == "--output-format" || name == "-output-format" {
			if hasEquals {
				raw = strings.TrimSpace(val)
			} else if i+1 < len(args) {
				raw = strings.TrimSpace(args[i+1])
				i++
			}
			continue
		}
		if shouldSkipFlagValue(args, i, name, hasEquals) {
			i++
		}
	}
	if raw == "" || strings.EqualFold(raw, "text") {
		return "", false
	}
	parsed, err := contractv2.ParseWireFormat(raw)
	if err != nil {
		return contractv2.FormatJSON, true
	}
	return parsed, true
}

func writeRunFailure(stdout, stderr io.Writer, args []string, err error) {
	if format, hasV2 := wantsV2OutputFormat(args); hasV2 {
		writeFailureV2(stdout, stderr, format, extractTopLevelCommand(args), err)
		return
	}
	writeFailure(stdout, stderr, wantsJSON(args), err)
}

// whereCommandKey resolves the canonical command key used for --where metadata
// and completion hints, disambiguating `capabilities` subcommands by payload type.
func whereCommandKey(command string, data any) string {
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
	default:
		return command
	}
}

func whereErrorCause(err error, whereKey string) string {
	var we *contractv2.WhereError
	if errors.As(err, &we) && strings.TrimSpace(we.Hint) != "" {
		return we.Hint
	}
	return contractv2.FormatWhereHint(whereKey)
}

func writeAtomicFile(path string, payload []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return apperrors.New(apperrors.E7006, "failed to create output directory").WithCause(err.Error())
	}
	tmp, err := os.CreateTemp(dir, ".omf-out-*.tmp")
	if err != nil {
		return apperrors.New(apperrors.E7006, "failed to create temp output file").WithCause(err.Error())
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return apperrors.New(apperrors.E7006, "failed to write output file").WithCause(err.Error())
	}
	if err := tmp.Close(); err != nil {
		return apperrors.New(apperrors.E7006, "failed to close output file").WithCause(err.Error())
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return apperrors.New(apperrors.E7006, "failed to move output file into place").WithCause(err.Error())
	}
	cleanup = false
	return nil
}

func writeResultV2(target io.Writer, command string, data any, opts v2OutputOptions) error {
	if (opts.Format == contractv2.FormatCBOR || opts.Format == contractv2.FormatCBORSeq) && opts.OutputPath == "" && output.IsTerminalOutput(target) {
		return apperrors.New(apperrors.E1001,
			"refusing to write raw binary CBOR to an interactive terminal; pass --output <file> or pipe stdout")
	}

	detail, err := contractv2.ValidateWhereFormatAndDetail(opts.Format, opts.Detail, opts.DetailSet, opts.Where)
	if err != nil {
		return apperrors.New(apperrors.E1001, err.Error())
	}

	whereKey := whereCommandKey(command, data)
	var where *contractv2.DynamicWhere
	if strings.TrimSpace(opts.Where) != "" {
		where = contractv2.NewDynamicWhere(whereKey, opts.Where)
	}

	if opts.Format.IsStreaming() {
		return writeStreamResultV2(target, opts.OutputPath, command, whereKey, data, detail, opts.Format, where, opts.Limit, opts.Cursor)
	}
	return writeSingleResultV2(target, opts.OutputPath, command, whereKey, data, detail, opts.Format, where, opts.Limit, opts.Cursor)
}

func writeSingleResultV2(
	w io.Writer,
	outputPath string,
	command string,
	whereKey string,
	data any,
	detail contractv2.DetailLevel,
	format contractv2.WireFormat,
	where *contractv2.DynamicWhere,
	limit int,
	cursor string,
) error {
	schema, projected, nextCursor, err := projectSingleDataV2(command, whereKey, data, detail, where, limit, cursor)
	if err != nil {
		return apperrors.New(apperrors.E1001, compactWhereErrorMessage(err.Error())).
			WithCause(whereErrorCause(err, whereKey))
	}
	env, err := contractv2.NewOK(schema, command, detail, projected)
	if err != nil {
		return apperrors.New(apperrors.E9001, "v2 envelope build failed").WithCause(err.Error())
	}
	env.Cursor = nextCursor

	payload, err := contractv2.Encode(format, env)
	if err != nil {
		return apperrors.New(apperrors.E7006, "v2 output serialization failed").WithCause(err.Error())
	}
	if outputPath != "" {
		return writeAtomicFile(outputPath, payload)
	}
	if _, err := w.Write(payload); err != nil {
		if output.IsBrokenPipe(err) {
			return errBrokenPipe
		}
		return apperrors.New(apperrors.E7006, "stdout v2 write failed").WithCause(err.Error()).
			WithDetails(map[string]any{"stdout_write_started": true})
	}
	return nil
}

func writeStreamResultV2(
	w io.Writer,
	outputPath string,
	command string,
	whereKey string,
	data any,
	detail contractv2.DetailLevel,
	format contractv2.WireFormat,
	where *contractv2.DynamicWhere,
	limit int,
	cursor string,
) error {
	schema, items, nextCursor, err := projectStreamItemsV2(command, whereKey, data, detail, where, limit, cursor)
	if err != nil {
		return apperrors.New(apperrors.E1001, compactWhereErrorMessage(err.Error())).
			WithCause(whereErrorCause(err, whereKey))
	}
	frames := contractv2.BuildStreamFrames(schema, command, detail, sliceToSeq2(items), nextCursor)

	if outputPath != "" {
		var binBuf []byte
		bw := &byteSliceWriter{buf: &binBuf}
		if err := contractv2.EncodeStream(bw, format, frames); err != nil {
			return apperrors.New(apperrors.E7006, "v2 stream serialization failed").WithCause(err.Error())
		}
		return writeAtomicFile(outputPath, binBuf)
	}

	if err := contractv2.EncodeStream(w, format, frames); err != nil {
		if output.IsBrokenPipe(err) {
			return errBrokenPipe
		}
		return apperrors.New(apperrors.E7006, "stdout v2 stream write failed").WithCause(err.Error()).
			WithDetails(map[string]any{"stdout_write_started": true})
	}
	return nil
}

func writeFailureV2(stdout, stderr io.Writer, format contractv2.WireFormat, command string, err error) {
	rawTyped := apperrors.From(err)
	if rawTyped.Code == apperrors.E7006 && rawTyped.Details != nil && rawTyped.Details["stdout_write_started"] == true {
		_, _ = fmt.Fprintf(stderr, "error: %s: %s\n", rawTyped.Code, rawTyped.Message)
		return
	}
	obj := errorObject(err)
	if (format == contractv2.FormatCBOR || format == contractv2.FormatCBORSeq) && output.IsTerminalOutput(stdout) {
		if obj.Cause != "" {
			_, _ = fmt.Fprintf(stderr, "error: %s: %s (%s)\n", obj.Code, obj.Message, obj.Cause)
		} else {
			_, _ = fmt.Fprintf(stderr, "error: %s: %s\n", obj.Code, obj.Message)
		}
		return
	}
	if command == "" {
		command = "unknown"
	}
	if format.IsStreaming() {
		exitCode := apperrors.ExitCode(err)
		frames := func(yield func(contractv2.StreamFrame, error) bool) {
			yield(contractv2.StreamFrame{
				Type:     contractv2.FrameError,
				Seq:      1,
				Schema:   contractv2.SchemaError,
				Command:  command,
				ExitCode: &exitCode,
				Error: &contractv2.ErrorPayload{
					Code:    obj.Code,
					Message: obj.Message,
					Details: obj.Details,
					Cause:   obj.Cause,
				},
			}, nil)
		}
		if writeErr := contractv2.EncodeStream(stdout, format, frames); writeErr != nil {
			if !errors.Is(writeErr, errBrokenPipe) && !output.IsBrokenPipe(writeErr) {
				_, _ = fmt.Fprintln(stderr, "error: OMF-E7006: stdout v2 error stream write failed")
			}
		}
		return
	}
	env := contractv2.NewError(command, obj.Code, obj.Message, obj.Details, obj.Cause)
	payload, encErr := contractv2.Encode(format, env)
	if encErr != nil {
		_, _ = fmt.Fprintf(stderr, "error: %s: %s\n", obj.Code, obj.Message)
		return
	}
	if _, writeErr := stdout.Write(payload); writeErr != nil {
		if !errors.Is(writeErr, errBrokenPipe) && !output.IsBrokenPipe(writeErr) {
			_, _ = fmt.Fprintln(stderr, "error: OMF-E7006: stdout v2 error write failed")
		}
	}
}

// compactWhereErrorMessage keeps expr-lang compile/eval diagnostics within the
// published 200-rune error.message contract bound so long --where syntax errors
// always return OMF-E1001 with hints instead of degrading to OMF-E9001.
func compactWhereErrorMessage(raw string) string {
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
