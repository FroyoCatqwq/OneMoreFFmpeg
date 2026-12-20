package contractv2

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
)

// NullJSONData represents an explicit JSON `null` payload that remains non-zero
// under encoding/json/v2 `omitzero` so successful envelopes always emit `"data":null`
// when a document-level --where predicate does not match.
var NullJSONData = jsontext.Value("null")

const maxWhereExprBytes = 1024

// ValidateWhereFormatAndDetail enforces the experimental --where contract:
//   - --where is supported on json, ndjson, cbor, and cbor-seq across compact, standard, and full detail levels.
//   - plain text output is rejected (use --match/--flags/--status in text mode).
func ValidateWhereFormatAndDetail(format WireFormat, detailRaw string, detailSet bool, where string) (DetailLevel, error) {
	if strings.TrimSpace(where) == "" {
		return ParseDetailLevel(detailRaw)
	}
	if len(where) > maxWhereExprBytes {
		return "", fmt.Errorf("--where expression exceeds maximum length (%d bytes)", maxWhereExprBytes)
	}
	if strings.ContainsRune(where, 0) {
		return "", fmt.Errorf("--where expression contains disallowed NUL byte")
	}
	switch format {
	case FormatJSON, FormatNDJSON, FormatCBOR, FormatCBORSeq:
	default:
		return "", fmt.Errorf("--where is experimental and supported with --output-format json, ndjson, cbor, or cbor-seq (text is not supported)")
	}
	if !detailSet || strings.TrimSpace(detailRaw) == "" {
		return ParseDetailLevel(detailRaw)
	}
	return ParseDetailLevel(detailRaw)
}

// DynamicWhere evaluates an expr-lang expression dynamically against real
// projected JSON/NDJSON structures (both composite documents and list items)
// at any detail level (compact, standard, full). Both boolean predicates and
// truthy value/subfield expressions (e.g. `verify_commands`, `gpus`, `cpu.brand`)
// are supported.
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

// Source returns the raw expr-lang expression string.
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

// isTruthy converts any expr-lang evaluation result to a boolean match decision:
//   - bool: its value
//   - nil: false
//   - string: non-empty
//   - numeric: non-zero (and non-NaN)
//   - slice / array / map: len > 0
//   - other non-nil values: true
func isTruthy(v any) bool {
	if v == nil {
		return false
	}
	switch val := v.(type) {
	case bool:
		return val
	case string:
		return val != ""
	case int:
		return val != 0
	case int8:
		return val != 0
	case int16:
		return val != 0
	case int32:
		return val != 0
	case int64:
		return val != 0
	case uint:
		return val != 0
	case uint8:
		return val != 0
	case uint16:
		return val != 0
	case uint32:
		return val != 0
	case uint64:
		return val != 0
	case float32:
		return val != 0 && !math.IsNaN(float64(val))
	case float64:
		return val != 0 && !math.IsNaN(val)
	default:
		rv := reflect.ValueOf(v)
		switch rv.Kind() {
		case reflect.Slice, reflect.Array, reflect.Map, reflect.String:
			return rv.Len() > 0
		case reflect.Pointer, reflect.Interface:
			return !rv.IsNil()
		default:
			return true
		}
	}
}

func compileDynamicEnv(source string, env map[string]any) (*vm.Program, error) {
	if len(source) > maxWhereExprBytes {
		return nil, fmt.Errorf("--where expression exceeds maximum length (%d bytes)", maxWhereExprBytes)
	}
	program, err := expr.Compile(source, expr.Env(env))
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
	return isTruthy(out), nil
}

// EvalDocument compiles and evaluates the expression against the projected JSON map of doc.
// compiled is false when compilation fails (e.g. expression references item-level shorthand fields).
func (d *DynamicWhere) EvalDocument(doc any) (matched bool, compiled bool, docEnv map[string]any, err error) {
	if d == nil {
		return true, true, nil, nil
	}
	env, err := ToDynamicJSONMap(doc)
	if err != nil {
		return false, false, nil, err
	}
	program, err := compileDynamicEnv(d.source, env)
	if err != nil {
		return false, false, env, err
	}
	matched, err = evalProgram(d.source, program, env)
	return matched, true, env, err
}

// FilterDynamicSlice filters items at the requested detail level using dynamic
// JSON-field binding derived from the actual projected items, then applies
// cursor/limit pagination.
// compiled is false when the expression does not compile against item-level fields.
func FilterDynamicSlice[T any, V any](
	items []T,
	detail DetailLevel,
	projector Projector[T, V],
	itemDefaults map[string]any,
	where *DynamicWhere,
	limit int,
	cursor string,
) (out []V, nextCursor string, total int, compiled bool, compileEnv map[string]any, err error) {
	if where == nil {
		views, next, count, pageErr := FilterAndPaginate(items, detail, projector, nil, limit, cursor)
		return views, next, count, true, nil, pageErr
	}

	views, itemEnvs, compileEnv, envErr := buildSliceCompileEnv(items, detail, projector, itemDefaults)
	if envErr != nil {
		return nil, "", 0, false, nil, envErr
	}

	program, compileErr := compileDynamicEnv(where.source, compileEnv)
	if compileErr != nil {
		return nil, "", 0, false, compileEnv, compileErr
	}

	matched := make([]V, 0, len(items))
	for i, env := range itemEnvs {
		ok, evalErr := evalProgram(where.source, program, env)
		if evalErr != nil {
			return nil, "", 0, true, compileEnv, evalErr
		}
		if ok {
			matched = append(matched, views[i])
		}
	}

	paged, next, pageErr := paginateSlice(matched, limit, cursor)
	if pageErr != nil {
		return nil, "", 0, true, compileEnv, pageErr
	}
	return paged, next, len(matched), true, compileEnv, nil
}

// FilterDynamicIndices returns the paginated original indices of items matching where
// using dynamic JSON-field binding at the requested detail level.
func FilterDynamicIndices[T any, V any](
	items []T,
	detail DetailLevel,
	projector Projector[T, V],
	itemDefaults map[string]any,
	where *DynamicWhere,
	limit int,
	cursor string,
) (indices []int, nextCursor string, total int, compiled bool, compileEnv map[string]any, err error) {
	if where == nil {
		idx, next, count, pageErr := FilterSliceIndices(items, projector, nil, limit, cursor)
		return idx, next, count, true, nil, pageErr
	}

	_, itemEnvs, compileEnv, envErr := buildSliceCompileEnv(items, detail, projector, itemDefaults)
	if envErr != nil {
		return nil, "", 0, false, nil, envErr
	}

	program, compileErr := compileDynamicEnv(where.source, compileEnv)
	if compileErr != nil {
		return nil, "", 0, false, compileEnv, compileErr
	}

	matched := make([]int, 0, len(items))
	for i, env := range itemEnvs {
		ok, evalErr := evalProgram(where.source, program, env)
		if evalErr != nil {
			return nil, "", 0, true, compileEnv, evalErr
		}
		if ok {
			matched = append(matched, i)
		}
	}

	paged, next, pageErr := paginateSlice(matched, limit, cursor)
	if pageErr != nil {
		return nil, "", 0, true, compileEnv, pageErr
	}
	return paged, next, len(matched), true, compileEnv, nil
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
