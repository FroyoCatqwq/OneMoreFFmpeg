package contractv2

import (
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// ProjectionQuery configures detail projection, --where filtering, and cursor pagination.
type ProjectionQuery struct {
	Detail       DetailLevel
	Where        *DynamicWhere
	ItemDefaults map[string]any
	Limit        int
	Cursor       string
}

func whereItemDefaults(whereKey string) map[string]any {
	if guide, ok := WhereFieldGuide(whereKey); ok {
		return guide.Schema
	}
	return nil
}

func evalDocumentFallback(
	doc any,
	detail DetailLevel,
	where *DynamicWhere,
	itemEnv map[string]any,
	itemCompileErr error,
) (any, error) {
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
		return NullJSONData, nil
	}
	return doc, nil
}

func wrapItemWhereErr(err error, detail DetailLevel, itemEnv map[string]any) error {
	if err == nil {
		return nil
	}
	return &WhereError{
		Err:  err,
		Hint: BuildDynamicWhereHint(detail, itemEnv, nil),
	}
}

func projectDocOnlySingle(schema string, view any, q ProjectionQuery) (string, any, string, error) {
	if q.Where != nil {
		doc, docErr := evalDocumentFallback(view, q.Detail, q.Where, nil, nil)
		return schema, doc, "", docErr
	}
	return schema, view, "", nil
}

func projectSliceSingle[In, Out any](
	schema string,
	rawItems []In,
	projector func(In, DetailLevel) Out,
	q ProjectionQuery,
	fallbackDoc func() (any, error),
	buildView func([]Out, int) any,
) (string, any, string, error) {
	if q.Where != nil {
		items, nextCursor, totalMatched, compiled, itemEnv, err := FilterDynamicSlice(
			rawItems, q.Detail, projector, q.ItemDefaults, q.Where, q.Limit, q.Cursor,
		)
		if !compiled {
			baseDoc, baseErr := fallbackDoc()
			if baseErr != nil {
				return "", nil, "", baseErr
			}
			doc, docErr := evalDocumentFallback(baseDoc, q.Detail, q.Where, itemEnv, err)
			return schema, doc, "", docErr
		}
		if err != nil {
			return "", nil, "", wrapItemWhereErr(err, q.Detail, itemEnv)
		}
		return schema, buildView(items, totalMatched), nextCursor, nil
	}
	if q.Limit > 0 || q.Cursor != "" {
		items, nextCursor, totalMatched, err := FilterAndPaginate(rawItems, q.Detail, projector, nil, q.Limit, q.Cursor)
		if err != nil {
			return "", nil, "", err
		}
		return schema, buildView(items, totalMatched), nextCursor, nil
	}
	baseDoc, baseErr := fallbackDoc()
	return schema, baseDoc, "", baseErr
}

func projectIndicesSingle[In, Out any](
	schema string,
	rawItems []In,
	projector func(In, DetailLevel) Out,
	q ProjectionQuery,
	baseDoc any,
	buildView func([]In) any,
) (string, any, string, error) {
	selectByIndices := func(indices []int) []In {
		selected := make([]In, 0, len(indices))
		for _, idx := range indices {
			selected = append(selected, rawItems[idx])
		}
		return selected
	}
	if q.Where != nil {
		indices, nextCursor, _, compiled, itemEnv, err := FilterDynamicIndices(
			rawItems, q.Detail, projector, q.ItemDefaults, q.Where, q.Limit, q.Cursor,
		)
		if !compiled {
			doc, docErr := evalDocumentFallback(baseDoc, q.Detail, q.Where, itemEnv, err)
			return schema, doc, "", docErr
		}
		if err != nil {
			return "", nil, "", wrapItemWhereErr(err, q.Detail, itemEnv)
		}
		return schema, buildView(selectByIndices(indices)), nextCursor, nil
	}
	if q.Limit > 0 || q.Cursor != "" {
		indices, nextCursor, _, err := FilterSliceIndices(rawItems, projector, nil, q.Limit, q.Cursor)
		if err != nil {
			return "", nil, "", err
		}
		return schema, buildView(selectByIndices(indices)), nextCursor, nil
	}
	return schema, baseDoc, "", nil
}

func projectPreflightSingle(typed model.PreflightData, q ProjectionQuery) (string, any, string, error) {
	view := ProjectPreflight(typed, q.Detail)
	if len(typed.FormatProbes) > 0 && len(typed.Checks) == 0 {
		return projectSliceSingle(
			SchemaPreflight, typed.FormatProbes, ProjectPreflightFormatProbe, q,
			func() (any, error) { return view, nil },
			func(probes []PreflightFormatProbeView, _ int) any {
				v := view
				v.FormatProbes = probes
				return v
			},
		)
	}
	schema, projected, nextCursor, err := projectSliceSingle(
		SchemaPreflight, typed.Checks, ProjectPreflightCheck, q,
		func() (any, error) { return view, nil },
		func(checks []PreflightCheckView, _ int) any {
			v := view
			v.Checks = checks
			return v
		},
	)
	if err != nil || q.Where == nil || len(typed.FormatProbes) == 0 {
		return schema, projected, nextCursor, err
	}
	pfView, ok := projected.(PreflightView)
	if !ok {
		return schema, projected, nextCursor, nil
	}
	probes, _, _, probeCompiled, probeEnv, probeErr := FilterDynamicSlice(
		typed.FormatProbes, q.Detail, ProjectPreflightFormatProbe, q.ItemDefaults, q.Where, q.Limit, q.Cursor,
	)
	if probeCompiled && probeErr != nil {
		return "", nil, "", wrapItemWhereErr(probeErr, q.Detail, probeEnv)
	}
	if probeCompiled {
		pfView.FormatProbes = probes
	}
	return schema, pfView, nextCursor, nil
}

func projectCheckArgsSingle(typed model.CapabilityCheckArgsData, q ProjectionQuery) (string, any, string, error) {
	view := ProjectCapabilityCheckArgs(typed, q.Detail)
	if q.Where != nil {
		matched, _, totalMatched, compiled, itemEnv, err := FilterDynamicSlice(
			typed.Results, q.Detail, ProjectCheckArgsResult, q.ItemDefaults, q.Where, 0, "",
		)
		if !compiled {
			doc, docErr := evalDocumentFallback(view, q.Detail, q.Where, itemEnv, err)
			return SchemaCapabilities, doc, "", docErr
		}
		if err != nil {
			return "", nil, "", wrapItemWhereErr(err, q.Detail, itemEnv)
		}
		validCount := 0
		for _, r := range matched {
			if r.Valid {
				validCount++
			}
		}
		paged, nextCursor, pageErr := paginateSlice(matched, q.Limit, q.Cursor)
		if pageErr != nil {
			return "", nil, "", pageErr
		}
		v := view
		v.Results = paged
		v.Total = totalMatched
		v.Valid = validCount
		v.Invalid = totalMatched - validCount
		v.NextCursor = nextCursor
		return SchemaCapabilities, v, nextCursor, nil
	}
	if q.Limit > 0 || q.Cursor != "" {
		items, nextCursor, totalMatched, err := FilterAndPaginate(
			typed.Results, q.Detail, ProjectCheckArgsResult, nil, q.Limit, q.Cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		v := view
		v.Results = items
		v.Total = totalMatched
		v.NextCursor = nextCursor
		return SchemaCapabilities, v, nextCursor, nil
	}
	return SchemaCapabilities, view, "", nil
}

// ProjectSingleData projects, filters, and paginates a domain model payload into
// a Data Contract v2 single-envelope view. Shared by CLI, RPC, Connect-RPC, and MCP.
func ProjectSingleData(
	command string,
	whereKey string,
	data any,
	detail DetailLevel,
	where *DynamicWhere,
	limit int,
	cursor string,
) (string, any, string, error) {
	q := ProjectionQuery{
		Detail:       detail,
		Where:        where,
		ItemDefaults: whereItemDefaults(whereKey),
		Limit:        limit,
		Cursor:       cursor,
	}

	switch typed := data.(type) {
	case model.VersionData:
		return projectDocOnlySingle(SchemaVersion, ProjectVersion(typed, detail), q)

	case model.DetectData:
		view := ProjectDetect(typed, detail)
		return projectSliceSingle(SchemaDetect, typed.Installations, ProjectInstallation, q,
			func() (any, error) { return view, nil },
			func(items []InstallationView, _ int) any {
				v := view
				v.Installations = items
				v.Count = len(items)
				v.Found = len(items) > 0
				return v
			},
		)

	case model.HardwareData:
		view := ProjectHardware(typed, detail)
		return projectSliceSingle(SchemaHardware, typed.GPUs, ProjectGPU, q,
			func() (any, error) { return view, nil },
			func(items []GPUView, _ int) any {
				v := view
				v.GPUs = items
				return v
			},
		)

	case model.CapabilityListData:
		if where == nil {
			view, nextCursor, err := ProjectCapabilityList(typed, detail, nil, limit, cursor)
			if err != nil {
				return "", nil, "", err
			}
			return SchemaCapabilities, view, nextCursor, nil
		}
		baseView, _, viewErr := ProjectCapabilityList(typed, detail, nil, 0, "")
		if viewErr != nil {
			return "", nil, "", viewErr
		}
		records := ConvertCapabilityEntries(typed.Kind, typed.Entries)
		schema, projected, nextCursor, err := projectSliceSingle(SchemaCapabilities, records, ProjectCapability, q,
			func() (any, error) { return baseView, nil },
			func(items []CapabilityView, totalMatched int) any {
				v := baseView
				v.Items = items
				v.Count = len(items)
				v.Total = totalMatched
				v.TotalUnfiltered = capabilityListUnfilteredTotal(typed, totalMatched, true)
				return v
			},
		)
		if err == nil && nextCursor != "" {
			if lv, ok := projected.(CapabilityListView); ok {
				lv.NextCursor = nextCursor
				projected = lv
			}
		}
		return schema, projected, nextCursor, err

	case model.PreflightData:
		return projectPreflightSingle(typed, q)

	case model.DoctorData:
		view := ProjectDoctor(typed, detail)
		return projectIndicesSingle(SchemaDoctor, typed.Checks, ProjectCheck, q, view,
			func(checks []model.Check) any {
				v := view
				v.Checks = checks
				v.CheckCount = len(checks)
				return v
			},
		)

	case model.ValidateData:
		view := ProjectValidate(typed, detail)
		return projectIndicesSingle(SchemaValidate, typed.Checks, ProjectCheck, q, view,
			func(checks []model.Check) any {
				v := view
				v.Checks = checks
				v.CheckCount = len(checks)
				return v
			},
		)

	case model.ProviderListData:
		return projectSliceSingle(SchemaProvider, typed.Providers, ProjectProviderSummary, q,
			func() (any, error) {
				baseItems, _, _, err := FilterAndPaginate(typed.Providers, detail, ProjectProviderSummary, nil, 0, "")
				return ProviderListView{Count: len(baseItems), Providers: baseItems}, err
			},
			func(items []ProviderSummaryView, _ int) any {
				return ProviderListView{Count: len(items), Providers: items}
			},
		)

	case model.ProviderAddData:
		return projectDocOnlySingle(SchemaProvider, ProjectProviderAdd(typed, detail), q)

	case model.EnvStatusData:
		return projectDocOnlySingle(SchemaEnv, ProjectEnvStatus(typed, detail), q)

	case model.EnvSetData:
		return projectDocOnlySingle(SchemaEnv, ProjectEnvSet(typed, detail), q)

	case model.JournalListData:
		view := ProjectJournalList(typed, detail)
		return projectIndicesSingle(SchemaJournal, typed.Records, ProjectJournalEntry, q, view,
			func(records []model.JournalEntry) any {
				v := view
				v.Records = records
				v.Count = len(records)
				return v
			},
		)

	case model.CapabilityCheckArgsData:
		return projectCheckArgsSingle(typed, q)

	case model.CapabilityProfileData:
		return projectDocOnlySingle(SchemaCapabilities, ProjectCapabilityProfile(typed, detail), q)

	case model.UpdateData:
		return projectDocOnlySingle(SchemaUpdate, ProjectUpdate(typed, detail), q)

	default:
		return projectDocOnlySingle(SchemaForCommand(command), data, q)
	}
}
