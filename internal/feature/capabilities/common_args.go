package capabilities

import (
	"fmt"
	"regexp"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

var commonArgPattern = regexp.MustCompile(`^-[A-Za-z0-9._+:?-]+$`)

// CommonArgQuery describes a validated single FFmpeg CLI/AVOption argument query.
type CommonArgQuery struct {
	Raw             string
	Flag            string
	BaseFlag        string
	StreamSpecifier string
	StreamTarget    string
	Aliases         []string
	SearchKeys      []string
}

// ParseCommonArgQuery validates and decomposes a single FFmpeg CLI/AVOption
// query such as `-bufsize`, `-crf`, `-c:v`, or `-b:a:0`. Leading `-` is mandatory,
// and compound value/filter expressions are rejected.
func ParseCommonArgQuery(raw string) (CommonArgQuery, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return CommonArgQuery{}, apperrors.New(apperrors.E7001,
			"argument is required: pass a single FFmpeg argument starting with '-' (e.g. -bufsize, -crf, -c:v)")
	}
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return CommonArgQuery{}, apperrors.New(apperrors.E7001,
			"expected a single FFmpeg argument expression without spaces (e.g. -bufsize, -crf, -c:v)").
			WithDetails(map[string]any{"arg": raw})
	}
	if !strings.HasPrefix(trimmed, "-") {
		return CommonArgQuery{}, apperrors.New(apperrors.E7001,
			"FFmpeg argument must start with '-' (e.g. -bufsize, -crf, -c:v)").
			WithDetails(map[string]any{"arg": trimmed})
	}
	if trimmed == "-" || trimmed == "--" || strings.Contains(trimmed, "=") || !commonArgPattern.MatchString(trimmed) {
		return CommonArgQuery{}, apperrors.New(apperrors.E7001,
			"invalid FFmpeg argument syntax; pass a single flag such as -bufsize, -crf, or -c:v").
			WithDetails(map[string]any{"arg": trimmed})
	}

	base, spec, hasColon := strings.Cut(trimmed, ":")
	if hasColon && (base == "-" || base == "--" || strings.TrimSpace(spec) == "") {
		return CommonArgQuery{}, apperrors.New(apperrors.E7001,
			"invalid stream specifier syntax (expected -<flag>:<stream_spec>, e.g. -c:v or -b:a:0)").
			WithDetails(map[string]any{"arg": trimmed})
	}

	q := CommonArgQuery{
		Raw:             raw,
		Flag:            trimmed,
		BaseFlag:        base,
		StreamSpecifier: spec,
		SearchKeys:      []string{base},
	}
	if spec != "" {
		q.StreamTarget = describeStreamSpecifier(spec)
		q.SearchKeys = appendUniqueStr(q.SearchKeys, trimmed)
	}
	applyCommonArgAliases(&q)
	return q, nil
}

// ParseCommonArgQueries parses either a single dashed FFmpeg argument
// (`-bufsize`) or a bracket list (`[-bufsize|-crf]` or `[-bufsize,-crf]`).
// Each item must still be a valid single dashed argument without embedded
// spaces (compound expressions like `-vf yadif` are rejected).
func ParseCommonArgQueries(raw string) ([]CommonArgQuery, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, apperrors.New(apperrors.E7001,
			"argument is required: pass a single FFmpeg argument (-bufsize) or bracket list ([-bufsize|-crf])")
	}
	if strings.HasPrefix(trimmed, "[") || strings.HasSuffix(trimmed, "]") {
		if !strings.HasPrefix(trimmed, "[") || !strings.HasSuffix(trimmed, "]") {
			return nil, apperrors.New(apperrors.E7001,
				"invalid multi-argument syntax; use [-args1|-args2] (e.g. [-bufsize|-crf])").
				WithDetails(map[string]any{"arg": raw})
		}
		inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		if inner == "" || strings.ContainsAny(inner, "[]") {
			return nil, apperrors.New(apperrors.E7001,
				"invalid multi-argument syntax; use [-args1|-args2] with non-empty arguments starting with '-'").
				WithDetails(map[string]any{"arg": raw})
		}
		parts := splitMultiArgList(inner)
		queries := make([]CommonArgQuery, 0, len(parts))
		seen := make(map[string]struct{}, len(parts))
		for _, part := range parts {
			item := strings.TrimSpace(part)
			if item == "" {
				return nil, apperrors.New(apperrors.E7001,
					"empty argument in list; expected [-args1|-args2] (e.g. [-bufsize|-crf])").
					WithDetails(map[string]any{"arg": raw})
			}
			q, err := ParseCommonArgQuery(item)
			if err != nil {
				return nil, err
			}
			if _, ok := seen[q.Flag]; ok {
				continue
			}
			seen[q.Flag] = struct{}{}
			queries = append(queries, q)
		}
		return queries, nil
	}

	q, err := ParseCommonArgQuery(trimmed)
	if err != nil {
		return nil, err
	}
	return []CommonArgQuery{q}, nil
}

// splitMultiArgList splits on '|' or ',' while preserving empty segments so
// malformed lists like "[-bufsize|]" or "[-bufsize,]" are still rejected.
func splitMultiArgList(inner string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(inner); i++ {
		if inner[i] == '|' || inner[i] == ',' {
			parts = append(parts, inner[start:i])
			start = i + 1
		}
	}
	parts = append(parts, inner[start:])
	return parts
}

func firstStreamTypeToken(spec string) string {
	for part := range strings.SplitSeq(spec, ":") {
		switch part {
		case "v", "V":
			return "v"
		case "a", "s", "d", "t":
			return part
		}
	}
	return ""
}

func describeStreamSpecifier(spec string) string {
	if spec == "" {
		return ""
	}
	parts := strings.Split(spec, ":")
	notes := make([]string, 0, len(parts))
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		switch {
		case part == "v":
			notes = append(notes, "video streams")
		case part == "V":
			notes = append(notes, "video streams (excluding attached pictures)")
		case part == "a":
			notes = append(notes, "audio streams")
		case part == "s":
			notes = append(notes, "subtitle streams")
		case part == "d":
			notes = append(notes, "data streams")
		case part == "t":
			notes = append(notes, "attachment streams")
		case part == "u":
			notes = append(notes, "usable streams")
		case part == "p" && i+1 < len(parts):
			notes = append(notes, "program "+parts[i+1])
			i++
		case part == "i" && i+1 < len(parts):
			notes = append(notes, "stream id "+parts[i+1])
			i++
		case part == "m" && i+1 < len(parts):
			if i+2 < len(parts) {
				notes = append(notes, fmt.Sprintf("metadata %s=%s", parts[i+1], parts[i+2]))
				i += 2
			} else {
				notes = append(notes, "metadata key "+parts[i+1])
				i++
			}
		case isAllDigits(part):
			notes = append(notes, "stream index #"+part)
		default:
			notes = append(notes, "specifier "+part)
		}
	}
	return strings.Join(notes, ", ")
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func appendUniqueStr(dst []string, items ...string) []string {
	for _, item := range items {
		if item == "" {
			continue
		}
		found := false
		for _, existing := range dst {
			if existing == item {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, item)
		}
	}
	return dst
}
