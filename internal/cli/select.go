package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appdetect "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

type installationChoice struct {
	ID      string   `json:"id"`
	Version string   `json:"version,omitempty"`
	Status  string   `json:"status"`
	RootDir string   `json:"root_dir"`
	FFmpeg  string   `json:"ffmpeg"`
	Sources []string `json:"sources,omitempty"`
}

func toInstallationChoices(installations []model.Installation) []installationChoice {
	out := make([]installationChoice, 0, len(installations))
	for _, inst := range installations {
		out = append(out, installationChoice{
			ID:      inst.ID,
			Version: inst.Version,
			Status:  inst.Status,
			RootDir: inst.RootDir,
			FFmpeg:  inst.FFmpeg,
			Sources: inst.Sources,
		})
	}
	return out
}

// selectTargetInstallation locates the single FFmpeg installation to operate on.
//   - Explicit target: at most one of --installation-id, --dir, or --ffmpeg.
//   - No explicit target: auto-discovers installations. Uses the sole usable
//     installation automatically; if multiple usable installations exist, prompts
//     interactively on a TTY or returns a structured list + guidance for CI /
//     agents / --json callers.
func selectTargetInstallation(
	ctx context.Context,
	cmd *urfave.Command,
	base appdetect.Options,
	commandLabel string,
	dir string,
	ffmpegPath string,
	id string,
	requireUsable bool,
) (model.Installation, map[string]model.ValidateData, error) {
	dir = strings.TrimSpace(dir)
	ffmpegPath = strings.TrimSpace(ffmpegPath)
	id = strings.TrimSpace(id)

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
		return model.Installation{}, nil, apperrors.New(apperrors.E7001,
			"use at most one of --installation-id, --dir, or --ffmpeg")
	}

	explicitPath := dir
	if explicitPath == "" {
		explicitPath = ffmpegPath
	}

	opts := base
	opts.NoValidate = false
	detector := appdetect.New()

	var result appdetect.Result
	var err error
	if explicitPath != "" {
		opts.Dir = explicitPath
		opts.Recursive = false
		opts.Scan = false
		opts.Roots = nil
		opts.NoPath = true
		opts.NoEnv = true
		opts.NoCommon = true
		result, err = detector.Detect(ctx, opts)
		if err != nil {
			return model.Installation{}, nil, err
		}
		if len(result.Installations) == 0 {
			return model.Installation{}, nil, apperrors.New(apperrors.E1002, "no FFmpeg installation found").
				WithDetails(map[string]any{"path": explicitPath})
		}
		selected := result.Installations[0]
		if requireUsable {
			selected, err = requireUsableInstallation(selected)
			if err != nil {
				return model.Installation{}, nil, err
			}
		}
		return selected, result.Reports, nil
	}

	opts.Dir = ""
	result, err = detector.Detect(ctx, opts)
	if err != nil {
		return model.Installation{}, nil, err
	}

	if id != "" {
		for _, installation := range result.Installations {
			if installation.ID == id {
				if requireUsable {
					usable, checkErr := requireUsableInstallation(installation)
					if checkErr != nil {
						return model.Installation{}, nil, checkErr
					}
					return usable, result.Reports, nil
				}
				return installation, result.Reports, nil
			}
		}
		// Also accept install.json installation_id values emitted by `install` / `one-install` / `upgrade`.
		if dataRoot, rootErr := paths.DataRoot(); rootErr == nil && dataRoot != "" {
			if managed, listErr := app.ListManagedInstallations(dataRoot); listErr == nil {
				for _, m := range managed {
					if !m.MatchesID(id) {
						continue
					}
					for _, installation := range result.Installations {
						if installation.ID == m.DetectID || m.MatchesID(installation.ID) {
							if requireUsable {
								usable, checkErr := requireUsableInstallation(installation)
								if checkErr != nil {
									return model.Installation{}, nil, checkErr
								}
								return usable, result.Reports, nil
							}
							return installation, result.Reports, nil
						}
					}
				}
			}
		}
		details := map[string]any{"installation_id": id}
		if len(result.Installations) > 0 {
			details["installations"] = toInstallationChoices(result.Installations)
			details["hint"] = "check available ids with `one-more-ffmpeg detect` or pick one above"
		}
		return model.Installation{}, nil, apperrors.New(apperrors.E1002, "installation not found").WithDetails(details)
	}

	// Auto-discovery path (no --installation-id, --dir, or --ffmpeg specified).
	candidates := result.Installations
	if requireUsable {
		usable := make([]model.Installation, 0, len(candidates))
		for _, inst := range candidates {
			if inst.Status != "unusable" && inst.Status != "unknown" {
				usable = append(usable, inst)
			}
		}
		if len(usable) > 0 {
			candidates = usable
		} else if len(candidates) > 0 {
			return model.Installation{}, nil, apperrors.New(apperrors.E1004, "no usable FFmpeg installation found").
				WithDetails(map[string]any{
					"installations": toInstallationChoices(candidates),
					"hint":          "run `one-more-ffmpeg validate --dir <path>` to inspect why it is unusable, or pass --dir <path>",
				})
		}
	}

	if len(candidates) == 0 {
		return model.Installation{}, nil, apperrors.New(apperrors.E1002, "no FFmpeg installation found").
			WithDetails(map[string]any{
				"hint": "install FFmpeg with `one-more-ffmpeg one-key-install-ffmpeg`, or specify --dir <path> / --ffmpeg <exe>",
			})
	}
	if len(candidates) == 1 {
		selected := candidates[0]
		if requireUsable {
			selected, err = requireUsableInstallation(selected)
			if err != nil {
				return model.Installation{}, nil, err
			}
		}
		return selected, result.Reports, nil
	}

	// Multiple installations discovered: prompt when interactive, otherwise
	// emit the full candidate list and actionable guidance for CI / agents.
	interactive, reason := isInteractiveSession(ctx, cmd)
	if !interactive {
		return model.Installation{}, nil, multipleInstallationsError(commandLabel, candidates, reason)
	}

	selected, promptErr := promptInstallationChoice(stdinFrom(ctx), stderrFrom(ctx), candidates)
	if promptErr != nil {
		return model.Installation{}, nil, promptErr
	}
	if requireUsable {
		selected, err = requireUsableInstallation(selected)
		if err != nil {
			return model.Installation{}, nil, err
		}
	}
	return selected, result.Reports, nil
}

func isInteractiveSession(ctx context.Context, cmd *urfave.Command) (bool, string) {
	if v2FormatEnabled(cmd) {
		return false, "structured_output"
	}
	if override, ok := interactiveOverrideFrom(ctx); ok {
		if override {
			return true, ""
		}
		return false, "non_interactive"
	}
	return output.IsInteractiveInput(stdinFrom(ctx))
}

func multipleInstallationsError(commandLabel string, candidates []model.Installation, reason string) error {
	choices := toInstallationChoices(candidates)
	first := choices[0]
	examples := []string{
		fmt.Sprintf("one-more-ffmpeg %s --installation-id %s", commandLabel, first.ID),
		fmt.Sprintf("one-more-ffmpeg %s --dir %q", commandLabel, first.RootDir),
	}
	return apperrors.New(apperrors.E7001,
		"multiple FFmpeg installations found; specify --installation-id, --dir, or --ffmpeg").
		WithDetails(map[string]any{
			"count":                  len(choices),
			"non_interactive_reason": reason,
			"installations":          choices,
			"hint":                   "specify --installation-id <id>, --dir <path>, or --ffmpeg <exe>",
			"examples":               examples,
		})
}

func promptInstallationChoice(r io.Reader, w io.Writer, candidates []model.Installation) (model.Installation, error) {
	_, _ = fmt.Fprintln(w, "Multiple FFmpeg installations found:")
	for idx, inst := range candidates {
		_, _ = fmt.Fprintf(w, "  [%d] %s  %s  %s  %s\n",
			idx+1, inst.ID, emptyAs(inst.Version, "-"), inst.Status, emptyAs(inst.FFmpeg, inst.RootDir))
	}
	scanner := bufio.NewScanner(r)
	for attempt := range 3 {
		if attempt > 0 {
			_, _ = fmt.Fprintf(w, "Invalid selection. Enter 1-%d, an installation id, or 'q' to cancel: ", len(candidates))
		} else {
			_, _ = fmt.Fprintf(w, "Select installation [1-%d] (or 'q' to cancel): ", len(candidates))
		}
		if !scanner.Scan() {
			return model.Installation{}, apperrors.New(apperrors.E1011, "selection canceled")
		}
		reply := strings.TrimSpace(scanner.Text())
		if reply == "" {
			continue
		}
		if strings.EqualFold(reply, "q") || strings.EqualFold(reply, "quit") {
			return model.Installation{}, apperrors.New(apperrors.E1011, "selection canceled")
		}
		if n, err := strconv.Atoi(reply); err == nil && n >= 1 && n <= len(candidates) {
			return candidates[n-1], nil
		}
		for _, inst := range candidates {
			if inst.ID == reply {
				return inst, nil
			}
		}
	}
	return model.Installation{}, apperrors.New(apperrors.E7001,
		"invalid installation selection; specify --installation-id or --dir").
		WithDetails(map[string]any{"installations": toInstallationChoices(candidates)})
}
