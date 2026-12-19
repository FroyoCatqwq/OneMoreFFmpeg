package contractv2

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

type synthItem struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	MediaType string   `json:"media_type"`
	HWAccel   bool     `json:"hwaccel"`
	Score     int      `json:"score"`
	Tags      []string `json:"tags,omitempty"`
}

func synthProjector(item synthItem, detail DetailLevel) synthItem {
	if detail == DetailCompact {
		return synthItem{
			ID:        item.ID,
			Name:      item.Name,
			MediaType: item.MediaType,
			HWAccel:   item.HWAccel,
		}
	}
	return item
}

func genSynthDataset(t *rapid.T) []synthItem {
	mediaTypes := []string{"video", "audio", "subtitle", "data"}
	tagPool := []string{"nvenc", "amf", "qsv", "vaapi", "lib", "software", "hdr", "10bit"}
	n := rapid.IntRange(1, 30).Draw(t, "n")
	items := make([]synthItem, n)
	for i := range n {
		prefix := rapid.SampledFrom([]string{"libx264", "libsvtav1", "h264_nvenc", "hevc_amf", "av1_qsv", "aac", "opus", "srt"}).Draw(t, fmt.Sprintf("name_%d", i))
		tagCount := rapid.IntRange(0, 3).Draw(t, fmt.Sprintf("tag_count_%d", i))
		tags := make([]string, tagCount)
		for j := range tagCount {
			tags[j] = rapid.SampledFrom(tagPool).Draw(t, fmt.Sprintf("tag_%d_%d", i, j))
		}
		items[i] = synthItem{
			ID:        i + 1,
			Name:      fmt.Sprintf("%s_%d", prefix, i),
			MediaType: rapid.SampledFrom(mediaTypes).Draw(t, fmt.Sprintf("mt_%d", i)),
			HWAccel:   rapid.Bool().Draw(t, fmt.Sprintf("hw_%d", i)),
			Score:     rapid.IntRange(0, 100).Draw(t, fmt.Sprintf("score_%d", i)),
			Tags:      tags,
		}
	}
	return items
}

func genAtomicPredicate(t *rapid.T, label string, detail DetailLevel, hasAnyTags bool) string {
	choices := []string{
		fmt.Sprintf("media_type == '%s'", rapid.SampledFrom([]string{"video", "audio", "subtitle", "data"}).Draw(t, label+"_mt")),
		fmt.Sprintf("hwaccel == %t", rapid.Bool().Draw(t, label+"_hw")),
		fmt.Sprintf("name contains '%s'", rapid.SampledFrom([]string{"lib", "nvenc", "amf", "h264", "aac", "missing"}).Draw(t, label+"_sub")),
		fmt.Sprintf("name startsWith '%s'", rapid.SampledFrom([]string{"lib", "h264", "hevc", "av1"}).Draw(t, label+"_pfx")),
		fmt.Sprintf("id >= %d", rapid.IntRange(0, 35).Draw(t, label+"_id")),
		"hwaccel",
	}
	if detail != DetailCompact {
		choices = append(choices,
			fmt.Sprintf("score >= %d", rapid.IntRange(0, 100).Draw(t, label+"_score")),
		)
	}
	if detail == DetailFull || (detail == DetailStandard && hasAnyTags) {
		choices = append(choices,
			fmt.Sprintf("'%s' in tags", rapid.SampledFrom([]string{"nvenc", "amf", "lib", "hdr"}).Draw(t, label+"_tag")),
			"len(tags) > 0",
		)
	}
	return rapid.SampledFrom(choices).Draw(t, label+"_pred")
}

func idsOf(items []synthItem) []int {
	out := make([]int, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

func intersectIDs(a, b []int) []int {
	var out []int
	for _, x := range a {
		if slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}

func unionIDs(universe, a, b []int) []int {
	var out []int
	for _, x := range universe {
		if slices.Contains(a, x) || slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}

func complementIDs(universe, a []int) []int {
	var out []int
	for _, x := range universe {
		if !slices.Contains(a, x) {
			out = append(out, x)
		}
	}
	return out
}

// TestDynamicWhereSetAlgebraProperties verifies Boolean set-algebra invariants
// (intersection, union, complement, idempotence, De Morgan) on dynamically generated
// datasets and --where AST expressions across all detail levels.
func TestDynamicWhereSetAlgebraProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		detail := rapid.SampledFrom([]DetailLevel{DetailCompact, DetailStandard, DetailFull}).Draw(t, "detail")
		items := genSynthDataset(t)
		hasAnyTags := false
		for _, it := range items {
			if len(it.Tags) > 0 {
				hasAnyTags = true
				break
			}
		}
		predA := genAtomicPredicate(t, "A", detail, hasAnyTags)
		predB := genAtomicPredicate(t, "B", detail, hasAnyTags)
		defaults := map[string]any{
			"id": 0, "name": "", "media_type": "", "hwaccel": false, "score": 0, "tags": []any{},
		}

		run := func(exprSrc string) []int {
			w := NewDynamicWhere("test", exprSrc)
			got, _, _, compiled, _, err := FilterDynamicSlice(items, detail, synthProjector, defaults, w, 0, "")
			if err != nil || !compiled {
				t.Fatalf("unexpected filter error for expr=%q (detail=%s): compiled=%v err=%v", exprSrc, detail, compiled, err)
			}
			return idsOf(got)
		}

		universe := idsOf(items)
		setA := run(predA)
		setB := run(predB)
		setAnd := run(fmt.Sprintf("(%s) && (%s)", predA, predB))
		setOr := run(fmt.Sprintf("(%s) || (%s)", predA, predB))
		setNotA := run(fmt.Sprintf("!(%s)", predA))
		setDeMorgan := run(fmt.Sprintf("!(%s) && !(%s)", predA, predB))
		setNotOr := run(fmt.Sprintf("!((%s) || (%s))", predA, predB))
		setIdem := run(fmt.Sprintf("(%s) && (%s)", predA, predA))

		if !slices.Equal(setAnd, intersectIDs(setA, setB)) {
			t.Fatalf("AND law violated for A=%q B=%q: got %v, want %v", predA, predB, setAnd, intersectIDs(setA, setB))
		}
		if !slices.Equal(setOr, unionIDs(universe, setA, setB)) {
			t.Fatalf("OR law violated for A=%q B=%q: got %v, want %v", predA, predB, setOr, unionIDs(universe, setA, setB))
		}
		if !slices.Equal(setNotA, complementIDs(universe, setA)) {
			t.Fatalf("NOT law violated for A=%q: got %v, want %v", predA, setNotA, complementIDs(universe, setA))
		}
		if !slices.Equal(setDeMorgan, setNotOr) {
			t.Fatalf("De Morgan law violated for A=%q B=%q: !A && !B=%v, !(A || B)=%v", predA, predB, setDeMorgan, setNotOr)
		}
		if !slices.Equal(setIdem, setA) {
			t.Fatalf("Idempotence law violated for A=%q: got %v, want %v", predA, setIdem, setA)
		}
	})
}

// TestDynamicWhereAdversarialMutationNeverPanics ensures arbitrary mutated /
// malformed expressions fail cleanly without panicking.
func TestDynamicWhereAdversarialMutationNeverPanics(t *testing.T) {
	items := []synthItem{
		{ID: 1, Name: "libx264", MediaType: "video", HWAccel: false, Score: 80, Tags: []string{"lib"}},
		{ID: 2, Name: "h264_nvenc", MediaType: "video", HWAccel: true, Score: 95, Tags: []string{"nvenc"}},
	}
	defaults := map[string]any{
		"id": 0, "name": "", "media_type": "", "hwaccel": false, "score": 0, "tags": []any{},
	}

	rapid.Check(t, func(t *rapid.T) {
		tokens := []string{
			"name", "hwaccel", "score", "tags", "nonexistent_field",
			"==", "!=", ">=", "<=", "&&", "||", "!", "in", "contains",
			"(", ")", "[", "]", "'unclosed", "\"quote", "??", "?.",
			"any(", "all(", "map(", "filter(", "|", "len(", "123", "true", "nil",
			"/", "%", "0", " ", strings.Repeat("(", 8),
		}
		k := rapid.IntRange(1, 10).Draw(t, "k")
		parts := make([]string, k)
		for i := range k {
			parts[i] = rapid.SampledFrom(tokens).Draw(t, fmt.Sprintf("tok_%d", i))
		}
		exprSrc := strings.Join(parts, " ")
		w := NewDynamicWhere("test", exprSrc)
		if w == nil {
			return
		}
		// Must never panic regardless of expression chaos.
		_, _, _, _, _, _ = FilterDynamicSlice(items, DetailFull, synthProjector, defaults, w, 0, "")
	})
}

type synthNestedGPU struct {
	Index            int    `json:"index"`
	Vendor           string `json:"vendor"`
	Kind             string `json:"kind"`
	DedicatedVRAMMib int    `json:"dedicated_vram_mib"`
}

type synthNestedCPU struct {
	PhysicalCores int      `json:"physical_cores"`
	LogicalCores  int      `json:"logical_cores"`
	Vendor        string   `json:"vendor"`
	SIMD          []string `json:"simd"`
}

type synthCompositeDoc struct {
	HostOS     string           `json:"host_os"`
	CPU        synthNestedCPU   `json:"cpu"`
	GPUs       []synthNestedGPU `json:"gpus"`
	Candidates []string         `json:"candidate_backends,omitempty"`
}

// TestDynamicWhereCompositeNestedDocumentProperties verifies EvalDocument over
// dynamically generated nested composite payloads (analogous to hardware / preflight)
// including nested fields, `in`, `any(...)`, `all(...)`, pipes `|`, truthy bare
// fields, and De Morgan / complement invariants.
func TestDynamicWhereCompositeNestedDocumentProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		simdPool := []string{"SSE4.2", "AVX", "AVX2", "FMA3", "AVX-512F", "NEON"}
		vendorPool := []string{"nvidia", "amd", "intel", "apple"}
		kindPool := []string{"discrete", "integrated"}
		backendPool := []string{"cuda", "nvenc", "d3d11va", "amf", "vaapi", "vulkan"}

		simdCount := rapid.IntRange(0, 4).Draw(t, "simd_n")
		simds := make([]string, simdCount)
		for i := range simdCount {
			simds[i] = rapid.SampledFrom(simdPool).Draw(t, fmt.Sprintf("simd_%d", i))
		}
		gpuCount := rapid.IntRange(0, 3).Draw(t, "gpu_n")
		gpus := make([]synthNestedGPU, gpuCount)
		for i := range gpuCount {
			gpus[i] = synthNestedGPU{
				Index:            i,
				Vendor:           rapid.SampledFrom(vendorPool).Draw(t, fmt.Sprintf("gv_%d", i)),
				Kind:             rapid.SampledFrom(kindPool).Draw(t, fmt.Sprintf("gk_%d", i)),
				DedicatedVRAMMib: rapid.IntRange(0, 24576).Draw(t, fmt.Sprintf("gvram_%d", i)),
			}
		}
		candCount := rapid.IntRange(0, 3).Draw(t, "cand_n")
		cands := make([]string, candCount)
		for i := range candCount {
			cands[i] = rapid.SampledFrom(backendPool).Draw(t, fmt.Sprintf("cand_%d", i))
		}

		doc := synthCompositeDoc{
			HostOS: rapid.SampledFrom([]string{"windows", "linux", "darwin"}).Draw(t, "os"),
			CPU: synthNestedCPU{
				PhysicalCores: rapid.IntRange(2, 64).Draw(t, "pcores"),
				LogicalCores:  rapid.IntRange(4, 128).Draw(t, "lcores"),
				Vendor:        rapid.SampledFrom([]string{"AuthenticAMD", "GenuineIntel", "Apple"}).Draw(t, "cvendor"),
				SIMD:          simds,
			},
			GPUs:       gpus,
			Candidates: cands,
		}

		preds := []string{
			fmt.Sprintf("cpu.physical_cores >= %d", rapid.IntRange(1, 64).Draw(t, "min_cores")),
			fmt.Sprintf("'%s' in cpu.simd", rapid.SampledFrom(simdPool).Draw(t, "want_simd")),
			fmt.Sprintf("any(gpus, .vendor == '%s')", rapid.SampledFrom(vendorPool).Draw(t, "want_gpu")),
			fmt.Sprintf("any(gpus, .dedicated_vram_mib >= %d)", rapid.IntRange(256, 16384).Draw(t, "min_vram")),
			"all(gpus, .dedicated_vram_mib >= 0)",
			"len(gpus) > 0",
			"gpus | len() > 0",
			"host_os == 'windows'",
		}
		pA := rapid.SampledFrom(preds).Draw(t, "pA")
		pB := rapid.SampledFrom(preds).Draw(t, "pB")

		eval := func(src string) bool {
			m, compiled, _, err := NewDynamicWhere("hardware", src).EvalDocument(doc)
			if err != nil || !compiled {
				t.Fatalf("EvalDocument(%q) failed: compiled=%v err=%v", src, compiled, err)
			}
			return m
		}

		a := eval(pA)
		b := eval(pB)
		if eval(fmt.Sprintf("(%s) && (%s)", pA, pB)) != (a && b) {
			t.Fatalf("doc AND failed for A=%q B=%q", pA, pB)
		}
		if eval(fmt.Sprintf("(%s) || (%s)", pA, pB)) != (a || b) {
			t.Fatalf("doc OR failed for A=%q B=%q", pA, pB)
		}
		if eval(fmt.Sprintf("!(%s)", pA)) != (!a) {
			t.Fatalf("doc NOT failed for A=%q", pA)
		}
		// Truthy bare array expression must equal len(gpus) > 0.
		if eval("gpus") != (len(doc.GPUs) > 0) {
			t.Fatalf("truthy gpus=%v, want %v", eval("gpus"), len(doc.GPUs) > 0)
		}
	})
}
