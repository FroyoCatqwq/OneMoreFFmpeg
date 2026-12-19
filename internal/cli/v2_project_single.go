package cli

import (
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func whereItemDefaults(whereKey string) map[string]any {
	if guide, ok := contractv2.WhereFieldGuide(whereKey); ok {
		return guide.Schema
	}
	return nil
}

// evalDocumentFallback evaluates a document-level --where expression against the
// projected JSON representation of doc at detail when item-level compilation did not apply.
func evalDocumentFallback(
	doc any,
	detail contractv2.DetailLevel,
	where *contractv2.DynamicWhere,
	itemEnv map[string]any,
	itemCompileErr error,
) (any, error) {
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
		return contractv2.NullJSONData, nil
	}
	return doc, nil
}

func wrapItemWhereErr(err error, detail contractv2.DetailLevel, itemEnv map[string]any) error {
	if err == nil {
		return nil
	}
	return &contractv2.WhereError{
		Err:  err,
		Hint: contractv2.BuildDynamicWhereHint(detail, itemEnv, nil),
	}
}

func projectSingleDataV2(
	command string,
	whereKey string,
	data any,
	detail contractv2.DetailLevel,
	where *contractv2.DynamicWhere,
	limit int,
	cursor string,
) (string, any, string, error) {
	itemDefaults := whereItemDefaults(whereKey)

	switch typed := data.(type) {
	case model.VersionData:
		view := contractv2.ProjectVersion(typed, detail)
		if where != nil {
			doc, docErr := evalDocumentFallback(view, detail, where, nil, nil)
			return contractv2.SchemaVersion, doc, "", docErr
		}
		return contractv2.SchemaVersion, view, "", nil

	case model.DetectData:
		view := contractv2.ProjectDetect(typed, detail)
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Installations, detail, contractv2.ProjectInstallation, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, detail, where, itemEnv, err)
				return contractv2.SchemaDetect, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			view.Installations = items
			view.Count = len(items)
			view.Found = len(items) > 0
			return contractv2.SchemaDetect, view, nextCursor, nil
		}
		if limit > 0 || cursor != "" {
			items, nextCursor, _, err := contractv2.FilterAndPaginate(
				typed.Installations, detail, contractv2.ProjectInstallation, nil, limit, cursor,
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
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.GPUs, detail, contractv2.ProjectGPU, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, detail, where, itemEnv, err)
				return contractv2.SchemaHardware, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			view.GPUs = items
			return contractv2.SchemaHardware, view, nextCursor, nil
		}
		if limit > 0 || cursor != "" {
			items, nextCursor, _, err := contractv2.FilterAndPaginate(
				typed.GPUs, detail, contractv2.ProjectGPU, nil, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			view.GPUs = items
			return contractv2.SchemaHardware, view, nextCursor, nil
		}
		return contractv2.SchemaHardware, view, "", nil

	case model.CapabilityListData:
		if where != nil {
			baseView, _, viewErr := contractv2.ProjectCapabilityList(typed, detail, nil, 0, "")
			if viewErr != nil {
				return "", nil, "", viewErr
			}
			records := contractv2.ConvertCapabilityEntries(typed.Kind, typed.Entries)
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				records, detail, contractv2.ProjectCapability, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(baseView, detail, where, itemEnv, err)
				return contractv2.SchemaCapabilities, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			baseView.Items = items
			baseView.Count = len(items)
			return contractv2.SchemaCapabilities, baseView, nextCursor, nil
		}
		view, nextCursor, err := contractv2.ProjectCapabilityList(typed, detail, nil, limit, cursor)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaCapabilities, view, nextCursor, nil

	case model.PreflightData:
		view := contractv2.ProjectPreflight(typed, detail)
		if where != nil {
			if len(typed.FormatProbes) > 0 && len(typed.Checks) == 0 {
				probes, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
					typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, itemDefaults, where, limit, cursor,
				)
				if !compiled {
					doc, docErr := evalDocumentFallback(view, detail, where, itemEnv, err)
					return contractv2.SchemaPreflight, doc, "", docErr
				}
				if err != nil {
					return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
				}
				view.FormatProbes = probes
				return contractv2.SchemaPreflight, view, nextCursor, nil
			}
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Checks, detail, contractv2.ProjectPreflightCheck, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, detail, where, itemEnv, err)
				return contractv2.SchemaPreflight, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			view.Checks = items
			if len(typed.FormatProbes) > 0 {
				probes, _, _, probeCompiled, probeEnv, probeErr := contractv2.FilterDynamicSlice(
					typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, itemDefaults, where, limit, cursor,
				)
				if probeCompiled && probeErr != nil {
					return "", nil, "", wrapItemWhereErr(probeErr, detail, probeEnv)
				}
				if probeCompiled {
					view.FormatProbes = probes
				}
			}
			return contractv2.SchemaPreflight, view, nextCursor, nil
		}
		if limit > 0 || cursor != "" {
			if len(typed.FormatProbes) > 0 && len(typed.Checks) == 0 {
				probes, nextCursor, _, err := contractv2.FilterAndPaginate(
					typed.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, nil, limit, cursor,
				)
				if err != nil {
					return "", nil, "", err
				}
				view.FormatProbes = probes
				return contractv2.SchemaPreflight, view, nextCursor, nil
			}
			items, nextCursor, _, err := contractv2.FilterAndPaginate(
				typed.Checks, detail, contractv2.ProjectPreflightCheck, nil, limit, cursor,
			)
			if err != nil {
				return "", nil, "", err
			}
			view.Checks = items
			return contractv2.SchemaPreflight, view, nextCursor, nil
		}
		return contractv2.SchemaPreflight, view, "", nil

	case model.DoctorData:
		view := contractv2.ProjectDoctor(typed, detail)
		if where != nil {
			indices, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicIndices(
				typed.Checks, detail, contractv2.ProjectCheck, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, detail, where, itemEnv, err)
				return contractv2.SchemaDoctor, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			checks := make([]model.Check, 0, len(indices))
			for _, idx := range indices {
				checks = append(checks, typed.Checks[idx])
			}
			view.Checks = checks
			view.CheckCount = len(checks)
			return contractv2.SchemaDoctor, view, nextCursor, nil
		}
		if limit > 0 || cursor != "" {
			indices, nextCursor, _, err := contractv2.FilterSliceIndices(
				typed.Checks, contractv2.ProjectCheck, nil, limit, cursor,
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
		if where != nil {
			indices, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicIndices(
				typed.Checks, detail, contractv2.ProjectCheck, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, detail, where, itemEnv, err)
				return contractv2.SchemaValidate, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			checks := make([]model.Check, 0, len(indices))
			for _, idx := range indices {
				checks = append(checks, typed.Checks[idx])
			}
			view.Checks = checks
			view.CheckCount = len(checks)
			return contractv2.SchemaValidate, view, nextCursor, nil
		}
		if limit > 0 || cursor != "" {
			indices, nextCursor, _, err := contractv2.FilterSliceIndices(
				typed.Checks, contractv2.ProjectCheck, nil, limit, cursor,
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
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Providers, detail, contractv2.ProjectProviderSummary, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				baseItems, _, _, _ := contractv2.FilterAndPaginate(typed.Providers, detail, contractv2.ProjectProviderSummary, nil, 0, "")
				baseView := contractv2.ProviderListView{Count: len(baseItems), Providers: baseItems}
				doc, docErr := evalDocumentFallback(baseView, detail, where, itemEnv, err)
				return contractv2.SchemaProvider, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			return contractv2.SchemaProvider, contractv2.ProviderListView{Count: len(items), Providers: items}, nextCursor, nil
		}
		items, nextCursor, _, err := contractv2.FilterAndPaginate(
			typed.Providers, detail, contractv2.ProjectProviderSummary, nil, limit, cursor,
		)
		if err != nil {
			return "", nil, "", err
		}
		return contractv2.SchemaProvider, contractv2.ProviderListView{Count: len(items), Providers: items}, nextCursor, nil

	case model.ProviderAddData:
		view := contractv2.ProjectProviderAdd(typed, detail)
		if where != nil {
			doc, docErr := evalDocumentFallback(view, detail, where, nil, nil)
			return contractv2.SchemaProvider, doc, "", docErr
		}
		return contractv2.SchemaProvider, view, "", nil

	case model.EnvStatusData:
		view := contractv2.ProjectEnvStatus(typed, detail)
		if where != nil {
			doc, docErr := evalDocumentFallback(view, detail, where, nil, nil)
			return contractv2.SchemaEnv, doc, "", docErr
		}
		return contractv2.SchemaEnv, view, "", nil

	case model.EnvSetData:
		view := contractv2.ProjectEnvSet(typed, detail)
		if where != nil {
			doc, docErr := evalDocumentFallback(view, detail, where, nil, nil)
			return contractv2.SchemaEnv, doc, "", docErr
		}
		return contractv2.SchemaEnv, view, "", nil

	case model.JournalListData:
		view := contractv2.ProjectJournalList(typed, detail)
		if where != nil {
			indices, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicIndices(
				typed.Records, detail, contractv2.ProjectJournalEntry, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, detail, where, itemEnv, err)
				return contractv2.SchemaJournal, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			records := make([]model.JournalEntry, 0, len(indices))
			for _, idx := range indices {
				records = append(records, typed.Records[idx])
			}
			view.Records = records
			view.Count = len(records)
			return contractv2.SchemaJournal, view, nextCursor, nil
		}
		if limit > 0 || cursor != "" {
			indices, nextCursor, _, err := contractv2.FilterSliceIndices(
				typed.Records, contractv2.ProjectJournalEntry, nil, limit, cursor,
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
		if where != nil {
			items, nextCursor, _, compiled, itemEnv, err := contractv2.FilterDynamicSlice(
				typed.Results, detail, contractv2.ProjectCheckArgsResult, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, detail, where, itemEnv, err)
				return contractv2.SchemaCapabilities, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", wrapItemWhereErr(err, detail, itemEnv)
			}
			view.Results = items
			view.Total = len(items)
			return contractv2.SchemaCapabilities, view, nextCursor, nil
		}
		if limit > 0 || cursor != "" {
			items, nextCursor, _, err := contractv2.FilterAndPaginate(
				typed.Results, detail, contractv2.ProjectCheckArgsResult, nil, limit, cursor,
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
		view := contractv2.ProjectUpdate(typed, detail)
		if where != nil {
			doc, docErr := evalDocumentFallback(view, detail, where, nil, nil)
			return contractv2.SchemaUpdate, doc, "", docErr
		}
		return contractv2.SchemaUpdate, view, "", nil

	default:
		schema := schemaForCommandV2(command)
		if where != nil {
			doc, docErr := evalDocumentFallback(data, detail, where, nil, nil)
			return schema, doc, "", docErr
		}
		return schema, data, "", nil
	}
}
