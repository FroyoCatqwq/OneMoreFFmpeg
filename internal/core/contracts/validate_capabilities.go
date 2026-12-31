package contracts

import (
	"encoding/json/v2"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func validateHardwareData(raw []byte) error {
	var data model.HardwareData
	if err := json.Unmarshal(raw, &data); err != nil {
		return apperrors.New(apperrors.E7003, "hardware data is malformed").WithCause(err.Error())
	}
	if data.CollectedAt == "" || data.Host.OS == "" || data.Host.Arch == "" {
		return apperrors.New(apperrors.E7003, "hardware host and collected_at fields are required")
	}
	if data.CPU.LogicalCores < 1 {
		return apperrors.New(apperrors.E7003, "hardware cpu.logical_cores must be >= 1")
	}
	for _, gpu := range data.GPUs {
		switch gpu.Kind {
		case "discrete", "integrated", "virtual", "unknown":
		default:
			return apperrors.New(apperrors.E7003, "hardware gpu kind is invalid").WithDetails(map[string]any{"kind": gpu.Kind})
		}
		if gpu.Name == "" || gpu.Vendor == "" {
			return apperrors.New(apperrors.E7003, "hardware gpu name and vendor are required")
		}
	}
	return validateWarnings(data.Warnings)
}

func validatePreflightData(raw []byte) error {
	var data model.PreflightData
	if err := json.Unmarshal(raw, &data); err != nil {
		return apperrors.New(apperrors.E7003, "preflight data is malformed").WithCause(err.Error())
	}
	if data.InstallationID == "" || data.Fingerprint == "" || data.Scope == "" || data.CollectedAt == "" {
		return apperrors.New(apperrors.E7003, "preflight installation_id, fingerprint, scope, and collected_at are required")
	}
	if !sha256Pattern.MatchString(data.Fingerprint) {
		return apperrors.New(apperrors.E7003, "preflight fingerprint must be lowercase hex sha256")
	}
	switch data.Scope {
	case "auto", "hardware", "all", "targeted", "format":
	default:
		return apperrors.New(apperrors.E7003, "preflight scope is invalid").WithDetails(map[string]any{"scope": data.Scope})
	}
	var supported, failed, notDeclared, skipped int
	for _, check := range data.Checks {
		switch check.Kind {
		case "encoder", "decoder", "hwaccel", "filter":
		default:
			return apperrors.New(apperrors.E7003, "preflight check kind is invalid").WithDetails(map[string]any{"kind": check.Kind})
		}
		if check.Name == "" {
			return apperrors.New(apperrors.E7003, "preflight check name is required")
		}
		switch check.Status {
		case model.PreflightStatusSupported:
			supported++
		case model.PreflightStatusDeclaredButFailed:
			failed++
		case model.PreflightStatusNotDeclared:
			notDeclared++
		case model.PreflightStatusSkipped:
			skipped++
		default:
			return apperrors.New(apperrors.E7003, "preflight check status is invalid").WithDetails(map[string]any{"status": check.Status})
		}
	}
	for _, probe := range data.FormatProbes {
		if probe.Format == "" || len(probe.Encoders) == 0 {
			return apperrors.New(apperrors.E7003, "preflight format probe format and encoders are required")
		}
		switch probe.Status {
		case model.PreflightStatusSupported:
			supported++
		case model.PreflightStatusDeclaredButFailed:
			failed++
		case model.PreflightStatusNotDeclared:
			notDeclared++
		case model.PreflightStatusSkipped:
			skipped++
		default:
			return apperrors.New(apperrors.E7003, "preflight format probe status is invalid").WithDetails(map[string]any{"status": probe.Status})
		}
	}
	total := len(data.Checks) + len(data.FormatProbes)
	if data.Summary.Total != total ||
		data.Summary.Supported != supported ||
		data.Summary.DeclaredButFailed != failed ||
		data.Summary.NotDeclared != notDeclared ||
		data.Summary.Skipped != skipped {
		return apperrors.New(apperrors.E7003, "preflight summary counts do not match checks and format probes")
	}
	return validateWarnings(data.Warnings)
}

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

func validateCapabilityInspect(raw []byte) error {
	var data model.CapabilityInspectData
	if err := json.Unmarshal(raw, &data); err != nil {
		return apperrors.New(apperrors.E7003, "capability inspect data is malformed").WithCause(err.Error())
	}
	if data.InstallationID == "" || data.Fingerprint == "" || data.Expression == "" {
		return apperrors.New(apperrors.E7003, "capability inspect field is required")
	}
	if !sha256Pattern.MatchString(data.Fingerprint) {
		return apperrors.New(apperrors.E7003, "capability inspect fingerprint must be lowercase hex sha256")
	}
	if _, ok := rawField(raw, "items"); !ok {
		return apperrors.New(apperrors.E7003, "capability inspect items are required")
	}
	for _, item := range data.Items {
		switch item.Kind {
		case "filtergraph", "component", "flag":
		default:
			return apperrors.New(apperrors.E7003, "capability inspect item kind is invalid").WithDetails(map[string]any{"kind": item.Kind})
		}
		if err := validateWarnings(item.Warnings); err != nil {
			return err
		}
	}
	return validateWarnings(data.Warnings)
}

func validateCapabilityBatch(raw []byte) error {
	var data model.CapabilityBatchData
	if err := json.Unmarshal(raw, &data); err != nil {
		return apperrors.New(apperrors.E7003, "capability batch data is malformed").WithCause(err.Error())
	}
	if data.InstallationID == "" || data.Fingerprint == "" {
		return apperrors.New(apperrors.E7003, "capability batch field is required")
	}
	if !sha256Pattern.MatchString(data.Fingerprint) {
		return apperrors.New(apperrors.E7003, "capability batch fingerprint must be lowercase hex sha256")
	}
	if _, ok := rawField(raw, "items"); !ok {
		return apperrors.New(apperrors.E7003, "capability batch items are required")
	}
	if data.Total != len(data.Items) || data.Succeeded+data.Failed != data.Total {
		return apperrors.New(apperrors.E7003, "capability batch counts do not match items")
	}
	for _, item := range data.Items {
		switch item.Kind {
		case "all", "list", "topic", "options", "common-args", "inspect":
		default:
			return apperrors.New(apperrors.E7003, "capability batch item kind is invalid").WithDetails(map[string]any{"kind": item.Kind})
		}
		if item.Error != nil && !apperrors.IsKnown(item.Error.Code) {
			return apperrors.New(apperrors.E7003, "capability batch item error code is not registered").WithDetails(map[string]any{"code": item.Error.Code})
		}
	}
	return validateWarnings(data.Warnings)
}

func validateCapabilityCheckArgs(raw []byte) error {
	var data model.CapabilityCheckArgsData
	if err := json.Unmarshal(raw, &data); err != nil {
		return apperrors.New(apperrors.E7003, "capability check-args data is malformed").WithCause(err.Error())
	}
	if data.InstallationID == "" || data.Fingerprint == "" {
		return apperrors.New(apperrors.E7003, "capability check-args field is required")
	}
	if !sha256Pattern.MatchString(data.Fingerprint) {
		return apperrors.New(apperrors.E7003, "capability check-args fingerprint must be lowercase hex sha256")
	}
	if _, ok := rawField(raw, "results"); !ok {
		return apperrors.New(apperrors.E7003, "capability check-args results are required")
	}
	if data.Total != len(data.Results) || data.Valid+data.Invalid != data.Total {
		return apperrors.New(apperrors.E7003, "capability check-args counts do not match results")
	}
	for _, r := range data.Results {
		switch r.Mode {
		case "full", "partial":
		default:
			return apperrors.New(apperrors.E7003, "capability check-args mode is invalid").WithDetails(map[string]any{"mode": r.Mode})
		}
		switch r.ProbeStatus {
		case "passed", "failed", "skipped":
		default:
			return apperrors.New(apperrors.E7003, "capability check-args probe_status is invalid").WithDetails(map[string]any{"probe_status": r.ProbeStatus})
		}
		switch r.ProbeInputMode {
		case "", "real_input", "synthetic", "mixed", "lavfi", "none":
		default:
			return apperrors.New(apperrors.E7003, "capability check-args probe_input_mode is invalid").WithDetails(map[string]any{"probe_input_mode": r.ProbeInputMode})
		}
		for _, diag := range r.Diagnostics {
			switch diag.Severity {
			case "error", "warning", "info":
			default:
				return apperrors.New(apperrors.E7003, "capability check-args diagnostic severity is invalid").WithDetails(map[string]any{"severity": diag.Severity})
			}
		}
	}
	return validateWarnings(data.Warnings)
}

func validateCapabilityProfileCommand(command string, profile model.CapabilityProfileData) error {
	if command != "capabilities" {
		return apperrors.New(apperrors.E7003, "command emits an unexpected capability profile payload").
			WithDetails(map[string]any{"command": command})
	}
	if profile.InstallationID == "" || profile.Fingerprint == "" {
		return apperrors.New(apperrors.E7003, "capability profile field is required")
	}
	if !sha256Pattern.MatchString(profile.Fingerprint) {
		return apperrors.New(apperrors.E7003, "capability profile fingerprint must be lowercase hex sha256")
	}
	return validateWarnings(profile.Warnings)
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
