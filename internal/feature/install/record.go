package install

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
)

const recordName = "install.json"

// record is the on-disk manifest, richer than the CLI data object.
type record struct {
	Schema       string            `json:"schema"`
	InstalledAt  string            `json:"installed_at"`
	AssetName    string            `json:"asset_name"`
	Channel      string            `json:"channel,omitempty"`
	Variant      string            `json:"variant,omitempty"`
	Linkage      string            `json:"linkage,omitempty"`
	Target       string            `json:"target,omitempty"`
	Installation model.InstallData `json:"installation"`
}

func writeRecord(dir string, value record) error {
	payload, err := json.Marshal(value, jsontext.WithIndent("  "))
	if err != nil {
		return apperrors.New(apperrors.E5008, "install record cannot be encoded").WithCause(err.Error())
	}
	return writeAtomic(filepath.Join(dir, recordName), payload)
}

func readRecord(dir string) (record, bool) {
	// #nosec G304 -- reads install.json record inside managed installation directory
	payload, err := os.ReadFile(filepath.Join(dir, recordName))
	if err != nil {
		return record{}, false
	}
	var value record
	if err := json.Unmarshal(payload, &value); err != nil {
		return record{}, false
	}
	return value, true
}

func writeLock(dir string, data model.InstallData) error {
	payload, err := json.Marshal(data, jsontext.WithIndent("  "))
	if err != nil {
		return apperrors.New(apperrors.E5009, "trio lock cannot be encoded").WithCause(err.Error())
	}
	return writeAtomic(filepath.Join(dir, "ffmpeg-trio.lock"), payload)
}

func writeAtomic(path string, payload []byte) error {
	if err := fsatomic.WriteFile(path, payload, 0o644); err != nil {
		return apperrors.New(apperrors.E5009, "install metadata cannot be committed").WithCause(err.Error())
	}
	return nil
}
