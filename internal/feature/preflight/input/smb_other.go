//go:build !windows && !linux && !darwin

package input

import (
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// InspectTransport rejects unmounted smb:// URLs and treats other paths as local.
func InspectTransport(rawPath, _ string) (TransportMeta, error) {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rawPath)), "smb://") {
		return TransportMeta{}, apperrors.New(apperrors.E7005,
			"unmounted smb:// URLs are not supported; mount the SMB2/SMB3 share to a local directory first").
			WithDetails(map[string]any{"input": rawPath})
	}
	return TransportMeta{SourceType: "local"}, nil
}
