package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/google/jsonschema-go/jsonschema"
	docs "github.com/urfave/cli-docs/v3"
	urfave "github.com/urfave/cli/v3"
)

func main() {
	var (
		mode    = flag.String("mode", "markdown", "output mode: markdown|tabular|man|error-codes|v2-schemas|go-schema|cli-tree")
		outPath = flag.String("out", "", "optional output file path (writes to stdout if empty)")
	)
	flag.Parse()

	cmd, err := appcli.New(appcli.RunOptions{
		Version: buildinfo.Info{Version: "dev"},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "omf-docgen: build cli command: %v\n", err)
		os.Exit(1)
	}

	var rendered string
	switch *mode {
	case "markdown":
		md, err := docs.ToMarkdown(cmd)
		if err != nil {
			fmt.Fprintf(os.Stderr, "omf-docgen: ToMarkdown: %v\n", err)
			os.Exit(1)
		}
		header := "<!-- 本文件由 cmd/omf-docgen（基于 urfave/cli-docs/v3）自动生成，请勿手工修改。 -->\n\n" +
			"# CLI 全量命令与参数参考（自动生成）\n\n" +
			"> 本文档直接从 Go 源码中的 `internal/cli` 命令树自动提取，涵盖全部全局选项、子命令、别名与实验性/废弃标注。\n\n"
		rendered = header + md
	case "tabular":
		md, err := docs.ToTabularMarkdown(cmd, "one-more-ffmpeg")
		if err != nil {
			fmt.Fprintf(os.Stderr, "omf-docgen: ToTabularMarkdown: %v\n", err)
			os.Exit(1)
		}
		rendered = "<!-- 本文件由 cmd/omf-docgen（基于 urfave/cli-docs/v3）自动生成，请勿手工修改。 -->\n\n" + md
	case "man":
		man, err := docs.ToManWithSection(cmd, 1)
		if err != nil {
			fmt.Fprintf(os.Stderr, "omf-docgen: ToManWithSection: %v\n", err)
			os.Exit(1)
		}
		rendered = man
	case "error-codes":
		rendered = renderErrorCodesTable()
	case "v2-schemas":
		rendered = renderV2SchemasTable()
	case "go-schema":
		js, err := renderGoReflectedSchema()
		if err != nil {
			fmt.Fprintf(os.Stderr, "omf-docgen: go-schema: %v\n", err)
			os.Exit(1)
		}
		rendered = js
	case "cli-tree":
		treeJSON, err := renderCLITree(cmd)
		if err != nil {
			fmt.Fprintf(os.Stderr, "omf-docgen: cli-tree: %v\n", err)
			os.Exit(1)
		}
		rendered = treeJSON
	default:
		fmt.Fprintf(os.Stderr, "omf-docgen: unsupported mode %q\n", *mode)
		os.Exit(2)
	}

	if *outPath == "" {
		fmt.Print(rendered)
		return
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "omf-docgen: mkdir: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outPath, []byte(rendered), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "omf-docgen: write %s: %v\n", *outPath, err)
		os.Exit(1)
	}
}

func renderErrorCodesTable() string {
	known := apperrors.KnownCodes()
	codes := make([]string, 0, len(known))
	for c := range known {
		codes = append(codes, string(c))
	}
	sort.Strings(codes)

	var b strings.Builder
	b.WriteString("| 编号 | 常量名 | 类别 | 退出码 | 默认说明 |\n")
	b.WriteString("| --- | --- | --- | ---: | --- |\n")
	for _, raw := range codes {
		entry := known[apperrors.Code(raw)]
		kind := "错误"
		if entry.Warning {
			kind = "警告"
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %s | `%d` | %s |\n",
			raw, entry.Name, kind, entry.Exit, entry.Description)
	}
	return b.String()
}

func renderV2SchemasTable() string {
	schemas := contractv2.KnownSchemas()
	var b strings.Builder
	b.WriteString("| 序号 | Data Contract v2 标识符 |\n")
	b.WriteString("| ---: | --- |\n")
	for i, id := range schemas {
		fmt.Fprintf(&b, "| %d | `%s` |\n", i+1, id)
	}
	return b.String()
}

func renderGoReflectedSchema() (string, error) {
	s, err := jsonschema.For[contractv2.Envelope[map[string]any]](nil)
	if err != nil {
		return "", err
	}
	s.Title = "OneMoreFFmpeg Data Contract v2 Envelope (Go 结构体反射生成)"
	s.Description = "由 github.com/google/jsonschema-go 直接从 internal/core/contractv2.Envelope[map[string]any] 反射生成的 Draft 2020-12 JSON Schema。"
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw) + "\n", nil
}

type cliFlagMeta struct {
	Name        string   `json:"name"`
	Aliases     []string `json:"aliases,omitempty"`
	Type        string   `json:"type"`
	Usage       string   `json:"usage,omitempty"`
	Hidden      bool     `json:"hidden,omitempty"`
	TakesValue  bool     `json:"takes_value"`
	DefaultText string   `json:"default_text,omitempty"`
}

type cliCommandMeta struct {
	Name        string           `json:"name"`
	Aliases     []string         `json:"aliases,omitempty"`
	Usage       string           `json:"usage,omitempty"`
	Hidden      bool             `json:"hidden,omitempty"`
	Flags       []cliFlagMeta    `json:"flags,omitempty"`
	Subcommands []cliCommandMeta `json:"subcommands,omitempty"`
}

func renderCLITree(root *urfave.Command) (string, error) {
	meta := extractCommandMeta(root)
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw) + "\n", nil
}

func extractCommandMeta(cmd *urfave.Command) cliCommandMeta {
	out := cliCommandMeta{
		Name:    cmd.Name,
		Aliases: append([]string(nil), cmd.Aliases...),
		Usage:   cmd.Usage,
		Hidden:  cmd.Hidden,
	}
	for _, f := range cmd.Flags {
		names := f.Names()
		if len(names) == 0 {
			continue
		}
		fm := cliFlagMeta{
			Name: names[0],
		}
		if len(names) > 1 {
			fm.Aliases = append([]string(nil), names[1:]...)
		}
		switch typed := f.(type) {
		case *urfave.BoolFlag:
			fm.Type = "bool"
			fm.Usage = typed.Usage
			fm.Hidden = typed.Hidden
			fm.TakesValue = false
		case *urfave.StringFlag:
			fm.Type = "string"
			fm.Usage = typed.Usage
			fm.Hidden = typed.Hidden
			fm.TakesValue = true
			fm.DefaultText = typed.DefaultText
		case *urfave.StringSliceFlag:
			fm.Type = "string_slice"
			fm.Usage = typed.Usage
			fm.Hidden = typed.Hidden
			fm.TakesValue = true
		case *urfave.IntFlag:
			fm.Type = "int"
			fm.Usage = typed.Usage
			fm.Hidden = typed.Hidden
			fm.TakesValue = true
		case *urfave.Int64Flag:
			fm.Type = "int64"
			fm.Usage = typed.Usage
			fm.Hidden = typed.Hidden
			fm.TakesValue = true
		case *urfave.Float64Flag:
			fm.Type = "float64"
			fm.Usage = typed.Usage
			fm.Hidden = typed.Hidden
			fm.TakesValue = true
		case *urfave.DurationFlag:
			fm.Type = "duration"
			fm.Usage = typed.Usage
			fm.Hidden = typed.Hidden
			fm.TakesValue = true
		default:
			fm.Type = fmt.Sprintf("%T", f)
			fm.TakesValue = true
		}
		out.Flags = append(out.Flags, fm)
	}
	for _, sub := range cmd.Commands {
		if sub == nil || sub.Name == "help" {
			continue
		}
		out.Subcommands = append(out.Subcommands, extractCommandMeta(sub))
	}
	return out
}
