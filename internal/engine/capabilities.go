package engine

import (
	"context"
	"iter"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight"
)

func (c *Core) resolveCapabilitiesOpts(ctx context.Context, req CapabilitiesRequest, defaultLabel string) (capabilities.Options, error) {
	var inst model.Installation
	if req.Installation != nil {
		inst = *req.Installation
	} else {
		spec := req.Target
		spec.RequireUsable = true
		if spec.CommandLabel == "" {
			spec.CommandLabel = defaultLabel
		}
		if req.NoCache || req.Refresh {
			spec.Detect.NoCache = true
			spec.Detect.WriteCache = false
		} else if !spec.Detect.NoCache {
			spec.Detect.WriteCache = true
		}
		if req.CacheDir != "" && spec.Detect.CacheDir == "" {
			spec.Detect.CacheDir = req.CacheDir
		}
		resolved, err := c.ResolveInstallation(ctx, spec)
		if err != nil {
			return capabilities.Options{}, err
		}
		inst = resolved.Installation
	}
	return capabilities.Options{
		Installation:   inst,
		Refresh:        req.Refresh,
		NoCache:        req.NoCache,
		CacheDir:       req.CacheDir,
		CommandTimeout: req.CommandTimeout,
	}, nil
}

func (c *Core) CapabilitiesAll(ctx context.Context, req CapabilitiesRequest) (model.CapabilitySet, error) {
	opts, err := c.resolveCapabilitiesOpts(ctx, req, "capabilities all")
	if err != nil {
		return model.CapabilitySet{}, err
	}
	opts.HelpTopic = "full"
	set, err := c.collector().Collect(ctx, opts)
	if err != nil {
		return model.CapabilitySet{}, err
	}
	if !req.IncludeRaw {
		set = set.StripRaw()
	}
	return set, nil
}

func (c *Core) CapabilitiesProfile(ctx context.Context, req CapabilitiesRequest) (model.CapabilityProfileData, error) {
	opts, err := c.resolveCapabilitiesOpts(ctx, req, "capabilities profile")
	if err != nil {
		return model.CapabilityProfileData{}, err
	}
	return c.collector().CollectProfile(ctx, opts)
}

func (c *Core) CapabilitiesList(ctx context.Context, req CapabilitiesListRequest) (model.CapabilityListData, error) {
	if err := capabilities.ValidateFlagsFilter(req.Kind, req.FlagsFilter); err != nil {
		return model.CapabilityListData{}, err
	}
	opts, err := c.resolveCapabilitiesOpts(ctx, req.Base, "capabilities list")
	if err != nil {
		return model.CapabilityListData{}, err
	}
	list, err := c.collector().CollectList(ctx, opts, req.Kind)
	if err != nil {
		return model.CapabilityListData{}, err
	}
	list = capabilities.FilterList(list, req.Match, req.FlagsFilter)
	if !req.Base.IncludeRaw {
		list = list.StripRaw()
	}
	return list, nil
}

func (c *Core) CapabilitiesHelp(ctx context.Context, req CapabilitiesHelpRequest) (model.CapabilityHelpData, error) {
	opts, err := c.resolveCapabilitiesOpts(ctx, req.Base, "capabilities topic")
	if err != nil {
		return model.CapabilityHelpData{}, err
	}
	helpData, err := c.collector().CollectHelp(ctx, opts, req.Topic)
	if err != nil {
		return model.CapabilityHelpData{}, err
	}
	helpData = capabilities.FilterHelpOptions(helpData, req.Match)
	if !req.Base.IncludeRaw {
		helpData = helpData.StripRaw()
	}
	return helpData, nil
}

func (c *Core) CapabilitiesCommonArg(ctx context.Context, req CapabilitiesCommonArgRequest) (model.CapabilityHelpData, error) {
	opts, err := c.resolveCapabilitiesOpts(ctx, req.Base, "capabilities common-args")
	if err != nil {
		return model.CapabilityHelpData{}, err
	}
	helpData, err := c.collector().CollectCommonArg(ctx, opts, req.RawArg, req.ScopeTopic)
	if err != nil {
		return model.CapabilityHelpData{}, err
	}
	if !req.Base.IncludeRaw {
		helpData = helpData.StripRaw()
	}
	return helpData, nil
}

func (c *Core) CapabilitiesInspect(ctx context.Context, req CapabilitiesInspectRequest) (model.CapabilityInspectData, error) {
	if _, err := capabilities.ParseInspectTokens(req.Args); err != nil {
		return model.CapabilityInspectData{}, err
	}
	opts, err := c.resolveCapabilitiesOpts(ctx, req.Base, "capabilities inspect")
	if err != nil {
		return model.CapabilityInspectData{}, err
	}
	data, err := c.collector().InspectExpression(ctx, opts, req.Args)
	if err != nil {
		return model.CapabilityInspectData{}, err
	}
	if !req.Base.IncludeRaw {
		data = data.StripRaw()
	}
	return data, nil
}

func (c *Core) CapabilitiesBatch(ctx context.Context, req CapabilitiesBatchRequest) (model.CapabilityBatchData, error) {
	opts, err := c.resolveCapabilitiesOpts(ctx, req.Base, "capabilities batch")
	if err != nil {
		return model.CapabilityBatchData{}, err
	}
	data, err := c.collector().CollectBatch(ctx, opts, req.Specs, req.Options)
	if err != nil {
		return model.CapabilityBatchData{}, err
	}
	if !req.Base.IncludeRaw {
		data = data.StripRaw()
	}
	return data, nil
}

func (c *Core) CapabilitiesCheckArgs(ctx context.Context, req CapabilitiesCheckArgsRequest) (model.CapabilityCheckArgsData, error) {
	opts, err := c.resolveCapabilitiesOpts(ctx, req.Base, "capabilities check-args")
	if err != nil {
		return model.CapabilityCheckArgsData{}, err
	}
	checkOpts := req.Options
	if checkOpts.ProbeTimeout == 0 {
		checkOpts.ProbeTimeout = opts.CommandTimeout
	}
	data, err := c.collector().CheckArgs(ctx, opts, req.Commands, checkOpts)
	if err != nil {
		return model.CapabilityCheckArgsData{}, err
	}
	if !req.Base.IncludeRaw {
		data = data.StripRaw()
	}
	return data, nil
}

func (c *Core) Preflight(ctx context.Context, req PreflightRequest) (model.PreflightData, error) {
	var inst model.Installation
	if req.Installation != nil {
		inst = *req.Installation
	} else {
		spec := req.Target
		spec.RequireUsable = true
		if spec.CommandLabel == "" {
			spec.CommandLabel = "preflight"
		}
		if req.NoCache || req.Refresh {
			spec.Detect.NoCache = true
			spec.Detect.WriteCache = false
		} else if !spec.Detect.NoCache {
			spec.Detect.WriteCache = true
		}
		if req.CacheDir != "" && spec.Detect.CacheDir == "" {
			spec.Detect.CacheDir = req.CacheDir
		}
		resolved, err := c.ResolveInstallation(ctx, spec)
		if err != nil {
			return model.PreflightData{}, err
		}
		inst = resolved.Installation
	}
	data, err := c.preflightRunner().Run(ctx, preflight.Options{
		Installation:    inst,
		All:             req.All,
		Scope:           req.Scope,
		MediaTypes:      req.MediaTypes,
		Codec:           req.Codec,
		Codecs:          req.Codecs,
		Decoders:        req.Decoders,
		HWAccels:        req.HWAccels,
		Filters:         req.Filters,
		Format:          req.Format,
		SubtitleMode:    req.SubtitleMode,
		SubtitleFormat:  req.SubtitleFormat,
		Input:           req.Input,
		ChunkSizeBytes:  req.ChunkSizeBytes,
		StatusFilters:   req.StatusFilters,
		TagFilters:      req.TagFilters,
		SMBHealthConfig: req.SMBHealthConfig,
		VerifyPlay:      req.VerifyPlay,
		Timeout:         req.Timeout,
		Refresh:         req.Refresh,
		NoCache:         req.NoCache,
		CacheDir:        req.CacheDir,
		DataRoot:        c.resolveDataRoot(req.DataRoot),
		SkipHardware:    req.SkipHardware,
		ProgressWriter:  req.ProgressWriter,
	})
	if err != nil {
		return model.PreflightData{}, err
	}
	if !req.IncludeRaw {
		data = data.StripRaw()
	}
	return data, nil
}

// PreflightStream runs preflight and yields each check, format probe, and final
// summary as an iter.Seq2 event stream suitable for Connect-RPC v2 server-streaming.
func (c *Core) PreflightStream(ctx context.Context, req PreflightRequest) iter.Seq2[PreflightEvent, error] {
	return func(yield func(PreflightEvent, error) bool) {
		data, err := c.Preflight(ctx, req)
		if err != nil {
			yield(PreflightEvent{}, err)
			return
		}
		for i := range data.Checks {
			chk := data.Checks[i]
			if !yield(PreflightEvent{Kind: "check", Check: &chk}, nil) {
				return
			}
		}
		for i := range data.FormatProbes {
			fp := data.FormatProbes[i]
			if !yield(PreflightEvent{Kind: "format_probe", FormatProbe: &fp}, nil) {
				return
			}
		}
		yield(PreflightEvent{Kind: "summary", Summary: &data}, nil)
	}
}
