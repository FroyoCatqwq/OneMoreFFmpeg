package contractv2

import (
	"encoding/json/jsontext"
	"iter"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func evalStreamDocumentFallback(
	doc any,
	detail DetailLevel,
	where *DynamicWhere,
	itemEnv map[string]any,
	itemCompileErr error,
) ([]any, error) {
	matched, compiled, docEnv, docErr := where.EvalDocument(doc)
	if !compiled {
		baseErr := docErr
		if itemCompileErr != nil {
			baseErr = itemCompileErr
		}
		return nil, &WhereError{
			Err:  baseErr,
			Hint: BuildDynamicWhereHint(detail, itemEnv, docEnv),
		}
	}
	if docErr != nil {
		return nil, &WhereError{
			Err:  docErr,
			Hint: BuildDynamicWhereHint(detail, itemEnv, docEnv),
		}
	}
	if !matched {
		return []any{}, nil
	}
	return []any{doc}, nil
}

func isNullJSONData(v any) bool {
	raw, ok := v.(jsontext.Value)
	return ok && string(raw) == string(NullJSONData)
}

func projectStreamSlice[In, Out any](
	schema string,
	rawItems []In,
	projector func(In, DetailLevel) Out,
	q ProjectionQuery,
	fallbackDoc func() (any, error),
) (string, []any, string, error) {
	if q.Where != nil {
		items, nextCursor, _, compiled, itemEnv, err := FilterDynamicSlice(
			rawItems, q.Detail, projector, q.ItemDefaults, q.Where, q.Limit, q.Cursor,
		)
		if !compiled {
			doc, docErr := fallbackDoc()
			if docErr != nil {
				return "", nil, "", docErr
			}
			docItems, evalErr := evalStreamDocumentFallback(doc, q.Detail, q.Where, itemEnv, err)
			return schema, docItems, "", evalErr
		}
		if err != nil {
			return "", nil, "", wrapItemWhereErr(err, q.Detail, itemEnv)
		}
		return schema, toAnySlice(items), nextCursor, nil
	}
	items, nextCursor, _, err := FilterAndPaginate(rawItems, q.Detail, projector, nil, q.Limit, q.Cursor)
	if err != nil {
		return "", nil, "", err
	}
	return schema, toAnySlice(items), nextCursor, nil
}

func projectPreflightStream(typed model.PreflightData, q ProjectionQuery) (string, []any, string, error) {
	fallbackDoc := func() (any, error) { return ProjectPreflight(typed, q.Detail), nil }
	if len(typed.FormatProbes) > 0 && len(typed.Checks) == 0 {
		return projectStreamSlice(SchemaPreflight, typed.FormatProbes, ProjectPreflightFormatProbe, q, fallbackDoc)
	}
	schema, out, nextCursor, err := projectStreamSlice(SchemaPreflight, typed.Checks, ProjectPreflightCheck, q, fallbackDoc)
	if err != nil || len(typed.FormatProbes) == 0 {
		return schema, out, nextCursor, err
	}
	if q.Where != nil {
		if len(out) == 1 {
			if _, isDoc := out[0].(PreflightView); isDoc {
				return schema, out, nextCursor, nil
			}
		}
		probes, _, _, probeCompiled, probeEnv, probeErr := FilterDynamicSlice(
			typed.FormatProbes, q.Detail, ProjectPreflightFormatProbe, q.ItemDefaults, q.Where, 0, "",
		)
		if probeCompiled && probeErr != nil {
			return "", nil, "", wrapItemWhereErr(probeErr, q.Detail, probeEnv)
		}
		if probeCompiled {
			out = append(out, toAnySlice(probes)...)
		}
		return schema, out, nextCursor, nil
	}
	probes, _, _, err := FilterAndPaginate(typed.FormatProbes, q.Detail, ProjectPreflightFormatProbe, nil, 0, "")
	if err != nil {
		return "", nil, "", err
	}
	return schema, append(out, toAnySlice(probes)...), nextCursor, nil
}

// ProjectStreamItems projects, filters, and paginates a domain payload into
// stream item records for NDJSON / CBOR-Seq framing.
func ProjectStreamItems(
	command string,
	whereKey string,
	data any,
	detail DetailLevel,
	where *DynamicWhere,
	limit int,
	cursor string,
) (string, []any, string, error) {
	q := ProjectionQuery{
		Detail:       detail,
		Where:        where,
		ItemDefaults: whereItemDefaults(whereKey),
		Limit:        limit,
		Cursor:       cursor,
	}

	switch typed := data.(type) {
	case model.CapabilityListData:
		records := ConvertCapabilityEntries(typed.Kind, typed.Entries)
		return projectStreamSlice(SchemaCapabilities, records, ProjectCapability, q, func() (any, error) {
			view, _, err := ProjectCapabilityList(typed, detail, nil, 0, "")
			return view, err
		})
	case model.DetectData:
		return projectStreamSlice(SchemaDetect, typed.Installations, ProjectInstallation, q, func() (any, error) {
			return ProjectDetect(typed, detail), nil
		})
	case model.HardwareData:
		return projectStreamSlice(SchemaHardware, typed.GPUs, ProjectGPU, q, func() (any, error) {
			return ProjectHardware(typed, detail), nil
		})
	case model.PreflightData:
		return projectPreflightStream(typed, q)
	case model.ProviderListData:
		return projectStreamSlice(SchemaProvider, typed.Providers, ProjectProviderSummary, q, func() (any, error) {
			baseItems, _, _, err := FilterAndPaginate(typed.Providers, detail, ProjectProviderSummary, nil, 0, "")
			return ProviderListView{Count: len(baseItems), Providers: baseItems}, err
		})
	case model.JournalListData:
		return projectStreamSlice(SchemaJournal, typed.Records, ProjectJournalEntry, q, func() (any, error) {
			return ProjectJournalList(typed, detail), nil
		})
	case model.CapabilityCheckArgsData:
		return projectStreamSlice(SchemaCapabilities, typed.Results, ProjectCheckArgsResult, q, func() (any, error) {
			return ProjectCapabilityCheckArgs(typed, detail), nil
		})
	case model.DoctorData:
		return projectStreamSlice(SchemaDoctor, typed.Checks, ProjectCheck, q, func() (any, error) {
			return ProjectDoctor(typed, detail), nil
		})
	case model.ValidateData:
		return projectStreamSlice(SchemaValidate, typed.Checks, ProjectCheck, q, func() (any, error) {
			return ProjectValidate(typed, detail), nil
		})
	default:
		schema, projected, nextCursor, err := ProjectSingleData(command, whereKey, data, detail, where, limit, cursor)
		if err != nil {
			return "", nil, "", err
		}
		if isNullJSONData(projected) {
			return schema, []any{}, nextCursor, nil
		}
		return schema, []any{projected}, nextCursor, nil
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
