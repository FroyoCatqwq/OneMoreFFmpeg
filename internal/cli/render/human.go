// Package render provides human-readable rendering for OneMoreFFmpeg v2 data
// projections, FFmpeg capability outputs, and detailed CLI usage guides.
package render

import (
	"fmt"
	"io"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
)

// HumanOptions configures human-readable v2 text transforms and output routing.
type HumanOptions struct {
	Detail        string
	DetailSet     bool
	Where         string
	Limit         int
	Cursor        string
	OutputPath    string
	CompactFlag   bool
	WriteFile     func(path string, data []byte) error
	BrokenPipeErr error
}

// HasTransforms reports whether any v2 human-text transform or file output is active.
func HasTransforms(opts HumanOptions) bool {
	return opts.Where != "" || opts.Limit > 0 || opts.Cursor != "" || opts.DetailSet || opts.OutputPath != ""
}

// WriteHuman renders command data into human-readable text applying detail,
// pagination, compact formatting, and optional atomic file output.
func WriteHuman(target io.Writer, command string, data any, fallbackHuman string, opts HumanOptions) error {
	detail := contractv2.DetailStandard
	if opts.DetailSet {
		parsed, err := contractv2.ParseDetailLevel(opts.Detail)
		if err != nil {
			return apperrors.New(apperrors.E1001, err.Error())
		}
		detail = parsed
	} else if opts.CompactFlag {
		detail = contractv2.DetailCompact
	}

	if opts.Where != "" {
		return apperrors.New(apperrors.E1001,
			"experimental --where requires --output-format json, ndjson, cbor, or cbor-seq (not text mode)").
			WithCause("in human text mode, use --match, --flags, --status, or external jq/rg instead; for --where pass --output-format json, ndjson, cbor, or cbor-seq")
	}

	rendered, err := RenderHuman(command, data, fallbackHuman, detail, nil, opts.Limit, opts.Cursor, opts.DetailSet)
	if err != nil {
		return err
	}
	if opts.CompactFlag && !opts.DetailSet {
		rendered = output.CompactHumanOutput(rendered)
	}
	if opts.OutputPath != "" {
		if opts.WriteFile == nil {
			return apperrors.New(apperrors.E7006, "atomic file writer not configured")
		}
		return opts.WriteFile(opts.OutputPath, []byte(rendered))
	}
	if _, err := fmt.Fprint(target, rendered); err != nil {
		if output.IsBrokenPipe(err) && opts.BrokenPipeErr != nil {
			return opts.BrokenPipeErr
		}
		return apperrors.New(apperrors.E7006, "stdout write failed").WithCause(err.Error())
	}
	return nil
}

// RenderHuman formats a projected v2 payload as human-readable text.
func RenderHuman(
	command string,
	data any,
	fallbackHuman string,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
	detailSet bool,
) (string, error) {
	switch typed := data.(type) {
	case model.CapabilityListData:
		return renderCapabilityListHuman(command, typed, detail, filter, limit, cursor)
	case model.ProviderListData:
		return renderProviderListHuman(command, typed, detail, filter, limit, cursor)
	case model.DetectData:
		return renderDetectHuman(command, typed, detail, filter, limit, cursor)
	case model.HardwareData:
		return renderHardwareHuman(command, typed, detail, filter, limit, cursor)
	case model.PreflightData:
		return renderPreflightHuman(command, typed, detail, filter, limit, cursor)
	case model.DoctorData:
		return renderDoctorHuman(command, typed, detail, filter, limit, cursor)
	case model.ValidateData:
		return renderValidateHuman(command, typed, detail, filter, limit, cursor)
	case model.JournalListData:
		return renderJournalListHuman(command, typed, detail, filter, limit, cursor)
	case model.CapabilityCheckArgsData:
		return renderCheckArgsHuman(command, typed, detail, filter, limit, cursor)
	default:
		if filter != nil {
			return "", apperrors.New(apperrors.E1001,
				fmt.Sprintf("--where is not supported for command %q", command)).
				WithCause(contractv2.FormatWhereHint(command))
		}
		if limit > 0 || cursor != "" {
			return "", apperrors.New(apperrors.E1001,
				fmt.Sprintf("--limit/--cursor is not supported for command %q", command))
		}
		if detailSet && detail == contractv2.DetailCompact {
			return output.CompactHumanOutput(fallbackHuman), nil
		}
		return fallbackHuman, nil
	}
}

func wrapWhereErr(command string, err error) error {
	return apperrors.New(apperrors.E1001, err.Error()).WithCause(contractv2.FormatWhereHint(command))
}

func appendCursorFooter(b *strings.Builder, nextCursor string) {
	if nextCursor != "" {
		fmt.Fprintf(b, "cursor: %s (pass --cursor %s for next page)\n", nextCursor, nextCursor)
	}
}

func renderCapabilityListHuman(
	command string,
	src model.CapabilityListData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	records := contractv2.ConvertCapabilityEntries(src.Kind, src.Entries)
	indices, nextCursor, totalMatched, err := contractv2.FilterSliceIndices(records, contractv2.ProjectCapability, filter, limit, cursor)
	if err != nil {
		return "", wrapWhereErr(command, err)
	}
	filtered := src
	filtered.Entries = make([]model.CapabilityEntry, 0, len(indices))
	for _, idx := range indices {
		filtered.Entries = append(filtered.Entries, src.Entries[idx])
	}
	if detail == contractv2.DetailCompact {
		var b strings.Builder
		fmt.Fprintf(&b, "%s: %d/%d entries\n", filtered.Kind, len(filtered.Entries), totalMatched)
		for i, entry := range filtered.Entries {
			rec := records[indices[i]]
			if rec.MediaType != "" {
				fmt.Fprintf(&b, "  %-24s [%s]\n", entry.Name, rec.MediaType)
			} else {
				fmt.Fprintf(&b, "  %s\n", entry.Name)
			}
		}
		appendCursorFooter(&b, nextCursor)
		return b.String(), nil
	}
	if filter != nil || limit > 0 || cursor != "" {
		filtered.TotalEntries = totalMatched
		if filtered.Match == "" && filtered.FlagsFilter == "" {
			filtered.Match = "filtered"
		}
	}
	rendered := CapabilitiesList(filtered, false)
	if detail == contractv2.DetailFull && src.CommandLine != "" {
		rendered += fmt.Sprintf("command: %s\n", src.CommandLine)
	}
	if nextCursor != "" {
		var b strings.Builder
		b.WriteString(rendered)
		appendCursorFooter(&b, nextCursor)
		return b.String(), nil
	}
	return rendered, nil
}

func renderProviderListHuman(
	command string,
	src model.ProviderListData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	items, nextCursor, totalMatched, err := contractv2.FilterAndPaginate(
		src.Providers, detail, contractv2.ProjectProviderSummary, filter, limit, cursor,
	)
	if err != nil {
		return "", wrapWhereErr(command, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "providers: %d/%d\n", len(items), totalMatched)
	for _, item := range items {
		switch detail {
		case contractv2.DetailCompact:
			fmt.Fprintf(&b, "- %s (%s)\n", item.ID, item.Repository)
		case contractv2.DetailFull:
			redist := false
			if item.Redistributable != nil {
				redist = *item.Redistributable
			}
			fmt.Fprintf(&b, "- %s (%s) channels=%v variants=%v linkages=%v redistributable=%t\n",
				item.ID, item.Repository, item.Channels, item.Variants, item.Linkages, redist)
		default:
			fmt.Fprintf(&b, "- %s (%s) channels=%v variants=%v linkages=%v\n",
				item.ID, item.Repository, item.Channels, item.Variants, item.Linkages)
		}
	}
	appendCursorFooter(&b, nextCursor)
	return b.String(), nil
}

func renderDetectHuman(
	command string,
	src model.DetectData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	items, nextCursor, totalMatched, err := contractv2.FilterAndPaginate(
		src.Installations, detail, contractv2.ProjectInstallation, filter, limit, cursor,
	)
	if err != nil {
		return "", wrapWhereErr(command, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "installations: %d/%d\n", len(items), totalMatched)
	for _, inst := range items {
		if detail == contractv2.DetailCompact {
			fmt.Fprintf(&b, "- %s status=%s version=%s\n", inst.ID, inst.Status, inst.Version)
		} else {
			sources := strings.Join(inst.Sources, ",")
			if sources != "" {
				fmt.Fprintf(&b, "- %s status=%s version=%s sources=%s ffmpeg=%s\n",
					inst.ID, inst.Status, inst.Version, sources, inst.FFmpeg)
			} else {
				fmt.Fprintf(&b, "- %s status=%s version=%s ffmpeg=%s\n",
					inst.ID, inst.Status, inst.Version, inst.FFmpeg)
			}
		}
	}
	appendCursorFooter(&b, nextCursor)
	return b.String(), nil
}

func renderHardwareHuman(
	command string,
	src model.HardwareData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	items, nextCursor, totalMatched, err := contractv2.FilterAndPaginate(
		src.GPUs, detail, contractv2.ProjectGPU, filter, limit, cursor,
	)
	if err != nil {
		return "", wrapWhereErr(command, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "host: %s/%s cpu=%d/%d cores gpus=%d/%d\n",
		src.Host.OS, src.Host.Arch, src.CPU.PhysicalCores, src.CPU.LogicalCores, len(items), totalMatched)
	for _, g := range items {
		if detail == contractv2.DetailCompact {
			fmt.Fprintf(&b, "- [%d] %s (%s, %s, vram=%dMiB)\n", g.Index, g.Name, g.Vendor, g.Kind, g.DedicatedVRAMMiB)
		} else {
			fmt.Fprintf(&b, "- [%d] %s (%s, %s, vram=%dMiB, driver=%s, bus=%s)\n",
				g.Index, g.Name, g.Vendor, g.Kind, g.DedicatedVRAMMiB, g.DriverVersion, g.BusInfo)
		}
	}
	appendCursorFooter(&b, nextCursor)
	return b.String(), nil
}

func renderPreflightHuman(
	command string,
	src model.PreflightData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	if len(src.FormatProbes) > 0 && len(src.Checks) == 0 {
		probes, nextCursor, totalMatched, err := contractv2.FilterAndPaginate(
			src.FormatProbes, detail, contractv2.ProjectPreflightFormatProbe, filter, limit, cursor,
		)
		if err != nil {
			return "", wrapWhereErr(command, err)
		}
		var b strings.Builder
		fmt.Fprintf(&b, "preflight (%s): %d/%d format probes\n", src.Scope, len(probes), totalMatched)
		for _, p := range probes {
			codecs := strings.Join(p.Encoders, "+")
			if detail == contractv2.DetailCompact {
				fmt.Fprintf(&b, "- format/%s [%s]: %s (verified=%t)\n", p.Format, codecs, p.Status, p.Verified)
			} else {
				fmt.Fprintf(&b, "- format/%s [%s]: %s (verified=%t, reason=%s)\n",
					p.Format, codecs, p.Status, p.Verified, p.FailureReason)
			}
		}
		appendCursorFooter(&b, nextCursor)
		return b.String(), nil
	}
	items, nextCursor, totalMatched, err := contractv2.FilterAndPaginate(
		src.Checks, detail, contractv2.ProjectPreflightCheck, filter, limit, cursor,
	)
	if err != nil {
		return "", wrapWhereErr(command, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "preflight (%s): %d/%d checks\n", src.Scope, len(items), totalMatched)
	for _, c := range items {
		if detail == contractv2.DetailCompact {
			fmt.Fprintf(&b, "- %s/%s: %s (verified=%t)\n", c.Kind, c.Name, c.Status, c.Verified)
		} else {
			fmt.Fprintf(&b, "- %s/%s [%s]: %s (verified=%t, reason=%s)\n",
				c.Kind, c.Name, c.Backend, c.Status, c.Verified, c.FailureReason)
		}
	}
	appendCursorFooter(&b, nextCursor)
	return b.String(), nil
}

func renderDoctorHuman(
	command string,
	src model.DoctorData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	items, nextCursor, totalMatched, err := contractv2.FilterAndPaginate(
		src.Checks, detail, contractv2.ProjectCheck, filter, limit, cursor,
	)
	if err != nil {
		return "", wrapWhereErr(command, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "doctor: healthy=%t checks=%d/%d\n", src.Healthy, len(items), totalMatched)
	for _, c := range items {
		if detail == contractv2.DetailCompact {
			fmt.Fprintf(&b, "- %s: ok=%t\n", c.Name, c.OK)
		} else {
			fmt.Fprintf(&b, "- %s: ok=%t %s\n", c.Name, c.OK, c.Detail)
		}
	}
	appendCursorFooter(&b, nextCursor)
	return b.String(), nil
}

func renderValidateHuman(
	command string,
	src model.ValidateData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	items, nextCursor, totalMatched, err := contractv2.FilterAndPaginate(
		src.Checks, detail, contractv2.ProjectCheck, filter, limit, cursor,
	)
	if err != nil {
		return "", wrapWhereErr(command, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "validate (%s): status=%s checks=%d/%d\n", src.InstallationID, src.Status, len(items), totalMatched)
	for _, c := range items {
		if detail == contractv2.DetailCompact {
			fmt.Fprintf(&b, "- %s: ok=%t\n", c.Name, c.OK)
		} else {
			fmt.Fprintf(&b, "- %s: ok=%t %s\n", c.Name, c.OK, c.Detail)
		}
	}
	appendCursorFooter(&b, nextCursor)
	return b.String(), nil
}

func renderJournalListHuman(
	command string,
	src model.JournalListData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	items, nextCursor, totalMatched, err := contractv2.FilterAndPaginate(
		src.Records, detail, contractv2.ProjectJournalEntry, filter, limit, cursor,
	)
	if err != nil {
		return "", wrapWhereErr(command, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "journal: %d/%d records (pending=%d)\n", len(items), totalMatched, len(src.Pending))
	for _, r := range items {
		if detail == contractv2.DetailCompact {
			fmt.Fprintf(&b, "- %s %s status=%s\n", r.ID, r.Action, r.Status)
		} else {
			fmt.Fprintf(&b, "- %s %s status=%s target=%s created=%s\n", r.ID, r.Action, r.Status, r.Target, r.CreatedAt)
		}
	}
	appendCursorFooter(&b, nextCursor)
	return b.String(), nil
}

func renderCheckArgsHuman(
	command string,
	src model.CapabilityCheckArgsData,
	detail contractv2.DetailLevel,
	filter *contractv2.Filter,
	limit int,
	cursor string,
) (string, error) {
	items, nextCursor, totalMatched, err := contractv2.FilterAndPaginate(
		src.Results, detail, contractv2.ProjectCheckArgsResult, filter, limit, cursor,
	)
	if err != nil {
		return "", wrapWhereErr(command, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "check-args: %d/%d results (valid=%d, invalid=%d)\n", len(items), totalMatched, src.Valid, src.Invalid)
	for _, r := range items {
		decodePart := ""
		if r.DecodeStatus != "" {
			decodePart = " decode=" + r.DecodeStatus
		}
		if detail == contractv2.DetailCompact {
			fmt.Fprintf(&b, "- [%d] valid=%t probe=%s%s %s\n", r.Index, r.Valid, r.ProbeStatus, decodePart, r.Command)
		} else {
			fmt.Fprintf(&b, "- [%d] valid=%t static=%t probe=%s%s mode=%s %s\n",
				r.Index, r.Valid, r.StaticValid, r.ProbeStatus, decodePart, r.Mode, r.Command)
		}
	}
	appendCursorFooter(&b, nextCursor)
	return b.String(), nil
}
