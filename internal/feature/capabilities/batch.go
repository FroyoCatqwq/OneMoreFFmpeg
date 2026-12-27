package capabilities

import (
	"context"
	stderrors "errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

// ============================================================================
// Multi-capability batch query engine (`capabilities batch`)
// ============================================================================

// BatchSpec describes one normalized query unit inside `capabilities batch`.
type BatchSpec struct {
	Query  string
	Kind   string // "all" | "list" | "topic" | "options" | "common-args" | "inspect"
	Target string
}

// BatchOptions controls filtering and failure behavior for `capabilities batch`.
type BatchOptions struct {
	Match     string
	Flags     string
	FailFast  bool
	CountOnly bool
}

// ParseBatchSpecs parses positional or prefixed batch query expressions into
// expanded BatchSpecs.
func ParseBatchSpecs(rawSpecs []string) ([]BatchSpec, error) {
	var out []BatchSpec
	for _, raw := range rawSpecs {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			expanded, err := parseOneBatchSpec(trimmed)
			if err != nil {
				return nil, err
			}
			out = append(out, expanded...)
		}
	}
	if len(out) == 0 {
		return nil, apperrors.New(apperrors.E7001,
			"at least one batch query is required (e.g. encoders,decoders, encoder=libx264,decoder=wmv3, or --inspect \"-vf yadif\")").
			WithDetails(map[string]any{"examples": []string{
				"encoders,decoders",
				"encoder=libx264,decoder=wmv3",
				"list:encoders,formats topic:format=mp4 common-args:-crf",
				"inspect:-vf yadif,crop=640:480",
			}})
	}
	return out, nil
}

// ParseBatchListSpecs expands comma-separated list kinds into BatchSpecs.
func ParseBatchListSpecs(raw string) ([]BatchSpec, error) {
	parts := splitCommaNonEmpty(raw)
	if len(parts) == 0 {
		return nil, apperrors.New(apperrors.E7001, "list batch query requires at least one capability kind").
			WithDetails(map[string]any{"allowed": CapabilityKinds()})
	}
	out := make([]BatchSpec, 0, len(parts))
	for _, part := range parts {
		canonical, ok := ResolveCapabilityKind(part)
		if !ok {
			return nil, apperrors.New(apperrors.E7005, "unsupported capability kind in batch").
				WithDetails(map[string]any{"kind": part, "allowed": CapabilityKinds()})
		}
		out = append(out, BatchSpec{Query: "list:" + canonical, Kind: "list", Target: canonical})
	}
	return out, nil
}

// ParseBatchTopicSpecs expands comma-separated help topics while preserving
// commas inside FFmpeg demuxer names such as `demuxer=mov,mp4`.
func ParseBatchTopicSpecs(raw string) ([]BatchSpec, error) {
	parts := splitBatchTopics(raw)
	if len(parts) == 0 {
		return nil, apperrors.New(apperrors.E7001, "topic batch query requires at least one help topic")
	}
	out := make([]BatchSpec, 0, len(parts))
	for _, part := range parts {
		norm := NormalizeHelpTopic(part)
		if err := ValidateHelpTopic(norm); err != nil {
			return nil, err
		}
		out = append(out, BatchSpec{Query: "topic:" + norm, Kind: "topic", Target: norm})
	}
	return out, nil
}

// ParseBatchOptionsSpecs expands comma-separated option scopes (basic|long|full).
func ParseBatchOptionsSpecs(raw string) ([]BatchSpec, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []BatchSpec{{Query: "options:long", Kind: "options", Target: "long"}}, nil
	}
	parts := splitCommaNonEmpty(trimmed)
	if len(parts) == 0 {
		return nil, apperrors.New(apperrors.E7001, "options batch query requires basic, long, or full")
	}
	out := make([]BatchSpec, 0, len(parts))
	for _, part := range parts {
		norm := NormalizeHelpTopic(part)
		if !slices.Contains([]string{"basic", "long", "full"}, norm) {
			return nil, apperrors.New(apperrors.E2005, "invalid options scope in batch (expected basic, long, or full)").
				WithDetails(map[string]any{"scope": part, "allowed": []string{"basic", "long", "full"}})
		}
		out = append(out, BatchSpec{Query: "options:" + norm, Kind: "options", Target: norm})
	}
	return out, nil
}

// ParseBatchCommonArgsSpec validates a common-args batch query (`-crf` or `[-bufsize|-crf]`).
func ParseBatchCommonArgsSpec(raw string) ([]BatchSpec, error) {
	trimmed := strings.TrimSpace(raw)
	if _, err := ParseCommonArgQueries(trimmed); err != nil {
		return nil, err
	}
	return []BatchSpec{{Query: "common-args:" + trimmed, Kind: "common-args", Target: trimmed}}, nil
}

// ParseBatchInspectSpec validates an inspect batch query (`-vf yadif,crop=640:480`).
func ParseBatchInspectSpec(raw string) ([]BatchSpec, error) {
	tokens, err := ParseInspectTokens([]string{strings.TrimSpace(raw)})
	if err != nil {
		return nil, err
	}
	expr := strings.Join(tokens, " ")
	return []BatchSpec{{Query: "inspect:" + expr, Kind: "inspect", Target: expr}}, nil
}

func parseOneBatchSpec(raw string) ([]BatchSpec, error) {
	if strings.EqualFold(raw, "all") {
		return []BatchSpec{{Query: "all", Kind: "all", Target: "all"}}, nil
	}
	if prefix, payload, ok := strings.Cut(raw, ":"); ok {
		switch strings.ToLower(strings.TrimSpace(prefix)) {
		case "list":
			return ParseBatchListSpecs(payload)
		case "topic", "help-topic":
			return ParseBatchTopicSpecs(payload)
		case "options", "common":
			return ParseBatchOptionsSpecs(payload)
		case "common-args":
			return ParseBatchCommonArgsSpec(payload)
		case "inspect", "expr":
			return ParseBatchInspectSpec(payload)
		}
	}
	if strings.HasPrefix(raw, "-") && strings.ContainsAny(raw, " \t\r\n") {
		return ParseBatchInspectSpec(raw)
	}
	if strings.HasPrefix(raw, "-") || (strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]")) {
		return ParseBatchCommonArgsSpec(raw)
	}
	if strings.Contains(raw, "=") {
		return ParseBatchTopicSpecs(raw)
	}
	if parts := splitCommaNonEmpty(raw); len(parts) > 0 {
		if !slices.ContainsFunc(parts, func(p string) bool { _, ok := ResolveCapabilityKind(p); return !ok }) {
			return ParseBatchListSpecs(raw)
		}
		if !slices.ContainsFunc(parts, func(p string) bool { return !slices.Contains([]string{"basic", "long", "full"}, NormalizeHelpTopic(p)) }) {
			return ParseBatchOptionsSpecs(raw)
		}
	}
	return nil, apperrors.New(apperrors.E7001, "unrecognized batch query expression").
		WithDetails(map[string]any{
			"query": raw,
			"examples": []string{
				"encoders,decoders",
				"encoder=libx264,decoder=wmv3",
				"list:encoders,formats",
				"topic:formats,format=mp4",
				"options:basic,long",
				"common-args:[-bufsize|-crf]",
				"inspect:-vf yadif,crop=640:480",
			},
		})
}

func splitCommaNonEmpty(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func splitBatchTopics(raw string) []string {
	var out []string
	for seg := range strings.SplitSeq(raw, ",") {
		trimmed := strings.TrimSpace(seg)
		if trimmed == "" {
			continue
		}
		if len(out) == 0 || startsNewBatchTopic(trimmed) {
			out = append(out, trimmed)
		} else {
			out[len(out)-1] += "," + trimmed
		}
	}
	return out
}

func startsNewBatchTopic(seg string) bool {
	if strings.Contains(seg, "=") {
		return true
	}
	return slices.Contains([]string{"basic", "common", "long", "full", "formats", "format"}, strings.ToLower(seg))
}

// CollectBatch executes multiple capability queries concurrently (bounded by
// Collector.MaxParallel), coalescing duplicate in-flight queries via
// golang.org/x/sync/singleflight while preserving input order.
func (c *Collector) CollectBatch(ctx context.Context, opts Options, specs []BatchSpec, batchOpts BatchOptions) (model.CapabilityBatchData, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(specs) == 0 {
		return model.CapabilityBatchData{}, apperrors.New(apperrors.E7001, "at least one batch query is required")
	}
	if err := validateCollectorInstallation(opts.Installation); err != nil {
		return model.CapabilityBatchData{}, err
	}

	type execResult struct {
		item     model.BatchItem
		warnings []model.Warning
		err      error
	}

	results := make([]execResult, len(specs))
	var sf singleflight.Group
	var mu sync.Mutex
	var firstFailErr, panicErr error

	runCtx := ctx
	var cancel context.CancelFunc
	if batchOpts.FailFast {
		runCtx, cancel = context.WithCancel(ctx)
		defer cancel()
	}

	var group errgroup.Group
	limit := c.MaxParallel
	if limit <= 0 {
		limit = defaultParallel
	}
	group.SetLimit(limit)

	for i, spec := range specs {
		group.Go(func() error {
			defer func() {
				if recovered := recover(); recovered != nil {
					mu.Lock()
					if panicErr == nil {
						panicErr = apperrors.New(apperrors.E9002, "panic recovered during batch capability collection").
							WithCause(fmt.Sprintf("panic of type %T", recovered)).
							WithDetails(map[string]any{"query": spec.Query})
					}
					mu.Unlock()
				}
			}()
			key := spec.Kind + "\x00" + spec.Target
			v, _, _ := sf.Do(key, func() (any, error) {
				item, warns, err := c.executeBatchSpec(runCtx, opts, spec, batchOpts)
				return execResult{item: item, warnings: warns, err: err}, nil
			})
			res := v.(execResult)
			results[i] = res
			if res.err != nil && batchOpts.FailFast {
				mu.Lock()
				if firstFailErr == nil {
					firstFailErr = res.err
					if cancel != nil {
						cancel()
					}
				}
				mu.Unlock()
			}
			return nil
		})
	}
	_ = group.Wait()

	if panicErr != nil {
		return model.CapabilityBatchData{}, panicErr
	}
	if batchOpts.FailFast && firstFailErr != nil {
		return model.CapabilityBatchData{}, firstFailErr
	}
	if err := ctx.Err(); err != nil {
		if stderrors.Is(err, context.DeadlineExceeded) {
			return model.CapabilityBatchData{}, apperrors.New(apperrors.E1006, "batch capability collection timed out").WithCause(err.Error())
		}
		return model.CapabilityBatchData{}, apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
	}

	items := make([]model.BatchItem, 0, len(specs))
	warnings := []model.Warning{}
	if opts.Installation.FFplay == "" {
		warnings = append(warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
	}
	succeeded, failed := 0, 0
	fingerprintParts := make([]string, 0, len(specs))

	for i, spec := range specs {
		res := results[i]
		item := res.item
		item.Index, item.Query, item.Kind, item.Target = i, spec.Query, spec.Kind, spec.Target
		if res.err != nil {
			item.OK = false
			item.Error = toBatchItemError(res.err)
			failed++
		} else {
			item.OK = true
			succeeded++
		}
		warnings = mergeWarnings(warnings, res.warnings)
		items = append(items, item)
		fingerprintParts = append(fingerprintParts, spec.Kind+":"+spec.Target)
	}

	fpSuffix := "batch-v1:" + strings.Join(fingerprintParts, "|") + ":" + batchOpts.Match + ":" + batchOpts.Flags
	if batchOpts.CountOnly {
		fpSuffix += ":count_only=1"
	}
	return model.CapabilityBatchData{
		Schema:         model.CapabilityBatchSchema,
		InstallationID: opts.Installation.ID,
		Fingerprint:    c.capabilityFingerprint(opts.Installation, fpSuffix, nil, opts.CommandTimeout),
		Total:          len(items),
		Succeeded:      succeeded,
		Failed:         failed,
		Items:          items,
		Warnings:       warnings,
	}.Normalize(), nil
}

func (c *Collector) executeBatchSpec(ctx context.Context, opts Options, spec BatchSpec, batchOpts BatchOptions) (model.BatchItem, []model.Warning, error) {
	switch spec.Kind {
	case "all":
		allOpts := opts
		allOpts.HelpTopic = "full"
		set, err := c.Collect(ctx, allOpts)
		if err != nil {
			return model.BatchItem{}, nil, err
		}
		return model.BatchItem{CacheHit: set.CacheHit, All: new(set)}, set.Warnings, nil
	case "list":
		if err := ValidateFlagsFilter(spec.Target, batchOpts.Flags); err != nil {
			return model.BatchItem{}, nil, err
		}
		list, err := c.CollectList(ctx, opts, spec.Target)
		if err != nil {
			return model.BatchItem{}, nil, err
		}
		list = FilterList(list, batchOpts.Match, batchOpts.Flags)
		hwCount := 0
		for _, e := range list.Entries {
			if model.IsCapabilityHardware(list.Kind, e.Name, e.Flags) {
				hwCount++
			}
		}
		entryCount := len(list.Entries)
		list.HardwareCount = hwCount
		if batchOpts.CountOnly {
			list.CountOnly = true
			list.TotalEntries = entryCount
			list.Entries = []model.CapabilityEntry{}
			return model.BatchItem{
				CacheHit:      list.CacheHit,
				Count:         entryCount,
				HardwareCount: hwCount,
				List:          new(list),
			}, list.Warnings, nil
		}
		return model.BatchItem{
			CacheHit:      list.CacheHit,
			Count:         entryCount,
			HardwareCount: hwCount,
			List:          new(list),
		}, list.Warnings, nil
	case "topic", "options":
		helpData, err := c.CollectHelp(ctx, opts, spec.Target)
		if err != nil {
			return model.BatchItem{}, nil, err
		}
		helpData = FilterHelpOptions(helpData, batchOpts.Match)
		return model.BatchItem{CacheHit: helpData.CacheHit, Help: new(helpData)}, helpData.Warnings, nil
	case "common-args":
		helpData, err := c.CollectCommonArg(ctx, opts, spec.Target, "")
		if err != nil {
			return model.BatchItem{}, nil, err
		}
		return model.BatchItem{CacheHit: helpData.CacheHit, Help: new(helpData)}, helpData.Warnings, nil
	case "inspect":
		inspectData, err := c.InspectExpression(ctx, opts, []string{spec.Target})
		if err != nil {
			return model.BatchItem{}, nil, err
		}
		return model.BatchItem{CacheHit: inspectData.CacheHit, Inspect: new(inspectData)}, inspectData.Warnings, nil
	default:
		return model.BatchItem{}, nil, apperrors.New(apperrors.E7005, "unsupported batch query kind").
			WithDetails(map[string]any{"kind": spec.Kind})
	}
}

func toBatchItemError(err error) *model.BatchItemError {
	if typed, ok := apperrors.As(err); ok {
		return &model.BatchItemError{
			Code:    string(typed.Code),
			Message: typed.Message,
			Details: typed.Details,
			Cause:   typed.Cause,
		}
	}
	return &model.BatchItemError{
		Code:    string(apperrors.E9001),
		Message: err.Error(),
	}
}
