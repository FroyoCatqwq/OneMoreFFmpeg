package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	urfave "github.com/urfave/cli/v3"
)

type completionStateKey struct{}

type completionState struct {
	active        bool
	prevFlag      string
	prefix        string
	inlinePrefix  string
	strippedEmpty bool
	usedFlags     map[string]bool
}

func withCompletionState(ctx context.Context, state completionState) context.Context {
	return context.WithValue(ctx, completionStateKey{}, state)
}

func completionStateFrom(ctx context.Context) (completionState, bool) {
	if ctx == nil {
		return completionState{}, false
	}
	state, ok := ctx.Value(completionStateKey{}).(completionState)
	return state, ok && state.active
}

// prepareCompletionArgs inspects raw CLI args ending with
// `--generate-shell-completion`, extracts the flag/value prefix being
// completed, and strips trailing incomplete flags/tokens so urfave/cli/v3
// always routes cleanly to the target command's ShellComplete handler instead
// of treating `--generate-shell-completion` as a flag value or unknown flag.
func prepareCompletionArgs(args []string) ([]string, completionState) {
	state := completionState{active: true, usedFlags: map[string]bool{}}
	if len(args) < 2 || args[len(args)-1] != "--generate-shell-completion" {
		return args, state
	}
	prog := args[0]
	body := append([]string(nil), args[1:len(args)-1]...)

	// Record already-used flags (excluding the trailing token being completed).
	for i := 0; i < len(body); i++ {
		tok := body[i]
		if !strings.HasPrefix(tok, "-") || tok == "-" || tok == "--" {
			continue
		}
		name, _, hasEq := strings.Cut(tok, "=")
		if i < len(body)-1 || hasEq {
			state.usedFlags[name] = true
		}
		if takesValue[name] && !hasEq && i < len(body)-1 {
			i++
		}
	}

	if len(body) > 0 {
		last := body[len(body)-1]
		switch {
		// Case 1: trailing empty word after a value-taking flag (e.g. `update --channel ""`).
		case last == "" && len(body) >= 2 && takesValue[body[len(body)-2]]:
			state.prevFlag = body[len(body)-2]
			body = body[:len(body)-2]

		// Case 2: trailing value-taking flag directly before sentinel (e.g. `update --channel`).
		case takesValue[last]:
			state.prevFlag = last
			body = body[:len(body)-1]

		// Case 3: inline `--flag=prefix` for a value-taking flag (e.g. `update --channel=pr`).
		case strings.HasPrefix(last, "-") && strings.Contains(last, "="):
			flagName, val, _ := strings.Cut(last, "=")
			if takesValue[flagName] {
				state.prevFlag = flagName
				state.prefix = val
				state.inlinePrefix = flagName + "="
				body = body[:len(body)-1]
			}

		// Case 4: value prefix following a value-taking flag (e.g. `update --channel pr`).
		case len(body) >= 2 && takesValue[body[len(body)-2]] && !strings.HasPrefix(last, "-"):
			state.prevFlag = body[len(body)-2]
			state.prefix = last
			body = body[:len(body)-2]

		// Case 5: trailing empty word after a space (e.g. `update ""` or `capabilities ""`).
		case last == "":
			state.strippedEmpty = true
			body = body[:len(body)-1]

		// Case 6: partial flag or `-arg` token (e.g. `update --ch`, `root --`, or `common-args -b`).
		case strings.HasPrefix(last, "-"):
			state.prefix = last
			body = body[:len(body)-1]
		}
	}

	sanitized := make([]string, 0, len(body)+2)
	sanitized = append(sanitized, prog)
	sanitized = append(sanitized, body...)
	sanitized = append(sanitized, "--generate-shell-completion")
	return sanitized, state
}

func hasGenerateShellCompletion(args []string) bool {
	for _, arg := range args {
		if arg == "--generate-shell-completion" {
			return true
		}
	}
	return false
}

func completionLastArgsCtx(ctx context.Context, cmd *urfave.Command) (prev, last string) {
	if state, ok := completionStateFrom(ctx); ok {
		if state.prevFlag != "" || state.prefix != "" || state.strippedEmpty {
			return state.prevFlag, state.prefix
		}
		if cmd != nil && cmd.Root() != cmd {
			args := cmd.Args().Slice()
			if len(args) > 0 && args[len(args)-1] == "--generate-shell-completion" {
				args = args[:len(args)-1]
			}
			if len(args) > 0 {
				return "", args[len(args)-1]
			}
		}
		return "", ""
	}
	return completionLastArgs(cmd)
}

func completionLastArgs(cmd *urfave.Command) (prev, last string) {
	// Fallback when invoked without Run's completionState context.
	if n := len(os.Args); n >= 3 && os.Args[n-1] == "--generate-shell-completion" {
		if takesValue[os.Args[n-2]] {
			return os.Args[n-2], ""
		}
		if n >= 4 && takesValue[os.Args[n-3]] {
			return os.Args[n-3], os.Args[n-2]
		}
	}
	var args []string
	if cmd != nil && cmd.Root() != cmd {
		args = cmd.Args().Slice()
	} else {
		args = os.Args
	}
	if len(args) > 0 && args[len(args)-1] == "--generate-shell-completion" {
		args = args[:len(args)-1]
	}
	if len(args) == 0 {
		return "", ""
	}
	last = args[len(args)-1]
	if len(args) >= 2 {
		prev = args[len(args)-2]
	}
	return prev, last
}

func printCompletionItems(cmd *urfave.Command, prefix string, items [][2]string) {
	printCompletionItemsWithInline(cmd, "", prefix, items)
}

func printCompletionItemsWithInline(cmd *urfave.Command, inlinePrefix, prefix string, items [][2]string) {
	out := writerFor(cmd)
	for _, item := range items {
		if prefix != "" && !strings.HasPrefix(item[0], prefix) {
			continue
		}
		token := inlinePrefix + item[0]
		escaped := strings.ReplaceAll(token, ":", `\:`)
		if item[1] != "" {
			_, _ = fmt.Fprintf(out, "%s:%s\n", escaped, item[1])
		} else {
			_, _ = fmt.Fprintln(out, escaped)
		}
	}
}

// smartShellComplete wraps every CLI command with unified dynamic flag-value,
// subcommand, and flag completion across bash, zsh, fish, pwsh, and powershell.
func smartShellComplete(base urfave.ShellCompleteFunc) urfave.ShellCompleteFunc {
	return func(ctx context.Context, cmd *urfave.Command) {
		state, hasState := completionStateFrom(ctx)
		if hasState && state.prevFlag != "" {
			// When completing the value of a value-taking flag (e.g. `--dir <TAB>`
			// or `--path <TAB>`), never fall through to subcommands or flags if
			// the flag has no fixed enum choices; emit nothing so the shell falls
			// back to file/path or free-text completion.
			completeKnownFlagValues(ctx, cmd, state.prevFlag, state.inlinePrefix, state.prefix)
			return
		}
		if base != nil {
			base(ctx, cmd)
			return
		}
		_, last := completionLastArgsCtx(ctx, cmd)
		if strings.HasPrefix(last, "-") {
			printCommandFlagsCompletion(cmd, last, state.usedFlags)
			return
		}
		if printed := printSubcommandsCompletion(cmd, last); printed > 0 {
			return
		}
		// Leaf commands with no positional subcommands immediately surface
		// their own flags on Tab so users can discover options effortlessly.
		printCommandFlagsCompletion(cmd, "", state.usedFlags)
	}
}

func printSubcommandsCompletion(cmd *urfave.Command, prefix string) int {
	if cmd == nil {
		return 0
	}
	var items [][2]string
	for _, sub := range cmd.Commands {
		if sub == nil || sub.Hidden || sub.Name == "help" {
			continue
		}
		items = append(items, [2]string{sub.Name, sub.Usage})
	}
	if len(items) == 0 {
		return 0
	}
	printCompletionItems(cmd, prefix, items)
	return len(items)
}

func printCommandFlagsCompletion(cmd *urfave.Command, prefix string, used map[string]bool) {
	if cmd == nil {
		return
	}
	seen := map[string]bool{}
	var items [][2]string
	appendFlags := func(flags []urfave.Flag) {
		for _, f := range flags {
			names := f.Names()
			if len(names) == 0 {
				continue
			}
			primary := names[0]
			flagTok := "--" + primary
			if len(primary) == 1 {
				flagTok = "-" + primary
			}
			if seen[flagTok] || (used != nil && used[flagTok]) {
				continue
			}
			seen[flagTok] = true
			usage := ""
			if df, ok := f.(urfave.DocGenerationFlag); ok {
				usage = strings.TrimSpace(df.GetUsage())
			}
			items = append(items, [2]string{flagTok, usage})
		}
	}
	appendFlags(cmd.Flags)
	for _, anc := range cmd.Lineage() {
		if anc == nil || anc == cmd || anc == cmd.Root() {
			continue
		}
		appendFlags(anc.Flags)
	}
	if root := cmd.Root(); root != nil && root != cmd {
		appendFlags(filterRootFlagsForCompletion(cmd, root.Flags))
	}
	if !seen["--help"] {
		items = append(items, [2]string{"--help", "show help"})
	}
	printCompletionItems(cmd, prefix, items)
}

func filterRootFlagsForCompletion(cmd *urfave.Command, rootFlags []urfave.Flag) []urfave.Flag {
	if !isCompletionCommand(cmd) && !isServeCommand(cmd) && !isClientCommand(cmd) && !isMCPCommand(cmd) {
		return rootFlags
	}
	allow := func(name string) bool {
		switch name {
		case "log-level", "quiet", "in-detail-usage":
			return true
		}
		if isClientCommand(cmd) {
			switch cmd.Name {
			case "exec":
				switch name {
				case "output-format", "detail", "limit", "cursor", "no-cache":
					return true
				}
			case "ping", "methods":
				return name == "output-format"
			}
		}
		return false
	}
	allowed := make([]urfave.Flag, 0, len(rootFlags))
	for _, f := range rootFlags {
		names := f.Names()
		if len(names) > 0 && allow(names[0]) {
			allowed = append(allowed, f)
		}
	}
	return allowed
}

func isCommandInSubtree(cmd *urfave.Command, rootName string) bool {
	if cmd == nil {
		return false
	}
	for _, node := range cmd.Lineage() {
		if node != nil && node.Name == rootName {
			return true
		}
	}
	return cmd.Name == rootName
}

func isCompletionCommand(cmd *urfave.Command) bool { return isCommandInSubtree(cmd, "completion") }
func isServeCommand(cmd *urfave.Command) bool      { return isCommandInSubtree(cmd, "serve") }
func isClientCommand(cmd *urfave.Command) bool     { return isCommandInSubtree(cmd, "client") }
func isMCPCommand(cmd *urfave.Command) bool        { return isCommandInSubtree(cmd, "mcp") }
