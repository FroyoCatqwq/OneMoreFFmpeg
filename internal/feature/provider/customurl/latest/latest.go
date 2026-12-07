// Package latest reads the optional plain-text snapshots/latest.txt pointer.
// The upstream server only needs to serve a text file; no JSON, redirects,
// rewrites or scripts are involved.
package latest

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

const maxBytes = 4096

var (
	dayStamp  = regexp.MustCompile(`^[0-9]{8}$`)
	fullStamp = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z$`)
)

// Read fetches rawURL and returns the single build identifier it contains.
func Read(ctx context.Context, client *http.Client, rawURL string) (string, error) {
	body, err := netpolicy.FetchLimited(ctx, rawURL, netpolicy.FetchOptions{
		Client:           client,
		MaxBytes:         maxBytes,
		RequestErrorCode: apperrors.E3007,
		StatusErrorCode:  apperrors.E3007,
		SizeErrorCode:    apperrors.E4004,
		TargetLabel:      "latest.txt",
	})
	if err != nil {
		return "", err
	}
	return Parse(body)
}

// Parse validates the one-line content: YYYYMMDD or YYYYMMDDTHHMMSSZ,
// optional single trailing newline, no extra text.
func Parse(data []byte) (string, error) {
	line := string(bytes.TrimSuffix(data, []byte("\n")))
	line = strings.TrimSuffix(line, "\r")
	if line == "" || strings.ContainsAny(line, "\r\n \t") {
		return "", apperrors.New(apperrors.E7003, "latest.txt must contain one build identifier")
	}
	if !dayStamp.MatchString(line) && !fullStamp.MatchString(line) {
		return "", apperrors.New(apperrors.E7003, "latest.txt has invalid build identifier")
	}
	return line, nil
}
