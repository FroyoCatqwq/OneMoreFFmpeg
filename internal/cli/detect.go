package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appdetect "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
)

func detectCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "detect",
		Usage: "discover existing FFmpeg trio installations (read-only)",
		Flags: detectionFlags(),
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			opts, err := parseDetectOptions(cmd, true)
			if err != nil {
				return err
			}
			detector := appdetect.New()
			result, err := detector.Detect(ctx, opts)
			if err != nil {
				return err
			}
			data := model.DetectData{
				Schema:        model.DetectSchema,
				Installations: result.Installations,
				Errors:        result.Errors,
			}
			return writeResult(cmd, "detect", data, formatDetectHuman(data))
		},
	}
}

func formatDetectHuman(data model.DetectData) string {
	var b strings.Builder
	if len(data.Errors) > 0 {
		fmt.Fprintf(&b, "detect: %d installation(s), %d source error(s)\n", len(data.Installations), len(data.Errors))
	} else {
		fmt.Fprintf(&b, "detect: %d installation(s)\n", len(data.Installations))
	}
	for _, inst := range data.Installations {
		fmt.Fprintf(&b, "  - %s  %-10s  %-8s  %s\n",
			inst.ID, emptyAs(inst.Version, "-"), inst.Status, emptyAs(inst.FFmpeg, inst.RootDir))
	}
	for _, err := range data.Errors {
		fmt.Fprintf(&b, "  error: %s: %s\n", err.Code, err.Message)
	}
	return b.String()
}
