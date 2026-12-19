package contractv2

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// WhereError wraps a --where compilation or evaluation error with a dynamic
// field hint derived from the actual projected JSON keys at the active detail level.
type WhereError struct {
	Err  error
	Hint string
}

func (e *WhereError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *WhereError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func zeroValueFor(v any) any {
	switch v.(type) {
	case string:
		return ""
	case bool:
		return false
	case int, int8, int16, int32, int64:
		return int64(0)
	case uint, uint8, uint16, uint32, uint64:
		return int64(0)
	case float32, float64:
		return float64(0)
	case []any:
		return []any{}
	case []string:
		return []string{}
	case map[string]any:
		return map[string]any{}
	default:
		return nil
	}
}

func isZeroOrEmpty(v any) bool {
	if v == nil {
		return true
	}
	switch val := v.(type) {
	case string:
		return val == ""
	case bool:
		return !val
	case int:
		return val == 0
	case int64:
		return val == 0
	case float64:
		return val == 0
	case []any:
		return len(val) == 0
	case []string:
		return len(val) == 0
	case map[string]any:
		return len(val) == 0
	default:
		return false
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

// SortedEnvKeys returns the sorted top-level keys and list-typed keys of an env map.
func SortedEnvKeys(env map[string]any) (allKeys []string, listKeys []string) {
	if len(env) == 0 {
		return nil, nil
	}
	allKeys = make([]string, 0, len(env))
	for k, v := range env {
		allKeys = append(allKeys, k)
		switch v.(type) {
		case []any, []string:
			listKeys = append(listKeys, k)
		}
	}
	slices.Sort(allKeys)
	slices.Sort(listKeys)
	return allKeys, listKeys
}

func joinBoundedKeys(keys []string, maxCount int) string {
	if len(keys) <= maxCount {
		return strings.Join(keys, ", ")
	}
	return fmt.Sprintf("%s (+%d more)", strings.Join(keys[:maxCount], ", "), len(keys)-maxCount)
}

// BuildDynamicWhereHint formats a dynamic, detail-aware error hint listing the
// actual JSON keys present in the projected item and/or document payloads,
// bounded to stay well within the omf.error/v2 cause length contract.
func BuildDynamicWhereHint(detail DetailLevel, itemEnv, docEnv map[string]any) string {
	itemKeys, itemLists := SortedEnvKeys(itemEnv)
	docKeys, docLists := SortedEnvKeys(docEnv)

	var parts []string
	if len(itemKeys) > 0 {
		parts = append(parts, fmt.Sprintf("available item fields (detail=%s): %s", detail, joinBoundedKeys(itemKeys, 12)))
	}
	if len(docKeys) > 0 {
		parts = append(parts, fmt.Sprintf("document fields (detail=%s): %s", detail, joinBoundedKeys(docKeys, 10)))
	}
	listSet := make(map[string]struct{}, len(itemLists)+len(docLists))
	for _, k := range itemLists {
		listSet[k] = struct{}{}
	}
	for _, k := range docLists {
		listSet[k] = struct{}{}
	}
	if len(listSet) > 0 {
		lists := make([]string, 0, len(listSet))
		for k := range listSet {
			lists = append(lists, k)
		}
		slices.Sort(lists)
		parts = append(parts, fmt.Sprintf("list fields (%s) support `'val' in field`, `any(field, .k == 'v')`, or truthy `field`", joinBoundedKeys(lists, 6)))
	}
	if detail != DetailFull {
		parts = append(parts, "tip: more fields may be available with --detail standard or --detail full")
	}
	if len(parts) == 0 {
		return "experimental --where evaluates expr-lang against the active JSON/NDJSON output fields"
	}
	hint := strings.Join(parts, "; ")
	const maxHintBytes = 420
	if len(hint) > maxHintBytes {
		hint = hint[:maxHintBytes-3] + "..."
	}
	return hint
}

// buildSliceCompileEnv constructs per-item environments and a unified compile
// environment purely from the real projected JSON objects at detail.
// When items is empty, it falls back to itemDefaults (if provided) so valid
// item-level predicates on empty collections cleanly yield 0 results.
func buildSliceCompileEnv[T any, V any](
	items []T,
	detail DetailLevel,
	projector Projector[T, V],
	itemDefaults map[string]any,
) (views []V, itemEnvs []map[string]any, compileEnv map[string]any, err error) {
	if len(items) == 0 {
		compileEnv = make(map[string]any, len(itemDefaults))
		maps.Copy(compileEnv, itemDefaults)
		return []V{}, []map[string]any{}, compileEnv, nil
	}

	views = make([]V, len(items))
	itemEnvs = make([]map[string]any, len(items))
	unionDefaults := make(map[string]any)
	compileEnv = make(map[string]any)

	for i, raw := range items {
		v := projector(raw, detail)
		views[i] = v
		env, envErr := ToDynamicJSONMap(v)
		if envErr != nil {
			return nil, nil, nil, envErr
		}
		itemEnvs[i] = env
		for k, val := range env {
			if _, exists := unionDefaults[k]; !exists {
				unionDefaults[k] = zeroValueFor(val)
			}
			// Prefer a representative non-empty value for expr type inference
			// (e.g. a non-empty slice of objects so verify_commands[0].tool compiles).
			if cur, exists := compileEnv[k]; !exists || (isZeroOrEmpty(cur) && !isZeroOrEmpty(val)) {
				compileEnv[k] = val
			}
		}
	}

	// At DetailFull, merge canonical itemDefaults so optional omitzero fields
	// that happened to be empty across every item in the slice (e.g. media_type on
	// demuxers or verify_commands on unverified probes) remain addressable with zero values.
	if detail == DetailFull && len(itemDefaults) > 0 {
		for k, v := range itemDefaults {
			if _, exists := unionDefaults[k]; !exists {
				unionDefaults[k] = v
			}
			if _, exists := compileEnv[k]; !exists {
				compileEnv[k] = v
			}
		}
	}

	// Ensure every item env has all keys seen across the slice (omitzero fill-in).
	for i, env := range itemEnvs {
		if len(env) < len(unionDefaults) {
			itemEnvs[i] = MergeSchemaDefaults(env, unionDefaults)
		}
	}
	return views, itemEnvs, compileEnv, nil
}
