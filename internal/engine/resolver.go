package engine

import (
	"context"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// InstallationChoice summarizes a candidate installation in structured error details.
type InstallationChoice struct {
	ID      string   `json:"id"`
	Version string   `json:"version,omitempty"`
	Status  string   `json:"status"`
	Usable  bool     `json:"usable"`
	RootDir string   `json:"root_dir"`
	FFmpeg  string   `json:"ffmpeg"`
	Sources []string `json:"sources,omitempty"`
}

// ToInstallationChoices projects installations into compact selection summaries.
func ToInstallationChoices(installations []model.Installation) []InstallationChoice {
	out := make([]InstallationChoice, 0, len(installations))
	for _, inst := range installations {
		out = append(out, InstallationChoice{
			ID:      inst.ID,
			Version: inst.Version,
			Status:  inst.Status,
			Usable:  model.IsUsableStatus(inst.Status),
			RootDir: inst.RootDir,
			FFmpeg:  inst.FFmpeg,
			Sources: inst.Sources,
		})
	}
	return out
}

// RequireUsableInstallation validates that an installation is neither unusable nor unknown.
func RequireUsableInstallation(installation model.Installation) (model.Installation, error) {
	if !model.IsUsableStatus(installation.Status) {
		return model.Installation{}, apperrors.New(apperrors.E1004, "installation is not validated")
	}
	return installation, nil
}

// ResolveInstallation locates a single FFmpeg installation without interactive I/O.
// When multiple candidates match auto-discovery, it returns *AmbiguousInstallationsError.
func (c *Core) ResolveInstallation(ctx context.Context, spec TargetSpec) (ResolvedTarget, error) {
	dir := strings.TrimSpace(spec.Dir)
	ffmpegPath := strings.TrimSpace(spec.FFmpegPath)
	id := strings.TrimSpace(spec.InstallationID)

	specified := 0
	if dir != "" {
		specified++
	}
	if ffmpegPath != "" {
		specified++
	}
	if id != "" {
		specified++
	}
	if specified > 1 {
		return ResolvedTarget{}, apperrors.New(apperrors.E7001,
			"use at most one of --installation-id, --dir, or --ffmpeg")
	}

	opts := spec.Detect
	opts.NoValidate = false
	detector := c.detector()

	explicitPath := dir
	if explicitPath == "" {
		explicitPath = ffmpegPath
	}
	if explicitPath != "" {
		opts.Dir = explicitPath
		opts.Recursive = false
		opts.Scan = false
		opts.Roots = nil
		opts.NoPath = true
		opts.NoEnv = true
		opts.NoCommon = true
		opts.NoManaged = true
		result, err := detector.Detect(ctx, opts)
		if err != nil {
			return ResolvedTarget{}, err
		}
		if len(result.Installations) == 0 {
			return ResolvedTarget{}, apperrors.New(apperrors.E1002, "no FFmpeg installation found").
				WithDetails(map[string]any{"path": explicitPath})
		}
		selected := result.Installations[0]
		if spec.RequireUsable {
			selected, err = RequireUsableInstallation(selected)
			if err != nil {
				return ResolvedTarget{}, err
			}
		}
		return ResolvedTarget{Installation: selected, Reports: result.Reports}, nil
	}

	opts.Dir = ""
	result, err := detector.Detect(ctx, opts)
	if err != nil {
		return ResolvedTarget{}, err
	}

	if id != "" {
		return c.resolveByID(id, spec.RequireUsable, c.resolveDataRoot(spec.DataRoot), result.Installations, result.Reports)
	}

	candidates := result.Installations
	if spec.RequireUsable {
		usable := make([]model.Installation, 0, len(candidates))
		for _, inst := range candidates {
			if model.IsUsableStatus(inst.Status) {
				usable = append(usable, inst)
			}
		}
		if len(usable) > 0 {
			candidates = usable
		} else if len(candidates) > 0 {
			return ResolvedTarget{}, apperrors.New(apperrors.E1004, "no usable FFmpeg installation found").
				WithDetails(map[string]any{
					"installations": ToInstallationChoices(candidates),
					"hint":          "run `one-more-ffmpeg validate --dir <path>` to inspect why it is unusable, or pass --dir <path>",
				})
		}
	}

	if len(candidates) == 0 {
		return ResolvedTarget{}, apperrors.New(apperrors.E1002, "no FFmpeg installation found").
			WithDetails(map[string]any{
				"hint": "install FFmpeg with `one-more-ffmpeg one-key-install-ffmpeg`, or specify --dir <path> / --ffmpeg <exe>",
			})
	}
	if len(candidates) == 1 {
		selected := candidates[0]
		if spec.RequireUsable {
			selected, err = RequireUsableInstallation(selected)
			if err != nil {
				return ResolvedTarget{}, err
			}
		}
		return ResolvedTarget{Installation: selected, Reports: result.Reports}, nil
	}

	return ResolvedTarget{}, &AmbiguousInstallationsError{
		CommandLabel: spec.CommandLabel,
		Candidates:   candidates,
	}
}

func (c *Core) resolveByID(
	id string,
	requireUsable bool,
	dataRoot string,
	installations []model.Installation,
	reports map[string]model.ValidateData,
) (ResolvedTarget, error) {
	for _, installation := range installations {
		if installation.ID == id {
			if requireUsable {
				usable, err := RequireUsableInstallation(installation)
				if err != nil {
					return ResolvedTarget{}, err
				}
				return ResolvedTarget{Installation: usable, Reports: reports}, nil
			}
			return ResolvedTarget{Installation: installation, Reports: reports}, nil
		}
	}
	if dataRoot != "" {
		if managed, listErr := app.ListManagedInstallations(dataRoot); listErr == nil {
			for _, m := range managed {
				if !m.MatchesID(id) {
					continue
				}
				for _, installation := range installations {
					if installation.ID == m.DetectID || m.MatchesID(installation.ID) {
						if requireUsable {
							usable, err := RequireUsableInstallation(installation)
							if err != nil {
								return ResolvedTarget{}, err
							}
							return ResolvedTarget{Installation: usable, Reports: reports}, nil
						}
						return ResolvedTarget{Installation: installation, Reports: reports}, nil
					}
				}
			}
		}
	}
	details := map[string]any{"installation_id": id}
	if len(installations) > 0 {
		details["installations"] = ToInstallationChoices(installations)
		details["hint"] = "check available ids with `one-more-ffmpeg detect` or pick one above"
	}
	return ResolvedTarget{}, apperrors.New(apperrors.E1002, "installation not found").WithDetails(details)
}
