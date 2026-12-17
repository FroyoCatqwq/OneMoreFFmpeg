package cli

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	urfave "github.com/urfave/cli/v3"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/official"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

func providerFlags() []urfave.Flag {
	return []urfave.Flag{
		&urfave.StringFlag{Name: "provider", Usage: "provider id: official (default, FFmpeg-Builds latest) or a custom id from `provider add`"},
		&urfave.StringFlag{Name: "target", Usage: "win64|linux64|linuxarm64 (default: current platform)"},
		&urfave.StringFlag{Name: "variant", Value: "gpl", Usage: "gpl|lgpl|nonfree"},
		&urfave.StringFlag{Name: "linkage", Value: "static", Usage: "static|shared"},
		&urfave.BoolFlag{Name: "allow-nonfree", Usage: "accept nonfree binaries (local use only)"},
		&urfave.StringFlag{Name: "release-line", Usage: "official release line: master (default); n* stable lines are not supported yet"},
	}
}

func requestFromFlags(cmd *urfave.Command) provider.Request {
	return provider.Request{
		Provider:     cmd.String("provider"),
		Channel:      provider.ChannelDaily,
		Target:       cmd.String("target"),
		Variant:      cmd.String("variant"),
		Linkage:      cmd.String("linkage"),
		AllowNonfree: cmd.Bool("allow-nonfree"),
		ReleaseLine:  cmd.String("release-line"),
	}
}

func resolveCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "resolve",
		Usage: "resolve one provider release into a pinned asset",
		Flags: providerFlags(),
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			release, err := resolveRelease(ctx, cmd)
			if err != nil {
				return err
			}
			human := fmt.Sprintf("resolved %s/%s\nasset: %s\nsha256: %s\nchecksums: %s\nvariant: %s linkage: %s target: %s\n",
				release.Provider, release.ReleaseTag, release.AssetName, release.AssetSHA256,
				emptyAs(release.ChecksumsURL, "-"), release.Variant, release.Linkage, release.Target)
			human += formatWarnings(release)
			return writeResult(cmd, "resolve", release, human)
		},
	}
}

func resolveRelease(ctx context.Context, cmd *urfave.Command) (model.Release, error) {
	return resolveReleaseForRequest(ctx, cmd, requestFromFlags(cmd))
}

func resolveReleaseForRequest(ctx context.Context, cmd *urfave.Command, raw provider.Request) (model.Release, error) {
	cfg := configFrom(ctx)
	netCfg, err := networkConfigFor(ctx, cmd)
	if err != nil {
		return model.Release{}, err
	}
	timeout, _ := time.ParseDuration(netCfg.Timeout)
	hc, err := netpolicy.NewHTTPClientWithConfig(timeout, netCfg.Proxy, netCfg.CAPath, netCfg.HTTP3Enabled())
	if err != nil {
		return model.Release{}, err
	}
	// The official FFmpeg-Builds provider is the default recommendation. It
	// resolves assets from GitHub Releases with configurable naming rules.
	// Check BEFORE NormalizeRequest, which requires a non-empty custom id.
	providerID := strings.ToLower(strings.TrimSpace(raw.Provider))
	if providerID == official.ProviderID || providerID == "" {
		officialReq := official.Request{
			Target: raw.Target, Variant: raw.Variant, Linkage: raw.Linkage,
			Line: raw.ReleaseLine, AllowNonfree: raw.AllowNonfree, // empty => master snapshot
		}
		token := cmp.Or(strings.TrimSpace(os.Getenv("GITHUB_TOKEN")), strings.TrimSpace(os.Getenv("GH_TOKEN")))
		resolver := &official.Resolver{
			HTTPClient:  hc,
			Token:       token,
			MaxAttempts: netCfg.MaxAttempts,
			Now:         time.Now,
		}
		if netCfg.GitHubAPI != "" {
			rules := official.DefaultRules()
			rules.APIBase = netCfg.GitHubAPI
			resolver.Rules = rules
		}
		return resolver.Resolve(ctx, officialReq)
	}
	custom, err := loadCustomProvidersStrict()
	if err != nil {
		return model.Release{}, err
	}
	entry, found := provider.FindCustom(custom, providerID)
	if !found {
		return model.Release{}, apperrors.New(apperrors.E3001, "provider id is not registered").
			WithDetails(map[string]any{"provider": providerID})
	}
	if strings.EqualFold(entry.Mode, "directory") {
		request, err := provider.NormalizeRequestDirectory(raw)
		if err != nil {
			return model.Release{}, err
		}
		return provider.ResolveDirectory(ctx, entry, request, entry.URL, provider.DirectoryOptions{
			BaseClient: hc, MaxRedirects: cfg.Download.MaxRedirects, CAPath: netCfg.CAPath,
			Timeout: timeout, Now: time.Now,
		})
	}
	request, err := provider.NormalizeRequest(raw)
	if err != nil {
		return model.Release{}, err
	}
	resolver := &provider.Resolver{HTTPClient: hc, Now: time.Now}
	resolver.Timeout = timeout
	resolver.MaxRedirects = cfg.Download.MaxRedirects
	return resolver.Resolve(ctx, nil, request, custom)
}

func formatWarnings(release model.Release) string {
	if len(release.Warnings) == 0 {
		return ""
	}
	builder := strings.Builder{}
	for _, warning := range release.Warnings {
		fmt.Fprintf(&builder, "warning: %s: %s\n", warning.Code, warning.Message)
	}
	return builder.String()
}

func emptyAs(value, fallback string) string {
	return cmp.Or(strings.TrimSpace(value), fallback)
}
