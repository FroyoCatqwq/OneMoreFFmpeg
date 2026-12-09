package provider_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider"
)

func TestRegistryIsEmptyByDefault(t *testing.T) {
	// Built-in providers were removed; only user-supplied custom providers are
	// supported, so a fresh registry has no entries.
	require.Empty(t, provider.NewRegistry().List())
}

func TestRegistryGetUnknownProvider(t *testing.T) {
	_, err := provider.NewRegistry().Get("nope")
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E3001, typed.Code)
}

func TestAddCustomRejectsReservedIDs(t *testing.T) {
	for _, id := range []string{"custom", "official", "OFFICIAL"} {
		_, err := provider.AddCustom(nil, provider.Custom{
			ID:     id,
			URL:    "https://example.invalid/ffmpeg.zip",
			SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		})
		typed, ok := apperrors.As(err)
		require.True(t, ok, id)
		require.Equal(t, apperrors.E7005, typed.Code, id)
	}
}
