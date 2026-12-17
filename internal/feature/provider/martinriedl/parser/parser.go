// Package parser parses HTML pages, redirects, checksum files, and build
// metadata served by Martin Riedl's FFmpeg build server
// (https://ffmpeg.martin-riedl.de/).
//
// It combines three standard Go HTML libraries around a single parsed DOM:
//   - golang.org/x/net/html builds the canonical *html.Node DOM tree;
//   - github.com/PuerkitoBio/goquery extracts structured rows from history tables via CSS selectors;
//   - github.com/antchfx/htmlquery extracts download/checksum/metadata links via XPath queries.
package parser

import (
	"bytes"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/antchfx/htmlquery"
	"golang.org/x/net/html"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
)

// HistoryEntry is one build row listed on `/info/history/<os>/<arch>/<channel>`.
type HistoryEntry struct {
	BuildID   string
	Version   string
	CreatedAt string
}

// DetailPage holds the structured links parsed from `/info/detail/<os>/<arch>/<build_id>`.
type DetailPage struct {
	Release     string
	Created     string
	Archives    map[string]string // tool ("ffmpeg"|"ffprobe"|"ffplay") -> relative/absolute URL path
	Checksums   map[string]string // tool ("ffmpeg"|"ffprobe"|"ffplay") -> .sha256 URL path
	VersionsURL string            // versions.txt URL path if advertised
}

var (
	redirectDownloadRe  = regexp.MustCompile(`^/download/([a-z0-9_-]+)/([a-z0-9_-]+)/([^/]+)/ffmpeg\.zip$`)
	detailLinkPathRe    = regexp.MustCompile(`^/info/detail/([a-z0-9_-]+)/([a-z0-9_-]+)/([^/]+)$`)
	stableVersionLineRe = regexp.MustCompile(`^n?[0-9]+\.[0-9]+(?:\.[0-9]+)?$`)
)

// IsStableVersionLine reports whether line looks like an explicit stable FFmpeg
// version selector (e.g. "9.1", "9.0.2", "n9.1").
func IsStableVersionLine(line string) bool {
	return stableVersionLineRe.MatchString(strings.TrimSpace(line))
}

// ParseDocument parses raw HTML bytes into a canonical golang.org/x/net/html DOM tree.
func ParseDocument(body []byte) (*html.Node, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, apperrors.New(apperrors.E3007, "upstream HTML document cannot be parsed").WithCause(err.Error())
	}
	return doc, nil
}

// ParseRedirectLocation extracts the immutable build ID (e.g. "1797088830_N-129895-g2e35c08f41"
// or "1795205506_9.1") from a Location header targeting /download/<os>/<arch>/<build_id>/ffmpeg.zip.
func ParseRedirectLocation(location, wantOS, wantArch string) (string, bool) {
	trimmed := strings.TrimSpace(location)
	if trimmed == "" {
		return "", false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", false
	}
	m := redirectDownloadRe.FindStringSubmatch(parsed.Path)
	if len(m) != 4 {
		return "", false
	}
	if !strings.EqualFold(m[1], wantOS) || !strings.EqualFold(m[2], wantArch) {
		return "", false
	}
	buildID := strings.TrimSpace(m[3])
	if buildID == "" || strings.Contains(buildID, "..") {
		return "", false
	}
	return buildID, true
}

// ParseHistoryPage parses `/info/history/<os>/<arch>/<channel>` into ordered
// (newest-first) HistoryEntry rows. It parses the DOM once with x/net/html,
// uses goquery CSS selectors to read the history table rows (including timestamps),
// and falls back to htmlquery XPath anchor discovery if the table markup changes.
func ParseHistoryPage(body []byte, wantOS, wantArch string) ([]HistoryEntry, error) {
	doc, err := ParseDocument(body)
	if err != nil {
		return nil, err
	}

	var entries []HistoryEntry
	seen := make(map[string]struct{})
	addEntry := func(href, version, createdAt string) {
		buildID, ok := extractDetailBuildID(href, wantOS, wantArch)
		if !ok {
			return
		}
		if _, dup := seen[buildID]; dup {
			return
		}
		seen[buildID] = struct{}{}
		version = strings.TrimSpace(version)
		if version == "" {
			_, version = ParseBuildID(buildID)
		}
		entries = append(entries, HistoryEntry{
			BuildID:   buildID,
			Version:   version,
			CreatedAt: strings.TrimSpace(createdAt),
		})
	}

	// Primary path: goquery CSS selector over the structured history table.
	gqDoc := goquery.NewDocumentFromNode(doc)
	gqDoc.Find("table tr").Each(func(_ int, row *goquery.Selection) {
		link := row.Find(`a[href^="/info/detail/"]`).First()
		if link.Length() == 0 {
			return
		}
		href, _ := link.Attr("href")
		createdAt := ""
		cells := row.Find("td")
		if cells.Length() >= 2 {
			createdAt = strings.TrimSpace(cells.Eq(1).Text())
		}
		addEntry(href, link.Text(), createdAt)
	})

	// Fallback path: htmlquery XPath search over all detail links in the DOM.
	if len(entries) == 0 {
		for _, node := range htmlquery.Find(doc, "//a[starts-with(@href, '/info/detail/')]") {
			addEntry(htmlquery.SelectAttr(node, "href"), htmlquery.InnerText(node), "")
		}
	}

	return entries, nil
}

// ParseDetailPage uses x/net/html + htmlquery XPath queries to extract archive
// (.zip), checksum (.zip.sha256), and versions.txt paths advertised on
// `/info/detail/<os>/<arch>/<build_id>`.
func ParseDetailPage(body []byte, wantOS, wantArch, buildID string) (DetailPage, error) {
	doc, err := ParseDocument(body)
	if err != nil {
		return DetailPage{}, err
	}
	page := DetailPage{
		Archives:  make(map[string]string, 3),
		Checksums: make(map[string]string, 3),
	}

	// Extract metadata paragraphs (<p><b>Release: </b>9.1</p>, <p><b>Created: </b>...</p>).
	for _, p := range htmlquery.Find(doc, "//p[b]") {
		labelNode := htmlquery.FindOne(p, "./b")
		if labelNode == nil {
			continue
		}
		label := strings.ToLower(strings.TrimSpace(htmlquery.InnerText(labelNode)))
		full := strings.TrimSpace(htmlquery.InnerText(p))
		value := strings.TrimSpace(strings.TrimPrefix(full, strings.TrimSpace(htmlquery.InnerText(labelNode))))
		switch {
		case strings.HasPrefix(label, "release"):
			page.Release = value
		case strings.HasPrefix(label, "created"):
			page.Created = value
		}
	}

	expectedPrefix := "/download/" + strings.ToLower(wantOS) + "/" + strings.ToLower(wantArch) + "/"
	if strings.TrimSpace(buildID) != "" {
		expectedPrefix += buildID + "/"
	}

	for _, a := range htmlquery.Find(doc, "//a[starts-with(@href, '/download/')]") {
		href := strings.TrimSpace(htmlquery.SelectAttr(a, "href"))
		if href == "" {
			continue
		}
		parsed, parseErr := url.Parse(href)
		if parseErr != nil {
			continue
		}
		cleanPath := parsed.Path
		if !strings.HasPrefix(strings.ToLower(cleanPath), strings.ToLower(expectedPrefix)) {
			continue
		}
		baseName := strings.ToLower(path.Base(cleanPath))
		switch baseName {
		case "ffmpeg.zip":
			page.Archives["ffmpeg"] = cleanPath
		case "ffprobe.zip":
			page.Archives["ffprobe"] = cleanPath
		case "ffplay.zip":
			page.Archives["ffplay"] = cleanPath
		case "ffmpeg.zip.sha256":
			page.Checksums["ffmpeg"] = cleanPath
		case "ffprobe.zip.sha256":
			page.Checksums["ffprobe"] = cleanPath
		case "ffplay.zip.sha256":
			page.Checksums["ffplay"] = cleanPath
		case "versions.txt":
			page.VersionsURL = cleanPath
		}
	}
	return page, nil
}

func extractDetailBuildID(rawHref, wantOS, wantArch string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(rawHref))
	if err != nil {
		return "", false
	}
	m := detailLinkPathRe.FindStringSubmatch(parsed.Path)
	if len(m) != 4 {
		return "", false
	}
	if !strings.EqualFold(m[1], wantOS) || !strings.EqualFold(m[2], wantArch) {
		return "", false
	}
	buildID := strings.TrimSpace(m[3])
	if buildID == "" || strings.Contains(buildID, "..") {
		return "", false
	}
	return buildID, true
}

// MatchHistoryEntry selects the newest entry matching line. Accepts either
// exact version ("9.1", "9.0.2"), leading-n alias ("n9.1" -> "9.1"),
// major.minor prefix ("9.0" -> "9.0.2"), or full build ID.
func MatchHistoryEntry(entries []HistoryEntry, line string) (HistoryEntry, bool) {
	if len(entries) == 0 {
		return HistoryEntry{}, false
	}
	want := strings.TrimSpace(line)
	if want == "" || strings.EqualFold(want, "stable") || strings.EqualFold(want, "master") {
		return entries[0], true
	}
	normWant := normalizeVersionToken(want)
	for _, e := range entries {
		if strings.EqualFold(e.BuildID, want) || strings.EqualFold(e.Version, want) || strings.EqualFold(e.Version, normWant) {
			return e, true
		}
	}
	prefix := normWant + "."
	for _, e := range entries {
		if strings.HasPrefix(strings.ToLower(e.Version), strings.ToLower(prefix)) {
			return e, true
		}
	}
	return HistoryEntry{}, false
}

func normalizeVersionToken(v string) string {
	trimmed := strings.TrimSpace(v)
	if len(trimmed) > 1 && (trimmed[0] == 'n' || trimmed[0] == 'N') && trimmed[1] >= '0' && trimmed[1] <= '9' {
		return trimmed[1:]
	}
	return trimmed
}

// ParseBuildID splits "<unix_epoch>_<version>" (e.g. "1795207104_9.1" or
// "1797088830_N-129895-g2e35c08f41") into its publish timestamp and version tag.
func ParseBuildID(buildID string) (time.Time, string) {
	prefix, rest, ok := strings.Cut(strings.TrimSpace(buildID), "_")
	if !ok {
		return time.Time{}, strings.TrimSpace(buildID)
	}
	epoch, err := strconv.ParseInt(prefix, 10, 64)
	if err != nil || epoch <= 0 {
		return time.Time{}, strings.TrimSpace(rest)
	}
	return time.Unix(epoch, 0).UTC(), strings.TrimSpace(rest)
}

// ParseSingleSHA256 parses a companion `.sha256` file from martin-riedl.de.
// Upstream serves standard sha256sum lines (`<64-hex>  ffmpeg.zip\n`), and bare
// 64-hex digest files are also accepted.
func ParseSingleSHA256(body []byte, assetName string) (string, error) {
	if sum, err := checksum.ParseChecksums(bytes.NewReader(body), assetName); err == nil {
		return sum, nil
	}
	fields := strings.Fields(string(body))
	if len(fields) == 1 && checksum.IsLowerHex64(strings.ToLower(fields[0])) {
		return strings.ToLower(fields[0]), nil
	}
	return "", apperrors.New(apperrors.E3005, "upstream sha256 file does not contain a valid digest").
		WithDetails(map[string]any{"asset": assetName})
}

// DetectNonfreeFromVersionsTxt inspects martin-riedl's versions.txt
// configuration line for `--enable-nonfree`. Returns (isNonfree, recognized).
func DetectNonfreeFromVersionsTxt(body []byte) (bool, bool) {
	text := string(body)
	if !strings.Contains(text, "configuration:") {
		return false, false
	}
	return strings.Contains(text, "--enable-nonfree"), true
}
