package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/config"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	urfave "github.com/urfave/cli/v3"
)

type configContextKey struct{}

type stderrContextKey struct{}

type stdinContextKey struct{}

type interactiveContextKey struct{}

type cmdLogInfoContextKey struct{}

func logFFmpegCommand(ctx context.Context, msg, cmdline string) {
	if cmdline == "" {
		return
	}
	logging.LogProbe(ctx, msg, "tool", "ffmpeg", "command", cmdline)
}

func toolNameFromExecutable(executable string) string {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(executable)))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if base == "" {
		return "ffmpeg"
	}
	return base
}

func hasLogLevelFlag(args []string) bool {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		name, _, hasEquals := strings.Cut(arg, "=")
		if name == "--log-level" || name == "-log-level" {
			return true
		}
		if takesValue[name] && !hasEquals {
			index++
		}
	}
	return false
}

func withConfig(ctx context.Context, cfg config.Config) context.Context {
	return context.WithValue(ctx, configContextKey{}, cfg)
}

func withStderr(ctx context.Context, stderr io.Writer) context.Context {
	return context.WithValue(ctx, stderrContextKey{}, stderr)
}

func withStdin(ctx context.Context, stdin io.Reader) context.Context {
	return context.WithValue(ctx, stdinContextKey{}, stdin)
}

func withInteractive(ctx context.Context, interactive *bool) context.Context {
	if interactive == nil {
		return ctx
	}
	return context.WithValue(ctx, interactiveContextKey{}, *interactive)
}

// stderrFrom returns the caller-supplied stderr so non-fatal warnings from
// download/install obey the same output contract as the rest of the CLI.
func stderrFrom(ctx context.Context) io.Writer {
	if w, ok := ctx.Value(stderrContextKey{}).(io.Writer); ok && w != nil {
		return w
	}
	return os.Stderr
}

func stdinFrom(ctx context.Context) io.Reader {
	if r, ok := ctx.Value(stdinContextKey{}).(io.Reader); ok && r != nil {
		return r
	}
	return os.Stdin
}

func interactiveOverrideFrom(ctx context.Context) (bool, bool) {
	v, ok := ctx.Value(interactiveContextKey{}).(bool)
	return v, ok
}

func configFrom(ctx context.Context) config.Config {
	if cfg, ok := ctx.Value(configContextKey{}).(config.Config); ok {
		return cfg
	}
	return config.Default()
}

// networkConfigFor resolves effective network settings in precedence order:
// CLI flag (--proxy / --github-mirror) > ONE_MORE_FFMPEG_* env > config.toml > defaults.
func networkConfigFor(ctx context.Context, cmd *urfave.Command) (config.NetworkConfig, error) {
	netCfg := configFrom(ctx).Network
	if envProxy := strings.TrimSpace(os.Getenv("ONE_MORE_FFMPEG_PROXY")); envProxy != "" {
		netCfg.Proxy = envProxy
	}
	if envMirror := strings.TrimSpace(os.Getenv("ONE_MORE_FFMPEG_GITHUB_MIRROR")); envMirror != "" {
		netCfg.GitHubMirror = envMirror
	}
	if isFlagSetInChain(cmd, "proxy") {
		netCfg.Proxy = strings.TrimSpace(stringFlagInChain(cmd, "proxy"))
	}
	if isFlagSetInChain(cmd, "github-mirror") {
		netCfg.GitHubMirror = strings.TrimSpace(stringFlagInChain(cmd, "github-mirror"))
	}
	if _, err := netpolicy.ValidateProxyURL(netCfg.Proxy); err != nil {
		return config.NetworkConfig{}, err
	}
	if err := netpolicy.ValidateGitHubMirror(netCfg.GitHubMirror); err != nil {
		return config.NetworkConfig{}, err
	}
	return netCfg, nil
}

// loadConfig resolves the config source in this order:
//  1. an explicit --config path (must be readable);
//  2. <data-root>/config.toml when it exists (missing file is not an error);
//  3. built-in defaults.
//
// An unresolvable data root is ignored here: read-only commands such as
// `capabilities --no-cache` must work even without HOME/LOCALAPPDATA.
func loadConfig(cmd *urfave.Command) (config.Config, string, error) {
	if cmd.IsSet("config") {
		path := strings.TrimSpace(cmd.String("config"))
		if path == "" {
			return config.Default(), "", nil
		}
		cfg, err := config.Load(path)
		return cfg, path, err
	}
	path, err := paths.ConfigFile()
	if err != nil {
		typed, ok := apperrors.As(err)
		if ok && typed.Code == apperrors.E9003 {
			return config.Default(), "", nil
		}
		return config.Config{}, "", err
	}
	if _, err := os.Stat(path); err != nil && errors.Is(err, os.ErrNotExist) {
		return config.Default(), "", nil
	}
	cfg, err := config.LoadOptional(path)
	if err != nil {
		return config.Config{}, path, err
	}
	return cfg, path, nil
}
