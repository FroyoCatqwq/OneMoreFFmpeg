package capabilities

import (
	"context"
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func (c *Collector) analyzeFiltergraphArg(
	ctx context.Context,
	opts Options,
	cat *checkArgsCatalog,
	graph string,
) ([]model.CheckArgsDiagnostic, string, bool, bool) {
	inspectData, err := c.InspectExpression(ctx, opts, []string{"-vf", graph})
	if err != nil {
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "invalid_filter_option",
			Token:      graph,
			Message:    "Failed to parse filtergraph: " + err.Error(),
			Suggestion: "Verify filterchain syntax (`,` separates filters, `:` separates filter options, `;` separates chains).",
			DocsURL:    FFmpegFiltersDocsURL,
		}}, graph, false, true
	}

	var diags []model.CheckArgsDiagnostic
	rewritten := graph
	changed := false
	fatal := false

	for _, item := range inspectData.Items {
		for _, node := range item.Filters {
			if !node.Found {
				fatal = true
				cands := closestMatches(node.Name, cat.filterNames, 3)
				sugg := node.Hint
				if sugg == "" {
					sugg = buildCandidateSuggestion("filter", node.Name, cands)
				}
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "unknown_filter",
					Token:      node.Raw,
					Message:    fmt.Sprintf("Filter %q is not declared by this FFmpeg build.", node.Name),
					Suggestion: sugg,
					Candidates: cands,
					DocsURL:    FFmpegFiltersDocsURL,
				})
				if ref, ok := knownFilterOptionRefs[strings.ToLower(node.Name)]; ok && ref.example != "" {
					if fixed := strings.Replace(rewritten, node.Raw, ref.example, 1); fixed != rewritten {
						rewritten = fixed
						changed = true
					}
				} else if len(cands) > 0 {
					if fixed := strings.Replace(rewritten, node.Name, cands[0], 1); fixed != rewritten {
						rewritten = fixed
						changed = true
					}
				}
				continue
			}

			for _, p := range node.Params {
				if p.Matched {
					continue
				}
				fatal = true
				sugg := p.Note
				if sugg == "" {
					sugg = fmt.Sprintf("Check supported options for filter %q with `one-more-ffmpeg capabilities topic filter=%s`.", node.Name, node.Name)
				}
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "invalid_filter_option",
					Token:      node.Name + ":" + p.Raw,
					Message:    fmt.Sprintf("Invalid parameter %q on filter %q: %s", p.Raw, node.Name, emptyOr(p.Note, "option not found")),
					Suggestion: sugg,
					DocsURL:    DocsURLForTopic("filter=" + node.Name),
				})
				if p.Key != "" {
					if ref, ok := knownFilterOptionRefs[strings.ToLower(p.Key)]; ok && ref.example != "" {
						needle := ":" + p.Raw
						if strings.Contains(rewritten, needle) {
							rewritten = strings.Replace(rewritten, needle, ","+ref.example, 1)
							changed = true
						}
					}
				}
			}
		}
	}
	return diags, rewritten, changed, fatal
}
