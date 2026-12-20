package install

import (
	"os"
	"path/filepath"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

func modelLinkKind(kind platform.LinkKind) string {
	if kind == platform.LinkKindSymlink {
		return model.CurrentSymlink
	}
	return model.CurrentJunction
}

// InspectCurrent returns the current pointer kind and its target (if known).
func InspectCurrent(dataRoot string) (string, string) {
	current := filepath.Join(dataRoot, "current")
	if _, err := os.Lstat(current); err == nil && platform.IsLink(current) {
		if target, err := platform.ResolveLink(current); err == nil {
			target = anchorUnderDataRoot(dataRoot, target)
			return modelLinkKind(platform.LinkKindAt(current)), target
		}
	}
	// #nosec G304 -- reads current.pointer fallback file inside managed data-root
	if body, err := os.ReadFile(filepath.Join(dataRoot, "current.pointer")); err == nil {
		return model.CurrentPointerFile, strings.TrimSpace(string(body))
	}
	return currentType(dataRoot, ""), ""
}

// anchorUnderDataRoot rewrites a symlink/8.3-resolved target back under the
// caller's dataRoot when target lies inside the resolved dataRoot, so lexical
// confinement checks remain consistent on symlinked homes and Windows 8.3 paths.
func anchorUnderDataRoot(dataRoot, resolvedTarget string) string {
	resolvedRoot, err := platform.ResolveLink(dataRoot)
	if err != nil {
		return resolvedTarget
	}
	if rel, err := filepath.Rel(resolvedRoot, resolvedTarget); err == nil &&
		rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Join(filepath.Clean(dataRoot), rel)
	}
	return resolvedTarget
}

func currentType(dataRoot, target string) string {
	current := filepath.Join(dataRoot, "current")
	pointer := filepath.Join(dataRoot, "current.pointer")
	info, err := os.Lstat(current)
	if err == nil {
		// Only a real link is a managed pointer. A plain file or directory that
		// happens to sit at <root>/current is NOT ours: ResolveLink succeeds
		// for those too, which used to make doctor/env report a healthy junction
		// and made rollback treat the foreign entry as removable.
		if platform.IsLink(current) {
			if resolved, evalErr := platform.ResolveLink(current); evalErr == nil {
				if target != "" {
					expected, _ := platform.ResolveLink(target)
					if expected == resolved {
						return modelLinkKind(platform.LinkKindAt(current))
					}
				}
				return modelLinkKind(platform.LinkKindAt(current))
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return model.CurrentSymlink
			}
			return model.CurrentJunction
		}
		if _, pointerErr := os.Stat(pointer); pointerErr == nil {
			return model.CurrentPointerFile
		}
		return model.CurrentMissing
	}
	if _, err := os.Stat(pointer); err == nil {
		return model.CurrentPointerFile
	}
	return model.CurrentMissing
}

func switchCurrent(dataRoot, target string) (string, error) {
	current := filepath.Join(dataRoot, "current")
	if _, err := os.Lstat(current); err == nil && !platform.IsLink(current) {
		return "", apperrors.New(apperrors.E5004, "current exists and is not a managed link").WithDetails(map[string]any{"path": current})
	}
	kind, err := platform.ReplaceLink(current, target)
	if err == nil {
		_ = os.Remove(filepath.Join(dataRoot, "current.pointer"))
		return modelLinkKind(kind), nil
	}
	// Last resort: remove any broken link, then use a pointer file.
	if removeErr := platform.RemoveLink(current); removeErr != nil {
		return "", apperrors.New(apperrors.E5004, "broken current pointer cannot be removed").WithCause(removeErr.Error())
	}
	if writeErr := os.WriteFile(filepath.Join(dataRoot, "current.pointer"), []byte(target+"\n"), 0o600); writeErr != nil {
		// v0.6.x: this used to report err (the ReplaceLink failure) instead of
		// the write failure, so the diagnostic pointed at the wrong operation.
		return "", apperrors.New(apperrors.E5004, "current pointer cannot be written").WithCause(writeErr.Error())
	}
	return model.CurrentPointerFile, nil
}
