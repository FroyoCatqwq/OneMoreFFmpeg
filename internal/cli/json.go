package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/config"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
)

// errBrokenPipe signals that a downstream pipe reader (e.g. `| rg -m 1` or
// `| head`) closed stdout early; Run exits 0 cleanly without polluting stderr.
var errBrokenPipe = errors.New("broken pipe")

func wantsJSON(args []string) bool {
	value := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		name, _, hasEquals := strings.Cut(arg, "=")
		if shouldSkipFlagValue(args, i, name, hasEquals) {
			i++
			continue
		}
		switch {
		case arg == "--json" || arg == "-json":
			value = true
		case strings.HasPrefix(arg, "--json=") || strings.HasPrefix(arg, "-json="):
			_, raw, _ := strings.Cut(arg, "=")
			parsed, err := strconv.ParseBool(raw)
			if err == nil {
				value = parsed
			}
		}
	}
	return value
}

func wantsCompact(args []string) bool {
	value := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		name, _, hasEquals := strings.Cut(arg, "=")
		if shouldSkipFlagValue(args, i, name, hasEquals) {
			i++
			continue
		}
		switch {
		case arg == "--compact" || arg == "-compact":
			value = true
		case strings.HasPrefix(arg, "--compact=") || strings.HasPrefix(arg, "-compact="):
			_, raw, _ := strings.Cut(arg, "=")
			parsed, err := strconv.ParseBool(raw)
			if err == nil {
				value = parsed
			}
		}
	}
	return value
}

func compactEnabled(cmd *urfave.Command) bool {
	if cmd == nil {
		return false
	}
	if cmd.IsSet("compact") {
		return cmd.Bool("compact")
	}
	root := cmd.Root()
	if root != nil && root != cmd && root.IsSet("compact") {
		return root.Bool("compact")
	}
	if root != nil && root.Metadata != nil {
		if cfg, ok := root.Metadata["config"].(config.Config); ok {
			return cfg.Output.Compact
		}
	}
	return false
}

func jsonEnabled(cmd *urfave.Command) bool {
	if cmd == nil {
		return false
	}
	if cmd.Bool("json") {
		return true
	}
	root := cmd.Root()
	if root != nil && root != cmd && root.Bool("json") {
		return true
	}
	return false
}

func wantsQuiet(args []string) bool {
	value := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		name, _, hasEquals := strings.Cut(arg, "=")
		if shouldSkipFlagValue(args, i, name, hasEquals) {
			i++
			continue
		}
		switch {
		case arg == "--quiet" || arg == "-quiet":
			value = true
		case strings.HasPrefix(arg, "--quiet=") || strings.HasPrefix(arg, "-quiet="):
			_, raw, _ := strings.Cut(arg, "=")
			parsed, err := strconv.ParseBool(raw)
			if err == nil {
				value = parsed
			}
		}
	}
	return value
}

func quietEnabled(cmd *urfave.Command) bool {
	if cmd == nil {
		return false
	}
	if cmd.Bool("quiet") {
		return true
	}
	root := cmd.Root()
	if root != nil && root != cmd && root.Bool("quiet") {
		return true
	}
	return false
}

func rawEnabled(cmd *urfave.Command) bool {
	if cmd == nil {
		return false
	}
	if cmd.Bool("raw") {
		return true
	}
	root := cmd.Root()
	if root != nil && root != cmd && root.Bool("raw") {
		return true
	}
	return false
}

func writerFor(cmd *urfave.Command) io.Writer {
	if cmd != nil && cmd.Writer != nil {
		return cmd.Writer
	}
	if cmd != nil && cmd.Root() != nil && cmd.Root().Writer != nil {
		return cmd.Root().Writer
	}
	return os.Stdout
}

func stringFlagFromChain(cmd *urfave.Command, name string) (string, bool) {
	if cmd == nil {
		return "", false
	}
	if cmd.IsSet(name) {
		return strings.TrimSpace(cmd.String(name)), true
	}
	if root := cmd.Root(); root != nil && root != cmd && root.IsSet(name) {
		return strings.TrimSpace(root.String(name)), true
	}
	return "", false
}

func intFlagFromChain(cmd *urfave.Command, name string) int {
	if cmd == nil {
		return 0
	}
	if cmd.IsSet(name) {
		return cmd.Int(name)
	}
	if root := cmd.Root(); root != nil && root != cmd && root.IsSet(name) {
		return root.Int(name)
	}
	return 0
}

func v2OutputFormat(cmd *urfave.Command) (contractv2.WireFormat, bool, error) {
	raw, ok := stringFlagFromChain(cmd, "output-format")
	if !ok || raw == "" || strings.EqualFold(raw, "text") {
		return "", false, nil
	}
	wf, err := contractv2.ParseWireFormat(raw)
	if err != nil {
		return "", false, apperrors.New(apperrors.E1001, err.Error())
	}
	return wf, true, nil
}

func v2FormatEnabled(cmd *urfave.Command) bool {
	_, ok, err := v2OutputFormat(cmd)
	return err == nil && ok
}

func v2OutputOptionsFrom(cmd *urfave.Command, format contractv2.WireFormat) v2OutputOptions {
	detail, detailSet := stringFlagFromChain(cmd, "detail")
	whereExpr, _ := stringFlagFromChain(cmd, "where")
	cursor, _ := stringFlagFromChain(cmd, "cursor")
	outputPath, _ := stringFlagFromChain(cmd, "output")
	return v2OutputOptions{
		Format:     format,
		Detail:     detail,
		DetailSet:  detailSet,
		Where:      whereExpr,
		Limit:      intFlagFromChain(cmd, "limit"),
		Cursor:     cursor,
		OutputPath: outputPath,
	}
}

// shouldEmitStderrProgress reports whether interactive/stage progress should be
// emitted to stderr. Disabled under --json, --output-format, --quiet, or when
// stdout is piped to an external consumer unless --log-level was explicitly passed.
func shouldEmitStderrProgress(cmd *urfave.Command) bool {
	if jsonEnabled(cmd) || v2FormatEnabled(cmd) || quietEnabled(cmd) {
		return false
	}
	if output.IsPipedOutput(writerFor(cmd)) && !isFlagSetInChain(cmd, "log-level") {
		return false
	}
	return true
}

func encodeJSON(w io.Writer, value any) error {
	// JSON encoding is owned by internal/output; the CLI never depends on a
	// serialization library directly.
	payload, err := output.EncodeJSON(value)
	if err != nil {
		return apperrors.New(apperrors.E7006, "stdout JSON serialization failed").WithCause(err.Error())
	}
	if _, err := w.Write(payload); err != nil {
		if output.IsBrokenPipe(err) {
			return errBrokenPipe
		}
		// Mark this specific error so writeFailure does not attempt a second
		// stdout write (which would mix a partial object with an error object).
		return apperrors.New(apperrors.E7006, "stdout JSON write failed").WithCause(err.Error()).
			WithDetails(map[string]any{"stdout_write_started": true})
	}
	return nil
}

func writeResult(cmd *urfave.Command, command string, data any, human string) error {
	// Validate the contracted (command, data.schema) pair and schema fields in
	// a single serialization pass before anything is written so a regression can
	// never leak an unparseable/off-contract payload.
	if err := contracts.ValidateResult(command, data); err != nil {
		return err
	}
	if format, ok, err := v2OutputFormat(cmd); err != nil {
		return err
	} else if ok {
		return writeResultV2(writerFor(cmd), command, data, v2OutputOptionsFrom(cmd, format))
	}
	if !jsonEnabled(cmd) {
		opts := v2OutputOptionsFrom(cmd, "")
		if hasV2HumanTransforms(opts) {
			return writeHumanResultV2(writerFor(cmd), command, data, human, opts, compactEnabled(cmd))
		}
		rendered := human
		if compactEnabled(cmd) {
			rendered = output.CompactHumanOutput(human)
		}
		if _, err := fmt.Fprint(writerFor(cmd), rendered); err != nil {
			if output.IsBrokenPipe(err) {
				return errBrokenPipe
			}
			return apperrors.New(apperrors.E7006, "stdout write failed").WithCause(err.Error())
		}
		return nil
	}
	if v2OutputOptionsFrom(cmd, "").Where != "" {
		return apperrors.New(apperrors.E1001,
			"experimental --where requires --output-format json or ndjson (not deprecated legacy --json)").
			WithCause("replace --json with --output-format json or --output-format ndjson (supports --detail compact|standard|full) when using --where")
	}
	return encodeJSON(writerFor(cmd), model.Result{
		Schema:  model.ResultSchema,
		OK:      true,
		Command: command,
		Data:    data,
	})
}

func errorObject(err error) model.ErrorObject {
	typed := apperrors.From(err)
	obj := model.ErrorObject{
		Schema:  model.ErrorSchema,
		OK:      false,
		Code:    string(typed.Code),
		Message: typed.Message,
		Details: typed.Details,
		Cause:   typed.Cause,
	}
	// Never emit an off-contract error envelope: an oversized or credential-
	// bearing message/cause must degrade to a fixed safe error rather than
	// leaking data or breaking consumers' parsers.
	if validationErr := contracts.ErrorObjectFieldsAreValid(obj.Code, obj.Message, obj.Details, obj.Cause); validationErr != nil {
		return model.ErrorObject{
			Schema:  model.ErrorSchema,
			OK:      false,
			Code:    string(apperrors.E9001),
			Message: "internal error envelope violated the contract",
			Details: map[string]any{},
		}
	}
	return obj
}

func writeFailure(stdout, stderr io.Writer, asJSON bool, err error) {
	// Check the raw error BEFORE errorObject(err) contract validation: if an
	// E7006 occurred after writing partial JSON to stdout, errorObject(err)
	// degrading an oversized/credential-bearing cause into E9001 must NOT
	// strip stdout_write_started and trigger a second stdout JSON write.
	rawTyped := apperrors.From(err)
	if rawTyped.Code == apperrors.E7006 && rawTyped.Details != nil && rawTyped.Details["stdout_write_started"] == true {
		_, _ = fmt.Fprintf(stderr, "error: %s: %s\n", rawTyped.Code, rawTyped.Message)
		return
	}
	obj := errorObject(err)
	if asJSON {
		if writeErr := encodeJSON(stdout, obj); writeErr != nil {
			if !errors.Is(writeErr, errBrokenPipe) && !output.IsBrokenPipe(writeErr) {
				_, _ = fmt.Fprintln(stderr, "error: OMF-E7006: stdout JSON write failed")
			}
		}
		return
	}
	if obj.Cause != "" {
		_, _ = fmt.Fprintf(stderr, "error: %s: %s (cause: %s)\n", obj.Code, obj.Message, obj.Cause)
	} else {
		_, _ = fmt.Fprintf(stderr, "error: %s: %s\n", obj.Code, obj.Message)
	}
	writeHumanErrorDetails(stderr, obj.Details)
}

func writeHumanErrorDetails(stderr io.Writer, details map[string]any) {
	if len(details) == 0 {
		return
	}
	if rawList, ok := details["installations"]; ok {
		switch items := rawList.(type) {
		case []installationChoice:
			if len(items) > 0 {
				_, _ = fmt.Fprintln(stderr, "available FFmpeg installations:")
				for idx, item := range items {
					_, _ = fmt.Fprintf(stderr, "  %d. %s  %s  %s  %s\n",
						idx+1, item.ID, emptyAs(item.Version, "-"), item.Status, emptyAs(item.FFmpeg, item.RootDir))
				}
			}
		case []map[string]any:
			if len(items) > 0 {
				_, _ = fmt.Fprintln(stderr, "available FFmpeg installations:")
				for idx, item := range items {
					id, _ := item["id"].(string)
					ver, _ := item["version"].(string)
					st, _ := item["status"].(string)
					ff, _ := item["ffmpeg"].(string)
					_, _ = fmt.Fprintf(stderr, "  %d. %s  %s  %s  %s\n",
						idx+1, id, emptyAs(ver, "-"), st, ff)
				}
			}
		}
	}
	if hint, ok := details["hint"].(string); ok && hint != "" {
		_, _ = fmt.Fprintf(stderr, "hint: %s\n", hint)
	}
	if examples, ok := details["examples"].([]string); ok && len(examples) > 0 {
		for _, ex := range examples {
			_, _ = fmt.Fprintf(stderr, "  %s\n", ex)
		}
	}
}
