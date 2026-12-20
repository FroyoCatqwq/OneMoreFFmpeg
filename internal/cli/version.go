package cli

import (
	"context"
	"fmt"

	urfave "github.com/urfave/cli/v3"
)

func versionCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "version",
		Usage: "show build and runtime information",
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			data, err := engineFrom(ctx).Version(ctx)
			if err != nil {
				return err
			}
			human := fmt.Sprintf(
				"OneMoreFFmpeg %s (%s) %s/%s Go %s\n",
				data.Version, data.GitCommit, data.OS, data.Arch, data.GoVersion,
			)
			return writeResult(cmd, "version", data, human)
		},
	}
}
