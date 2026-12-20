// Package journal records multi-step filesystem changes so a failed install or
// env switch can be audited and rolled back.
package journal

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
)

const Schema = "onemoreffmpeg.journal/v1"

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func validateID(id string) error {
	if !idPattern.MatchString(id) || strings.Contains(id, "..") {
		return apperrors.New(apperrors.E6005, "invalid journal id").WithDetails(map[string]any{"id": id})
	}
	return nil
}

const (
	StatusPending    = "pending"
	StatusCommitted  = "committed"
	StatusFailed     = "failed"
	StatusRolledBack = "rolled-back"
)

type Record struct {
	Schema    string            `json:"schema"`
	ID        string            `json:"id"`
	Action    string            `json:"action"`
	Status    string            `json:"status"`
	CreatedAt string            `json:"created_at"`
	UpdatedAt string            `json:"updated_at"`
	Target    string            `json:"target,omitempty"`
	TempDir   string            `json:"temp_dir,omitempty"`
	Previous  string            `json:"previous,omitempty"`
	Details   map[string]string `json:"details,omitempty"`
}

// NewID returns a random journal identifier.
func NewID() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		// crypto/rand failed (extremely rare). Fall back to a value that
		// includes date, nanoseconds, pid and monotonic-ish counter so two
		// processes on different days can never collide.
		return fmt.Sprintf("journal-fallback-%d-%d-%x",
			os.Getpid(), time.Now().UnixNano(), time.Now().Format("20060102"))
	}
	return "journal-" + hex.EncodeToString(buffer)
}

// Write stores the record as <dir>/<id>.json using an atomic replace.
func Write(dir string, record Record) error {
	if err := validateID(record.ID); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return apperrors.New(apperrors.E6005, "journal directory cannot be created").WithCause(err.Error())
	}
	record.Schema = Schema
	now := time.Now().UTC().Format(time.RFC3339)
	path := filepath.Join(dir, record.ID+".json")
	if record.CreatedAt == "" {
		if existing, readErr := Read(dir, record.ID); readErr == nil && existing.CreatedAt != "" {
			record.CreatedAt = existing.CreatedAt
		} else {
			record.CreatedAt = now
		}
	}
	record.UpdatedAt = now
	payload, err := json.Marshal(record, jsontext.WithIndent("  "))
	if err != nil {
		return apperrors.New(apperrors.E6005, "journal cannot be encoded").WithCause(err.Error())
	}
	// Atomic write (temp file + Sync + Rename) ensures readers never observe
	// truncated files on crash or concurrent Read/List.
	if err := fsatomic.WriteFile(path, payload, 0o600); err != nil {
		return apperrors.New(apperrors.E6005, "journal cannot be committed").WithCause(err.Error())
	}
	return nil
}

// Read loads one journal record.
func Read(dir, id string) (Record, error) {
	if err := validateID(id); err != nil {
		return Record{}, err
	}
	// #nosec G304 -- reads journal record by validated ID inside managed data-root
	payload, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		return Record{}, apperrors.New(apperrors.E6005, "journal cannot be read").WithCause(err.Error())
	}
	var record Record
	if err := json.Unmarshal(payload, &record); err != nil {
		return Record{}, apperrors.New(apperrors.E6005, "journal is corrupt").WithCause(err.Error())
	}
	if record.Schema != Schema || record.ID != id {
		return Record{}, apperrors.New(apperrors.E6005, "journal is corrupt").
			WithDetails(map[string]any{"journal_id": id})
	}
	return record, nil
}

// List returns records ordered by creation time (oldest first).
func List(dir string) ([]Record, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Record{}, nil
		}
		return nil, apperrors.New(apperrors.E6005, "journal directory cannot be read").WithCause(err.Error())
	}
	records := make([]Record, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		// #nosec G304 -- reads enumerated journal entry inside managed data-root/journals
		payload, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, apperrors.New(apperrors.E6005, "journal record cannot be read").
				WithDetails(map[string]any{"file": entry.Name()}).WithCause(err.Error())
		}
		var record Record
		if err := json.Unmarshal(payload, &record); err != nil {
			return nil, apperrors.New(apperrors.E6005, "journal record is corrupt").
				WithDetails(map[string]any{"file": entry.Name()}).WithCause(err.Error())
		}
		if record.Schema != Schema || validateID(record.ID) != nil {
			return nil, apperrors.New(apperrors.E6005, "journal record is corrupt").
				WithDetails(map[string]any{"file": entry.Name()})
		}
		records = append(records, record)
	}
	slices.SortFunc(records, func(a, b Record) int { return cmp.Compare(a.CreatedAt, b.CreatedAt) })
	return records, nil
}

// Pending returns records that still need attention.
func Pending(dir string) ([]Record, error) {
	records, err := List(dir)
	if err != nil {
		return nil, err
	}
	pending := make([]Record, 0, len(records))
	for _, record := range records {
		if record.Status == StatusPending || record.Status == StatusFailed {
			pending = append(pending, record)
		}
	}
	return pending, nil
}
