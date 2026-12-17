// Package selfupdate checks GitHub Releases for a newer OneMoreFFmpeg build
// and replaces the running executable atomically. It is deliberately split
// into Check (queries GitHub via internal/feature/provider/github) and Apply
// (downloads + verifies + replaces) so CLI code never talks to GitHub or a
// download library directly.
package selfupdate

import (
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	ggithub "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/github"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/lock"
)

const (
	defaultOwner     = "FroyoCatqwq"
	defaultRepo      = "OneMoreFFmpeg"
	defaultGitHubAPI = "https://api.github.com"
	maxUpdateBytes   = int64(256 << 20)

	// ChannelStable checks only stable X.Y.Z releases (default for stable builds).
	ChannelStable = "stable"
	// ChannelPrerelease checks both prerelease (X.Y.Z-preN) and stable releases,
	// selecting the highest SemVer version (default when running a prerelease build).
	ChannelPrerelease = "prerelease"
)

// Progress reports byte-transfer progress during a self-update download.
type Progress interface {
	Update(n int64)
	Complete()
	Fail(err error)
	Abort()
	Close()
}

// ProgressFactory creates a Progress instance for a transfer.
type ProgressFactory func(label string, total int64) Progress

// Options controls a self-update run.
type Options struct {
	CurrentVersion    string
	Owner             string
	Repo              string
	GOOS              string
	GOARCH            string
	Executable        string
	LockPath          string        // optional override; defaults to Executable + ".update.lock"
	LockTimeout       time.Duration // optional wait timeout; <= 0 uses lock default
	HTTPClient        *http.Client
	Client            *ggithub.Client
	Dir               string // staging directory for the new binary
	Progress          ProgressFactory
	FileOps           FileOps // injectable file operations; nil uses realFileOps
	GitHubAPI         string  // override API base (empty uses api.github.com)
	Proxy             string  // optional http(s):// or socks5(h):// proxy URL
	GitHubMirror      string  // auto (default), gh-proxy, off, or comma-separated https:// mirror URLs
	MaxAttempts       int     // GitHub API retry budget (0 uses default 3)
	Channel           string  // optional: "stable" or "prerelease" (empty uses auto: prerelease if current is prerelease, else stable)
	IncludePrerelease bool    // shorthand for ChannelPrerelease when Channel is empty
	Warn              func(string)
}

// Update describes an available update.
type Update struct {
	Version    string `json:"version"`
	Prerelease bool   `json:"prerelease,omitempty"`
	AssetName  string `json:"asset_name"`
	AssetURL   string `json:"asset_url"`
	SHA256     string `json:"sha256"`
	ReleaseURL string `json:"release_url"`
}

// NormalizeChannel normalizes user-supplied release channel strings.
// Empty string returns ("", nil) to let EffectiveChannel pick the default.
func NormalizeChannel(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case ChannelStable, "release":
		return ChannelStable, nil
	case ChannelPrerelease, "pre", "preview":
		return ChannelPrerelease, nil
	default:
		return "", apperrors.New(apperrors.E7005, "invalid update channel (expected stable or prerelease)").
			WithDetails(map[string]any{"channel": raw, "allowed": []string{ChannelStable, ChannelPrerelease}})
	}
}

// EffectiveChannel resolves the active release channel for these options:
// explicit Channel > IncludePrerelease > auto (prerelease when CurrentVersion is a prerelease, else stable).
func (o Options) EffectiveChannel() string {
	if ch, err := NormalizeChannel(o.Channel); err == nil && ch != "" {
		return ch
	}
	if o.IncludePrerelease || IsPrereleaseVersion(o.CurrentVersion) {
		return ChannelPrerelease
	}
	return ChannelStable
}

// ReleasesURL returns the GitHub Releases page for the configured repository.
func (o Options) ReleasesURL() string {
	o = o.normalized()
	return fmt.Sprintf("https://github.com/%s/%s/releases", o.Owner, o.Repo)
}

// ChangelogURL returns the repository CHANGELOG.md page on GitHub.
func (o Options) ChangelogURL() string {
	o = o.normalized()
	return fmt.Sprintf("https://github.com/%s/%s/blob/stable/docs/releases/CHANGELOG.md", o.Owner, o.Repo)
}

func (o Options) normalized() Options {
	if o.Owner == "" {
		o.Owner = defaultOwner
	}
	if o.Repo == "" {
		o.Repo = defaultRepo
	}
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.GOARCH == "" {
		o.GOARCH = runtime.GOARCH
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 3
	}
	return o
}

func (o Options) updateLockPath() string {
	if p := strings.TrimSpace(o.LockPath); p != "" {
		return p
	}
	return o.Executable + ".update.lock"
}

func (o Options) acquireUpdateLock() (func(), error) {
	lockPath := o.updateLockPath()
	var (
		unlock func()
		err    error
	)
	if o.LockTimeout > 0 {
		unlock, err = lock.FilePathWithTimeout(lockPath, o.LockTimeout)
	} else {
		unlock, err = lock.FilePath(lockPath)
	}
	if err != nil {
		if typed, ok := apperrors.As(err); ok {
			return nil, apperrors.New(typed.Code, "cannot lock executable for self-update").
				WithDetails(map[string]any{"lock": lockPath}).
				WithCause(typed.Error())
		}
		return nil, apperrors.New(apperrors.E6009, "cannot lock executable for self-update").
			WithDetails(map[string]any{"lock": lockPath}).
			WithCause(err.Error())
	}
	return unlock, nil
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(aa, bb)
	}
	return aa == bb
}
