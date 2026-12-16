package config

import (
	"bytes"
	stderrors "errors"
	"io"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// maxConfigBytes bounds configuration files: a TOML config is a few kilobytes
// by design, so anything larger is malformed or abusive.
const maxConfigBytes = 1 << 20

func Load(path string) (Config, error) {
	if path == "" {
		return Default(), nil
	}
	f, err := os.Open(path)
	if err != nil {
		return Config{}, apperrors.New(apperrors.E7007, "config path invalid or unreadable").WithCause(err.Error())
	}
	defer func() { _ = f.Close() }()
	if fi, statErr := f.Stat(); statErr == nil && fi.IsDir() {
		return Config{}, apperrors.New(apperrors.E7007, "config path is a directory")
	}
	return Parse(f)
}

// LoadOptional loads path when it exists and returns defaults otherwise.
// A missing default config file is not an error; an unreadable path is.
func LoadOptional(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		return Default(), nil
	}
	if _, err := os.Stat(path); err != nil {
		if stderrors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Config{}, apperrors.New(apperrors.E7007, "config path invalid or unreadable").WithCause(err.Error())
	}
	return Load(path)
}

func Parse(r io.Reader) (Config, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxConfigBytes+1))
	if err != nil {
		return Config{}, apperrors.New(apperrors.E7002, "config cannot be read").WithCause(err.Error())
	}
	if len(raw) > maxConfigBytes {
		return Config{}, apperrors.New(apperrors.E7005, "config file is too large")
	}

	var presence struct {
		Schema string `toml:"schema"`
	}
	if err := toml.Unmarshal(raw, &presence); err != nil {
		return Config{}, apperrors.New(apperrors.E7002, "TOML 1.1 syntax error").WithCause(err.Error())
	}
	if presence.Schema == "" {
		return Config{}, apperrors.New(apperrors.E7003, "config schema is required")
	}
	if presence.Schema != SchemaVersion {
		return Config{}, apperrors.New(apperrors.E7003, "config schema mismatch")
	}

	cfg := Default()
	dec := toml.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		// Syntax was already validated above, so the only remaining failures are
		// unknown keys or type/value mismatches; no message matching is needed.
		if _, ok := stderrors.AsType[*toml.StrictMissingError](err); ok {
			return Config{}, apperrors.New(apperrors.E7004, "unknown key in config").WithCause(err.Error())
		}
		return Config{}, apperrors.New(apperrors.E7005, "config value type mismatch").WithCause(err.Error())
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
