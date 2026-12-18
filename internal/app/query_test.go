package app

import (
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/hardware"
)

func TestQueryServiceDetectAndHardware(t *testing.T) {
	t.Parallel()

	svc := DefaultQueryService()

	emptyDir := t.TempDir()
	detectData, err := svc.Detect(t.Context(), detect.Options{
		Dir:      emptyDir,
		NoPath:   true,
		NoEnv:    true,
		NoCommon: true,
	})
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if detectData.Schema != model.DetectSchema {
		t.Fatalf("unexpected detect schema: %q", detectData.Schema)
	}
	if len(detectData.Installations) != 0 {
		t.Fatalf("expected 0 installations in empty dir, got %d", len(detectData.Installations))
	}

	hw, err := svc.Hardware(t.Context(), hardware.Options{
		SkipRuntimeProbe: true,
		DataRoot:         t.TempDir(),
	})
	if err != nil {
		t.Fatalf("Hardware: %v", err)
	}
	if hw.Schema != model.HardwareSchema || hw.Host.OS == "" || hw.Host.Arch == "" {
		t.Fatalf("unexpected hardware data: %+v", hw)
	}
}
