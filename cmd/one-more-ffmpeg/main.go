package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	_ "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
)

var (
	version   = "dev"
	commit    = "unknown"
	buildTime = "unknown"
)

func run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	info := buildinfo.New(version, commit, buildTime)
	return appcli.Run(ctx, appcli.RunOptions{
		Args:    args,
		Stdout:  stdout,
		Stderr:  stderr,
		Version: info,
	})
}

func main() {
	os.Exit(run(os.Args, os.Stdout, os.Stderr))
}
