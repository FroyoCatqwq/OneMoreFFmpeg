package rpcclient

import (
	"strings"

	"connectrpc.com/connect/v2"
)

const ServicePrefix = "/omf.v2.Service/"

// Canonical Connect-RPC v2 procedure specifications for OneMoreFFmpeg.
var (
	SpecPing = connect.Spec{
		Procedure:        ServicePrefix + "Ping",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecMethods = connect.Spec{
		Procedure:        ServicePrefix + "Methods",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecVersion = connect.Spec{
		Procedure:        ServicePrefix + "Version",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecHardware = connect.Spec{
		Procedure:        ServicePrefix + "Hardware",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecDetect = connect.Spec{
		Procedure:        ServicePrefix + "Detect",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecDoctor = connect.Spec{
		Procedure:        ServicePrefix + "Doctor",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecValidate = connect.Spec{
		Procedure:        ServicePrefix + "Validate",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecCapabilitiesList = connect.Spec{
		Procedure:        ServicePrefix + "CapabilitiesList",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecCapabilitiesTopic = connect.Spec{
		Procedure:        ServicePrefix + "CapabilitiesTopic",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecCapabilitiesOptions = connect.Spec{
		Procedure:        ServicePrefix + "CapabilitiesOptions",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecCapabilitiesProfile = connect.Spec{
		Procedure:        ServicePrefix + "CapabilitiesProfile",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecCapabilitiesCommonArgs = connect.Spec{
		Procedure:        ServicePrefix + "CapabilitiesCommonArgs",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecCapabilitiesInspect = connect.Spec{
		Procedure:        ServicePrefix + "CapabilitiesInspect",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecCapabilitiesBatch = connect.Spec{
		Procedure:        ServicePrefix + "CapabilitiesBatch",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecCapabilitiesCheckArgs = connect.Spec{
		Procedure:        ServicePrefix + "CapabilitiesCheckArgs",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecPreflight = connect.Spec{
		Procedure:        ServicePrefix + "Preflight",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
	SpecExec = connect.Spec{
		Procedure:        ServicePrefix + "Exec",
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyUnknown,
	}
	SpecExecStream = connect.Spec{
		Procedure:        ServicePrefix + "ExecStream",
		StreamType:       connect.StreamTypeServer,
		IdempotencyLevel: connect.IdempotencyUnknown,
	}
	SpecPreflightStream = connect.Spec{
		Procedure:        ServicePrefix + "PreflightStream",
		StreamType:       connect.StreamTypeServer,
		IdempotencyLevel: connect.IdempotencyNoSideEffects,
	}
)

// ResolveSpec maps a full Connect procedure path ("/omf.v2.Service/Ping"),
// short method name ("Ping"), or legacy dot name ("omf.ping") to a connect.Spec.
func ResolveSpec(nameOrProcedure string) (connect.Spec, bool) {
	trimmed := strings.TrimSpace(nameOrProcedure)
	switch trimmed {
	case SpecPing.Procedure, "Ping", "ping", "omf.ping":
		return SpecPing, true
	case SpecMethods.Procedure, "Methods", "methods", "omf.methods":
		return SpecMethods, true
	case SpecVersion.Procedure, "Version", "version", "omf.version":
		return SpecVersion, true
	case SpecHardware.Procedure, "Hardware", "hardware", "omf.hardware":
		return SpecHardware, true
	case SpecDetect.Procedure, "Detect", "detect", "omf.detect":
		return SpecDetect, true
	case SpecDoctor.Procedure, "Doctor", "doctor", "omf.doctor":
		return SpecDoctor, true
	case SpecValidate.Procedure, "Validate", "validate", "omf.validate":
		return SpecValidate, true
	case SpecCapabilitiesList.Procedure, "CapabilitiesList", "capabilities.list", "omf.capabilities.list":
		return SpecCapabilitiesList, true
	case SpecCapabilitiesTopic.Procedure, "CapabilitiesTopic", "capabilities.topic", "omf.capabilities.topic":
		return SpecCapabilitiesTopic, true
	case SpecCapabilitiesOptions.Procedure, "CapabilitiesOptions", "capabilities.options", "omf.capabilities.options":
		return SpecCapabilitiesOptions, true
	case SpecCapabilitiesProfile.Procedure, "CapabilitiesProfile", "capabilities.profile", "omf.capabilities.profile":
		return SpecCapabilitiesProfile, true
	case SpecCapabilitiesCommonArgs.Procedure, "CapabilitiesCommonArgs", "capabilities.common_args", "capabilities.common-args", "omf.capabilities.common_args":
		return SpecCapabilitiesCommonArgs, true
	case SpecCapabilitiesInspect.Procedure, "CapabilitiesInspect", "capabilities.inspect", "omf.capabilities.inspect":
		return SpecCapabilitiesInspect, true
	case SpecCapabilitiesBatch.Procedure, "CapabilitiesBatch", "capabilities.batch", "omf.capabilities.batch":
		return SpecCapabilitiesBatch, true
	case SpecCapabilitiesCheckArgs.Procedure, "CapabilitiesCheckArgs", "capabilities.check_args", "capabilities.check-args", "omf.capabilities.check_args":
		return SpecCapabilitiesCheckArgs, true
	case SpecPreflight.Procedure, "Preflight", "preflight", "omf.preflight":
		return SpecPreflight, true
	case SpecExec.Procedure, "Exec", "exec", "omf.exec":
		return SpecExec, true
	case SpecExecStream.Procedure, "ExecStream", "exec.stream", "omf.exec.stream":
		return SpecExecStream, true
	case SpecPreflightStream.Procedure, "PreflightStream", "preflight.stream", "omf.preflight.stream":
		return SpecPreflightStream, true
	default:
		if strings.HasPrefix(trimmed, "/") {
			return connect.Spec{Procedure: trimmed, StreamType: connect.StreamTypeUnary}, false
		}
		return connect.Spec{Procedure: ServicePrefix + trimmed, StreamType: connect.StreamTypeUnary}, false
	}
}

// MethodCatalog returns the built-in Connect-RPC v2 procedures exported by the server.
func MethodCatalog() []MethodInfo {
	return []MethodInfo{
		{Name: "omf.ping", Procedure: SpecPing.Procedure, Description: "Health and server metadata check", ReadOnly: true},
		{Name: "omf.methods", Procedure: SpecMethods.Procedure, Description: "List supported Connect-RPC v2 procedures", ReadOnly: true},
		{Name: "omf.exec", Procedure: SpecExec.Procedure, Description: "Execute a OneMoreFFmpeg command in-process and return structured v2 output", ReadOnly: false},
		{Name: "omf.exec.stream", Procedure: SpecExecStream.Procedure, Description: "Server-stream live NDJSON frames for a OneMoreFFmpeg command", ReadOnly: false, Streaming: true},
		{Name: "omf.version", Procedure: SpecVersion.Procedure, Description: "Query OneMoreFFmpeg build and runtime metadata", ReadOnly: true},
		{Name: "omf.hardware", Procedure: SpecHardware.Procedure, Description: "Query detected CPU/GPU/RAM hardware profile", ReadOnly: true},
		{Name: "omf.detect", Procedure: SpecDetect.Procedure, Description: "Discover installed FFmpeg builds", ReadOnly: true},
		{Name: "omf.doctor", Procedure: SpecDoctor.Procedure, Description: "Run environment and installation health diagnostics", ReadOnly: true},
		{Name: "omf.validate", Procedure: SpecValidate.Procedure, Description: "Validate an FFmpeg/ffprobe/ffplay installation in real time", ReadOnly: true},
		{Name: "omf.capabilities.list", Procedure: SpecCapabilitiesList.Procedure, Description: "Query FFmpeg capability list (encoders, decoders, filters, etc.)", ReadOnly: true},
		{Name: "omf.capabilities.topic", Procedure: SpecCapabilitiesTopic.Procedure, Description: "Query FFmpeg help topic or common option documentation", ReadOnly: true},
		{Name: "omf.capabilities.options", Procedure: SpecCapabilitiesOptions.Procedure, Description: "Query FFmpeg CLI common options (basic, long, or full)", ReadOnly: true},
		{Name: "omf.capabilities.profile", Procedure: SpecCapabilitiesProfile.Procedure, Description: "Query aggregated lightweight FFmpeg capability build profile", ReadOnly: true},
		{Name: "omf.capabilities.common_args", Procedure: SpecCapabilitiesCommonArgs.Procedure, Description: "Look up FFmpeg CLI argument definitions and aliases", ReadOnly: true},
		{Name: "omf.capabilities.inspect", Procedure: SpecCapabilitiesInspect.Procedure, Description: "Inspect compound FFmpeg argument expressions and filter chains", ReadOnly: true},
		{Name: "omf.capabilities.batch", Procedure: SpecCapabilitiesBatch.Procedure, Description: "Execute multiple FFmpeg capability queries concurrently", ReadOnly: true},
		{Name: "omf.capabilities.check_args", Procedure: SpecCapabilitiesCheckArgs.Procedure, Description: "Validate FFmpeg command lines (static, dry-run, and optional decode round-trip)", ReadOnly: true},
		{Name: "omf.preflight", Procedure: SpecPreflight.Procedure, Description: "Run FFmpeg preflight compatibility checks", ReadOnly: true},
		{Name: "omf.preflight.stream", Procedure: SpecPreflightStream.Procedure, Description: "Server-stream FFmpeg preflight checks and format probes", ReadOnly: true, Streaming: true},
	}
}
