package cli

import (
	"context"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
	urfave "github.com/urfave/cli/v3"
)

const (
	defaultDownloadMaxBytes     int64 = 512 << 20
	defaultDownloadMaxRedirects int   = 5
	defaultDownloadMinSpeedBps  int64 = 512 * 1024
	defaultNetworkTimeout             = 30 * time.Second
	defaultNetworkMaxAttempts         = 3
)

type networkSettings struct {
	Timeout      time.Duration
	MaxAttempts  int
	Proxy        string
	GitHubMirror string
	GitHubAPI    string
	CAPath       string
	HTTP3        bool
}

func (n networkSettings) HTTP3Enabled() bool {
	if raw := strings.TrimSpace(os.Getenv("OMF_DISABLE_HTTP3")); raw != "" {
		switch strings.ToLower(raw) {
		case "1", "true", "yes", "on":
			return false
		}
	}
	return n.HTTP3
}

type stderrContextKey struct{}

type stdinContextKey struct{}

type interactiveContextKey struct{}

type cmdLogInfoContextKey struct{}

type engineContextKey struct{}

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

func withEngine(ctx context.Context, eng engine.Service) context.Context {
	if eng == nil {
		return ctx
	}
	return context.WithValue(ctx, engineContextKey{}, eng)
}

func engineFrom(ctx context.Context) engine.Service {
	if eng, ok := ctx.Value(engineContextKey{}).(engine.Service); ok && eng != nil {
		return eng
	}
	return engine.Default(buildinfo.Info{})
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

// networkConfigFor resolves effective network settings in precedence order:
// CLI flag (--proxy / --github-mirror) > ONE_MORE_FFMPEG_* env > defaults.
func networkConfigFor(_ context.Context, cmd *urfave.Command) (networkSettings, error) {
	netCfg := networkSettings{
		Timeout:      defaultNetworkTimeout,
		MaxAttempts:  defaultNetworkMaxAttempts,
		GitHubMirror: "auto",
		HTTP3:        true,
	}
	if envProxy := strings.TrimSpace(os.Getenv("ONE_MORE_FFMPEG_PROXY")); envProxy != "" {
		netCfg.Proxy = envProxy
	}
	if envMirror := strings.TrimSpace(os.Getenv("ONE_MORE_FFMPEG_GITHUB_MIRROR")); envMirror != "" {
		netCfg.GitHubMirror = envMirror
	}
	if envAPI := strings.TrimSpace(os.Getenv("ONE_MORE_FFMPEG_GITHUB_API")); envAPI != "" {
		if err := validateGitHubAPIURL(envAPI); err != nil {
			return networkSettings{}, err
		}
		netCfg.GitHubAPI = envAPI
	}
	if envCA := strings.TrimSpace(os.Getenv("ONE_MORE_FFMPEG_CA_PATH")); envCA != "" {
		netCfg.CAPath = envCA
	}
	if isFlagSetInChain(cmd, "proxy") {
		netCfg.Proxy = strings.TrimSpace(stringFlagInChain(cmd, "proxy"))
	}
	if isFlagSetInChain(cmd, "github-mirror") {
		netCfg.GitHubMirror = strings.TrimSpace(stringFlagInChain(cmd, "github-mirror"))
	}
	if _, err := netpolicy.ValidateProxyURL(netCfg.Proxy); err != nil {
		return networkSettings{}, err
	}
	if err := netpolicy.ValidateGitHubMirror(netCfg.GitHubMirror); err != nil {
		return networkSettings{}, err
	}
	return netCfg, nil
}

func validateGitHubAPIURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return apperrors.New(apperrors.E7005, "ONE_MORE_FFMPEG_GITHUB_API must be a valid URL")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
		return nil
	case "http":
		host := strings.ToLower(parsed.Hostname())
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return nil
		}
		return apperrors.New(apperrors.E7005, "ONE_MORE_FFMPEG_GITHUB_API must use https (http allowed only for localhost/127.0.0.1/::1)")
	default:
		return apperrors.New(apperrors.E7005, "ONE_MORE_FFMPEG_GITHUB_API must use https")
	}
}
