package contractv2

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
)

// NullJSONData represents an explicit JSON `null` payload that remains non-zero
// under encoding/json/v2 `omitzero` so successful envelopes always emit `"data":null`
// when a document-level --where predicate does not match.
var NullJSONData = jsontext.Value("null")

// ValidateWhereFormatAndDetail enforces the v1.4 --where contract:
//   - --where is only allowed on json and ndjson (not text, legacy --json, cbor, or cbor-seq).
//   - When --where is set, --detail defaults to full when omitted and rejects compact/standard.
func ValidateWhereFormatAndDetail(format WireFormat, detailRaw string, detailSet bool, where string) (DetailLevel, error) {
	if strings.TrimSpace(where) == "" {
		return ParseDetailLevel(detailRaw)
	}
	if format != FormatJSON && format != FormatNDJSON {
		return "", fmt.Errorf("--where is only supported with --output-format json or ndjson (cbor and cbor-seq are not supported yet)")
	}
	if !detailSet || strings.TrimSpace(detailRaw) == "" {
		return DetailFull, nil
	}
	parsed, err := ParseDetailLevel(detailRaw)
	if err != nil {
		return "", err
	}
	if parsed != DetailFull {
		return "", fmt.Errorf("--where requires --detail full (or omit --detail to default to full); for %s output use --match/--flags or external jq/rg", parsed)
	}
	return DetailFull, nil
}

// DynamicWhere evaluates an expr-lang boolean predicate dynamically against
// real DetailFull JSON structures (both composite documents and list items).
type DynamicWhere struct {
	command string
	source  string
}

// NewDynamicWhere constructs a DynamicWhere evaluator for command and expression source.
func NewDynamicWhere(command, source string) *DynamicWhere {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" {
		return nil
	}
	return &DynamicWhere{
		command: command,
		source:  trimmed,
	}
}

// Source returns the raw expr-lang predicate string.
func (d *DynamicWhere) Source() string {
	if d == nil {
		return ""
	}
	return d.source
}

// Command returns the canonical command key associated with this filter.
func (d *DynamicWhere) Command() string {
	if d == nil {
		return ""
	}
	return d.command
}

// ToDynamicJSONMap serializes v using encoding/json/v2 and decodes it into a
// normalized map[string]any where whole-number JSON floats become int64 so
// integer comparisons (e.g. dedicated_vram_mib == 485, physical_cores >= 8)
// work naturally in expr-lang.
func ToDynamicJSONMap(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal dynamic filter input: %w", err)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, fmt.Errorf("unmarshal dynamic filter input: %w", err)
	}
	normalized := normalizeJSONNumbers(decoded)
	m, ok := normalized.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("dynamic filter input must serialize to a JSON object, got %T", normalized)
	}
	return m, nil
}

func normalizeJSONNumbers(v any) any {
	switch val := v.(type) {
	case float64:
		if !math.IsNaN(val) && !math.IsInf(val, 0) && val == math.Trunc(val) &&
			val >= float64(math.MinInt64) && val <= float64(math.MaxInt64) {
			return int64(val)
		}
		return val
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeJSONNumbers(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeJSONNumbers(item)
		}
		return out
	default:
		return v
	}
}

// MergeSchemaDefaults overlays actual JSON fields onto canonical zero-value defaults
// so omitted optional JSON fields (omitzero) remain addressable in --where expressions.
func MergeSchemaDefaults(env, defaults map[string]any) map[string]any {
	out := make(map[string]any, len(defaults)+len(env))
	maps.Copy(out, defaults)
	maps.Copy(out, env)
	return out
}

func compileDynamicEnv(source string, env map[string]any) (*vm.Program, error) {
	program, err := expr.Compile(source, expr.Env(env), expr.AsBool())
	if err != nil {
		return nil, fmt.Errorf("compile filter %q: %w", source, err)
	}
	return program, nil
}

func evalProgram(source string, program *vm.Program, env map[string]any) (bool, error) {
	out, err := expr.Run(program, env)
	if err != nil {
		return false, fmt.Errorf("eval filter %q: %w", source, err)
	}
	matched, ok := out.(bool)
	if !ok {
		return false, fmt.Errorf("filter %q returned non-bool %T", source, out)
	}
	return matched, nil
}

// EvalDocument compiles and evaluates the expression against the full JSON map of doc.
// compiled is false when compilation fails (e.g. expression references item-level shorthand fields).
func (d *DynamicWhere) EvalDocument(doc any) (matched bool, compiled bool, err error) {
	if d == nil {
		return true, true, nil
	}
	env, err := ToDynamicJSONMap(doc)
	if err != nil {
		return false, false, err
	}
	program, err := compileDynamicEnv(d.source, env)
	if err != nil {
		return false, false, err
	}
	matched, err = evalProgram(d.source, program, env)
	return matched, true, err
}

// FilterDynamicSlice filters items at DetailFull using dynamic JSON-field binding merged with
// itemDefaults, then applies cursor/limit pagination.
// compiled is false when the expression does not compile against item-level fields.
func FilterDynamicSlice[T any, V any](
	items []T,
	projector Projector[T, V],
	itemDefaults map[string]any,
	where *DynamicWhere,
	limit int,
	cursor string,
) (out []V, nextCursor string, total int, compiled bool, err error) {
	if where == nil {
		views, next, count, pageErr := FilterAndPaginate(items, DetailFull, projector, nil, limit, cursor)
		return views, next, count, true, pageErr
	}

	// Build a representative item environment for strict one-time compilation:
	// start with canonical item defaults, then overlay the first projected item's real JSON fields.
	compileEnv := make(map[string]any, len(itemDefaults))
	maps.Copy(compileEnv, itemDefaults)
	itemEnvs := make([]map[string]any, len(items))
	views := make([]V, len(items))
	for i, raw := range items {
		v := projector(raw, DetailFull)
		views[i] = v
		env, envErr := ToDynamicJSONMap(v)
		if envErr != nil {
			return nil, "", 0, false, envErr
		}
		merged := MergeSchemaDefaults(env, itemDefaults)
		itemEnvs[i] = merged
		if i == 0 {
			maps.Copy(compileEnv, merged)
		}
	}

	program, compileErr := compileDynamicEnv(where.source, compileEnv)
	if compileErr != nil {
		return nil, "", 0, false, compileErr
	}

	matched := make([]V, 0, len(items))
	for i, env := range itemEnvs {
		ok, evalErr := evalProgram(where.source, program, env)
		if evalErr != nil {
			return nil, "", 0, true, evalErr
		}
		if ok {
			matched = append(matched, views[i])
		}
	}

	paged, next, pageErr := paginateSlice(matched, limit, cursor)
	if pageErr != nil {
		return nil, "", 0, true, pageErr
	}
	return paged, next, len(matched), true, nil
}

// FilterDynamicIndices returns the paginated original indices of items matching where
// using dynamic DetailFull JSON-field binding.
func FilterDynamicIndices[T any, V any](
	items []T,
	projector Projector[T, V],
	itemDefaults map[string]any,
	where *DynamicWhere,
	limit int,
	cursor string,
) (indices []int, nextCursor string, total int, compiled bool, err error) {
	if where == nil {
		idx, next, count, pageErr := FilterSliceIndices(items, projector, nil, limit, cursor)
		return idx, next, count, true, pageErr
	}

	compileEnv := make(map[string]any, len(itemDefaults))
	maps.Copy(compileEnv, itemDefaults)
	itemEnvs := make([]map[string]any, len(items))
	for i, raw := range items {
		v := projector(raw, DetailFull)
		env, envErr := ToDynamicJSONMap(v)
		if envErr != nil {
			return nil, "", 0, false, envErr
		}
		merged := MergeSchemaDefaults(env, itemDefaults)
		itemEnvs[i] = merged
		if i == 0 {
			maps.Copy(compileEnv, merged)
		}
	}

	program, compileErr := compileDynamicEnv(where.source, compileEnv)
	if compileErr != nil {
		return nil, "", 0, false, compileErr
	}

	matched := make([]int, 0, len(items))
	for i, env := range itemEnvs {
		ok, evalErr := evalProgram(where.source, program, env)
		if evalErr != nil {
			return nil, "", 0, true, evalErr
		}
		if ok {
			matched = append(matched, i)
		}
	}

	paged, next, pageErr := paginateSlice(matched, limit, cursor)
	if pageErr != nil {
		return nil, "", 0, true, pageErr
	}
	return paged, next, len(matched), true, nil
}

func paginateSlice[T any](matched []T, limit int, cursor string) ([]T, string, error) {
	offset := 0
	if cursor != "" {
		parsed, err := strconv.Atoi(cursor)
		if err != nil || parsed < 0 {
			return nil, "", fmt.Errorf("invalid cursor %q: expected non-negative integer offset", cursor)
		}
		offset = parsed
	}
	total := len(matched)
	if offset >= total {
		return []T{}, "", nil
	}
	end := total
	nextCursor := ""
	if limit > 0 && offset+limit < total {
		end = offset + limit
		nextCursor = strconv.Itoa(end)
	}
	return matched[offset:end], nextCursor, nil
}
