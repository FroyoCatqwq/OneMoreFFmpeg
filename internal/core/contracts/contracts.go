// Package contracts validates CLI JSON examples and the error-code registry.
package contracts

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

var (
	codePattern       = regexp.MustCompile(`\bOMF-[EW][0-9]{4}\b`)
	sha256Pattern     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	artifactIDPattern = regexp.MustCompile(`^art-[0-9a-f]{16}$`)
)

var knownCommands = map[string]struct{}{
	"version":                  {},
	"detect":                   {},
	"validate":                 {},
	"capabilities":             {},
	"provider.list":            {},
	"provider.add":             {},
	"resolve":                  {},
	"download":                 {},
	"install":                  {},
	"env.status":               {},
	"env.set":                  {},
	"env.unset":                {},
	"env.rollback":             {},
	"doctor":                   {},
	"uninstall":                {},
	"upgrade":                  {},
	"one-key-install-ffmpeg":   {},
	"one-key-uninstall-ffmpeg": {},
	"journal.list":             {},
	"journal.rollback":         {},
	"update":                   {},
	"hardware":                 {},
	"preflight":                {},
}

// commandDataSchemas is the authoritative command -> allowed data.schema map.
// It is shared by example validation, freeze tests and runtime result output so
// a command can never emit a schema it is not contracted to emit.
var commandDataSchemas = map[string][]string{
	"version":                  {model.VersionSchema},
	"detect":                   {model.DetectSchema},
	"validate":                 {model.ValidateSchema},
	"capabilities":             {model.CapabilitiesSchema, model.CapabilityListSchema, model.CapabilityHelpSchema, model.CapabilityInspectSchema, model.CapabilityBatchSchema, model.CapabilityCheckArgsSchema}, // --only emits capability-list; --help-topic/topic/options/common-args emits capability-help; inspect/batch/check-args emit their dedicated v1 schemas
	"provider.list":            {model.ProviderListSchema},
	"provider.add":             {model.ProviderAddSchema},
	"resolve":                  {model.ReleaseSchema},
	"download":                 {model.ArtifactSchema},
	"install":                  {model.InstallSchema},
	"env.status":               {model.EnvStatusSchema},
	"env.set":                  {model.EnvSetSchema},
	"env.unset":                {model.EnvSetSchema},
	"env.rollback":             {model.EnvSetSchema},
	"doctor":                   {model.DoctorSchema},
	"uninstall":                {model.UninstallSchema},
	"upgrade":                  {model.UpgradeSchema},
	"one-key-install-ffmpeg":   {model.InstallSchema},
	"one-key-uninstall-ffmpeg": {model.UninstallSchema},
	"journal.list":             {model.JournalListSchema},
	"journal.rollback":         {model.JournalActionSchema},
	"update":                   {model.UpdateSchema},
	"hardware":                 {model.HardwareSchema},
	"preflight":                {model.PreflightSchema},
}

// CommandDataSchemas returns a deep copy of the command -> allowed data.schema map.
func CommandDataSchemas() map[string][]string {
	out := make(map[string][]string, len(commandDataSchemas))
	for cmd, schemas := range commandDataSchemas {
		out[cmd] = slices.Clone(schemas)
	}
	return out
}

// AllowedDataSchemas returns a copy of the allowed data schemas for command.
func AllowedDataSchemas(command string) ([]string, bool) {
	schemas, ok := commandDataSchemas[command]
	if !ok {
		return nil, false
	}
	return slices.Clone(schemas), true
}

// ValidateCommand checks that a result command is part of the frozen CLI set.
func ValidateCommand(command string) error {
	if _, ok := knownCommands[command]; !ok {
		return apperrors.New(apperrors.E7003, "unknown result.command").WithDetails(map[string]any{"command": command})
	}
	return nil
}

// ValidateResult validates the command name, data.schema membership,
// (command, data.schema) compatibility, and schema-specific fields in a single
// JSON serialization pass. It is the runtime hot path used by CLI writeResult.
func ValidateResult(command string, data any) error {
	if err := ValidateCommand(command); err != nil {
		return err
	}
	if profile, ok := data.(model.CapabilityProfileData); ok {
		return validateCapabilityProfileCommand(command, profile)
	}
	if profile, ok := data.(*model.CapabilityProfileData); ok && profile != nil {
		return validateCapabilityProfileCommand(command, *profile)
	}
	raw, object, schema, err := marshalDataObject(data)
	if err != nil {
		return err
	}
	if schema == "" {
		return apperrors.New(apperrors.E7003, "data.schema is required")
	}
	if !model.IsKnownDataSchema(schema) {
		return apperrors.New(apperrors.E7003, "unknown data.schema").WithDetails(map[string]any{"schema": schema})
	}
	allowed := commandDataSchemas[command]
	if !slices.Contains(allowed, schema) {
		return apperrors.New(apperrors.E7003, "command emits an unexpected data.schema").
			WithDetails(map[string]any{"command": command, "schema": schema, "allowed": allowed})
	}
	return validateDataFieldsRaw(schema, raw, object)
}

func marshalDataObject(data any) ([]byte, map[string]any, string, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, nil, "", apperrors.New(apperrors.E7006, "data cannot be serialized").WithCause(err.Error())
	}
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, nil, "", apperrors.New(apperrors.E7003, "data is not a JSON object").WithCause(err.Error())
	}
	schema, _ := object["schema"].(string)
	return raw, object, schema, nil
}

// ValidateCommandData checks that (command, data.schema) is an allowed pair.
// It is the single source of truth used at runtime and for golden examples.
func ValidateCommandData(command string, data any) error {
	if err := ValidateCommand(command); err != nil {
		return err
	}
	_, _, schema, err := marshalDataObject(data)
	if err != nil {
		return err
	}
	allowed := commandDataSchemas[command]
	if slices.Contains(allowed, schema) {
		return nil
	}
	return apperrors.New(apperrors.E7003, "command emits an unexpected data.schema").
		WithDetails(map[string]any{"command": command, "schema": schema, "allowed": allowed})
}

// ErrorObjectFieldsAreValid enforces the published error-envelope field rules.
func ErrorObjectFieldsAreValid(code, message string, details map[string]any, cause string) error {
	if !apperrors.IsKnown(code) {
		return apperrors.New(apperrors.E7003, "unknown error.code").WithDetails(map[string]any{"code": code})
	}
	if message == "" || utf8.RuneCountInString(message) > 200 {
		return apperrors.New(apperrors.E7003, "error.message must be 1..200 characters")
	}
	if details == nil {
		return apperrors.New(apperrors.E7003, "error.details must be an object")
	}
	if cause != "" {
		if utf8.RuneCountInString(cause) > 500 {
			return apperrors.New(apperrors.E7003, "error.cause must be at most 500 characters")
		}
		if looksLikeCredential(cause) {
			return apperrors.New(apperrors.E7003, "error.cause must not contain credentials")
		}
	}
	return nil
}

func ValidateData(data any) error {
	_, _, schema, err := marshalDataObject(data)
	if err != nil {
		return err
	}
	if schema == "" {
		return apperrors.New(apperrors.E7003, "data.schema is required")
	}
	if !model.IsKnownDataSchema(schema) {
		return apperrors.New(apperrors.E7003, "unknown data.schema").WithDetails(map[string]any{"schema": schema})
	}
	return nil
}

// ValidateDataFields validates the schema-specific fields of a runtime data
// object. It is used by both example validation and CLI output so stdout JSON
// cannot silently violate the published contract.
func ValidateDataFields(data any) error {
	raw, object, schema, err := marshalDataObject(data)
	if err != nil {
		return err
	}
	if schema == "" {
		return apperrors.New(apperrors.E7003, "data.schema is required")
	}
	if !model.IsKnownDataSchema(schema) {
		return apperrors.New(apperrors.E7003, "unknown data.schema").WithDetails(map[string]any{"schema": schema})
	}
	return validateDataFieldsRaw(schema, raw, object)
}

func ValidateExample(path string) error {
	// #nosec G304 -- reads contract JSON file from caller-provided path
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return err
	}
	schema, _ := obj["schema"].(string)
	switch schema {
	case model.ResultSchema:
		ok, okType := obj["ok"].(bool)
		if !okType || !ok {
			return apperrors.New(apperrors.E7003, "result.ok must be true")
		}
		command, ok := obj["command"].(string)
		if !ok || command == "" {
			return apperrors.New(apperrors.E7003, "result.command is required")
		}
		data, ok := obj["data"].(map[string]any)
		if !ok {
			return apperrors.New(apperrors.E7003, "result.data is required")
		}
		dataSchema, ok := data["schema"].(string)
		if !ok || dataSchema == "" {
			return apperrors.New(apperrors.E7003, "result.data.schema is required")
		}
		if !model.IsKnownDataSchema(dataSchema) {
			return apperrors.New(apperrors.E7003, "unknown result.data.schema").WithDetails(map[string]any{"schema": dataSchema})
		}
		// The example must use a schema the command is actually allowed to emit.
		if err := ValidateCommandData(command, data); err != nil {
			return err
		}
		if err := validateDataFields(dataSchema, data); err != nil {
			return err
		}
	case model.ErrorSchema:
		ok, okType := obj["ok"].(bool)
		if !okType || ok {
			return apperrors.New(apperrors.E7003, "error.ok must be false")
		}
		code, ok := obj["code"].(string)
		if !ok || code == "" {
			return apperrors.New(apperrors.E7003, "error.code is required")
		}
		message, ok := obj["message"].(string)
		if !ok {
			return apperrors.New(apperrors.E7003, "error.message is required")
		}
		details, _ := obj["details"].(map[string]any)
		cause, _ := obj["cause"].(string)
		if rawCause, present := obj["cause"]; present {
			if _, ok := rawCause.(string); !ok {
				return apperrors.New(apperrors.E7003, "error.cause must be a string")
			}
		}
		if err := ErrorObjectFieldsAreValid(code, message, details, cause); err != nil {
			return err
		}
	default:
		return apperrors.New(apperrors.E7003, "unknown example schema")
	}
	return nil
}

func ValidateExamplesDir(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		if err := ValidateExample(filepath.Join(dir, entry.Name())); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func validateDataFields(schema string, data map[string]any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return apperrors.New(apperrors.E7003, "data cannot be serialized").WithCause(err.Error())
	}
	return validateDataFieldsRaw(schema, raw, data)
}

func validateDataFieldsRaw(schema string, raw []byte, data map[string]any) error {
	switch schema {
	case model.ProviderListSchema:
		return validateProviderList(raw)
	case model.ProviderAddSchema:
		return validateProviderAdd(raw)
	case model.ReleaseSchema:
		return validateRelease(raw)
	case model.ArtifactSchema:
		return validateArtifact(raw, data)
	case model.CapabilitiesSchema:
		return validateCapabilities(data)
	case model.InstallSchema:
		return validateInstall(raw)
	case model.CapabilityListSchema:
		return validateCapabilityList(raw)
	case model.CapabilityHelpSchema:
		return validateCapabilityHelp(raw)
	case model.CapabilityInspectSchema:
		return validateCapabilityInspect(raw)
	case model.CapabilityBatchSchema:
		return validateCapabilityBatch(raw)
	case model.CapabilityCheckArgsSchema:
		return validateCapabilityCheckArgs(raw)
	case model.VersionSchema:
		return validateVersionData(raw)
	case model.DetectSchema:
		return validateDetectData(raw)
	case model.ValidateSchema:
		return validateValidateData(raw)
	case model.EnvStatusSchema:
		return validateEnvStatus(raw)
	case model.EnvSetSchema:
		return validateEnvSet(raw)
	case model.DoctorSchema:
		return validateDoctorData(raw)
	case model.UninstallSchema:
		return validateUninstallData(raw)
	case model.JournalListSchema:
		return validateJournalList(raw)
	case model.JournalActionSchema:
		return validateJournalAction(raw)
	case model.UpdateSchema:
		return validateUpdateData(raw)
	case model.UpgradeSchema:
		return validateUpgradeData(raw)
	case model.HardwareSchema:
		return validateHardwareData(raw)
	case model.PreflightSchema:
		return validatePreflightData(raw)
	}
	return nil
}

func rawField(raw []byte, name string) (any, bool) {
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, false
	}
	value, ok := object[name]
	return value, ok
}

// looksLikeCredential is a conservative guard for golden error examples: a
// documented cause must be a human-readable summary, never a token or header.
func looksLikeCredential(value string) bool {
	lower := strings.ToLower(value)
	for _, marker := range []string{"authorization:", "bearer ", "ghp_", "github_pat_", "token=", "api_key="} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func validateWarnings(warnings []model.Warning) error {
	for _, warning := range warnings {
		if !apperrors.IsKnown(warning.Code) {
			return apperrors.New(apperrors.E7003, "warning code is not registered").WithDetails(map[string]any{"code": warning.Code})
		}
	}
	return nil
}

func ValidateErrorRegistryDocs(path string, isKnown func(string) bool) error {
	// #nosec G304 -- reads contract fixture/schema JSON from caller-provided path
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, match := range codePattern.FindAllString(string(raw), -1) {
		if seen[match] {
			continue
		}
		seen[match] = true
		if !isKnown(match) {
			return apperrors.New(apperrors.E9001, "documented code missing from registry").WithDetails(map[string]any{"code": match})
		}
	}
	return nil
}

func ValidateRegistryCoveredByDocs(path string, codes []string) error {
	// #nosec G304 -- reads contract snapshot/schema JSON from caller-provided path
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(raw)
	for _, code := range codes {
		if !strings.Contains(text, code) {
			return apperrors.New(apperrors.E9001, "registry code missing from documentation").WithDetails(map[string]any{"code": code})
		}
	}
	return nil
}
