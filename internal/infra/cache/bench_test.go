package cache_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
)

type benchEntry struct {
	Name        string   `json:"name"`
	Flags       string   `json:"flags"`
	Description string   `json:"description"`
	Raw         string   `json:"raw"`
	Aliases     []string `json:"aliases,omitempty"`
}

type benchCapabilityPayload struct {
	Schema         string                `json:"schema"`
	InstallationID string                `json:"installation_id"`
	Fingerprint    string                `json:"fingerprint"`
	Encoders       []benchEntry          `json:"encoders"`
	Decoders       []benchEntry          `json:"decoders"`
	Formats        []benchEntry          `json:"formats"`
	Filters        []benchEntry          `json:"filters"`
	HelpText       map[string]string     `json:"help_text"`
	Commands       map[string]benchEntry `json:"commands"`
}

func makeRealisticCapabilityPayload() benchCapabilityPayload {
	buildEntries := func(prefix string, count int) []benchEntry {
		out := make([]benchEntry, count)
		for i := range count {
			out[i] = benchEntry{
				Name:        fmt.Sprintf("%s_codec_%03d", prefix, i),
				Flags:       "VFS..D",
				Description: fmt.Sprintf("FFmpeg %s media component #%03d (hardware/software profile)", prefix, i),
				Raw:         fmt.Sprintf(" VFS..D %-24s FFmpeg %s media component #%03d (hardware/software profile)", fmt.Sprintf("%s_codec_%03d", prefix, i), prefix, i),
			}
		}
		return out
	}
	help := make(map[string]string, 40)
	for i := range 40 {
		help[fmt.Sprintf("section_%02d", i)] = fmt.Sprintf(
			"AVOptions for component_%02d:\n  -preset <string> E..V....... Set the encoding preset (default medium)\n  -crf <float> E..V....... Select quality for constant quality mode (from -1 to 51) (default -1)\n  -b:v <int64> E..V....... set video bitrate (in bits/s)\n",
			i,
		)
	}
	cmds := make(map[string]benchEntry, 19)
	for i := range 19 {
		cmds[fmt.Sprintf("-cmd%02d", i)] = benchEntry{
			Name:        fmt.Sprintf("-cmd%02d", i),
			Description: "ok",
		}
	}
	return benchCapabilityPayload{
		Schema:         "onemoreffmpeg.capabilities/v1",
		InstallationID: "inst-bench-0001",
		Fingerprint:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Encoders:       buildEntries("enc", 450),
		Decoders:       buildEntries("dec", 450),
		Formats:        buildEntries("fmt", 350),
		Filters:        buildEntries("flt", 450),
		HelpText:       help,
		Commands:       cmds,
	}
}

func diskSizeOfSingleEntry(b *testing.B, dir string) int64 {
	b.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		b.Fatal(err)
	}
	var total int64
	for _, e := range entries {
		info, err := os.Stat(filepath.Join(dir, e.Name()))
		if err != nil {
			b.Fatal(err)
		}
		total += info.Size()
	}
	return total
}

func BenchmarkStoreWrite_PlainJSON(b *testing.B) {
	payload := makeRealisticCapabilityPayload()
	dir := b.TempDir()
	store, err := cache.New[string, benchCapabilityPayload](cache.Options{
		Dir:                dir,
		DisableCompression: true,
	})
	if err != nil {
		b.Fatal(err)
	}
	if err := store.Set("caps", payload); err != nil {
		b.Fatal(err)
	}
	diskBytes := diskSizeOfSingleEntry(b, dir)
	b.ResetTimer()
	for b.Loop() {
		if err := store.Set("caps", payload); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(diskBytes), "disk-bytes")
}

func BenchmarkStoreWrite_Zstd(b *testing.B) {
	payload := makeRealisticCapabilityPayload()
	plainDir := b.TempDir()
	plainStore, err := cache.New[string, benchCapabilityPayload](cache.Options{
		Dir:                plainDir,
		DisableCompression: true,
	})
	if err != nil {
		b.Fatal(err)
	}
	if err := plainStore.Set("caps", payload); err != nil {
		b.Fatal(err)
	}
	plainBytes := diskSizeOfSingleEntry(b, plainDir)

	zstDir := b.TempDir()
	store, err := cache.New[string, benchCapabilityPayload](cache.Options{Dir: zstDir})
	if err != nil {
		b.Fatal(err)
	}
	if err := store.Set("caps", payload); err != nil {
		b.Fatal(err)
	}
	zstBytes := diskSizeOfSingleEntry(b, zstDir)
	b.ResetTimer()
	for b.Loop() {
		if err := store.Set("caps", payload); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(zstBytes), "disk-bytes")
	if zstBytes > 0 {
		b.ReportMetric(float64(plainBytes)/float64(zstBytes), "compress-ratio")
	}
}

func BenchmarkStoreReadColdDisk_PlainJSON(b *testing.B) {
	payload := makeRealisticCapabilityPayload()
	dir := b.TempDir()
	writer, err := cache.New[string, benchCapabilityPayload](cache.Options{
		Dir:                dir,
		DisableCompression: true,
	})
	if err != nil {
		b.Fatal(err)
	}
	if err := writer.Set("caps", payload); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		cold, err := cache.New[string, benchCapabilityPayload](cache.Options{
			Dir:                dir,
			DisableCompression: true,
		})
		if err != nil {
			b.Fatal(err)
		}
		if _, ok, err := cold.GetErr("caps"); err != nil || !ok {
			b.Fatalf("expected hit, got ok=%v err=%v", ok, err)
		}
	}
}

func BenchmarkStoreReadColdDisk_Zstd(b *testing.B) {
	payload := makeRealisticCapabilityPayload()
	dir := b.TempDir()
	writer, err := cache.New[string, benchCapabilityPayload](cache.Options{Dir: dir})
	if err != nil {
		b.Fatal(err)
	}
	if err := writer.Set("caps", payload); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		cold, err := cache.New[string, benchCapabilityPayload](cache.Options{Dir: dir})
		if err != nil {
			b.Fatal(err)
		}
		if _, ok, err := cold.GetErr("caps"); err != nil || !ok {
			b.Fatalf("expected hit, got ok=%v err=%v", ok, err)
		}
	}
}

func BenchmarkStoreReadWarmL1_Zstd(b *testing.B) {
	payload := makeRealisticCapabilityPayload()
	dir := b.TempDir()
	store, err := cache.New[string, benchCapabilityPayload](cache.Options{Dir: dir})
	if err != nil {
		b.Fatal(err)
	}
	if err := store.Set("caps", payload); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if _, ok, err := store.GetErr("caps"); err != nil || !ok {
			b.Fatalf("expected L1 hit, got ok=%v err=%v", ok, err)
		}
	}
}
