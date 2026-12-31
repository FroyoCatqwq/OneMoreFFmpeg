package mcp

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	maxMCPParamStrLen   = 4096
	maxMCPWhereExprLen  = 1024
	maxMCPCheckCommands = 16
	maxMCPBatchItems    = 32
	maxMCPInspectArgs   = 64
	maxMCPLimit         = 5000
)

var blockedMCPInputSchemes = []string{
	"http://", "https://", "ftp://", "ftps://",
	"rtmp://", "rtmps://", "rtsp://", "rtsps://",
	"tcp://", "udp://", "rtp://", "srt://",
	"smb://", "cifs://",
	"file://", "pipe:", "concat:", "subfile:", "crypto:", "data:",
}

// TargetInput identifies a specific FFmpeg installation (all fields optional;
// at most one selector should be set).
type TargetInput struct {
	InstallationID string `json:"installation_id,omitempty" jsonschema:"Optional managed or discovered installation ID (from ffmpeg_detect)"`
	Dir            string `json:"dir,omitempty" jsonschema:"Optional explicit directory containing the FFmpeg binary"`
	FFmpeg         string `json:"ffmpeg,omitempty" jsonschema:"Optional explicit path to the ffmpeg executable"`
}

func (t TargetInput) validate() error {
	if err := validateControlFree("installation_id", t.InstallationID, maxMCPParamStrLen); err != nil {
		return err
	}
	if err := validateLocalTargetPath("dir", t.Dir); err != nil {
		return err
	}
	return validateLocalTargetPath("ffmpeg", t.FFmpeg)
}

func (t TargetInput) toTargetSpec(commandLabel string) engine.TargetSpec {
	return engine.TargetSpec{
		InstallationID: strings.TrimSpace(t.InstallationID),
		Dir:            strings.TrimSpace(t.Dir),
		FFmpegPath:     strings.TrimSpace(t.FFmpeg),
		RequireUsable:  true,
		CommandLabel:   commandLabel,
	}
}

type renderQuery struct {
	Command string
	Detail  string
	Where   string
	Limit   int
	Cursor  string
}

func (q renderQuery) validate() error {
	if err := validateControlFree("detail", q.Detail, 64); err != nil {
		return err
	}
	if err := validateControlFree("where", q.Where, maxMCPWhereExprLen); err != nil {
		return err
	}
	if err := validateControlFree("cursor", q.Cursor, 256); err != nil {
		return err
	}
	if q.Limit < 0 || q.Limit > maxMCPLimit {
		return apperrors.New(apperrors.E1001, fmt.Sprintf("limit must be between 0 and %d", maxMCPLimit))
	}
	return nil
}

func readOnlyAnnotations(title string, openWorld bool) *sdkmcp.ToolAnnotations {
	return &sdkmcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    true,
		DestructiveHint: new(false),
		IdempotentHint:  true,
		OpenWorldHint:   new(openWorld),
	}
}

func validateControlFree(field, s string, maxLen int) error {
	if len(s) > maxLen {
		return apperrors.New(apperrors.E1001, fmt.Sprintf("%s exceeds maximum length (%d bytes)", field, maxLen))
	}
	if simd.HasControlOrNewlineString(s) {
		return apperrors.New(apperrors.E1001, fmt.Sprintf("%s contains disallowed control characters", field))
	}
	return nil
}

func validateStringSlice(field string, values []string, maxItems, maxItemLen int) error {
	if len(values) > maxItems {
		return apperrors.New(apperrors.E1001, fmt.Sprintf("%s exceeds maximum count (%d)", field, maxItems))
	}
	for i, v := range values {
		if err := validateControlFree(fmt.Sprintf("%s[%d]", field, i), v, maxItemLen); err != nil {
			return err
		}
	}
	return nil
}

func validateLocalInputPath(raw string) error {
	return validateLocalTargetPath("input", raw)
}

func validateLocalTargetPath(field, raw string) error {
	if err := validateControlFree(field, raw, maxMCPParamStrLen); err != nil {
		return err
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if len(trimmed) >= 2 && (trimmed[0] == '\\' || trimmed[0] == '/') && (trimmed[1] == '\\' || trimmed[1] == '/') {
		return apperrors.New(apperrors.E1001, fmt.Sprintf("remote UNC/SMB %s paths are not permitted in read-only MCP mode", field))
	}
	low := strings.ToLower(trimmed)
	for _, scheme := range blockedMCPInputSchemes {
		if strings.HasPrefix(low, scheme) {
			return apperrors.New(apperrors.E1001, fmt.Sprintf("%s scheme %q is not permitted in read-only MCP mode", field, scheme))
		}
	}
	return nil
}

func resolveDetail(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return string(contractv2.DetailCompact)
	}
	return trimmed
}

func renderToolResult(q renderQuery, data any) (*sdkmcp.CallToolResult, map[string]any, error) {
	detail := resolveDetail(q.Detail)
	env, err := contractv2.RenderSingleEnvelope(contractv2.RenderOptions{
		Command:   q.Command,
		Data:      data,
		Format:    contractv2.FormatJSON,
		Detail:    detail,
		DetailSet: true,
		Where:     strings.TrimSpace(q.Where),
		Limit:     q.Limit,
		Cursor:    strings.TrimSpace(q.Cursor),
	})
	if err != nil {
		wrapped := wrapRenderError(err, contractv2.WhereCommandKey(q.Command, data))
		return toolErrorResult(q.Command, wrapped)
	}

	raw, err := contractv2.Encode(contractv2.FormatJSON, env)
	if err != nil {
		return toolErrorResult(q.Command, err)
	}
	trimmed := bytes.TrimSpace(raw)

	var structured map[string]any
	if err := json.Unmarshal(trimmed, &structured); err != nil {
		return toolErrorResult(q.Command, err)
	}

	res := &sdkmcp.CallToolResult{
		Content: []sdkmcp.Content{
			&sdkmcp.TextContent{Text: string(trimmed)},
		},
	}
	return res, structured, nil
}

func toolErrorResult(command string, err error) (*sdkmcp.CallToolResult, map[string]any, error) {
	typed := normalizeEngineError(err)
	env := contractv2.NewError(command, string(typed.Code), typed.Message, typed.Details, typed.Cause)
	raw, encErr := contractv2.Encode(contractv2.FormatJSON, env)
	text := typed.Error()
	if encErr == nil {
		text = string(bytes.TrimSpace(raw))
	}
	return &sdkmcp.CallToolResult{
		IsError: true,
		Content: []sdkmcp.Content{
			&sdkmcp.TextContent{Text: text},
		},
	}, nil, nil
}

func wrapRenderError(err error, whereKey string) error {
	if _, ok := errors.AsType[*contractv2.WhereError](err); ok {
		return apperrors.New(apperrors.E1001, contractv2.CompactWhereErrorMessage(err.Error())).
			WithCause(contractv2.WhereErrorCause(err, whereKey))
	}
	return apperrors.New(apperrors.E1001, contractv2.CompactWhereErrorMessage(err.Error()))
}

func normalizeEngineError(err error) *apperrors.Error {
	if ambig, ok := errors.AsType[*engine.AmbiguousInstallationsError](err); ok {
		return apperrors.New(apperrors.E7001, ambig.Error()).WithDetails(map[string]any{
			"count":         len(ambig.Candidates),
			"installations": engine.ToInstallationChoices(ambig.Candidates),
			"hint":          "specify installation_id, dir, or ffmpeg from ffmpeg_detect",
		})
	}
	return apperrors.From(err)
}
