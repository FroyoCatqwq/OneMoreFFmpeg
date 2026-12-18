package contractv2_test

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	mathrand "math/rand/v2"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func newEntropyRNG(t *testing.T) *mathrand.Rand {
	t.Helper()
	var seed [16]byte
	if _, err := rand.Read(seed[:]); err != nil {
		t.Fatalf("crypto/rand failed: %v", err)
	}
	s1 := binary.LittleEndian.Uint64(seed[:8])
	s2 := binary.LittleEndian.Uint64(seed[8:])
	t.Logf("randomized seed=(%d, %d)", s1, s2)
	return mathrand.New(mathrand.NewPCG(s1, s2))
}

func assertValidProjectedEnvelope(t *testing.T, schema, command string, detail contractv2.DetailLevel, projected any) {
	t.Helper()
	env, err := contractv2.NewOK(schema, command, detail, projected)
	if err != nil {
		t.Fatalf("NewOK(%s, %s) error: %v", command, detail, err)
	}
	jsonBytes, err := contractv2.Encode(contractv2.FormatJSON, env)
	if err != nil {
		t.Fatalf("Encode JSON(%s, %s) error: %v", command, detail, err)
	}
	if err := contractv2.ValidateEnvelopeJSON(jsonBytes); err != nil {
		t.Fatalf("ValidateEnvelopeJSON(%s, %s) failed: %v\npayload=%s", command, detail, err, string(jsonBytes))
	}
	cborBytes, err := contractv2.Encode(contractv2.FormatCBOR, env)
	if err != nil {
		t.Fatalf("Encode CBOR(%s, %s) error: %v", command, detail, err)
	}
	var decoded map[string]any
	if err := contractv2.Decode(contractv2.FormatCBOR, cborBytes, &decoded); err != nil {
		t.Fatalf("Decode CBOR(%s, %s) error: %v", command, detail, err)
	}
	switch dataMap := decoded["data"].(type) {
	case map[string]any:
		if _, hasInnerSchema := dataMap["schema"]; hasInnerSchema {
			t.Fatalf("command %s leaked duplicate inner data.schema", command)
		}
	case map[any]any:
		if _, hasInnerSchema := dataMap["schema"]; hasInnerSchema {
			t.Fatalf("command %s leaked duplicate inner data.schema", command)
		}
	default:
		t.Fatalf("expected data map for %s, got %T", command, decoded["data"])
	}
}

func TestProjectExtendedModels_RandomizedLevelsAndSchemaValidation(t *testing.T) {
	t.Parallel()
	rng := newEntropyRNG(t)
	levels := []contractv2.DetailLevel{
		contractv2.DetailCompact,
		contractv2.DetailStandard,
		contractv2.DetailFull,
	}

	for iterIdx := range 4 {
		installID := fmt.Sprintf("inst-%d-%d", iterIdx, rng.IntN(9999))
		valData := model.ValidateData{
			Schema:         "onemoreffmpeg.validate/v1",
			InstallationID: installID,
			Status:         "healthy",
			Checks: []model.Check{
				{Name: "ffmpeg_exec", OK: true, Detail: "ok"},
				{Name: "ffprobe_exec", OK: rng.IntN(2) == 0, Detail: "probed"},
			},
			Warnings: []model.Warning{{Code: "W1", Message: "test warning"}},
		}

		provList := model.ProviderListData{
			Schema: "onemoreffmpeg.provider.list/v1",
			Providers: []model.ProviderSummary{
				{
					ID:              fmt.Sprintf("prov-%d", rng.IntN(100)),
					Repository:      "owner/repo",
					Channels:        []string{"stable", "daily"},
					Variants:        []string{"gpl"},
					Linkages:        []string{"static"},
					Redistributable: rng.IntN(2) == 0,
				},
			},
		}

		provAdd := model.ProviderAddData{
			Schema: "onemoreffmpeg.provider.add/v1",
			ID:     fmt.Sprintf("custom-%d", rng.IntN(100)),
			URL:    "https://example.invalid/ffmpeg.zip",
			SHA256: strings.Repeat("a", 64),
			Status: "registered",
		}

		valStr := "/usr/local/bin"
		envStatus := model.EnvStatusData{
			Schema:              "onemoreffmpeg.env.status/v1",
			CurrentType:         "managed",
			CurrentTarget:       installID,
			PathContainsCurrent: true,
			ResolvedFFmpeg:      "/opt/ffmpeg/bin/ffmpeg",
			Variables:           map[string]*string{"FFMPEG_HOME": &valStr},
			Warnings:            []model.Warning{{Code: "W2", Message: "path order"}},
		}

		envSet := model.EnvSetData{
			Schema:            "onemoreffmpeg.env.set/v1",
			DryRun:            rng.IntN(2) == 0,
			Applied:           true,
			Operations:        []string{"set FFMPEG_HOME", "prepend PATH"},
			JournalID:         fmt.Sprintf("j-%d", rng.IntN(999)),
			RollbackSupported: true,
		}

		journalList := model.JournalListData{
			Schema:  "onemoreffmpeg.journal.list/v1",
			Pending: []string{"j-pending-1"},
			Records: []model.JournalEntry{
				{ID: "j-1", Action: "install", Status: "committed", CreatedAt: "2026-12-18T00:00:00Z"},
			},
		}

		hugeStderr := strings.Repeat("E", contractv2.MaxFullRawStderrBytes+512)
		checkArgs := model.CapabilityCheckArgsData{
			Schema:         "onemoreffmpeg.capabilities.check_args/v1",
			InstallationID: installID,
			Fingerprint:    "fp-1234",
			Concurrency:    2,
			Total:          1,
			Valid:          0,
			Invalid:        1,
			Results: []model.CheckArgsCommandResult{
				{
					Index:            0,
					Command:          fmt.Sprintf("ffmpeg -i in_%d.mp4 -c:v libx264 out.mp4", rng.IntN(999)),
					Valid:            false,
					StaticValid:      true,
					Mode:             "static+probe",
					ProbeStatus:      "failed",
					ProbeDurationMs:  42,
					ProbeStderr:      "trimmed error",
					ProbeCommand:     "ffmpeg -f lavfi ...",
					RawProbeStderr:   hugeStderr,
					SuggestedCommand: "ffmpeg -i in.mp4 -c:v h264 out.mp4",
				},
			},
		}

		updateData := model.UpdateData{
			Schema:          "onemoreffmpeg.update/v1",
			CurrentVersion:  "1.4.0-pre1",
			LatestVersion:   "1.4.0-pre2",
			UpdateAvailable: true,
			Applied:         false,
			Channel:         "prerelease",
			Prerelease:      true,
			AssetName:       "one-more-ffmpeg_1.4.0-pre2_windows_amd64.zip",
			ReleaseURL:      "https://example.invalid/releases/v1.4.0-pre2",
			ChangelogURL:    "https://example.invalid/changelog",
			Operations:      []string{"check", "stage"},
		}

		for _, lvl := range levels {
			assertValidProjectedEnvelope(t, contractv2.SchemaValidate, "validate", lvl, contractv2.ProjectValidate(valData, lvl))
			assertValidProjectedEnvelope(t, contractv2.SchemaProvider, "provider.list", lvl, contractv2.ProjectProviderList(provList, lvl))
			assertValidProjectedEnvelope(t, contractv2.SchemaProvider, "provider.add", lvl, contractv2.ProjectProviderAdd(provAdd, lvl))
			assertValidProjectedEnvelope(t, contractv2.SchemaEnv, "env.status", lvl, contractv2.ProjectEnvStatus(envStatus, lvl))
			assertValidProjectedEnvelope(t, contractv2.SchemaEnv, "env.set", lvl, contractv2.ProjectEnvSet(envSet, lvl))
			assertValidProjectedEnvelope(t, contractv2.SchemaJournal, "journal.list", lvl, contractv2.ProjectJournalList(journalList, lvl))

			projectedCheckArgs := contractv2.ProjectCapabilityCheckArgs(checkArgs, lvl)
			assertValidProjectedEnvelope(t, contractv2.SchemaCapabilities, "capabilities.check-args", lvl, projectedCheckArgs)
			if lvl == contractv2.DetailFull && len(projectedCheckArgs.Results[0].RawProbeStderr) > contractv2.MaxFullRawStderrBytes+64 {
				t.Fatalf("raw_probe_stderr was not capped: len=%d", len(projectedCheckArgs.Results[0].RawProbeStderr))
			}
			if lvl == contractv2.DetailCompact && projectedCheckArgs.Results[0].RawProbeStderr != "" {
				t.Fatalf("compact level must omit raw_probe_stderr")
			}

			assertValidProjectedEnvelope(t, contractv2.SchemaUpdate, "update", lvl, contractv2.ProjectUpdate(updateData, lvl))
		}
	}
}
