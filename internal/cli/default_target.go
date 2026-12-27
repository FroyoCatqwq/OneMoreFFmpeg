package cli

import (
	"os"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	urfave "github.com/urfave/cli/v3"
)

func defaultTargetFlags() []urfave.Flag {
	return []urfave.Flag{
		&urfave.StringFlag{
			Name:  "default-ffmpeg",
			Usage: "default ffmpeg executable path used when a request omits target selectors (env: OMF_DEFAULT_FFMPEG)",
		},
		&urfave.StringFlag{
			Name:  "default-dir",
			Usage: "default directory containing FFmpeg used when a request omits target selectors (env: OMF_DEFAULT_DIR)",
		},
		&urfave.StringFlag{
			Name:  "default-installation-id",
			Usage: "default FFmpeg installation ID used when a request omits target selectors (env: OMF_DEFAULT_INSTALLATION_ID)",
		},
		&urfave.BoolFlag{
			Name:  "default-from-env",
			Usage: "resolve default target from ONE_MORE_FFMPEG_DIR, FFMPEG_DIR, or managed current pointer when a request omits target selectors (env: OMF_DEFAULT_FROM_ENV)",
		},
	}
}

func resolveDefaultTargetFromCmd(cmd *urfave.Command) (engine.DefaultTarget, error) {
	dt := engine.DefaultTarget{
		FFmpegPath:     strings.TrimSpace(cmd.String("default-ffmpeg")),
		Dir:            strings.TrimSpace(cmd.String("default-dir")),
		InstallationID: strings.TrimSpace(cmd.String("default-installation-id")),
		FromEnv:        cmd.Bool("default-from-env"),
	}
	// Only fall back to OMF_DEFAULT_* env vars when no CLI --default-* flag was explicitly set,
	// so explicit CLI flags override ambient environment defaults without triggering mutual-exclusion errors.
	if dt.IsZero() && !cmd.IsSet("default-ffmpeg") && !cmd.IsSet("default-dir") &&
		!cmd.IsSet("default-installation-id") && !cmd.IsSet("default-from-env") {
		dt.FFmpegPath = strings.TrimSpace(os.Getenv("OMF_DEFAULT_FFMPEG"))
		dt.Dir = strings.TrimSpace(os.Getenv("OMF_DEFAULT_DIR"))
		dt.InstallationID = strings.TrimSpace(os.Getenv("OMF_DEFAULT_INSTALLATION_ID"))
		if raw := strings.TrimSpace(os.Getenv("OMF_DEFAULT_FROM_ENV")); raw != "" {
			if parsed, err := strconv.ParseBool(raw); err == nil && parsed {
				dt.FromEnv = true
			}
		}
	}
	if err := dt.Validate(); err != nil {
		return engine.DefaultTarget{}, err
	}
	return dt.Normalize(), nil
}
