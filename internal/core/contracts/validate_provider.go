package contracts

import (
	"encoding/json/v2"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func validateProviderList(raw []byte) error {
	var list model.ProviderListData
	if err := json.Unmarshal(raw, &list); err != nil {
		return apperrors.New(apperrors.E7003, "provider list is malformed").WithCause(err.Error())
	}
	for _, provider := range list.Providers {
		if provider.ID == "" || provider.Repository == "" {
			return apperrors.New(apperrors.E7003, "provider id and repository are required")
		}
		if len(provider.Channels) == 0 || len(provider.Variants) == 0 || len(provider.Linkages) == 0 {
			return apperrors.New(apperrors.E7003, "provider channels, variants and linkages are required").WithDetails(map[string]any{"provider": provider.ID})
		}
	}
	return nil
}

func validateProviderAdd(raw []byte) error {
	var added model.ProviderAddData
	if err := json.Unmarshal(raw, &added); err != nil {
		return apperrors.New(apperrors.E7003, "provider add is malformed").WithCause(err.Error())
	}
	if added.ID == "" || added.URL == "" {
		return apperrors.New(apperrors.E7003, "provider add id and url are required")
	}
	if !isHTTPS(added.URL) {
		return apperrors.New(apperrors.E7003, "provider add url must be http(s)")
	}
	switch added.Status {
	case "added", "dry-run":
	default:
		return apperrors.New(apperrors.E7003, "provider add status must be added or dry-run")
	}
	if added.SHA256 != "" && !sha256Pattern.MatchString(added.SHA256) {
		return apperrors.New(apperrors.E7003, "provider add sha256 must be lowercase hex")
	}
	return nil
}
