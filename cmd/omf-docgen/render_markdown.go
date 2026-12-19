package main

import (
	"fmt"
	"iter"
	"slices"
	"strings"

	urfave "github.com/urfave/cli/v3"
)

// flagDescriptor is a normalized view of any urfave.Flag for deduplicated doc rendering.
type flagDescriptor struct {
	Primary     string
	Names       []string
	Category    string
	Usage       string
	DefaultText string
	Hidden      bool
}

// MarkdownDocRenderer renders a deduplicated, categorized CLI reference document
// directly from the live urfave/cli/v3 command tree.
type MarkdownDocRenderer struct {
	root        *urfave.Command
	globalNames map[string]struct{}
}

// NewMarkdownDocRenderer builds a renderer rooted at cmd.
func NewMarkdownDocRenderer(root *urfave.Command) *MarkdownDocRenderer {
	globals := make(map[string]struct{}, len(root.Flags))
	for desc := range visibleFlags(root.Flags) {
		globals[desc.Primary] = struct{}{}
	}
	return &MarkdownDocRenderer{
		root:        root,
		globalNames: globals,
	}
}

// Render returns the complete deduplicated Markdown reference document.
func (r *MarkdownDocRenderer) Render() string {
	var b strings.Builder
	b.WriteString("<!-- 本文件由 cmd/omf-docgen 自动生成（已按全局选项与父子命令继承关系去重折叠），请勿手工修改。 -->\n\n")
	b.WriteString("# CLI 全量命令与参数参考（自动生成）\n\n")
	b.WriteString("> 本文档直接从 Go 源码中的 `internal/cli` 命令树自动提取。\n")
	b.WriteString("> - **全局选项**按职责分组展示在顶部，适用于所有支持结构化输出的命令，不再在子命令下重复展开。\n")
	b.WriteString("> - **二级子命令**自动折叠与父命令相同的继承参数，仅列出该子命令独有的参数。\n\n")

	b.WriteString("## 1. 基本用法\n\n")
	b.WriteString("```text\n")
	fmt.Fprintf(&b, "%s [GLOBAL OPTIONS] <command> [COMMAND OPTIONS] [ARGUMENTS...]\n", r.root.Name)
	b.WriteString("```\n\n")
	if r.root.Usage != "" {
		fmt.Fprintf(&b, "%s。\n\n", r.root.Usage)
	}

	b.WriteString("## 2. 全局选项（GLOBAL OPTIONS）\n\n")
	r.renderCategorizedFlagTables(&b, slices.Collect(visibleFlags(r.root.Flags)), 3)

	b.WriteString("## 3. 命令参考（COMMANDS）\n\n")
	for sub := range visibleSubcommands(r.root) {
		r.renderCommand(&b, sub, nil, nil, 3)
	}
	return b.String()
}

func (r *MarkdownDocRenderer) renderCommand(
	b *strings.Builder,
	cmd *urfave.Command,
	parentPath []string,
	parentFlagNames map[string]struct{},
	headingLevel int,
) {
	path := append(slices.Clone(parentPath), cmd.Name)
	fullName := strings.Join(path, " ")
	hashes := strings.Repeat("#", min(headingLevel, 6))

	fmt.Fprintf(b, "%s `%s`\n\n", hashes, fullName)
	if cmd.Usage != "" {
		fmt.Fprintf(b, "%s\n\n", strings.TrimSpace(cmd.Usage))
	}
	if len(cmd.Aliases) > 0 {
		aliases := make([]string, 0, len(cmd.Aliases))
		for _, a := range cmd.Aliases {
			aliases = append(aliases, "`"+a+"`")
		}
		fmt.Fprintf(b, "- **别名**：%s\n", strings.Join(aliases, "、"))
	}
	if strings.TrimSpace(cmd.ArgsUsage) != "" {
		fmt.Fprintf(b, "- **参数**：`%s`\n", strings.TrimSpace(cmd.ArgsUsage))
	}
	if len(cmd.Aliases) > 0 || strings.TrimSpace(cmd.ArgsUsage) != "" {
		b.WriteByte('\n')
	}

	var ownFlags []flagDescriptor
	var inheritedNames []string
	for desc := range visibleFlags(cmd.Flags) {
		if _, isGlobal := r.globalNames[desc.Primary]; isGlobal {
			continue
		}
		if parentFlagNames != nil {
			if _, isInherited := parentFlagNames[desc.Primary]; isInherited {
				inheritedNames = append(inheritedNames, desc.Primary)
				continue
			}
		}
		ownFlags = append(ownFlags, desc)
	}

	if len(inheritedNames) > 0 && len(parentPath) > 0 {
		parentName := strings.Join(parentPath, " ")
		parentAnchor := markdownAnchor(parentName)
		fmt.Fprintf(b, "> 继承父命令 [`%s`](#%s) 的通用参数（%d 项）。\n\n", parentName, parentAnchor, len(inheritedNames))
	}

	if len(ownFlags) > 0 {
		renderCompactFlagTable(b, ownFlags)
	}

	// Build the inherited flag set for child subcommands.
	nextParentFlags := make(map[string]struct{}, len(ownFlags)+len(inheritedNames))
	for _, f := range ownFlags {
		nextParentFlags[f.Primary] = struct{}{}
	}
	for _, name := range inheritedNames {
		nextParentFlags[name] = struct{}{}
	}

	for child := range visibleSubcommands(cmd) {
		r.renderCommand(b, child, path, nextParentFlags, headingLevel+1)
	}
}

func (r *MarkdownDocRenderer) renderCategorizedFlagTables(b *strings.Builder, flags []flagDescriptor, headingLevel int) {
	if len(flags) == 0 {
		return
	}
	var order []string
	grouped := make(map[string][]flagDescriptor)
	for _, f := range flags {
		cat := f.Category
		if cat == "" {
			cat = "通用"
		}
		if _, exists := grouped[cat]; !exists {
			order = append(order, cat)
		}
		grouped[cat] = append(grouped[cat], f)
	}
	hashes := strings.Repeat("#", min(headingLevel, 6))
	for _, cat := range order {
		fmt.Fprintf(b, "%s %s\n\n", hashes, localizeCategory(cat))
		renderCompactFlagTable(b, grouped[cat])
	}
}

func renderCompactFlagTable(b *strings.Builder, flags []flagDescriptor) {
	hasCategory := false
	cats := make(map[string]struct{})
	for _, f := range flags {
		if f.Category != "" {
			cats[f.Category] = struct{}{}
		}
	}
	if len(cats) > 1 {
		hasCategory = true
	}

	if hasCategory {
		b.WriteString("| 参数 | 分组 | 默认值 | 说明 |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
	} else {
		b.WriteString("| 参数 | 默认值 | 说明 |\n")
		b.WriteString("| --- | --- | --- |\n")
	}

	for _, f := range flags {
		flagCol := formatFlagNames(f.Names)
		defCol := "—"
		if f.DefaultText != "" {
			defCol = "`" + escapeTableCell(f.DefaultText) + "`"
		}
		usageCol := escapeTableCell(f.Usage)
		if hasCategory {
			catLabel := localizeCategory(f.Category)
			if catLabel == "" {
				catLabel = "通用"
			}
			fmt.Fprintf(b, "| %s | %s | %s | %s |\n", flagCol, catLabel, defCol, usageCol)
		} else {
			fmt.Fprintf(b, "| %s | %s | %s |\n", flagCol, defCol, usageCol)
		}
	}
	b.WriteByte('\n')
}

func visibleSubcommands(cmd *urfave.Command) iter.Seq[*urfave.Command] {
	return func(yield func(*urfave.Command) bool) {
		for _, sub := range cmd.Commands {
			if sub == nil || sub.Hidden || sub.Name == "help" {
				continue
			}
			if !yield(sub) {
				return
			}
		}
	}
}

func visibleFlags(flags []urfave.Flag) iter.Seq[flagDescriptor] {
	return func(yield func(flagDescriptor) bool) {
		for _, f := range flags {
			desc, ok := describeFlag(f)
			if !ok || desc.Hidden {
				continue
			}
			if !yield(desc) {
				return
			}
		}
	}
}

func describeFlag(f urfave.Flag) (flagDescriptor, bool) {
	if f == nil {
		return flagDescriptor{}, false
	}
	names := f.Names()
	if len(names) == 0 {
		return flagDescriptor{}, false
	}
	desc := flagDescriptor{
		Primary: names[0],
		Names:   slices.Clone(names),
	}
	switch typed := f.(type) {
	case *urfave.BoolFlag:
		desc.Category = typed.Category
		desc.Usage = typed.Usage
		desc.Hidden = typed.Hidden
		if typed.Value {
			desc.DefaultText = "true"
		}
	case *urfave.StringFlag:
		desc.Category = typed.Category
		desc.Usage = typed.Usage
		desc.Hidden = typed.Hidden
		if typed.DefaultText != "" {
			desc.DefaultText = typed.DefaultText
		} else if typed.Value != "" {
			desc.DefaultText = typed.Value
		}
	case *urfave.StringSliceFlag:
		desc.Category = typed.Category
		desc.Usage = typed.Usage
		desc.Hidden = typed.Hidden
	case *urfave.IntFlag:
		desc.Category = typed.Category
		desc.Usage = typed.Usage
		desc.Hidden = typed.Hidden
		if typed.DefaultText != "" {
			desc.DefaultText = typed.DefaultText
		} else if typed.Value != 0 {
			desc.DefaultText = fmt.Sprintf("%d", typed.Value)
		}
	case *urfave.Int64Flag:
		desc.Category = typed.Category
		desc.Usage = typed.Usage
		desc.Hidden = typed.Hidden
		if typed.Value != 0 {
			desc.DefaultText = fmt.Sprintf("%d", typed.Value)
		}
	case *urfave.Float64Flag:
		desc.Category = typed.Category
		desc.Usage = typed.Usage
		desc.Hidden = typed.Hidden
		if typed.Value != 0 {
			desc.DefaultText = fmt.Sprintf("%g", typed.Value)
		}
	case *urfave.DurationFlag:
		desc.Category = typed.Category
		desc.Usage = typed.Usage
		desc.Hidden = typed.Hidden
		if typed.Value != 0 {
			desc.DefaultText = typed.Value.String()
		}
	}
	return desc, true
}

func formatFlagNames(names []string) string {
	formatted := make([]string, 0, len(names))
	for _, n := range names {
		if len(n) == 1 {
			formatted = append(formatted, "`-"+n+"`")
		} else {
			formatted = append(formatted, "`--"+n+"`")
		}
	}
	return strings.Join(formatted, ", ")
}

func escapeTableCell(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", `\|`)
	return s
}

func markdownAnchor(heading string) string {
	s := strings.ToLower(strings.TrimSpace(heading))
	s = strings.ReplaceAll(s, " ", "-")
	return s
}

func localizeCategory(cat string) string {
	switch cat {
	case "Output & Filtering":
		return "输出与过滤（Output & Filtering）"
	case "Network & Mirror":
		return "网络与镜像（Network & Mirror）"
	case "Logging & Help":
		return "日志与帮助（Logging & Help）"
	case "Target Selection":
		return "目标定位"
	case "Discovery Sources":
		return "发现来源"
	case "Deep Filesystem Scan":
		return "深度扫描"
	case "Cache Control":
		return "缓存控制"
	case "Query Mode":
		return "查询模式"
	case "Filtering":
		return "结果过滤"
	case "Probe Targets":
		return "探测目标"
	case "Format & Subtitles":
		return "封装与字幕"
	case "Input & SMB":
		return "输入源与 SMB"
	default:
		return cat
	}
}
