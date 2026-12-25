package platform

import (
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/klauspost/cpuid/v2"
	"golang.org/x/mod/semver"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

const (
	// MinGlibcVersion matches upstream FFmpeg's minimum Linux glibc baseline.
	MinGlibcVersion = "2.28"
	// MinWindowsMajor and MinWindowsBuild enforce Windows 10 1809 / Windows Server 2019.
	MinWindowsMajor uint32 = 10
	MinWindowsBuild uint32 = 17763
	// MinMacOSVersion enforces macOS 14 Sonoma on Apple Silicon (darwin/arm64).
	MinMacOSVersion = "14.0"
	// MinX64Level enforces x86-64-v2 microarchitecture (SSE4.2 / POPCNT / SSSE3 / CMPXCHG16B) paired with AVX.
	MinX64Level = 2
	// RequireAMD64AVX enforces AVX + OSXSAVE on top of x86-64-v2 on amd64 hosts.
	RequireAMD64AVX = true
)

// BaselineInfo summarizes host platform requirements checked at startup and
// surfaced by `hardware` and `doctor`.
type BaselineInfo struct {
	OS           string
	Arch         string
	X64Level     int
	HasAVX       bool
	SIMDBaseline string
	GlibcVersion string
	LibcKind     string // "glibc" | "musl" | ""
	WindowsMajor uint32
	WindowsMinor uint32
	WindowsBuild uint32
	MacOSVersion string
	Supported    bool
	Requirement  string
	Detected     string
	Reason       string
}

var (
	baselineOnce   sync.Once
	cachedBaseline BaselineInfo
	// baselineProbeFn is overridden in unit tests to simulate older OS/CPU hosts.
	baselineProbeFn = probeHostBaseline
)

// RuntimeBaseline returns the cached host baseline probe for this process.
func RuntimeBaseline() BaselineInfo {
	baselineOnce.Do(func() {
		cachedBaseline = baselineProbeFn()
	})
	return cachedBaseline
}

// CheckRuntimeBaseline enforces the minimum supported architecture, CPU level,
// Linux glibc version (>= 2.28), and Windows build (>= 17763 / 1809).
func CheckRuntimeBaseline() error {
	return EvaluateBaseline(RuntimeBaseline())
}

// EvaluateBaseline validates a probed BaselineInfo against OneMoreFFmpeg's
// minimum system requirements and returns a structured OMF-E1004 error on failure.
func EvaluateBaseline(info BaselineInfo) error {
	if info.Arch == "386" || info.Arch == "i386" {
		return apperrors.New(apperrors.E1004,
			"32-bit x86 (i386) architecture is no longer supported; use 64-bit amd64 (x86-64-v2 + AVX)").
			WithDetails(map[string]any{
				"requirement": "amd64 (x86-64-v2 + AVX)",
				"detected":    info.Arch,
			})
	}
	if info.Arch == "amd64" && info.X64Level > 0 && info.X64Level < MinX64Level {
		return apperrors.New(apperrors.E1004,
			fmt.Sprintf("unsupported CPU microarchitecture x86-64-v%d; x86-64-v2 + AVX or newer is required", info.X64Level)).
			WithDetails(map[string]any{
				"requirement": "x86-64-v2+avx",
				"detected":    fmt.Sprintf("x86-64-v%d", info.X64Level),
			})
	}
	if info.Arch == "amd64" && RequireAMD64AVX && info.X64Level >= MinX64Level && !info.HasAVX {
		return apperrors.New(apperrors.E1004,
			fmt.Sprintf("unsupported CPU x86-64-v%d without AVX; x86-64-v2 + AVX is required", info.X64Level)).
			WithDetails(map[string]any{
				"requirement": "x86-64-v2+avx",
				"detected":    fmt.Sprintf("x86-64-v%d (no AVX)", info.X64Level),
			})
	}
	switch info.OS {
	case "linux":
		if info.LibcKind == "musl" {
			return apperrors.New(apperrors.E1004,
				"musl libc is unsupported for upstream FFmpeg builds; Linux glibc >= 2.28 is required").
				WithDetails(map[string]any{
					"requirement": "glibc >= " + MinGlibcVersion,
					"detected":    "musl",
				})
		}
		if info.GlibcVersion != "" && compareDottedVersion(info.GlibcVersion, MinGlibcVersion) < 0 {
			return apperrors.New(apperrors.E1004,
				fmt.Sprintf("Linux glibc %s is unsupported; glibc >= %s is required to match upstream FFmpeg", info.GlibcVersion, MinGlibcVersion)).
				WithDetails(map[string]any{
					"requirement": "glibc >= " + MinGlibcVersion,
					"detected":    "glibc " + info.GlibcVersion,
				})
		}
	case "windows":
		if info.WindowsMajor > 0 && (info.WindowsMajor < MinWindowsMajor || (info.WindowsMajor == MinWindowsMajor && info.WindowsBuild < MinWindowsBuild)) {
			return apperrors.New(apperrors.E1004,
				fmt.Sprintf("Windows %d.%d (build %d) is unsupported; Windows 10 1809 / Windows Server 2019 (build %d) or newer is required",
					info.WindowsMajor, info.WindowsMinor, info.WindowsBuild, MinWindowsBuild)).
				WithDetails(map[string]any{
					"requirement": fmt.Sprintf("Windows >= 10.0.%d (1809 / Server 2019)", MinWindowsBuild),
					"detected":    fmt.Sprintf("Windows %d.%d.%d", info.WindowsMajor, info.WindowsMinor, info.WindowsBuild),
				})
		}
	case "darwin":
		if info.Arch != "" && info.Arch != "arm64" {
			return apperrors.New(apperrors.E1004,
				fmt.Sprintf("macOS %s architecture is unsupported; Apple Silicon (arm64) on macOS %s (Sonoma) or newer is required", info.Arch, MinMacOSVersion)).
				WithDetails(map[string]any{
					"requirement": "darwin/arm64 (Apple Silicon), macOS >= " + MinMacOSVersion,
					"detected":    "darwin/" + info.Arch,
				})
		}
		if info.MacOSVersion != "" && compareDottedVersion(info.MacOSVersion, MinMacOSVersion) < 0 {
			return apperrors.New(apperrors.E1004,
				fmt.Sprintf("macOS %s is unsupported; macOS %s (Sonoma) or newer on Apple Silicon is required", info.MacOSVersion, MinMacOSVersion)).
				WithDetails(map[string]any{
					"requirement": "macOS >= " + MinMacOSVersion + " (Sonoma)",
					"detected":    "macOS " + info.MacOSVersion,
				})
		}
	}
	return nil
}

func probeHostBaseline() BaselineInfo {
	info := BaselineInfo{
		OS:   runtime.GOOS,
		Arch: runtime.GOARCH,
	}
	switch runtime.GOARCH {
	case "amd64":
		info.X64Level = cpuid.CPU.X64Level()
		info.HasAVX = cpuid.CPU.Has(cpuid.AVX) && cpuid.CPU.Has(cpuid.OSXSAVE)
		info.SIMDBaseline = "x86-64-v2+avx"
	case "arm64":
		info.SIMDBaseline = "armv8.0-a+neon"
	}
	probeOSBaseline(&info)
	if err := EvaluateBaseline(info); err != nil {
		info.Supported = false
		info.Reason = err.Error()
	} else {
		info.Supported = true
	}
	return info
}

// compareDottedVersion compares two dotted numeric version strings (e.g.
// "2.28", "2.31", "2.40.1") using golang.org/x/mod/semver.
func compareDottedVersion(a, b string) int {
	va := normalizeSemver(a)
	vb := normalizeSemver(b)
	if va == "" || vb == "" {
		return 0
	}
	return semver.Compare(va, vb)
}

func normalizeSemver(raw string) string {
	s := strings.TrimSpace(strings.TrimPrefix(raw, "v"))
	if s == "" {
		return ""
	}
	// Strip any trailing distro suffix like "2.31-0ubuntu9".
	if idx := strings.IndexAny(s, "-+ "); idx > 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	switch len(parts) {
	case 1:
		s += ".0.0"
	case 2:
		s += ".0"
	default:
		s = strings.Join(parts[:3], ".")
	}
	v := "v" + s
	if !semver.IsValid(v) {
		return ""
	}
	return v
}
