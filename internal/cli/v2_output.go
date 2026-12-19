package cli

import (
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path/filepath"
	"strings"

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

// whereCommandKey resolves the canonical command key used for --where schema
// lookup and eligibility checks, disambiguating `capabilities` subcommands
// (which share the "capabilities" top-level command name) by payload type.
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

	detail, err := contractv2.ParseDetailLevel(opts.Detail)
	if err != nil {
		return apperrors.New(apperrors.E1001, err.Error())
	}

	whereKey := whereCommandKey(command, data)
	var filter *contractv2.Filter
	if opts.Where != "" {
		if _, supported := contractv2.WhereFieldGuide(whereKey); !supported {
			return apperrors.New(apperrors.E1001,
				fmt.Sprintf("--where is not supported for command %q", whereKey)).
				WithCause(contractv2.FormatWhereHint(whereKey))
		}
		filter, err = contractv2.CompileFilterForCommand(whereKey, opts.Where)
		if err != nil {
			return apperrors.New(apperrors.E1001, err.Error()).
				WithCause(contractv2.FormatWhereHint(whereKey))
		}
	}

	if opts.Format.IsStreaming() {
		return writeStreamResultV2(target, opts.OutputPath, command, whereKey, data, detail, opts.Format, filter, opts.Limit, opts.Cursor)
	}
	return writeSingleResultV2(target, opts.OutputPath, command, whereKey, data, detail, opts.Format, filter, opts.Limit, opts.Cursor)
}

func writeSingleResultV2(
	w io.Writer,
	outputPath string,
	command string,
	whereKey string,
	data any,
	detail contractv2.DetailLevel,
	format contractv2.WireFormat,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) error {
	schema, projected, nextCursor, err := projectSingleDataV2(command, data, detail, filter, limit, cursor)
	if err != nil {
		return apperrors.New(apperrors.E1001, err.Error()).
			WithCause(contractv2.FormatWhereHint(whereKey))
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
	filter *contractv2.Filter,
	limit int,
	cursor string,
) error {
	schema, items, nextCursor, err := projectStreamItemsV2(command, data, detail, filter, limit, cursor)
	if err != nil {
		return apperrors.New(apperrors.E1001, err.Error()).
			WithCause(contractv2.FormatWhereHint(whereKey))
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

func projectSingleDataV2(
	command string,
	data any,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, any, string, error) {
	switch typed := data.(type) {
	case model.VersionData:
		if filter != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return contractv2.SchemaVersion, contractv2.ProjectVersion(typed, detail), "", nil
	case model.DetectData:
		view := contractv2.ProjectDetect(typed, detail)
		if filter != nil || limit > 0 || cursor != "" {
			items, nextCursor, _, err := contractv2.FilterAndPaginate(
				typed.Installations, detail, contractv2.ProjectInstallation, filter, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			view.Installations = items
			view.Count = len(items)
			view.Found = len(items) > 0
			return contractv2.SchemaDetect, view, nextCursor, nil
		}
		return contractv2.SchemaDetect, view, "", nil
	case model.HardwareData:
		view := contractv2.ProjectHardware(typed, detail)
		if filter != nil || limit > 0 || cursor != "" {
			items, nextCursor, _, err := contractv2.FilterAndPaginate(
				typed.GPUs, detail, contractv2.ProjectGPU, filter, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			view.GPUs = items
			return contractv2.SchemaHardware, view, nextCursor, nil
		}
		return contractv2.SchemaHardware, view, "", nil
	case model.CapabilityListData:
		view, nextCursor, err := contractv2.ProjectCapabilityList(typed, detail, filter, limit, cursor)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaCapabilities, view, nextCursor, nil
	case model.PreflightData:
		view := contractv2.ProjectPreflight(typed, detail)
		if filter != nil || limit > 0 || cursor != "" {
			if len(typed.FormatProbes) > 0 && len(typed.Checks) == 0 {
				probes, nextCursor, _, err := contractv2.FilterAndPaginate(
					typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, filter, limit, cursor,
				)
				if err != nil {
					return "", nil, "", err
				}
				view.FormatProbes = probes
				return contractv2.SchemaPreflight, view, nextCursor, nil
			}
			items, nextCursor, _, err := contractv2.FilterAndPaginate(
				typed.Checks, detail, contractv2.ProjectPreflightCheck, filter, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			view.Checks = items
			if len(typed.FormatProbes) > 0 {
				probes, _, _, err := contractv2.FilterAndPaginate(
					typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, filter, limit, cursor,
				)
				if err != nil {
					return "", nil, "", err
				}
				view.FormatProbes = probes
			}
			return contractv2.SchemaPreflight, view, nextCursor, nil
		}
		return contractv2.SchemaPreflight, view, "", nil
	case model.DoctorData:
		view := contractv2.ProjectDoctor(typed, detail)
		if filter != nil || limit > 0 || cursor != "" {
			indices, nextCursor, _, err := contractv2.FilterSliceIndices(
				typed.Checks, contractv2.ProjectCheck, filter, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			checks := make([]model.Check, 0, len(indices))
			for _, idx := range indices {
				checks = append(checks, typed.Checks[idx])
			}
			view.Checks = checks
			view.CheckCount = len(checks)
			return contractv2.SchemaDoctor, view, nextCursor, nil
		}
		return contractv2.SchemaDoctor, view, "", nil
	case model.ValidateData:
		view := contractv2.ProjectValidate(typed, detail)
		if filter != nil || limit > 0 || cursor != "" {
			indices, nextCursor, _, err := contractv2.FilterSliceIndices(
				typed.Checks, contractv2.ProjectCheck, filter, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			checks := make([]model.Check, 0, len(indices))
			for _, idx := range indices {
				checks = append(checks, typed.Checks[idx])
			}
			view.Checks = checks
			view.CheckCount = len(checks)
			return contractv2.SchemaValidate, view, nextCursor, nil
		}
		return contractv2.SchemaValidate, view, "", nil
	case model.ProviderListData:
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Providers, detail, contractv2.ProjectProviderSummary, filter, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaProvider, contractv2.ProviderListView{Count: len(items), Providers: items}, nextCursor, nil
	case model.ProviderAddData:
		if filter != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return contractv2.SchemaProvider, contractv2.ProjectProviderAdd(typed, detail), "", nil
	case model.EnvStatusData:
		if filter != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return contractv2.SchemaEnv, contractv2.ProjectEnvStatus(typed, detail), "", nil
	case model.EnvSetData:
		if filter != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return contractv2.SchemaEnv, contractv2.ProjectEnvSet(typed, detail), "", nil
	case model.JournalListData:
		view := contractv2.ProjectJournalList(typed, detail)
		if filter != nil || limit > 0 || cursor != "" {
			indices, nextCursor, _, err := contractv2.FilterSliceIndices(
				typed.Records, contractv2.ProjectJournalEntry, filter, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			records := make([]model.JournalEntry, 0, len(indices))
			for _, idx := range indices {
				records = append(records, typed.Records[idx])
			}
			view.Records = records
			view.Count = len(records)
			return contractv2.SchemaJournal, view, nextCursor, nil
		}
		return contractv2.SchemaJournal, view, "", nil
	case model.CapabilityCheckArgsData:
		view := contractv2.ProjectCapabilityCheckArgs(typed, detail)
		if filter != nil || limit > 0 || cursor != "" {
			items, nextCursor, _, err := contractv2.FilterAndPaginate(
				typed.Results, detail, contractv2.ProjectCheckArgsResult, filter, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			view.Results = items
			view.Total = len(items)
			return contractv2.SchemaCapabilities, view, nextCursor, nil
		}
		return contractv2.SchemaCapabilities, view, "", nil
	case model.UpdateData:
		if filter != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return contractv2.SchemaUpdate, contractv2.ProjectUpdate(typed, detail), "", nil
	default:
		if filter != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return schemaForCommandV2(command), data, "", nil
	}
}

func projectStreamItemsV2(
	command string,
	data any,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, []any, string, error) {
	switch typed := data.(type) {
	case model.CapabilityListData:
		records := contractv2.ConvertCapabilityEntries(typed.Kind, typed.Entries)
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			records, detail, contractv2.ProjectCapability, filter, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaCapabilities, toAnySlice(items), nextCursor, nil
	case model.DetectData:
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Installations, detail, contractv2.ProjectInstallation, filter, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaDetect, toAnySlice(items), nextCursor, nil
	case model.HardwareData:
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.GPUs, detail, contractv2.ProjectGPU, filter, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaHardware, toAnySlice(items), nextCursor, nil
	case model.PreflightData:
		if len(typed.FormatProbes) > 0 && len(typed.Checks) == 0 {
			probes, nextCursor, _, err := contractv2.FilterAndPaginate(
				typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, filter, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			return contractv2.SchemaPreflight, toAnySlice(probes), nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Checks, detail, contractv2.ProjectPreflightCheck, filter, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		out := toAnySlice(items)
		if len(typed.FormatProbes) > 0 {
			probes, _, _, err := contractv2.FilterAndPaginate(
				typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, filter, 0, "",
			)
			if err != nil {
				return "", nil, "", err
			}
			out = append(out, toAnySlice(probes)...)
		}
		return contractv2.SchemaPreflight, out, nextCursor, nil
	case model.ProviderListData:
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Providers, detail, contractv2.ProjectProviderSummary, filter, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaProvider, toAnySlice(items), nextCursor, nil
	case model.JournalListData:
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Records, detail, contractv2.ProjectJournalEntry, filter, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaJournal, toAnySlice(items), nextCursor, nil
	case model.CapabilityCheckArgsData:
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Results, detail, contractv2.ProjectCheckArgsResult, filter, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaCapabilities, toAnySlice(items), nextCursor, nil
	case model.DoctorData:
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Checks, detail, contractv2.ProjectCheck, filter, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaDoctor, toAnySlice(items), nextCursor, nil
	case model.ValidateData:
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Checks, detail, contractv2.ProjectCheck, filter, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaValidate, toAnySlice(items), nextCursor, nil
	default:
		schema, projected, nextCursor, err := projectSingleDataV2(command, data, detail, filter, limit, cursor)
		if err != nil {
			return "", nil, "", err
		}
		return schema, []any{projected}, nextCursor, nil
	}
}

func schemaForCommandV2(command string) string {
	fields := strings.FieldsFunc(strings.TrimSpace(command), func(r rune) bool {
		return r == ' ' || r == '.' || r == '\t'
	})
	if len(fields) == 0 {
		return contractv2.SchemaEnvelope
	}
	switch fields[0] {
	case "version":
		return contractv2.SchemaVersion
	case "detect":
		return contractv2.SchemaDetect
	case "validate":
		return contractv2.SchemaValidate
	case "capabilities":
		return contractv2.SchemaCapabilities
	case "hardware":
		return contractv2.SchemaHardware
	case "preflight":
		return contractv2.SchemaPreflight
	case "doctor":
		return contractv2.SchemaDoctor
	case "provider":
		return contractv2.SchemaProvider
	case "resolve":
		return contractv2.SchemaRelease
	case "download":
		return contractv2.SchemaArtifact
	case "install", "one-key-install":
		return contractv2.SchemaInstall
	case "uninstall", "one-key-uninstall":
		return contractv2.SchemaUninstall
	case "upgrade":
		return contractv2.SchemaUpgrade
	case "env":
		return contractv2.SchemaEnv
	case "journal":
		return contractv2.SchemaJournal
	case "update":
		return contractv2.SchemaUpdate
	default:
		return contractv2.SchemaEnvelope
	}
}

func toAnySlice[T any](in []T) []any {
	out := make([]any, len(in))
	for i, item := range in {
		out[i] = item
	}
	return out
}

func sliceToSeq2[T any](items []T) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for _, item := range items {
			if !yield(item, nil) {
				return
			}
		}
	}
}

type byteSliceWriter struct {
	buf *[]byte
}

func (b *byteSliceWriter) Write(p []byte) (int, error) {
	*b.buf = append(*b.buf, p...)
	return len(p), nil
}
