package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	urfave "github.com/urfave/cli/v3"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	appdetect "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
)

// selectTargetInstallation delegates non-interactive target resolution to the
// Core Engine and, when multiple installations are discovered on an interactive
// TTY, prompts the user to choose one.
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
	resolved, err := engineFrom(ctx).ResolveInstallation(ctx, engine.TargetSpec{
		Dir:            dir,
		FFmpegPath:     ffmpegPath,
		InstallationID: id,
		Detect:         base,
		RequireUsable:  requireUsable,
		CommandLabel:   commandLabel,
	})
	if err == nil {
		return resolved.Installation, resolved.Reports, nil
	}

	ambig, isAmbig := errors.AsType[*engine.AmbiguousInstallationsError](err)
	if !isAmbig {
		return model.Installation{}, nil, err
	}

	interactive, reason := isInteractiveSession(ctx, cmd)
	if !interactive {
		return model.Installation{}, nil, multipleInstallationsError(commandLabel, ambig.Candidates, reason)
	}

	selected, promptErr := promptInstallationChoice(stdinFrom(ctx), stderrFrom(ctx), ambig.Candidates)
	if promptErr != nil {
		return model.Installation{}, nil, promptErr
	}
	if requireUsable {
		selected, err = engine.RequireUsableInstallation(selected)
		if err != nil {
			return model.Installation{}, nil, err
		}
	}
	// Re-run targeted lookup by selected dir so validation reports are populated when needed.
	if selected.RootDir != "" {
		if single, rerr := engineFrom(ctx).ResolveInstallation(ctx, engine.TargetSpec{
			Dir:           selected.RootDir,
			Detect:        base,
			RequireUsable: requireUsable,
			CommandLabel:  commandLabel,
		}); rerr == nil {
			return single.Installation, single.Reports, nil
		}
	}
	return selected, nil, nil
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
	choices := engine.ToInstallationChoices(candidates)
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
		WithDetails(map[string]any{"installations": engine.ToInstallationChoices(candidates)})
}
