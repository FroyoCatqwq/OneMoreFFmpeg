package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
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
	writeFailure(stderr, err)
}

func writeAtomicFile(path string, payload []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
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
			"refusing to write raw binary CBOR to an interactive terminal; pass --output-file <file> or pipe stdout")
	}

	whereKey := contractv2.WhereCommandKey(command, data)
	renderOpts := contractv2.RenderOptions{
		Command:   command,
		Data:      data,
		Format:    opts.Format,
		Detail:    opts.Detail,
		DetailSet: opts.DetailSet,
		Where:     opts.Where,
		Limit:     opts.Limit,
		Cursor:    opts.Cursor,
	}

	if opts.Format.IsStreaming() {
		frames, err := contractv2.RenderStreamFrames(renderOpts)
		if err != nil {
			return wrapContractV2RenderError(err, whereKey)
		}
		if opts.OutputPath != "" {
			var buf bytes.Buffer
			if err := contractv2.EncodeStream(&buf, opts.Format, frames); err != nil {
				return apperrors.New(apperrors.E7006, "v2 stream serialization failed").WithCause(err.Error())
			}
			return writeAtomicFile(opts.OutputPath, buf.Bytes())
		}
		if err := contractv2.EncodeStream(target, opts.Format, frames); err != nil {
			if output.IsBrokenPipe(err) {
				return errBrokenPipe
			}
			return apperrors.New(apperrors.E7006, "stdout v2 stream write failed").WithCause(err.Error()).
				WithDetails(map[string]any{"stdout_write_started": true})
		}
		return nil
	}

	payload, err := contractv2.RenderSingleBytes(renderOpts)
	if err != nil {
		return wrapContractV2RenderError(err, whereKey)
	}
	if opts.OutputPath != "" {
		return writeAtomicFile(opts.OutputPath, payload)
	}
	if _, err := target.Write(payload); err != nil {
		if output.IsBrokenPipe(err) {
			return errBrokenPipe
		}
		return apperrors.New(apperrors.E7006, "stdout v2 write failed").WithCause(err.Error()).
			WithDetails(map[string]any{"stdout_write_started": true})
	}
	return nil
}

func wrapContractV2RenderError(err error, whereKey string) error {
	if _, ok := errors.AsType[*contractv2.WhereError](err); ok {
		return apperrors.New(apperrors.E1001, contractv2.CompactWhereErrorMessage(err.Error())).
			WithCause(contractv2.WhereErrorCause(err, whereKey))
	}
	return apperrors.New(apperrors.E1001, contractv2.CompactWhereErrorMessage(err.Error()))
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
		frames := func(yield func(contractv2.StreamFrame, error) bool) {
			yield(contractv2.StreamFrame{
				Type:     contractv2.FrameError,
				Seq:      1,
				Schema:   contractv2.SchemaError,
				Command:  command,
				ExitCode: new(apperrors.ExitCode(err)),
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
