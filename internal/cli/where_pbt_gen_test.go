package cli_test

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"pgregory.net/rapid"
)

type whereFieldKind uint8

const (
	whereFieldBool whereFieldKind = iota
	whereFieldString
	whereFieldNumber
	whereFieldStringSlice
)

type whereField struct {
	Path       string
	Kind       whereFieldKind
	StrValues  []string
	NumValues  []float64
	ListValues [][]string
}

type whereSchema struct {
	Fields []whereField
}

// introspectWhereSchema dynamically inspects live JSON samples (list items or
// single document maps) and builds a typed field catalog without hardcoding any
// field names or literal values.
func introspectWhereSchema(samples []map[string]any) whereSchema {
	type acc struct {
		kind     whereFieldKind
		strSet   map[string]struct{}
		numSet   map[float64]struct{}
		listVals [][]string
	}
	byPath := make(map[string]*acc)

	var visit func(prefix string, obj map[string]any, depth int)
	visit = func(prefix string, obj map[string]any, depth int) {
		if depth > 2 {
			return
		}
		for k, raw := range obj {
			if isVolatileDocumentField(k) || !isSafeWhereIdent(k) {
				continue
			}
			path := k
			if prefix != "" {
				path = prefix + "." + k
			}
			switch v := raw.(type) {
			case bool:
				if _, ok := byPath[path]; !ok {
					byPath[path] = &acc{kind: whereFieldBool}
				}
			case string:
				if len(v) > 64 || strings.ContainsAny(v, "'\\\r\n\t`") {
					continue
				}
				entry, ok := byPath[path]
				if !ok {
					entry = &acc{kind: whereFieldString, strSet: make(map[string]struct{})}
					byPath[path] = entry
				}
				if entry.kind == whereFieldString {
					entry.strSet[v] = struct{}{}
				}
			case float64:
				if math.IsNaN(v) || math.IsInf(v, 0) {
					continue
				}
				entry, ok := byPath[path]
				if !ok {
					entry = &acc{kind: whereFieldNumber, numSet: make(map[float64]struct{})}
					byPath[path] = entry
				}
				if entry.kind == whereFieldNumber {
					entry.numSet[v] = struct{}{}
				}
			case []any:
				var strs []string
				allStr := true
				for _, elem := range v {
					s, ok := elem.(string)
					if !ok || len(s) > 48 || strings.ContainsAny(s, "'\\\r\n\t`") {
						allStr = false
						break
					}
					strs = append(strs, s)
				}
				if allStr {
					entry, ok := byPath[path]
					if !ok {
						entry = &acc{kind: whereFieldStringSlice}
						byPath[path] = entry
					}
					if entry.kind == whereFieldStringSlice {
						entry.listVals = append(entry.listVals, strs)
					}
				}
			case map[string]any:
				visit(path, v, depth+1)
			}
		}
	}

	for _, sample := range samples {
		visit("", sample, 0)
	}

	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	slices.Sort(paths)

	fields := make([]whereField, 0, len(paths))
	for _, p := range paths {
		a := byPath[p]
		f := whereField{Path: p, Kind: a.kind}
		switch a.kind {
		case whereFieldString:
			for s := range a.strSet {
				f.StrValues = append(f.StrValues, s)
			}
			slices.Sort(f.StrValues)
		case whereFieldNumber:
			for n := range a.numSet {
				f.NumValues = append(f.NumValues, n)
			}
			slices.Sort(f.NumValues)
		case whereFieldStringSlice:
			f.ListValues = a.listVals
		}
		fields = append(fields, f)
	}
	return whereSchema{Fields: fields}
}

func isSafeWhereIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		isAlpha := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_'
		isDigit := r >= '0' && r <= '9'
		if i == 0 && !isAlpha {
			return false
		}
		if !isAlpha && !isDigit {
			return false
		}
	}
	// Avoid expr-lang reserved keywords as bare field names.
	switch strings.ToLower(s) {
	case "in", "not", "and", "or", "true", "false", "nil", "let", "if", "else", "matches", "contains", "startswith", "endswith":
		return false
	}
	return true
}

func escapeSingleQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, ``)
	s = strings.ReplaceAll(s, `'`, ``)
	return s
}

func drawRandomAlphaToken(rt *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9_]{2,10}`).Draw(rt, label)
}

// drawAtom synthesizes a single valid atomic --where predicate from the
// introspected live schema using random operators and observed/mutated values.
func (s whereSchema) drawAtom(rt *rapid.T, label string) string {
	f := rapid.SampledFrom(s.Fields).Draw(rt, label+"_field")
	switch f.Kind {
	case whereFieldBool:
		op := rapid.IntRange(0, 3).Draw(rt, label+"_bool_op")
		switch op {
		case 0:
			return fmt.Sprintf("%s == true", f.Path)
		case 1:
			return fmt.Sprintf("%s == false", f.Path)
		case 2:
			return f.Path
		default:
			return fmt.Sprintf("!%s", f.Path)
		}

	case whereFieldString:
		obs := ""
		if len(f.StrValues) > 0 {
			obs = escapeSingleQuote(rapid.SampledFrom(f.StrValues).Draw(rt, label+"_str_obs"))
		}
		randTok := drawRandomAlphaToken(rt, label+"_str_rand")
		op := rapid.IntRange(0, 7).Draw(rt, label+"_str_op")
		switch op {
		case 0:
			return fmt.Sprintf("%s == '%s'", f.Path, obs)
		case 1:
			return fmt.Sprintf("%s != '%s'", f.Path, randTok)
		case 2:
			if len(obs) >= 2 {
				start := rapid.IntRange(0, len(obs)-1).Draw(rt, label+"_sub_start")
				end := rapid.IntRange(start+1, len(obs)).Draw(rt, label+"_sub_end")
				return fmt.Sprintf("%s contains '%s'", f.Path, obs[start:end])
			}
			return fmt.Sprintf("%s != ''", f.Path)
		case 3:
			if len(obs) >= 1 {
				n := rapid.IntRange(1, min(len(obs), 4)).Draw(rt, label+"_pre_len")
				return fmt.Sprintf("%s startsWith '%s'", f.Path, obs[:n])
			}
			return fmt.Sprintf("%s == ''", f.Path)
		case 4:
			if len(obs) >= 1 {
				n := rapid.IntRange(1, min(len(obs), 4)).Draw(rt, label+"_suf_len")
				return fmt.Sprintf("%s endsWith '%s'", f.Path, obs[len(obs)-n:])
			}
			return fmt.Sprintf("%s == ''", f.Path)
		case 5:
			minLen := rapid.IntRange(0, max(len(obs), 1)).Draw(rt, label+"_min_len")
			return fmt.Sprintf("(%s | len()) >= %d", f.Path, minLen)
		case 6:
			return fmt.Sprintf("(%s | lower()) == '%s'", f.Path, strings.ToLower(obs))
		default:
			return fmt.Sprintf("%s in ['%s', '%s']", f.Path, obs, randTok)
		}

	case whereFieldNumber:
		obs := 0.0
		if len(f.NumValues) > 0 {
			obs = rapid.SampledFrom(f.NumValues).Draw(rt, label+"_num_obs")
		}
		delta := float64(rapid.IntRange(-2, 2).Draw(rt, label+"_num_delta"))
		rhs := obs + delta
		op := rapid.SampledFrom([]string{"==", "!=", ">=", "<=", ">", "<"}).Draw(rt, label+"_num_op")
		if rhs == math.Trunc(rhs) {
			return fmt.Sprintf("%s %s %d", f.Path, op, int64(rhs))
		}
		return fmt.Sprintf("%s %s %.2f", f.Path, op, rhs)

	case whereFieldStringSlice:
		var elems []string
		for _, lv := range f.ListValues {
			elems = append(elems, lv...)
		}
		if len(elems) > 0 && rapid.Bool().Draw(rt, label+"_slice_in") {
			el := escapeSingleQuote(rapid.SampledFrom(elems).Draw(rt, label+"_slice_elem"))
			return fmt.Sprintf("'%s' in %s", el, f.Path)
		}
		n := rapid.IntRange(0, 2).Draw(rt, label+"_slice_len")
		return fmt.Sprintf("len(%s) >= %d", f.Path, n)
	}
	return "true"
}

// drawExpr recursively generates a random valid boolean AST for --where up to maxDepth.
func (s whereSchema) drawExpr(rt *rapid.T, label string, maxDepth int) string {
	if maxDepth <= 0 {
		return s.drawAtom(rt, label)
	}
	choice := rapid.IntRange(0, 4).Draw(rt, label+"_node")
	switch choice {
	case 0:
		return s.drawAtom(rt, label+"_leaf")
	case 1:
		left := s.drawExpr(rt, label+"_l", maxDepth-1)
		right := s.drawExpr(rt, label+"_r", maxDepth-1)
		return fmt.Sprintf("(%s) && (%s)", left, right)
	case 2:
		left := s.drawExpr(rt, label+"_l", maxDepth-1)
		right := s.drawExpr(rt, label+"_r", maxDepth-1)
		return fmt.Sprintf("(%s) || (%s)", left, right)
	case 3:
		inner := s.drawExpr(rt, label+"_not", maxDepth-1)
		return fmt.Sprintf("!(%s)", inner)
	default:
		inner := s.drawExpr(rt, label+"_grp", maxDepth-1)
		return fmt.Sprintf("(%s)", inner)
	}
}

// drawMalformedWhereExpr generates random invalid/malformed --where expressions
// (zero hardcoded static bad-expression list) to verify OMF-E1001 handling.
func drawMalformedWhereExpr(rt *rapid.T, label string) string {
	tokA := drawRandomAlphaToken(rt, label+"_a")
	tokB := drawRandomAlphaToken(rt, label+"_b")
	num := rapid.IntRange(1, 999).Draw(rt, label+"_n")
	kind := rapid.IntRange(0, 6).Draw(rt, label+"_kind")
	switch kind {
	case 0: // unclosed string literal
		return fmt.Sprintf("%s == '%s", tokA, tokB)
	case 1: // unbalanced open paren
		return fmt.Sprintf("((%s == %d", tokA, num)
	case 2: // dangling binary operator
		op := rapid.SampledFrom([]string{"&&", "||", "==", "!=", ">="}).Draw(rt, label+"_op")
		return fmt.Sprintf("%s %s", tokA, op)
	case 3: // unknown field identifier
		return fmt.Sprintf("omf_unknown_%s_%d == %d", tokA, num, num)
	case 4: // unknown function call
		return fmt.Sprintf("omf_nofunc_%s(%s, %d)", tokA, tokB, num)
	case 5: // double operator syntax error
		return fmt.Sprintf("&& || %s", tokA)
	default: // empty parentheses
		return fmt.Sprintf("(%s) && ()", tokA)
	}
}
