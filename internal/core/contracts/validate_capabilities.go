package contracts

import (
	"encoding/json"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func validateCapabilityList(raw []byte) error {
	var data model.CapabilityListData
	if err := json.Unmarshal(raw, &data); err != nil {
		return apperrors.New(apperrors.E7003, "capability list is malformed").WithCause(err.Error())
	}
	if data.Kind == "" || data.InstallationID == "" || data.Fingerprint == "" || data.Command == "" {
		return apperrors.New(apperrors.E7003, "capability list field is required")
	}
	if !model.IsCapabilityKind(data.Kind) {
		return apperrors.New(apperrors.E7003, "capability list kind is invalid").WithDetails(map[string]any{"kind": data.Kind})
	}
	return validateWarnings(data.Warnings)
}

func validateCapabilityHelp(raw []byte) error {
	var data model.CapabilityHelpData
	if err := json.Unmarshal(raw, &data); err != nil {
		return apperrors.New(apperrors.E7003, "capability help is malformed").WithCause(err.Error())
	}
	if data.Topic == "" || data.InstallationID == "" || data.Fingerprint == "" || data.Command == "" {
		return apperrors.New(apperrors.E7003, "capability help field is required")
	}
	if !sha256Pattern.MatchString(data.Fingerprint) {
		return apperrors.New(apperrors.E7003, "capability help fingerprint must be lowercase hex sha256")
	}
	return validateWarnings(data.Warnings)
}

func validateCapabilities(data map[string]any) error {
	commands, ok := data["commands"].(map[string]any)
	if !ok {
		return apperrors.New(apperrors.E7003, "capabilities.commands is required")
	}
	expected := model.CapabilityCommandKeys("full")
	if len(commands) != len(expected) {
		return apperrors.New(apperrors.E7003, "capabilities.commands count mismatch").WithDetails(map[string]any{"expected": len(expected), "actual": len(commands)})
	}
	for _, key := range expected {
		if strings.HasPrefix(key, "-h ") {
			continue
		}
		if _, ok := commands[key]; !ok {
			return apperrors.New(apperrors.E7003, "capabilities command missing").WithDetails(map[string]any{"command": key})
		}
	}
	helpCommands := 0
	for key := range commands {
		if topic, ok := strings.CutPrefix(key, "-h "); ok {
			helpCommands++
			help, ok := data["help"].(map[string]any)
			if !ok {
				return apperrors.New(apperrors.E7003, "capabilities.help is required")
			}
			if _, ok := help[topic]; !ok {
				return apperrors.New(apperrors.E7003, "capabilities help entry missing").WithDetails(map[string]any{"topic": topic})
			}
		}
	}
	if helpCommands != 1 {
		return apperrors.New(apperrors.E7003, "capabilities.commands must contain exactly one -h <topic> key").WithDetails(map[string]any{"count": helpCommands})
	}
	for _, field := range []string{
		"installation_id", "fingerprint", "version", "license",
		"formats", "muxers", "demuxers", "devices", "decoders", "encoders", "codecs", "filters",
		"hwaccels", "protocols", "bsfs",
		"pixel_formats", "channel_layouts", "sample_formats", "buildconf",
		"help", "warnings",
	} {
		if _, ok := data[field]; !ok {
			return apperrors.New(apperrors.E7003, "capabilities field missing").WithDetails(map[string]any{"field": field})
		}
	}
	if fingerprint, ok := data["fingerprint"].(string); !ok || !sha256Pattern.MatchString(fingerprint) {
		return apperrors.New(apperrors.E7003, "capabilities.fingerprint must be lowercase hex sha256")
	}
	for _, field := range []string{"version", "license", "help"} {
		if _, ok := data[field].(map[string]any); !ok {
			return apperrors.New(apperrors.E7003, "capabilities field must be an object").WithDetails(map[string]any{"field": field})
		}
	}
	for _, field := range []string{
		"formats", "muxers", "demuxers", "devices", "decoders", "encoders", "codecs", "filters",
		"hwaccels", "protocols", "bsfs",
		"pixel_formats", "channel_layouts", "sample_formats", "buildconf", "warnings",
	} {
		if _, ok := data[field].([]any); !ok {
			return apperrors.New(apperrors.E7003, "capabilities field must be an array").WithDetails(map[string]any{"field": field})
		}
	}
	rawWarnings, err := json.Marshal(data["warnings"])
	if err != nil {
		return apperrors.New(apperrors.E7003, "capabilities warnings cannot be serialized").WithCause(err.Error())
	}
	var warnings []model.Warning
	if err := json.Unmarshal(rawWarnings, &warnings); err != nil {
		return apperrors.New(apperrors.E7003, "capabilities warnings are malformed").WithCause(err.Error())
	}
	return validateWarnings(warnings)
}
