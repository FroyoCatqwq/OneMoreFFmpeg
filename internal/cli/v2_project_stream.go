package cli

import (
	"encoding/json/jsontext"
	"iter"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func evalStreamDocumentFallback(
	doc any,
	detail contractv2.DetailLevel,
	where *contractv2.DynamicWhere,
	itemEnv map[string]any,
	itemCompileErr error,
) ([]any, error) {
	matched, compiled, docEnv, docErr := where.EvalDocument(doc)
	if !compiled {
		baseErr := docErr
		if itemCompileErr != nil {
			baseErr = itemCompileErr
		}
		return nil, &contractv2.WhereError{
			Err:  baseErr,
			Hint: contractv2.BuildDynamicWhereHint(detail, itemEnv, docEnv),
		}
	}
	if docErr != nil {
		return nil, &contractv2.WhereError{
			Err:  docErr,
			Hint: contractv2.BuildDynamicWhereHint(detail, itemEnv, docEnv),
		}
	}
	if !matched {
		return []any{}, nil
	}
	return []any{doc}, nil
}

func isNullJSONData(v any) bool {
	raw, ok := v.(jsontext.Value)
	return ok && string(raw) == string(contractv2.NullJSONData)
}

func projectStreamItemsV2(
	command string,
	whereKey string,
	data any,
	detail contractv2.DetailLevel,
	where *contractv2.DynamicWhere,
	limit int,
	cursor string,
) (string, []any, string, error) {
	itemDefaults := whereItemDefaults(whereKey)

	switch typed := data.(type) {
	case model.CapabilityListData:
		records := contractv2.ConvertCapabilityEntries(typed.Kind, typed.Entries)
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				records, detail, contractv2.ProjectCapability, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				baseView, _, viewErr := contractv2.ProjectCapabilityList(typed, detail, nil, 0, "")
				if viewErr != nil {
					return "", nil, "", viewErr
				}
				docItems, docErr := evalStreamDocumentFallback(baseView, detail, where, itemEnv, err)
				return contractv2.SchemaCapabilities, docItems, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			return contractv2.SchemaCapabilities, toAnySlice(items), nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			records, detail, contractv2.ProjectCapability, nil, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaCapabilities, toAnySlice(items), nextCursor, nil

	case model.DetectData:
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Installations, detail, contractv2.ProjectInstallation, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				docItems, docErr := evalStreamDocumentFallback(contractv2.ProjectDetect(typed, detail), detail, where, itemEnv, err)
				return contractv2.SchemaDetect, docItems, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			return contractv2.SchemaDetect, toAnySlice(items), nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Installations, detail, contractv2.ProjectInstallation, nil, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaDetect, toAnySlice(items), nextCursor, nil

	case model.HardwareData:
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.GPUs, detail, contractv2.ProjectGPU, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				docItems, docErr := evalStreamDocumentFallback(contractv2.ProjectHardware(typed, detail), detail, where, itemEnv, err)
				return contractv2.SchemaHardware, docItems, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			return contractv2.SchemaHardware, toAnySlice(items), nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.GPUs, detail, contractv2.ProjectGPU, nil, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaHardware, toAnySlice(items), nextCursor, nil

	case model.PreflightData:
		if where != nil {
			if len(typed.FormatProbes) > 0 && len(typed.Checks) == 0 {
				probes, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
					typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, itemDefaults, where, limit, cursor,
				)
				if !compiled {
					docItems, docErr := evalStreamDocumentFallback(contractv2.ProjectPreflight(typed, detail), detail, where, itemEnv, err)
					return contractv2.SchemaPreflight, docItems, "", docErr
				}
				if err != nil {
					return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
				}
				return contractv2.SchemaPreflight, toAnySlice(probes), nextCursor, nil
			}
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Checks, detail, contractv2.ProjectPreflightCheck, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				docItems, docErr := evalStreamDocumentFallback(contractv2.ProjectPreflight(typed, detail), detail, where, itemEnv, err)
				return contractv2.SchemaPreflight, docItems, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			out := toAnySlice(items)
			if len(typed.FormatProbes) > 0 {
				probes, _, _, probeCompiled, probeEnv, probeErr := contractv2.FilterDynamicSlice(
					typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, itemDefaults, where, 0, "",
				)
				if probeCompiled && probeErr != nil {
					return "", nil, "", wrapItemWhereErr(probeErr, detail, probeEnv)
				}
				if probeCompiled {
					out = append(out, toAnySlice(probes)...)
				}
			}
			return contractv2.SchemaPreflight, out, nextCursor, nil
		}
		if len(typed.FormatProbes) > 0 && len(typed.Checks) == 0 {
			probes, nextCursor, _, err := contractv2.FilterAndPaginate(
				typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, nil, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			return contractv2.SchemaPreflight, toAnySlice(probes), nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Checks, detail, contractv2.ProjectPreflightCheck, nil, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		out := toAnySlice(items)
		if len(typed.FormatProbes) > 0 {
			probes, _, _, err := contractv2.FilterAndPaginate(
				typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, nil, 0, "",
			)
			if err != nil {
				return "", nil, "", err
			}
			out = append(out, toAnySlice(probes)...)
		}
		return contractv2.SchemaPreflight, out, nextCursor, nil

	case model.ProviderListData:
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Providers, detail, contractv2.ProjectProviderSummary, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				baseItems, _, _, _ := contractv2.FilterAndPaginate(typed.Providers, detail, contractv2.ProjectProviderSummary, nil, 0, "")
				baseView := contractv2.ProviderListView{Count: len(baseItems), Providers: baseItems}
				docItems, docErr := evalStreamDocumentFallback(baseView, detail, where, itemEnv, err)
				return contractv2.SchemaProvider, docItems, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			return contractv2.SchemaProvider, toAnySlice(items), nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Providers, detail, contractv2.ProjectProviderSummary, nil, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaProvider, toAnySlice(items), nextCursor, nil

	case model.JournalListData:
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Records, detail, contractv2.ProjectJournalEntry, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				docItems, docErr := evalStreamDocumentFallback(contractv2.ProjectJournalList(typed, detail), detail, where, itemEnv, err)
				return contractv2.SchemaJournal, docItems, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			return contractv2.SchemaJournal, toAnySlice(items), nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Records, detail, contractv2.ProjectJournalEntry, nil, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaJournal, toAnySlice(items), nextCursor, nil

	case model.CapabilityCheckArgsData:
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Results, detail, contractv2.ProjectCheckArgsResult, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				docItems, docErr := evalStreamDocumentFallback(contractv2.ProjectCapabilityCheckArgs(typed, detail), detail, where, itemEnv, err)
				return contractv2.SchemaCapabilities, docItems, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			return contractv2.SchemaCapabilities, toAnySlice(items), nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Results, detail, contractv2.ProjectCheckArgsResult, nil, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaCapabilities, toAnySlice(items), nextCursor, nil

	case model.DoctorData:
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Checks, detail, contractv2.ProjectCheck, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				docItems, docErr := evalStreamDocumentFallback(contractv2.ProjectDoctor(typed, detail), detail, where, itemEnv, err)
				return contractv2.SchemaDoctor, docItems, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			return contractv2.SchemaDoctor, toAnySlice(items), nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Checks, detail, contractv2.ProjectCheck, nil, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaDoctor, toAnySlice(items), nextCursor, nil

	case model.ValidateData:
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Checks, detail, contractv2.ProjectCheck, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				docItems, docErr := evalStreamDocumentFallback(contractv2.ProjectValidate(typed, detail), detail, where, itemEnv, err)
				return contractv2.SchemaValidate, docItems, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			return contractv2.SchemaValidate, toAnySlice(items), nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Checks, detail, contractv2.ProjectCheck, nil, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaValidate, toAnySlice(items), nextCursor, nil

	default:
		schema, projected, nextCursor, err := projectSingleDataV2(command, whereKey, data, detail, where, limit, cursor)
		if err != nil {
			return "", nil, "", err
		}
		if isNullJSONData(projected) {
			return schema, []any{}, nextCursor, nil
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
