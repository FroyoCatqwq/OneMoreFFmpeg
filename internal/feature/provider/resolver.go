package provider

import (
	"context"
	"iter"
	"slices"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// ReleaseSource is the unified v1.3.5+ interface implemented by FFmpeg release
// providers (official, martinriedl, custom, and future v1.4 sources).
type ReleaseSource interface {
	Provider
	Resolve(ctx context.Context, req Request) (model.Release, error)
}

// ReleaseSourceFunc adapts a static ProviderSummary and resolution function to ReleaseSource.
type ReleaseSourceFunc struct {
	Info model.ProviderSummary
	Fn   func(ctx context.Context, req Request) (model.Release, error)
}

// ID returns the provider identifier.
func (f ReleaseSourceFunc) ID() string { return f.Info.ID }

// Summary returns the provider summary metadata.
func (f ReleaseSourceFunc) Summary() model.ProviderSummary { return f.Info }

// Resolve delegates release resolution to Fn.
func (f ReleaseSourceFunc) Resolve(ctx context.Context, req Request) (model.Release, error) {
	if f.Fn == nil {
		return model.Release{}, apperrors.New(apperrors.E3001, "provider release source is not configured").
			WithDetails(map[string]any{"provider": f.Info.ID})
	}
	return f.Fn(ctx, req)
}

// SourceRegistry maintains deterministic registration order and unified lookup
// across all active FFmpeg ReleaseSource implementations.
type SourceRegistry struct {
	order   []string
	sources map[string]ReleaseSource
}

// NewSourceRegistry constructs a SourceRegistry pre-populated with items.
func NewSourceRegistry(items ...ReleaseSource) *SourceRegistry {
	reg := &SourceRegistry{
		sources: make(map[string]ReleaseSource, len(items)),
	}
	for _, item := range items {
		reg.Register(item)
	}
	return reg
}

// Register adds or replaces a ReleaseSource by its ID while preserving insertion order.
func (r *SourceRegistry) Register(item ReleaseSource) {
	if r == nil || item == nil {
		return
	}
	if r.sources == nil {
		r.sources = make(map[string]ReleaseSource)
	}
	id := item.ID()
	if _, exists := r.sources[id]; !exists {
		r.order = append(r.order, id)
	}
	r.sources[id] = item
}

// Get looks up a registered ReleaseSource by ID.
func (r *SourceRegistry) Get(id string) (ReleaseSource, error) {
	if r != nil {
		if item, ok := r.sources[id]; ok {
			return item, nil
		}
	}
	return nil, apperrors.New(apperrors.E3001, "provider id is not registered").
		WithDetails(map[string]any{"provider": id})
}

// Resolve looks up req.Provider and executes its ReleaseSource.
func (r *SourceRegistry) Resolve(ctx context.Context, req Request) (model.Release, error) {
	src, err := r.Get(req.Provider)
	if err != nil {
		return model.Release{}, err
	}
	return src.Resolve(ctx, req)
}

// All returns a Go 1.27 iter.Seq yielding sources in deterministic registration order.
func (r *SourceRegistry) All() iter.Seq[ReleaseSource] {
	return func(yield func(ReleaseSource) bool) {
		if r == nil {
			return
		}
		for _, id := range r.order {
			if !yield(r.sources[id]) {
				return
			}
		}
	}
}

// IDs returns a defensive copy of registered source IDs in deterministic order.
func (r *SourceRegistry) IDs() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.order)
}

// Summaries returns provider summaries in deterministic registration order.
func (r *SourceRegistry) Summaries() []model.ProviderSummary {
	if r == nil {
		return []model.ProviderSummary{}
	}
	out := make([]model.ProviderSummary, 0, len(r.order))
	for src := range r.All() {
		out = append(out, src.Summary())
	}
	return out
}
