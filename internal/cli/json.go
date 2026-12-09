package cli

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
)

func wantsJSON(args []string) bool {
	value := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if takesValue[arg] {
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
		if takesValue[arg] {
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

func encodeJSON(w io.Writer, value any) error {
	// JSON encoding is owned by internal/output; the CLI never depends on a
	// serialization library directly.
	payload, err := output.EncodeJSON(value)
	if err != nil {
		return apperrors.New(apperrors.E7006, "stdout JSON serialization failed").WithCause(err.Error())
	}
	if _, err := w.Write(payload); err != nil {
		// Mark this specific error so writeFailure does not attempt a second
		// stdout write (which would mix a partial object with an error object).
		return apperrors.New(apperrors.E7006, "stdout JSON write failed").WithCause(err.Error()).
			WithDetails(map[string]any{"stdout_write_started": true})
	}
	return nil
}

func writeResult(cmd *urfave.Command, command string, data any, human string) error {
	// Validate the contracted (command, data.schema) pair before anything is
	// written so a regression can never leak an unparseable/off-contract payload.
	if err := contracts.ValidateCommandData(command, data); err != nil {
		return err
	}
	if err := contracts.ValidateDataFields(data); err != nil {
		return err
	}
	if !jsonEnabled(cmd) {
		if _, err := fmt.Fprint(writerFor(cmd), human); err != nil {
			return apperrors.New(apperrors.E7006, "stdout write failed").WithCause(err.Error())
		}
		return nil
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
			_, _ = fmt.Fprintln(stderr, "error: OMF-E7006: stdout JSON write failed")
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
