package parser

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseHistoryPageTableAndXPathFallback(t *testing.T) {
	tableHTML := []byte(`<!DOCTYPE html>
<html><body>
<table>
  <thead><th>Version</th><th>Created at</th></thead>
  <tbody>
    <tr>
      <td><a href="/info/detail/macos/arm64/1795207104_9.1">9.1</a></td>
      <td>2026-11-20 21:38:25 +0100 CET</td>
    </tr>
    <tr>
      <td><a href="/info/detail/macos/arm64/1789931890_9.0.2">9.0.2</a></td>
      <td>2026-09-20 21:18:11 +0200 CEST</td>
    </tr>
    <tr>
      <td><a href="/info/detail/linux/amd64/1795205506_9.1">9.1</a></td>
      <td>other platform ignored</td>
    </tr>
  </tbody>
</table>
</body></html>`)

	entries, err := ParseHistoryPage(tableHTML, "macos", "arm64")
	require.NoError(t, err)
	require.Len(t, entries, 2)
	require.Equal(t, "1795207104_9.1", entries[0].BuildID)
	require.Equal(t, "9.1", entries[0].Version)
	require.Contains(t, entries[0].CreatedAt, "2026-11-20")
	require.Equal(t, "1789931890_9.0.2", entries[1].BuildID)
	require.Equal(t, "9.0.2", entries[1].Version)

	// Match selectors: empty -> latest, n9.0 -> 9.0.2 prefix match.
	latest, ok := MatchHistoryEntry(entries, "")
	require.True(t, ok)
	require.Equal(t, "9.1", latest.Version)
	older, ok := MatchHistoryEntry(entries, "n9.0")
	require.True(t, ok)
	require.Equal(t, "9.0.2", older.Version)

	// Non-table DOM triggers htmlquery XPath fallback.
	divHTML := []byte(`<div><a href="/info/detail/linux/arm64/1795204341_9.1">9.1</a></div>`)
	fallback, err := ParseHistoryPage(divHTML, "linux", "arm64")
	require.NoError(t, err)
	require.Len(t, fallback, 1)
	require.Equal(t, "1795204341_9.1", fallback[0].BuildID)
}

func TestParseDetailPageXPath(t *testing.T) {
	detailHTML := []byte(`<!DOCTYPE html>
<html><body>
<div class="custom-box">
  <p><b>Release: </b>9.1</p>
  <p><b>Created: </b>20 Nov 2026 21:38 CET</p>
  <p><a href="/download/macos/arm64/1795207104_9.1/ffmpeg.pkg">PKG</a></p>
  <p>
    <a href="/download/macos/arm64/1795207104_9.1/ffmpeg.zip">FFmpeg (ZIP)</a>
    <a href="/download/macos/arm64/1795207104_9.1/ffmpeg.zip.sha256">SHA256</a>
  </p>
  <p>
    <a href="/download/macos/arm64/1795207104_9.1/ffprobe.zip">FFprobe (ZIP)</a>
    <a href="/download/macos/arm64/1795207104_9.1/ffprobe.zip.sha256">SHA256</a>
  </p>
  <p>
    <a href="/download/macos/arm64/1795207104_9.1/ffplay.zip">FFplay (ZIP)</a>
    <a href="/download/macos/arm64/1795207104_9.1/ffplay.zip.sha256">SHA256</a>
  </p>
  <p>
    <a href="/download/macos/arm64/1795207104_9.1/versions.txt">Versions</a>
  </p>
</div>
</body></html>`)

	page, err := ParseDetailPage(detailHTML, "macos", "arm64", "1795207104_9.1")
	require.NoError(t, err)
	require.Equal(t, "9.1", page.Release)
	require.Equal(t, "20 Nov 2026 21:38 CET", page.Created)
	require.Equal(t, "/download/macos/arm64/1795207104_9.1/ffmpeg.zip", page.Archives["ffmpeg"])
	require.Equal(t, "/download/macos/arm64/1795207104_9.1/ffprobe.zip", page.Archives["ffprobe"])
	require.Equal(t, "/download/macos/arm64/1795207104_9.1/ffplay.zip", page.Archives["ffplay"])
	require.Equal(t, "/download/macos/arm64/1795207104_9.1/ffmpeg.zip.sha256", page.Checksums["ffmpeg"])
	require.Equal(t, "/download/macos/arm64/1795207104_9.1/ffprobe.zip.sha256", page.Checksums["ffprobe"])
	require.Equal(t, "/download/macos/arm64/1795207104_9.1/ffplay.zip.sha256", page.Checksums["ffplay"])
	require.Equal(t, "/download/macos/arm64/1795207104_9.1/versions.txt", page.VersionsURL)
}

func TestParseBuildIDRedirectAndLicenseHelpers(t *testing.T) {
	bid, ok := ParseRedirectLocation("/download/macos/arm64/1797088830_N-129895-g2e35c08f41/ffmpeg.zip", "macos", "arm64")
	require.True(t, ok)
	require.Equal(t, "1797088830_N-129895-g2e35c08f41", bid)

	ts, ver := ParseBuildID(bid)
	require.Equal(t, time.Unix(1797088830, 0).UTC(), ts)
	require.Equal(t, "N-129895-g2e35c08f41", ver)

	nonfree, recognized := DetectNonfreeFromVersionsTxt([]byte("configuration: --enable-gpl --enable-nonfree --enable-decklink\n"))
	require.True(t, recognized)
	require.True(t, nonfree)

	free, recognized := DetectNonfreeFromVersionsTxt([]byte("configuration: --enable-version3 --enable-gpl --enable-openssl\n"))
	require.True(t, recognized)
	require.False(t, free)

	sum, err := ParseSingleSHA256([]byte("1f66e9a690a7f1c9e60b012379f8869c11818d1797f45b21dbb2f2564ba61ae1  ffmpeg.zip\n"), "ffmpeg.zip")
	require.NoError(t, err)
	require.Equal(t, "1f66e9a690a7f1c9e60b012379f8869c11818d1797f45b21dbb2f2564ba61ae1", sum)
}
