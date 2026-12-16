//go:build linux

package platform

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/ebitengine/purego"
)

var glibcVersionPattern = regexp.MustCompile(`\b([0-9]+\.[0-9]+(?:\.[0-9]+)?)\b`)

func probeOSBaseline(info *BaselineInfo) {
	if ver := detectGlibcViaPurego(); ver != "" {
		info.LibcKind = "glibc"
		info.GlibcVersion = ver
		info.Requirement = "glibc >= " + MinGlibcVersion
		info.Detected = "glibc " + ver
		return
	}
	kind, ver := detectLibcViaLdd()
	info.LibcKind = kind
	info.GlibcVersion = ver
	info.Requirement = "glibc >= " + MinGlibcVersion
	if kind == "musl" {
		info.Detected = "musl"
	} else if ver != "" {
		info.Detected = "glibc " + ver
	}
}

func detectGlibcViaPurego() string {
	lib, err := purego.Dlopen("libc.so.6", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil || lib == 0 {
		return ""
	}
	defer func() { _ = purego.Dlclose(lib) }()
	sym, err := purego.Dlsym(lib, "gnu_get_libc_version")
	if err != nil || sym == 0 {
		return ""
	}
	var fn func() string
	purego.RegisterFunc(&fn, sym)
	return strings.TrimSpace(fn())
}

func detectLibcViaLdd() (kind, version string) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ldd", "--version").CombinedOutput()
	text := string(out)
	if err != nil && strings.TrimSpace(text) == "" {
		return "", ""
	}
	return parseLddVersionOutput(text)
}

func parseLddVersionOutput(out string) (kind, version string) {
	lower := strings.ToLower(out)
	if strings.Contains(lower, "musl") {
		return "musl", ""
	}
	firstLine := strings.TrimSpace(strings.Split(out, "\n")[0])
	if strings.Contains(strings.ToLower(firstLine), "gnu libc") ||
		strings.Contains(strings.ToLower(firstLine), "glibc") ||
		strings.Contains(strings.ToLower(firstLine), "eglibc") {
		matches := glibcVersionPattern.FindAllStringSubmatch(firstLine, -1)
		if len(matches) > 0 {
			return "glibc", matches[len(matches)-1][1]
		}
	}
	return "", ""
}
