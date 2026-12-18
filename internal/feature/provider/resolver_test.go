package provider

import (
	"context"
	"slices"
	"testing"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestSourceRegistryOrderLookupAndResolve(t *testing.T) {
	t.Parallel()

	reg := NewSourceRegistry(
		ReleaseSourceFunc{
			Info: model.ProviderSummary{ID: "official"},
			Fn: func(_ context.Context, req Request) (model.Release, error) {
				return model.Release{Provider: "official", Target: req.Target, AssetName: "ffmpeg.zip"}, nil
			},
		},
		ReleaseSourceFunc{
			Info: model.ProviderSummary{ID: "martinriedl"},
			Fn: func(_ context.Context, req Request) (model.Release, error) {
				return model.Release{Provider: "martinriedl", Target: req.Target, AssetName: "ffmpeg.tar.xz"}, nil
			},
		},
	)

	if got := reg.IDs(); !slices.Equal(got, []string{"official", "martinriedl"}) {
		t.Fatalf("unexpected IDs: %v", got)
	}
	if summaries := reg.Summaries(); len(summaries) != 2 || summaries[1].ID != "martinriedl" {
		t.Fatalf("unexpected summaries: %+v", summaries)
	}

	rel, err := reg.Resolve(t.Context(), Request{Provider: "official", Target: "windows-amd64"})
	if err != nil {
		t.Fatalf("Resolve(official): %v", err)
	}
	if rel.AssetName != "ffmpeg.zip" || rel.Target != "windows-amd64" {
		t.Fatalf("unexpected release: %+v", rel)
	}

	_, err = reg.Resolve(t.Context(), Request{Provider: "unknown"})
	typed, ok := apperrors.As(err)
	if !ok || typed.Code != apperrors.E3001 {
		t.Fatalf("expected E3001 for unknown provider, got %v", err)
	}
}
