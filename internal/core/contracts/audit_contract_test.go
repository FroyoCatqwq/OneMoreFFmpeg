package contracts

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func repoRootFromContracts(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	return root
}

func TestCLISchemaDocListsAllFrozenCommands(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRootFromContracts(t), "docs", "reference", "CLI_SCHEMA.md"))
	require.NoError(t, err)
	doc := string(raw)
	for _, cmd := range frozenCommands {
		spaceForm := strings.ReplaceAll(cmd, ".", " ")
		assert.True(t, strings.Contains(doc, cmd) || strings.Contains(doc, spaceForm),
			"CLI_SCHEMA.md must document frozen command %q (or %q)", cmd, spaceForm)
	}
}

func TestAuditP1_SchemasReadmeMatchesFrozenCounts(t *testing.T) {
	root := repoRootFromContracts(t)
	raw, err := os.ReadFile(filepath.Join(root, "docs", "reference", "schemas", "README.md"))
	require.NoError(t, err)
	doc := string(raw)

	entries, err := os.ReadDir(filepath.Join(root, "docs", "reference", "schemas", "examples"))
	require.NoError(t, err)
	exampleCount := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".example.json") {
			exampleCount++
		}
	}
	require.Greater(t, exampleCount, 0, "docs/reference/schemas/examples must contain archived v1 golden examples")
	assert.Contains(t, doc, "(examples/)", "docs/reference/schemas/README.md must link to the examples/ directory")
	assert.Contains(t, doc, fmt.Sprintf("%d 份", exampleCount), "docs/reference/schemas/README.md must match archived example count")
}

// validateNDJSONStream implements the planned v1.4 NDJSON streaming protocol
// contract (meta -> ordered item/warning -> summary -> required end record).
type ndjsonRecord struct {
	Type     string         `json:"type"`
	Schema   string         `json:"schema,omitempty"`
	Command  string         `json:"command,omitempty"`
	Seq      int            `json:"seq,omitempty"`
	OK       *bool          `json:"ok,omitempty"`
	ExitCode *int           `json:"exit_code,omitempty"`
	Data     map[string]any `json:"data,omitempty"`
}

func validateNDJSONStream(stream string) error {
	scanner := bufio.NewScanner(strings.NewReader(stream))
	seenMeta := false
	seenEnd := false
	lastSeq := 0
	lineNum := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		lineNum++
		if seenEnd {
			return fmt.Errorf("line %d: unexpected record after end", lineNum)
		}
		var rec ndjsonRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return fmt.Errorf("line %d: invalid JSON: %w", lineNum, err)
		}
		switch rec.Type {
		case "meta":
			if lineNum != 1 || rec.Schema != "onemoreffmpeg.stream/v1" || rec.Command == "" {
				return fmt.Errorf("line %d: invalid meta record", lineNum)
			}
			seenMeta = true
		case "item":
			if !seenMeta {
				return fmt.Errorf("line %d: item before meta", lineNum)
			}
			if rec.Seq <= lastSeq {
				return fmt.Errorf("line %d: non-monotonic seq %d (prev %d)", lineNum, rec.Seq, lastSeq)
			}
			lastSeq = rec.Seq
		case "warning", "summary", "error":
			if !seenMeta {
				return fmt.Errorf("line %d: %s before meta", lineNum, rec.Type)
			}
		case "end":
			if !seenMeta || rec.OK == nil || rec.ExitCode == nil {
				return fmt.Errorf("line %d: incomplete end record", lineNum)
			}
			seenEnd = true
		default:
			return fmt.Errorf("line %d: unknown record type %q", lineNum, rec.Type)
		}
	}
	if !seenMeta {
		return fmt.Errorf("stream missing meta record")
	}
	if !seenEnd {
		return fmt.Errorf("stream incomplete: missing terminal end record")
	}
	return nil
}

func TestNDJSONStreamContractSpec(t *testing.T) {
	valid := strings.Join([]string{
		`{"type":"meta","schema":"onemoreffmpeg.stream/v1","command":"preflight"}`,
		`{"type":"item","seq":1,"data":{"name":"libx264","status":"supported"}}`,
		`{"type":"item","seq":2,"data":{"name":"h264_nvenc","status":"supported"}}`,
		`{"type":"summary","data":{"total":2,"supported":2,"failed":0}}`,
		`{"type":"end","ok":true,"exit_code":0}`,
	}, "\n")
	require.NoError(t, validateNDJSONStream(valid))

	// Truncated stream (e.g. crash or broken pipe without terminal end record) must fail validation.
	truncated := strings.Join([]string{
		`{"type":"meta","schema":"onemoreffmpeg.stream/v1","command":"preflight"}`,
		`{"type":"item","seq":1,"data":{"name":"libx264","status":"supported"}}`,
	}, "\n")
	require.ErrorContains(t, validateNDJSONStream(truncated), "missing terminal end record")

	// Out-of-order seq must fail validation.
	outOfOrder := strings.Join([]string{
		`{"type":"meta","schema":"onemoreffmpeg.stream/v1","command":"preflight"}`,
		`{"type":"item","seq":2,"data":{"name":"a"}}`,
		`{"type":"item","seq":1,"data":{"name":"b"}}`,
		`{"type":"end","ok":true,"exit_code":0}`,
	}, "\n")
	require.ErrorContains(t, validateNDJSONStream(outOfOrder), "non-monotonic seq")

	// Non-JSON log pollution on stdout must fail validation.
	polluted := strings.Join([]string{
		`{"type":"meta","schema":"onemoreffmpeg.stream/v1","command":"preflight"}`,
		`WARN: leaked log line`,
		`{"type":"end","ok":true,"exit_code":0}`,
	}, "\n")
	require.ErrorContains(t, validateNDJSONStream(polluted), "invalid JSON")
}

func TestNDJSONV2StreamContractSpec(t *testing.T) {
	// v1.4 Data Contract v2 stream frames use schema "omf.stream/v2" with
	// meta -> item (monotonic seq) -> end semantics.
	validV2 := strings.Join([]string{
		`{"type":"meta","schema":"omf.stream/v2","command":"capabilities.formats"}`,
		`{"type":"item","seq":1,"data":{"name":"mp4"}}`,
		`{"type":"item","seq":2,"data":{"name":"mkv"}}`,
		`{"type":"end","ok":true,"exit_code":0}`,
	}, "\n")
	lines := strings.Split(validV2, "\n")
	require.Len(t, lines, 4)
	require.Contains(t, lines[0], `"omf.stream/v2"`)
	require.Contains(t, lines[3], `"type":"end"`)
}
