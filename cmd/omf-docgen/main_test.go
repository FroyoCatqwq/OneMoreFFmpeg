package main

import (
	"encoding/json"
	"strings"
	"testing"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/stretchr/testify/require"
	urfave "github.com/urfave/cli/v3"
)

func buildTestRootCommand(t *testing.T) *urfave.Command {
	t.Helper()
	cmd, err := appcli.New(appcli.RunOptions{
		Version: buildinfo.Info{Version: "test-dev"},
	})
	require.NoError(t, err)
	return cmd
}

func TestRenderCLITreeContract(t *testing.T) {
	cmd := buildTestRootCommand(t)
	raw, err := renderCLITree(cmd)
	require.NoError(t, err)

	var tree cliCommandMeta
	require.NoError(t, json.Unmarshal([]byte(raw), &tree))
	require.Equal(t, "one-more-ffmpeg", tree.Name)
	require.GreaterOrEqual(t, len(tree.Flags), 14, "expected at least 14 root global flags")
	require.GreaterOrEqual(t, len(tree.Subcommands), 15, "expected top-level commands in cli-tree")

	globalNames := make(map[string]struct{}, len(tree.Flags))
	for _, f := range tree.Flags {
		require.NotEmpty(t, f.Name)
		globalNames[f.Name] = struct{}{}
	}

	var totalCommands int
	var walk func(prefix string, cmds []cliCommandMeta)
	walk = func(prefix string, cmds []cliCommandMeta) {
		for _, c := range cmds {
			totalCommands++
			require.NotEmpty(t, c.Name)
			path := c.Name
			if prefix != "" {
				path = prefix + " " + c.Name
			}
			for _, f := range c.Flags {
				require.NotEmpty(t, f.Name)
				_, shadowed := globalNames[f.Name]
				require.False(t, shadowed, "subcommand %s shadows root global flag --%s", path, f.Name)
			}
			walk(path, c.Subcommands)
		}
	}
	walk("", tree.Subcommands)
	require.GreaterOrEqual(t, totalCommands, 50, "expected full command tree in cli-tree export")
}

func TestRenderMarkdownDocDeduplication(t *testing.T) {
	cmd := buildTestRootCommand(t)
	md := NewMarkdownDocRenderer(cmd).Render()

	require.Contains(t, md, "# CLI 全量命令与参数参考")
	require.Contains(t, md, "## 2. 全局选项（GLOBAL OPTIONS）")
	require.Contains(t, md, "--output-format")
	require.Contains(t, md, "--no-cache")
	// Verify deduplication: --no-cache should only appear in global flags / notes,
	// never repeated across 25+ subcommand flag tables.
	require.Less(t, strings.Count(md, "`--no-cache`"), 6, "expected deduplicated --no-cache in rendered markdown")
}

func TestRenderReferenceTablesAndGoSchema(t *testing.T) {
	errTable := renderErrorCodesTable()
	require.Contains(t, errTable, "OMF-E1001")
	require.Contains(t, errTable, "OMF-W1008")

	schemaTable := renderV2SchemasTable()
	require.Contains(t, schemaTable, "omf.envelope/v2")
	require.Contains(t, schemaTable, "omf.stream/v2")

	goSchema, err := renderGoReflectedSchema()
	require.NoError(t, err)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal([]byte(goSchema), &parsed))
	require.NotEmpty(t, parsed)
}
