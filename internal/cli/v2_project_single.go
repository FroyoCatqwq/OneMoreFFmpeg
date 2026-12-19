package cli

import (
	"fmt"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func whereItemDefaults(whereKey string) map[string]any {
	if guide, ok := contractv2.WhereFieldGuide(whereKey); ok {
		return guide.Schema
	}
	return nil
}

// evalDocumentFallback evaluates a document-level --where predicate against the
// full JSON representation of fullDoc when item-level compilation did not apply.
func evalDocumentFallback(fullDoc any, where *contractv2.DynamicWhere, itemCompileErr error) (any, error) {
	matched, compiled, docErr := where.EvalDocument(fullDoc)
	if !compiled {
		if itemCompileErr != nil {
			return nil, itemCompileErr
		}
		return nil, docErr
	}
	if docErr != nil {
		return nil, docErr
	}
	if !matched {
		return contractv2.NullJSONData, nil
	}
	return fullDoc, nil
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
		if where != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return contractv2.SchemaVersion, contractv2.ProjectVersion(typed, detail), "", nil

	case model.DetectData:
		view := contractv2.ProjectDetect(typed, detail)
		if where != nil {
			items, nextCursor, _, compiled, err := contractv2.FilterDynamicSlice(
				typed.Installations, contractv2.ProjectInstallation, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, where, err)
				return contractv2.SchemaDetect, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", err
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
			items, nextCursor, _, compiled, err := contractv2.FilterDynamicSlice(
				typed.GPUs, contractv2.ProjectGPU, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, where, err)
				return contractv2.SchemaHardware, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", err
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
			records := contractv2.ConvertCapabilityEntries(typed.Kind, typed.Entries)
			items, nextCursor, _, compiled, err := contractv2.FilterDynamicSlice(
				records, contractv2.ProjectCapability, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				fullView, _, viewErr := contractv2.ProjectCapabilityList(typed, contractv2.DetailFull, nil, 0, "")
				if viewErr != nil {
					return "", nil, "", viewErr
				}
				doc, docErr := evalDocumentFallback(fullView, where, err)
				return contractv2.SchemaCapabilities, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", err
			}
			cacheHit := typed.CacheHit
			view := contractv2.CapabilityListView{
				InstallationID: typed.InstallationID,
				Kind:           typed.Kind,
				Count:          len(items),
				Items:          items,
				DocsURL:        typed.DocsURL,
				CacheHit:       &cacheHit,
			}
			return contractv2.SchemaCapabilities, view, nextCursor, nil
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
				probes, nextCursor, _, compiled, err := contractv2.FilterDynamicSlice(
					typed.FormatProbes, contractv2.ProjectPreflightFormatProbe, itemDefaults, where, limit, cursor,
				)
				if !compiled {
					doc, docErr := evalDocumentFallback(view, where, err)
					return contractv2.SchemaPreflight, doc, "", docErr
				}
				if err != nil {
					return "", nil, "", err
				}
				view.FormatProbes = probes
				return contractv2.SchemaPreflight, view, nextCursor, nil
			}
			items, nextCursor, _, compiled, err := contractv2.FilterDynamicSlice(
				typed.Checks, contractv2.ProjectPreflightCheck, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, where, err)
				return contractv2.SchemaPreflight, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", err
			}
			view.Checks = items
			if len(typed.FormatProbes) > 0 {
				probes, _, _, probeCompiled, probeErr := contractv2.FilterDynamicSlice(
					typed.FormatProbes, contractv2.ProjectPreflightFormatProbe, itemDefaults, where, limit, cursor,
				)
				if probeCompiled && probeErr != nil {
					return "", nil, "", probeErr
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
			indices, nextCursor, _, compiled, err := contractv2.FilterDynamicIndices(
				typed.Checks, contractv2.ProjectCheck, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, where, err)
				return contractv2.SchemaDoctor, doc, "", docErr
			}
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
			indices, nextCursor, _, compiled, err := contractv2.FilterDynamicIndices(
				typed.Checks, contractv2.ProjectCheck, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, where, err)
				return contractv2.SchemaValidate, doc, "", docErr
			}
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
			items, nextCursor, _, compiled, err := contractv2.FilterDynamicSlice(
				typed.Providers, contractv2.ProjectProviderSummary, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				fullItems, _, _, _ := contractv2.FilterAndPaginate(typed.Providers, contractv2.DetailFull, contractv2.ProjectProviderSummary, nil, 0, "")
				fullView := contractv2.ProviderListView{Count: len(fullItems), Providers: fullItems}
				doc, docErr := evalDocumentFallback(fullView, where, err)
				return contractv2.SchemaProvider, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", err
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
		if where != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return contractv2.SchemaProvider, contractv2.ProjectProviderAdd(typed, detail), "", nil

	case model.EnvStatusData:
		if where != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return contractv2.SchemaEnv, contractv2.ProjectEnvStatus(typed, detail), "", nil

	case model.EnvSetData:
		if where != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return contractv2.SchemaEnv, contractv2.ProjectEnvSet(typed, detail), "", nil

	case model.JournalListData:
		view := contractv2.ProjectJournalList(typed, detail)
		if where != nil {
			indices, nextCursor, _, compiled, err := contractv2.FilterDynamicIndices(
				typed.Records, contractv2.ProjectJournalEntry, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, where, err)
				return contractv2.SchemaJournal, doc, "", docErr
			}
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
			items, nextCursor, _, compiled, err := contractv2.FilterDynamicSlice(
				typed.Results, contractv2.ProjectCheckArgsResult, itemDefaults, where, limit, cursor,
			)
			if !compiled {
				doc, docErr := evalDocumentFallback(view, where, err)
				return contractv2.SchemaCapabilities, doc, "", docErr
			}
			if err != nil {
				return "", nil, "", err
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
		if where != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return contractv2.SchemaUpdate, contractv2.ProjectUpdate(typed, detail), "", nil

	default:
		if where != nil {
			return "", nil, "", fmt.Errorf("--where is not supported for command %q", command)
		}
		return schemaForCommandV2(command), data, "", nil
	}
}
