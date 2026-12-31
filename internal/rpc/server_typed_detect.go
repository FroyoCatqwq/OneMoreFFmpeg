package rpc

import (
	"context"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	appdetect "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
)

func validateDetectParams(p DetectParams) error {
	if err := validateRPCLocalPath("dir", p.Dir); err != nil {
		return err
	}
	if err := validateControlFree("detail", p.Detail, 64); err != nil {
		return err
	}
	if err := validateControlFree("cursor", p.Cursor, 256); err != nil {
		return err
	}
	if err := validateControlFree("where", p.Where, maxRPCWhereExprLen); err != nil {
		return err
	}
	return validateControlFree("output_format", p.OutputFormat, 32)
}

func (s *Server) invokeDetect(ctx context.Context, p DetectParams) (*ExecResult, error) {
	if err := validateDetectParams(p); err != nil {
		return nil, err
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	dir := strings.TrimSpace(p.Dir)
	if s.cfg.Engine != nil {
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "detect",
			Format:  format,
			Detail:  p.Detail,
			Where:   p.Where,
			Limit:   p.Limit,
			Cursor:  p.Cursor,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.Detect(execCtx, engine.DetectRequest{
				Options: appdetect.Options{
					Dir:        dir,
					NoPath:     p.NoPath,
					NoEnv:      p.NoEnv,
					NoCommon:   p.NoCommon,
					NoManaged:  p.NoManaged,
					Isolated:   p.Isolated,
					NoValidate: p.NoValidate,
					NoCache:    p.NoCache,
				},
			})
		})
	}
	args := []string{"detect"}
	if dir != "" {
		args = append(args, "--dir="+dir)
	}
	if p.NoPath {
		args = append(args, "--no-path")
	}
	if p.NoEnv {
		args = append(args, "--no-env")
	}
	if p.NoCommon {
		args = append(args, "--no-common")
	}
	if p.NoManaged {
		args = append(args, "--no-managed")
	}
	if p.Isolated {
		args = append(args, "--isolated")
	}
	if p.NoValidate {
		args = append(args, "--no-validate")
	}
	return s.executeCommand(ctx, ExecParams{
		Args:         args,
		OutputFormat: format,
		Detail:       p.Detail,
		Where:        p.Where,
		Limit:        p.Limit,
		Cursor:       p.Cursor,
		NoCache:      p.NoCache,
	})
}
