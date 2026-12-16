package preflight

import (
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

const (
	FilterStatusSupported         = "supported"
	FilterStatusVerified          = "verified"
	FilterStatusDeclaredButFailed = "declared_but_failed"
	FilterStatusNotDeclared       = "not_declared"
	FilterStatusSkipped           = "skipped"
)

var (
	validStatusFilters = []string{
		FilterStatusSupported,
		FilterStatusVerified,
		FilterStatusDeclaredButFailed,
		FilterStatusNotDeclared,
		FilterStatusSkipped,
	}
	validTagFilters = []string{
		"hwaccel",
		"video",
		"audio",
		"image",
		"subtitle",
		"decoder",
		"filter",
		"encoder",
		"format",
	}
)

// NormalizeStatusFilters validates and canonicalizes `--status` filter tokens.
func NormalizeStatusFilters(raw []string) ([]string, error) {
	var out []string
	for _, item := range raw {
		tok := strings.ToLower(strings.TrimSpace(item))
		if tok == "" {
			continue
		}
		var canonical string
		switch tok {
		case "supported", "ok", "pass":
			canonical = FilterStatusSupported
		case "verified", "true_supported", "true-supported", "real_supported", "real-supported":
			canonical = FilterStatusVerified
		case "declared_but_failed", "declared-but-failed", "declared_failed", "declared-failed", "failed", "fail":
			canonical = FilterStatusDeclaredButFailed
		case "not_declared", "not-declared", "unavailable", "missing", "unsupported":
			canonical = FilterStatusNotDeclared
		case "skipped", "skip":
			canonical = FilterStatusSkipped
		default:
			return nil, apperrors.New(apperrors.E7005,
				"invalid --status filter (expected supported, verified, declared_but_failed, not_declared, or skipped)").
				WithDetails(map[string]any{"flag": "--status", "value": item, "allowed": validStatusFilters})
		}
		out = appendUnique(out, canonical)
	}
	return out, nil
}

// NormalizeTagFilters validates and canonicalizes `--tag` filter tokens.
func NormalizeTagFilters(raw []string) ([]string, error) {
	var out []string
	for _, item := range raw {
		tok := strings.ToLower(strings.TrimSpace(strings.Trim(item, "[]")))
		if tok == "" {
			continue
		}
		switch tok {
		case "hw", "hwaccels":
			tok = "hwaccel"
		case "encoders", "enc":
			tok = "encoder"
		case "decoders", "dec":
			tok = "decoder"
		case "filters":
			tok = "filter"
		case "sub", "subs", "subtitles":
			tok = "subtitle"
		case "img", "images":
			tok = "image"
		case "formats":
			tok = "format"
		}
		if !slices.Contains(validTagFilters, tok) {
			return nil, apperrors.New(apperrors.E7005,
				"invalid --tag filter (expected hwaccel, video, audio, image, subtitle, decoder, filter, encoder, or format)").
				WithDetails(map[string]any{"flag": "--tag", "value": item, "allowed": validTagFilters})
		}
		out = appendUnique(out, tok)
	}
	return out, nil
}

// ApplyOutputFilters filters Checks and FormatProbes by `--status` and `--tag`
// after execution or cache lookup, updating Summary so the /v1 contract remains
// consistent while recording UnfilteredTotal.
func ApplyOutputFilters(data model.PreflightData, statusFilters, tagFilters []string) model.PreflightData {
	if len(statusFilters) == 0 && len(tagFilters) == 0 {
		return data
	}
	unfilteredTotal := len(data.Checks) + len(data.FormatProbes)
	filteredChecks := make([]model.PreflightCheck, 0, len(data.Checks))
	for _, c := range data.Checks {
		if matchesStatusFilter(c.Status, c.Verified, statusFilters) && matchesCheckTagFilter(c, tagFilters) {
			filteredChecks = append(filteredChecks, c)
		}
	}
	filteredFormats := make([]model.PreflightFormatProbe, 0, len(data.FormatProbes))
	for _, fp := range data.FormatProbes {
		if matchesStatusFilter(fp.Status, fp.Verified, statusFilters) && matchesFormatTagFilter(fp, tagFilters) {
			filteredFormats = append(filteredFormats, fp)
		}
	}

	data.Checks = filteredChecks
	data.FormatProbes = filteredFormats
	data.StatusFilter = slices.Clone(statusFilters)
	data.TagFilter = slices.Clone(tagFilters)
	data.UnfilteredTotal = unfilteredTotal
	data.Summary = buildPreflightSummary(filteredChecks, filteredFormats)
	return data.Normalize()
}

func matchesStatusFilter(status string, verified bool, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	for _, f := range filters {
		switch f {
		case FilterStatusVerified:
			if status == model.PreflightStatusSupported && verified {
				return true
			}
		default:
			if status == f {
				return true
			}
		}
	}
	return false
}

func matchesCheckTagFilter(c model.PreflightCheck, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	for _, f := range filters {
		if c.Kind == f || (c.MediaType != "" && c.MediaType == f) {
			return true
		}
	}
	return false
}

func matchesFormatTagFilter(fp model.PreflightFormatProbe, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	for _, f := range filters {
		if f == "format" {
			return true
		}
		if slices.Contains(fp.MediaTypes, f) {
			return true
		}
		for _, d := range fp.EncoderDetails {
			if d.MediaType == f {
				return true
			}
		}
	}
	return false
}
