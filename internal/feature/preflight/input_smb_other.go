//go:build !windows && !linux && !darwin

package preflight

import (
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

func inspectInputTransport(rawPath, _ string) (inputTransportMeta, error) {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rawPath)), "smb://") {
		return inputTransportMeta{}, apperrors.New(apperrors.E7005,
			"unmounted smb:// URLs are not supported; mount the SMB2/SMB3 share to a local directory first").
			WithDetails(map[string]any{"input": rawPath})
	}
	return inputTransportMeta{SourceType: "local"}, nil
}
