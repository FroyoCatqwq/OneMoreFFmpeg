package completion

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// RenderScript generates a dynamic shell completion script that queries the
// live CLI binary (`--generate-shell-completion`) on Tab completion so new
// commands and flags stay up to date across upgrades.
func RenderScript(shell, selfExe string) (string, error) {
	canonical, err := NormalizeShell(shell)
	if err != nil {
		return "", err
	}
	cmdNames := commandTargetNames(canonical, selfExe)
	switch canonical {
	case "bash":
		return renderBashScript(cmdNames), nil
	case "zsh":
		return renderZshScript(cmdNames), nil
	case "fish":
		return renderFishScript(cmdNames), nil
	case "pwsh", "powershell":
		return renderPowerShellScript(cmdNames), nil
	default:
		return "", apperrors.New(apperrors.E7005, "unsupported shell").WithDetails(map[string]any{"shell": shell})
	}
}

func commandTargetNames(shell, selfExe string) []string {
	out := []string{"one-more-ffmpeg"}
	if shell == "pwsh" || shell == "powershell" {
		out = append(out, "one-more-ffmpeg.exe")
	}
	base := strings.TrimSpace(filepath.Base(selfExe))
	if base != "" && base != "." && base != string(filepath.Separator) && !strings.ContainsAny(base, " \t\r\n'\"`$();&|<>") {
		if !slices.Contains(out, base) {
			out = append(out, base)
		}
		if (shell == "pwsh" || shell == "powershell") && strings.HasSuffix(strings.ToLower(base), ".exe") {
			stem := base[:len(base)-len(".exe")]
			if stem != "" && !slices.Contains(out, stem) {
				out = append(out, stem)
			}
		}
	}
	return out
}

func renderBashScript(targets []string) string {
	var b strings.Builder
	b.WriteString(`# Dynamic bash completion for one-more-ffmpeg (requires --generate-shell-completion).
__one_more_ffmpeg_complete() {
  local cur cword
  local -a words
  COMPREPLY=()
  words=("${COMP_WORDS[@]}")
  cword=${COMP_CWORD}
  if [[ $cword -lt 0 ]] || [[ ${#words[@]} -eq 0 ]]; then
    return 0
  fi
  cur="${words[$cword]}"
  local -a before=("${words[@]:0:$cword}")
  local opts
  opts="$("${before[@]}" "${cur}" --generate-shell-completion 2>/dev/null)"

  local -a tokens=()
  local -a descriptions=()
  local longest=0
  local line token desc
  while IFS= read -r line; do
    [[ -z "${line}" ]] && continue
    local safe="${line//\\:/__OMF_COLON__}"
    if [[ "${safe}" == *:* ]]; then
      token="${safe%%:*}"
      desc="${safe#*:}"
    else
      token="${safe}"
      desc=""
    fi
    token="${token//__OMF_COLON__/:}"
    desc="${desc//__OMF_COLON__/:}"
    [[ -z "${token}" ]] && continue
    tokens+=("${token}")
    descriptions+=("${desc}")
    if (( ${#token} > longest )); then
      longest=${#token}
    fi
  done <<< "${opts}"

  if [[ ${#tokens[@]} -eq 0 ]]; then
    return 0
  fi

  local -a matches=()
  while IFS= read -r token; do
    matches+=("${token}")
  done < <(compgen -W "${tokens[*]}" -- "${cur}")

  if [[ "${COMP_TYPE:-}" == "63" && ${#matches[@]} -gt 1 ]]; then
    local -a listed=()
    local i padded
    for token in "${matches[@]}"; do
      desc=""
      for i in "${!tokens[@]}"; do
        if [[ "${tokens[$i]}" == "${token}" ]]; then
          desc="${descriptions[$i]}"
          break
        fi
      done
      if [[ -n "${desc}" ]]; then
        printf -v padded '%-*s' "${longest}" "${token}"
        listed+=("${padded}  -- ${desc}")
      else
        listed+=("${token}")
      fi
    done
    COMPREPLY=("${listed[@]}")
  else
    COMPREPLY=("${matches[@]}")
  fi
  return 0
}

`)
	for _, name := range targets {
		fmt.Fprintf(&b, "complete -o bashdefault -o default -F __one_more_ffmpeg_complete %s\n", name)
	}
	return b.String()
}

func renderZshScript(targets []string) string {
	var b strings.Builder
	b.WriteString("#compdef one-more-ffmpeg\n")
	b.WriteString(`# Dynamic zsh completion for one-more-ffmpeg.
_one_more_ffmpeg() {
  local -a opts raw_lines
  local current="${words[CURRENT]}"
  local -a before=("${words[@]:0:$((CURRENT-1))}")
  raw_lines=("${(@f)$(${before[@]} "${current}" --generate-shell-completion 2>/dev/null)}")
  opts=()
  local line
  for line in "${raw_lines[@]}"; do
    [[ -z "$line" ]] && continue
    opts+=("$line")
  done
  if (( ${#opts[@]} > 0 )); then
    _describe -t values 'one-more-ffmpeg' opts
  else
    _files
  fi
}

if [[ "${funcstack[1]:-}" == "_one_more_ffmpeg" ]]; then
  _one_more_ffmpeg
else
  if ! (( $+functions[compdef] )); then
    autoload -Uz compinit && compinit -i
  fi
`)
	for _, name := range targets {
		fmt.Fprintf(&b, "  compdef _one_more_ffmpeg %s\n", name)
	}
	b.WriteString("fi\n")
	return b.String()
}

func renderFishScript(targets []string) string {
	var b strings.Builder
	b.WriteString(`# Dynamic fish completion for one-more-ffmpeg.
function __one_more_ffmpeg_perform_completion
  set -l args (commandline -opc)
  set -l lastArg (commandline -ct)
  if test (count $args) -eq 0
    return
  end
  set -l results ($args[1] $args[2..-1] "$lastArg" --generate-shell-completion 2>/dev/null)
  for line in $results
    set -l trimmed (string trim -- "$line")
    if test -z "$trimmed"
      continue
    end
    set -l safe (string replace -a '\:' '__OMF_COLON__' -- "$trimmed")
    set -l parts (string split -m 1 ":" -- "$safe")
    set -l tok (string replace -a '__OMF_COLON__' ':' -- "$parts[1]")
    if test (count $parts) -eq 2
      set -l dsc (string replace -a '__OMF_COLON__' ':' -- "$parts[2]")
      printf "%s\t%s\n" "$tok" "$dsc"
    else
      printf "%s\n" "$tok"
    end
  end
end

`)
	for _, name := range targets {
		fmt.Fprintf(&b, "complete -c %s -e\n", name)
		fmt.Fprintf(&b, "complete -c %s -f -a '(__one_more_ffmpeg_perform_completion)'\n", name)
	}
	return b.String()
}

func renderPowerShellScript(targets []string) string {
	quotedNames := make([]string, 0, len(targets))
	for _, name := range targets {
		quotedNames = append(quotedNames, psSingleQuote(name))
	}
	return fmt.Sprintf(`# Dynamic PowerShell completion for Windows PowerShell 5.1 and PowerShell 7+.
Register-ArgumentCompleter -Native -CommandName @(%s) -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $elements = @($commandAst.CommandElements | ForEach-Object { $_.ToString() })
    if ($elements.Count -eq 0) { return }
    $exe = $elements[0]
    $rest = @()
    if ($elements.Count -gt 1) {
        $rest = @($elements[1..($elements.Count - 1)])
    }
    if ([string]::IsNullOrEmpty($wordToComplete)) {
        $compArgs = @($rest + '' + '--generate-shell-completion')
    } else {
        $prev = @()
        if ($rest.Count -gt 1) {
            $prev = @($rest[0..($rest.Count - 2)])
        }
        $compArgs = @($prev + $wordToComplete + '--generate-shell-completion')
    }
    $lines = & $exe @compArgs 2>$null
    foreach ($line in $lines) {
        if ([string]::IsNullOrWhiteSpace($line)) { continue }
        $parts = $line -split '(?<!\\):', 2
        $token = $parts[0].Replace('\:', ':').Trim()
        if ([string]::IsNullOrEmpty($token)) { continue }
        if (-not [string]::IsNullOrEmpty($wordToComplete) -and -not $token.StartsWith($wordToComplete)) {
            continue
        }
        $desc = $token
        if ($parts.Count -eq 2 -and -not [string]::IsNullOrWhiteSpace($parts[1])) {
            $desc = $parts[1].Replace('\:', ':').Trim()
        }
        [System.Management.Automation.CompletionResult]::new($token, $token, 'ParameterValue', $desc)
    }
}
`, strings.Join(quotedNames, ", "))
}
