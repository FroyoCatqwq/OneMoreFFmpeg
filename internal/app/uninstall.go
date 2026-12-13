package app

import (
	"errors"
	"fmt"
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
	Purge          bool
}

// Uninstall validates installation boundaries and, when Apply is true, holds
// the single DataRoot transaction lock while quarantining (or permanently
// purging when Purge is true) the install directory and cleaning any dangling
// `current` pointer.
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

	var installationID string
	if meta, ok := InspectManagedInstallation(req.DataRoot, root); ok {
		installationID = meta.InstallationID
	}

	data := model.UninstallData{
		Schema:         model.UninstallSchema,
		InstallationID: installationID,
		RootDir:        root,
		DryRun:         !req.Apply,
	}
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
	if meta, ok := InspectManagedInstallation(req.DataRoot, root); ok && meta.InstallationID != "" {
		data.InstallationID = meta.InstallationID
	}

	journalID := journal.NewID()
	data.JournalID = journalID
	kind, currentTarget := install.InspectCurrent(req.DataRoot)
	details := map[string]string{
		"current_kind":   kind,
		"current_target": currentTarget,
	}
	if data.InstallationID != "" {
		details["installation_id"] = data.InstallationID
	}
	if req.Purge {
		details["purged"] = "1"
	}
	record := journal.Record{
		ID: journalID, Action: "uninstall", Status: journal.StatusPending, Target: root,
		Details: details,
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
	if req.Purge {
		if err := os.RemoveAll(quarantine); err != nil {
			record.Status = journal.StatusFailed
			record.Details["error"] = "quarantined installation cannot be purged"
			_ = journal.Write(journalDir, record)
			return model.UninstallData{}, apperrors.New(apperrors.E5007, "installation cannot be purged").WithCause(err.Error())
		}
		_ = os.Remove(filepath.Dir(quarantine))
		delete(record.Details, "quarantine")
		data.Purged = true
	}
	pruneEmptyAppsParents(appsRoot, root)

	record.Status = journal.StatusCommitted
	if err := journal.Write(journalDir, record); err != nil {
		msg := "uninstall committed changes but the final journal write failed"
		if !req.Purge {
			msg += "; run `journal rollback --journal " + journalID + " --apply` to restore"
		}
		return model.UninstallData{}, apperrors.New(apperrors.E5009, msg).WithCause(err.Error())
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
	managed, err := ListManagedInstallations(dataRoot)
	if err != nil {
		return "", err
	}

	var matches []string
	for _, item := range managed {
		if item.MatchesID(installationID) {
			matches = append(matches, item.RootDir)
		}
	}

	if len(matches) == 0 {
		// Fall back to a fast read-only detect scan so we can distinguish between:
		//   1) a managed installation whose binaries drifted from install.json hashes;
		//   2) an external/unmanaged installation (refuse clearly with E6007);
		//   3) a completely unknown installation_id (E1002 + managed candidates).
		if detected, ok := detectInstallationByID(installationID); ok {
			appsRoot := filepath.Join(dataRoot, "apps")
			if candidate := managedRootForDetectedPath(appsRoot, detected.RootDir); candidate != "" {
				matches = append(matches, candidate)
			} else {
				details := map[string]any{
					"installation_id": installationID,
					"root":            detected.RootDir,
					"hint":            "uninstall only removes OneMoreFFmpeg-managed installations under <data-root>/apps",
				}
				if summaries := managedSummaries(managed); len(summaries) > 0 {
					details["managed_installations"] = summaries
				}
				return "", apperrors.New(apperrors.E6007, "installation is not managed by OneMoreFFmpeg; refusing to remove outside the managed apps directory").
					WithDetails(details)
			}
		}
	}

	switch len(matches) {
	case 0:
		details := map[string]any{
			"installation_id": installationID,
			"hint":            "run `one-more-ffmpeg detect` to view installation IDs",
		}
		if summaries := managedSummaries(managed); len(summaries) > 0 {
			details["managed_installations"] = summaries
		}
		return "", apperrors.New(apperrors.E1002, "installation not found").WithDetails(details)
	case 1:
		return matches[0], nil
	default:
		return "", apperrors.New(apperrors.E7001, "multiple installations share this installation_id; pass --root").
			WithDetails(map[string]any{
				"installation_id":       installationID,
				"roots":                 matches,
				"managed_installations": managedSummaries(managed),
			})
	}
}

// managedRootForDetectedPath maps a detected binary directory (e.g.
// <data-root>/apps/<prov>/<tag>/<sha>/bin) back to its managed install root
// containing install.json, or returns "" if the path is not a managed install.
func managedRootForDetectedPath(appsRoot, detectedRoot string) string {
	if strings.TrimSpace(detectedRoot) == "" {
		return ""
	}
	cur := filepath.Clean(detectedRoot)
	for range 3 {
		if platform.LexicallyInside(appsRoot, cur) || platform.ResolvedInside(appsRoot, cur) {
			if _, err := os.Stat(filepath.Join(cur, "install.json")); err == nil {
				if rel, relErr := filepath.Rel(appsRoot, cur); relErr == nil && rel != "." && !strings.HasPrefix(rel, "..") {
					return cur
				}
				if resolvedApps, err1 := platform.ResolveLink(appsRoot); err1 == nil {
					if resolvedCur, err2 := platform.ResolveLink(cur); err2 == nil {
						if rel, relErr := filepath.Rel(resolvedApps, resolvedCur); relErr == nil && rel != "." && !strings.HasPrefix(rel, "..") {
							return filepath.Join(appsRoot, rel)
						}
					}
				}
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return ""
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
