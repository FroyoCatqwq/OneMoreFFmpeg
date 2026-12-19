package contractv2

import (
	"testing"
)

// FuzzDynamicWhereExpression ensures arbitrary --where expressions never panic
// during compilation, document evaluation, or slice filtering.
func FuzzDynamicWhereExpression(f *testing.F) {
	seeds := []string{
		`name == "libx264"`,
		`!(codec == "libx264") && (media_type == "video" || name ~= "h26")`,
		`available == true && priority >= 2`,
		`any(tags, . == "hw")`,
		`verify_commands`,
		`cpu?.physical_cores ?? 0 > 4`,
		`name == "h264" && (`,
		`((codec ~= "[unclosed") || )`,
		`! && == 123`,
		``,
		`   `,
		`1 / 0`,
		`len(name) > 0 && startsWith(name, "lib")`,
	}
	for _, s := range seeds {
		f.Add(s)
	}

	sampleDoc := map[string]any{
		"name":       "libx264",
		"codec":      "h264",
		"media_type": "video",
		"available":  true,
		"priority":   3,
		"tags":       []string{"sw", "video"},
		"cpu": map[string]any{
			"physical_cores": 8,
			"simd":           []string{"AVX2"},
		},
	}
	sampleRows := []map[string]any{
		sampleDoc,
		{
			"name":       "aac",
			"codec":      "aac",
			"media_type": "audio",
			"available":  false,
			"priority":   1,
			"tags":       []string{"audio"},
		},
	}

	identityProj := func(item map[string]any, _ DetailLevel) map[string]any {
		return item
	}

	f.Fuzz(func(t *testing.T, exprSrc string) {
		dw := NewDynamicWhere("fuzz.command", exprSrc)
		if dw == nil {
			return
		}
		_, _, _, _ = dw.EvalDocument(sampleDoc)
		_, _, _, _, _, _ = FilterDynamicSlice(sampleRows, DetailCompact, identityProj, nil, dw, 10, "")
	})
}
