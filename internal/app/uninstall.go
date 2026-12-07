package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/install"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/lock"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// UninstallRequest selects one managed installation to remove or preview.
type UninstallRequest struct {
	DataRoot       string
	Root           string
	Release        *model.Release
	Provider       string
	ReleaseTag     string
	InstallationID string
	Current        bool
	Apply          bool
}

// Uninstall validates installation boundaries and, when Apply is true, holds
// the single DataRoot transaction lock while quarantining the install directory
// and cleaning any dangling `current` pointer.
func Uninstall(req UninstallRequest) (model.UninstallData, error) {
	root, err := resolveUninstallRoot(req)
	if err != nil {
		return model.UninstallData{}, err
	}
	if !filepath.IsAbs(root) {
		return model.UninstallData{}, apperrors.New(apperrors.E7001, "installation root must be an absolute path")
	}
	root = filepath.Clean(root)
	appsRoot := filepath.Join(req.DataRoot, "apps")
	if err := validateUninstallRoot(appsRoot, root); err != nil {
		return model.UninstallData{}, err
	}

	data := model.UninstallData{Schema: model.UninstallSchema, RootDir: root, DryRun: !req.Apply}
	if !req.Apply {
		return data, nil
	}

	unlock, err := lock.DataRoot(req.DataRoot)
	if err != nil {
		return model.UninstallData{}, err
	}
	defer unlock()

	if _, err := os.Stat(root); err != nil {
		return model.UninstallData{}, apperrors.New(apperrors.E7007, "installation root does not exist").
			WithDetails(map[string]any{"root": root})
	}
	if err := validateUninstallRoot(appsRoot, root); err != nil {
		return model.UninstallData{}, err
	}
	journalID := journal.NewID()
	data.JournalID = journalID
	kind, currentTarget := install.InspectCurrent(req.DataRoot)
	record := journal.Record{
		ID: journalID, Action: "uninstall", Status: journal.StatusPending, Target: root,
		Details: map[string]string{"current_kind": kind, "current_target": currentTarget},
	}
	journalDir := filepath.Join(req.DataRoot, "journal")
	if err := journal.Write(journalDir, record); err != nil {
		return model.UninstallData{}, err
	}
	quarantine, err := install.Quarantine(req.DataRoot, root, journalID)
	if err != nil {
		record.Status = journal.StatusFailed
		record.Details["error"] = err.Error()
		_ = journal.Write(journalDir, record)
		return model.UninstallData{}, err
	}
	record.Details["quarantine"] = quarantine
	if err := journal.Write(journalDir, record); err != nil {
		_ = platform.RenamePath(quarantine, root)
		return model.UninstallData{}, apperrors.New(apperrors.E5009, "uninstall journal cannot be written").WithCause(err.Error())
	}
	fail := func(msg string, cause error) error {
		record.Status = journal.StatusFailed
		record.Details["error"] = msg
		if writeErr := journal.Write(journalDir, record); writeErr != nil {
			return apperrors.New(apperrors.E5009,
				"uninstall failed and its journal could not be saved; run doctor and restore from quarantine").
				WithDetails(map[string]any{"quarantine": quarantine, "journal_id": journalID}).
				WithCause(fmt.Sprintf("%s; journal: %v", msg, writeErr))
		}
		return apperrors.New(apperrors.E5004, msg).WithCause(cause.Error())
	}
	if currentTarget != "" && samePath(currentTarget, root) {
		currentPath := filepath.Join(req.DataRoot, "current")
		if _, lstatErr := os.Lstat(currentPath); lstatErr == nil && platform.IsLink(currentPath) {
			if err := platform.RemoveLink(currentPath); err != nil {
				_ = platform.RenamePath(quarantine, root)
				return model.UninstallData{}, fail("current pointer cannot be removed", err)
			}
		}
		if err := os.Remove(filepath.Join(req.DataRoot, "current.pointer")); err != nil && !errors.Is(err, os.ErrNotExist) {
			_ = platform.RenamePath(quarantine, root)
			_ = install.RestoreCurrent(req.DataRoot, currentTarget, kind)
			return model.UninstallData{}, fail("current pointer file cannot be removed", err)
		}
	}
	record.Status = journal.StatusCommitted
	if err := journal.Write(journalDir, record); err != nil {
		return model.UninstallData{}, apperrors.New(apperrors.E5009,
			"uninstall committed changes but the final journal write failed; "+
				"run `journal rollback --journal "+journalID+" --apply` to restore").
			WithCause(err.Error())
	}
	data.Applied = true
	return data, nil
}

// ResolveUninstallRoot resolves the target installation root for `uninstall`.
// Explicit locators (--root, --release, --provider/--release-tag, --installation-id,
// --current) take precedence; when omitted, it defaults to active `current` or
// the sole managed installation under <data-root>/apps.
func ResolveUninstallRoot(req UninstallRequest) (string, error) {
	return resolveUninstallRoot(req)
}

func resolveUninstallRoot(req UninstallRequest) (string, error) {
	if root := strings.TrimSpace(req.Root); root != "" {
		return root, nil
	}
	if req.Release != nil {
		return install.TargetDir(req.DataRoot, *req.Release), nil
	}
	if (req.Provider != "") != (req.ReleaseTag != "") {
		return "", apperrors.New(apperrors.E7001, "--provider and --release-tag must be used together")
	}
	if req.Provider != "" && req.ReleaseTag != "" {
		prov := strings.ToLower(strings.TrimSpace(req.Provider))
		tag := strings.TrimSpace(req.ReleaseTag)
		if strings.ContainsAny(prov, `/\*?[]`) || strings.ContainsAny(tag, `/\*?[]`) ||
			prov == "." || prov == ".." || tag == "." || tag == ".." {
			return "", apperrors.New(apperrors.E7001, "invalid --provider or --release-tag value")
		}
		appsRoot := filepath.Join(req.DataRoot, "apps")
		parent := filepath.Join(appsRoot, prov, tag)
		if !platform.LexicallyInside(appsRoot, parent) {
			return "", apperrors.New(apperrors.E6007, "refusing to inspect outside the managed apps directory")
		}
		entries, err := os.ReadDir(parent)
		if err != nil {
			return "", apperrors.New(apperrors.E7001, "cannot uniquely resolve the installation directory").
				WithDetails(map[string]any{"dir": parent, "matches": 0})
		}
		var matches []string
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			candidate := filepath.Join(parent, entry.Name())
			if _, statErr := os.Stat(filepath.Join(candidate, "install.json")); statErr == nil {
				matches = append(matches, candidate)
			}
		}
		if len(matches) != 1 {
			return "", apperrors.New(apperrors.E7001, "cannot uniquely resolve the installation directory").
				WithDetails(map[string]any{"dir": parent, "matches": len(matches)})
		}
		return matches[0], nil
	}
	if id := strings.TrimSpace(req.InstallationID); id != "" {
		return resolveRootByInstallationID(req.DataRoot, id)
	}
	if req.Current {
		if _, target := install.InspectCurrent(req.DataRoot); target != "" {
			if _, err := os.Stat(filepath.Join(target, "install.json")); err == nil {
				return target, nil
			}
		}
		return "", apperrors.New(apperrors.E1002, "no active current FFmpeg installation to uninstall")
	}
	return ResolveOneKeyUninstallRoot(req.DataRoot, "")
}

func resolveRootByInstallationID(dataRoot, installationID string) (string, error) {
	appsRoot := filepath.Join(dataRoot, "apps")
	rootFS, err := os.OpenRoot(appsRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", apperrors.New(apperrors.E1002, "installation not found").
				WithDetails(map[string]any{"installation_id": installationID})
		}
		return "", apperrors.New(apperrors.E5009, "managed installations cannot be scanned").WithCause(err.Error())
	}
	defer func() { _ = rootFS.Close() }()

	var matches []string
	walkErr := fs.WalkDir(rootFS.FS(), ".", func(relPath string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() || entry.Name() != "install.json" {
			return nil
		}
		raw, readErr := rootFS.ReadFile(filepath.FromSlash(relPath))
		if readErr != nil {
			return nil
		}
		var meta struct {
			InstallationID string `json:"installation_id"`
			Installation   struct {
				InstallationID string `json:"installation_id"`
			} `json:"installation"`
		}
		if json.Unmarshal(raw, &meta) == nil && cmp.Or(meta.Installation.InstallationID, meta.InstallationID) == installationID {
			matches = append(matches, filepath.Join(appsRoot, filepath.Dir(filepath.FromSlash(relPath))))
		}
		return nil
	})
	if walkErr != nil {
		return "", apperrors.New(apperrors.E5009, "managed installations cannot be scanned").WithCause(walkErr.Error())
	}
	switch len(matches) {
	case 0:
		return "", apperrors.New(apperrors.E1002, "installation not found").
			WithDetails(map[string]any{"installation_id": installationID})
	case 1:
		return matches[0], nil
	default:
		return "", apperrors.New(apperrors.E7001, "multiple installations share this installation_id; pass --root").
			WithDetails(map[string]any{"installation_id": installationID, "roots": matches})
	}
}

func validateUninstallRoot(appsRoot, root string) error {
	if !platform.LexicallyInside(appsRoot, root) {
		return apperrors.New(apperrors.E6007, "refusing to remove a path outside the managed apps directory").
			WithDetails(map[string]any{"root": root})
	}
	if !platform.ResolvedInside(appsRoot, root) || !platform.NoSymlinkComponents(appsRoot, root) {
		return apperrors.New(apperrors.E6007, "installation path resolves outside the managed apps directory").
			WithDetails(map[string]any{"root": root})
	}
	if _, err := os.Stat(filepath.Join(root, "install.json")); err != nil {
		return apperrors.New(apperrors.E6007, "refusing to remove a directory without install.json").
			WithDetails(map[string]any{"root": root})
	}
	return nil
}

func samePath(left, right string) bool {
	if resolved, err := platform.ResolveLink(left); err == nil {
		left = resolved
	}
	if resolved, err := platform.ResolveLink(right); err == nil {
		right = resolved
	}
	left = filepath.Clean(left)
	right = filepath.Clean(right)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}
