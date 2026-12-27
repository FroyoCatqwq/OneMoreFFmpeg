package capabilities

import (
	"context"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"golang.org/x/sync/errgroup"
)

const (
	maxProfileKindSamples = 6
	maxProfileHWSamples   = 32
)

// CollectProfile builds a lightweight, single-call summary of an FFmpeg
// installation's capabilities across all 15 capability list kinds, reusing the
// collector's L1/L2 caches and bounded concurrency pool.
func (c *Collector) CollectProfile(ctx context.Context, opts Options) (model.CapabilityProfileData, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateCollectorInstallation(opts.Installation); err != nil {
		return model.CapabilityProfileData{}, err
	}

	kinds := CapabilityKinds()
	type listResult struct {
		kind string
		list model.CapabilityListData
		err  error
	}
	results := make([]listResult, len(kinds))

	var group errgroup.Group
	limit := c.MaxParallel
	if limit <= 0 {
		limit = defaultParallel
	}
	group.SetLimit(limit)

	for i, kind := range kinds {
		group.Go(func() error {
			list, err := c.CollectList(ctx, opts, kind)
			results[i] = listResult{kind: kind, list: list, err: err}
			return nil
		})
	}
	_ = group.Wait()

	if err := ctx.Err(); err != nil {
		return model.CapabilityProfileData{}, err
	}

	out := model.CapabilityProfileData{
		InstallationID: opts.Installation.ID,
		Fingerprint:    c.capabilityFingerprint(opts.Installation, "profile-v1", nil, opts.CommandTimeout),
		Version:        opts.Installation.Version,
		Status:         opts.Installation.Status,
		Usable:         model.IsUsableStatus(opts.Installation.Status),
		Kinds:          make([]model.CapabilityKindSummary, 0, len(kinds)),
		Counts:         make(map[string]int, len(kinds)),
		HWAccels:       []string{},
		Warnings:       []model.Warning{},
	}

	allCacheHit := true
	anySuccess := false
	var firstErr error
	for _, res := range results {
		if res.err != nil {
			if firstErr == nil {
				firstErr = res.err
			}
			allCacheHit = false
			out.Kinds = append(out.Kinds, model.CapabilityKindSummary{
				Kind:      res.kind,
				Count:     0,
				Available: false,
			})
			out.Counts[res.kind] = 0
			out.Warnings = append(out.Warnings, newWarning("OMF-W1002", "capability profile skipped "+res.kind, map[string]any{"error": res.err.Error()}))
			continue
		}
		anySuccess = true
		if !res.list.CacheHit {
			allCacheHit = false
		}
		out.Warnings = mergeWarnings(out.Warnings, res.list.Warnings)

		hwCount, hwNames, samples := summarizeKindEntries(res.kind, res.list.Entries)
		out.Counts[res.kind] = len(res.list.Entries)
		out.Kinds = append(out.Kinds, model.CapabilityKindSummary{
			Kind:          res.kind,
			Count:         len(res.list.Entries),
			HardwareCount: hwCount,
			Available:     len(res.list.Entries) > 0,
			Samples:       samples,
		})

		switch res.kind {
		case "hwaccels":
			for _, e := range res.list.Entries {
				out.HWAccels = append(out.HWAccels, e.Name)
			}
		case "encoders":
			out.HasHWEncoders = hwCount > 0
			out.HWEncoders = hwNames
		case "decoders":
			out.HasHWDecoders = hwCount > 0
			out.HWDecoders = hwNames
		case "filters":
			out.HasHWFilters = hwCount > 0
			out.HWFilters = hwNames
		}
	}
	if !anySuccess && firstErr != nil {
		return model.CapabilityProfileData{}, firstErr
	}
	out.CacheHit = anySuccess && allCacheHit
	return out.Normalize(), nil
}

func summarizeKindEntries(kind string, entries []model.CapabilityEntry) (hwCount int, hwNames, samples []string) {
	samples = make([]string, 0, min(len(entries), maxProfileKindSamples))
	for _, e := range entries {
		if len(samples) < maxProfileKindSamples {
			samples = append(samples, e.Name)
		}
		if model.IsCapabilityHardware(kind, e.Name, e.Flags) {
			hwCount++
			if len(hwNames) < maxProfileHWSamples {
				hwNames = append(hwNames, e.Name)
			}
		}
	}
	return hwCount, hwNames, samples
}
