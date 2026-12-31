package checkargs

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

type filterChainPads struct {
	inputs  []string
	outputs []string
}

// analyzeFilterComplexTopology performs quote-aware static topology validation
// for `-filter_complex` / `-lavfi` graphs and `-map [pad]` references.
func analyzeFilterComplexTopology(parsed *ParsedCommand) ([]model.CheckArgsDiagnostic, bool) {
	if parsed == nil {
		return nil, false
	}

	var nodes []filterChainPads
	hasExternalScript := false
	for _, opt := range gatherAllParsedOptions(parsed) {
		low := strings.ToLower(opt.baseFlag)
		if low == "-filter_complex_script" || low == "-/filter_complex" || low == "-/lavfi" {
			hasExternalScript = true
			continue
		}
		if (low != "-filter_complex" && low != "-lavfi") || !opt.hasValue {
			continue
		}
		for _, rawChain := range splitFilterComplexChains(opt.value) {
			for _, rawNode := range splitFilterChainNodes(rawChain) {
				trimmed := strings.TrimSpace(rawNode)
				if trimmed == "" {
					continue
				}
				nodes = append(nodes, extractFilterNodePads(trimmed))
			}
		}
	}

	var diags []model.CheckArgsDiagnostic
	fatal := false

	// Walk filter nodes in order matching libavfilter/graphparser.c open_inputs
	// and open_outputs semantics: consuming an open output frees that label for
	// valid sequential shadowing (e.g. [0:v]scale[v];[v]fps=10[v] or mid-chain
	// [0:v]scale,[wm]overlay[wm]), while two simultaneously unconsumed outputs
	// with the same label are a fatal duplicate.
	openOutputs := make(map[string]bool, len(nodes)*2)
	everDefined := make(map[string]bool, len(nodes)*2)
	var definedList []string
	pendingInputs := make(map[string]int)
	var pendingOrder []string

	for _, node := range nodes {
		var nodeUnresolved []string
		for _, inPad := range node.inputs {
			if inPad == "" {
				continue
			}
			if openOutputs[inPad] {
				delete(openOutputs, inPad)
				continue
			}
			idx, hasExplicitIdx, isStreamSpec := classifyInputStreamPad(inPad)
			if hasExplicitIdx {
				if len(parsed.inputs) > 0 && idx >= len(parsed.inputs) {
					fatal = true
					diags = append(diags, model.CheckArgsDiagnostic{
						Severity:   "error",
						Code:       "invalid_stream_index",
						Token:      "[" + inPad + "]",
						Message:    fmt.Sprintf("Filtergraph input [%s] references input index %d, but only %d input(s) (0..%d) were provided.", inPad, idx, len(parsed.inputs), len(parsed.inputs)-1),
						Suggestion: fmt.Sprintf("Use a valid input index in 0..%d or add the missing `-i` input.", len(parsed.inputs)-1),
						DocsURL:    ffmpegFiltersDocsURL,
					})
				}
				continue
			}
			if isStreamSpec {
				// Implicit input-0 stream specifier such as [v:0], [a], [s:0].
				continue
			}
			nodeUnresolved = append(nodeUnresolved, inPad)
		}

		for _, outPad := range node.outputs {
			if outPad == "" {
				continue
			}
			if !everDefined[outPad] {
				everDefined[outPad] = true
				definedList = append(definedList, outPad)
			}
			if pendingInputs[outPad] > 0 {
				pendingInputs[outPad]--
				continue
			}
			if openOutputs[outPad] {
				fatal = true
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "duplicate_filter_pad",
					Token:      "[" + outPad + "]",
					Message:    fmt.Sprintf("Filtergraph output pad [%s] is defined more than once without being consumed.", outPad),
					Suggestion: fmt.Sprintf("Give each simultaneously open filtergraph output pad a unique label (for example [%s_1] and [%s_2]).", outPad, outPad),
					DocsURL:    ffmpegFiltersDocsURL,
				})
				continue
			}
			openOutputs[outPad] = true
		}

		// Record unresolved inputs after processing this filter node's outputs
		// so a single node cannot self-link `[ghost]filter[ghost]`.
		for _, inPad := range nodeUnresolved {
			pendingInputs[inPad]++
			pendingOrder = append(pendingOrder, inPad)
		}
	}
	slices.Sort(definedList)

	// Emit unbound_filter_pad for any input pad never satisfied by an output.
	for _, inPad := range pendingOrder {
		if pendingInputs[inPad] <= 0 {
			continue
		}
		pendingInputs[inPad]--
		fatal = true
		cands := ClosestMatches(inPad, definedList, 3)
		sugg := fmt.Sprintf("Define [%s] as an output pad of an earlier filterchain, or reference an input stream such as [0:v] or [0:a].", inPad)
		if len(cands) > 0 {
			sugg = fmt.Sprintf("Did you mean [%s]? %s", strings.Join(cands, "], ["), sugg)
		}
		diags = append(diags, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "unbound_filter_pad",
			Token:      "[" + inPad + "]",
			Message:    fmt.Sprintf("Filtergraph input pad [%s] is not defined by any output pad and is not a valid input stream specifier.", inPad),
			Suggestion: sugg,
			Candidates: cands,
			DocsURL:    ffmpegFiltersDocsURL,
		})
	}

	// Pass 3: validate `-map [pad]` references against open output pads unless
	// an external filtergraph script file provides pads static analysis cannot inspect.
	if hasExternalScript {
		return diags, fatal
	}
	mapDiags, mapFatal := validateMapPadReferences(parsed.outputOpts, openOutputs, definedList)
	if mapFatal {
		fatal = true
	}
	diags = append(diags, mapDiags...)
	return diags, fatal
}

func validateMapPadReferences(outputOpts []parsedCmdOption, openOutputs map[string]bool, definedList []string) ([]model.CheckArgsDiagnostic, bool) {
	openList := make([]string, 0, len(openOutputs))
	for pad := range openOutputs {
		openList = append(openList, pad)
	}
	slices.Sort(openList)
	if len(openList) == 0 {
		openList = definedList
	}

	var diags []model.CheckArgsDiagnostic
	fatal := false
	for _, opt := range outputOpts {
		if !strings.EqualFold(opt.baseFlag, "-map") || !opt.hasValue {
			continue
		}
		val := strings.TrimSpace(opt.value)
		if val == "" || strings.HasPrefix(val, "-") || strings.HasSuffix(val, "?") {
			continue
		}
		if !strings.HasPrefix(val, "[") || !strings.HasSuffix(val, "]") {
			continue
		}
		pad := strings.TrimSpace(val[1 : len(val)-1])
		if pad == "" || strings.ContainsAny(pad, "[]") || openOutputs[pad] {
			continue
		}
		fatal = true
		cands := ClosestMatches(pad, openList, 3)
		sugg := fmt.Sprintf("Ensure `-filter_complex` produces an unconsumed output pad [%s], or mark the mapping optional with `-map [%s]?`.", pad, pad)
		if len(cands) > 0 {
			sugg = fmt.Sprintf("Did you mean -map [%s]? %s", strings.Join(cands, "] or -map ["), sugg)
		}
		diags = append(diags, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "unbound_filter_pad",
			Token:      "-map " + val,
			Message:    fmt.Sprintf("`-map %s` references filtergraph output pad [%s], which is not an open output of any `-filter_complex` chain.", val, pad),
			Suggestion: sugg,
			Candidates: cands,
			DocsURL:    ffmpegFiltersDocsURL,
		})
	}
	return diags, fatal
}

// splitFilterComplexChains splits graph on unquoted top-level `;` separators.
func splitFilterComplexChains(graph string) []string {
	return splitFilterTokens(graph, ';', false)
}

// splitFilterChainNodes splits a single `;`-delimited filterchain into
// individual `,`-delimited filter nodes while ignoring commas inside quotes,
// escapes, parentheses (e.g. `min(1280,iw)`), and `[pad]` brackets.
func splitFilterChainNodes(chain string) []string {
	return splitFilterTokens(chain, ',', true)
}

func splitFilterTokens(src string, sep byte, respectNesting bool) []string {
	var parts []string
	var cur strings.Builder
	var quote byte
	escaped := false
	parenDepth := 0
	bracketDepth := 0

	for i := range len(src) {
		ch := src[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if quote == '\'' {
			cur.WriteByte(ch)
			if ch == '\'' {
				quote = 0
			}
			continue
		}
		if ch == '\\' {
			cur.WriteByte(ch)
			escaped = true
			continue
		}
		if quote != 0 {
			cur.WriteByte(ch)
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			cur.WriteByte(ch)
			continue
		}
		if respectNesting {
			switch ch {
			case '(':
				parenDepth++
			case ')':
				if parenDepth > 0 {
					parenDepth--
				}
			case '[':
				bracketDepth++
			case ']':
				if bracketDepth > 0 {
					bracketDepth--
				}
			}
		}
		if ch == sep && (!respectNesting || (parenDepth == 0 && bracketDepth == 0)) {
			parts = append(parts, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

type bracketSpan struct {
	start int
	end   int
	label string
}

// extractFilterNodePads extracts leading input pads and trailing output pads
// from one `,`-delimited filter node while ignoring brackets inside quoted
// filter options.
func extractFilterNodePads(node string) filterChainPads {
	var spans []bracketSpan
	var quote byte
	escaped := false
	openIdx := -1

	for i := range len(node) {
		ch := node[i]
		if escaped {
			escaped = false
			continue
		}
		if quote == '\'' {
			if ch == '\'' {
				quote = 0
			}
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			continue
		}
		if ch == '[' && openIdx < 0 {
			openIdx = i
		} else if ch == ']' && openIdx >= 0 {
			spans = append(spans, bracketSpan{
				start: openIdx,
				end:   i + 1,
				label: strings.TrimSpace(node[openIdx+1 : i]),
			})
			openIdx = -1
		}
	}

	var out filterChainPads
	// Leading contiguous pads from start of node.
	pos := 0
	leadCount := 0
	for _, sp := range spans {
		if strings.TrimSpace(node[pos:sp.start]) != "" {
			break
		}
		out.inputs = append(out.inputs, sp.label)
		pos = sp.end
		leadCount++
	}
	// If the entire node was just brackets, don't treat leading pads as outputs.
	if strings.TrimSpace(node[pos:]) == "" {
		return out
	}

	// Trailing contiguous pads up to end of node.
	endPos := len(node)
	var revOutputs []string
	for i := len(spans) - 1; i >= leadCount; i-- {
		sp := spans[i]
		if strings.TrimSpace(node[sp.end:endPos]) != "" {
			break
		}
		revOutputs = append(revOutputs, sp.label)
		endPos = sp.start
	}
	slices.Reverse(revOutputs)
	out.outputs = revOutputs
	return out
}

// classifyInputStreamPad determines whether a filtergraph input pad label
// addresses an FFmpeg input stream (explicit `[0:v]`, `[1]`, `[2:a:0]` or
// implicit input-0 `[v:0]`, `[a]`, `[s:0]`, `[m:lang:en]`).
func classifyInputStreamPad(label string) (inputIdx int, hasExplicitIdx bool, isStreamSpec bool) {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" {
		return 0, false, false
	}
	clean := strings.TrimSuffix(trimmed, "?")
	head, _, hasColon := strings.Cut(clean, ":")
	if head == "" {
		return 0, false, false
	}
	if idx, err := strconv.Atoi(head); err == nil && idx >= 0 {
		return idx, true, true
	}
	switch head {
	case "v", "V", "a", "s", "d", "t", "u":
		return 0, false, true
	case "p", "i", "m", "g":
		return 0, false, hasColon
	default:
		return 0, false, false
	}
}
