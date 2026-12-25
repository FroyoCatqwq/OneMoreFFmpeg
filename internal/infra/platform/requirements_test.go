package platform

import (
	"strings"
	"testing"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

func TestEvaluateBaseline(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		info    BaselineInfo
		wantErr string
	}{
		{
			name: "linux amd64 v2+avx glibc 2.28 accepted",
			info: BaselineInfo{OS: "linux", Arch: "amd64", X64Level: 2, HasAVX: true, LibcKind: "glibc", GlibcVersion: "2.28"},
		},
		{
			name: "linux amd64 v3+avx glibc 2.39 accepted",
			info: BaselineInfo{OS: "linux", Arch: "amd64", X64Level: 3, HasAVX: true, LibcKind: "glibc", GlibcVersion: "2.39"},
		},
		{
			name:    "linux amd64 v2 without AVX rejected",
			info:    BaselineInfo{OS: "linux", Arch: "amd64", X64Level: 2, HasAVX: false, LibcKind: "glibc", GlibcVersion: "2.39"},
			wantErr: "x86-64-v2 + AVX",
		},
		{
			name:    "linux amd64 v1 rejected",
			info:    BaselineInfo{OS: "linux", Arch: "amd64", X64Level: 1, HasAVX: false, LibcKind: "glibc", GlibcVersion: "2.39"},
			wantErr: "x86-64-v2",
		},
		{
			name:    "linux glibc 2.27 rejected",
			info:    BaselineInfo{OS: "linux", Arch: "amd64", X64Level: 2, HasAVX: true, LibcKind: "glibc", GlibcVersion: "2.27"},
			wantErr: "glibc >= 2.28",
		},
		{
			name:    "linux musl rejected",
			info:    BaselineInfo{OS: "linux", Arch: "amd64", X64Level: 2, HasAVX: true, LibcKind: "musl"},
			wantErr: "musl",
		},
		{
			name: "windows 10 1809 build 17763 accepted",
			info: BaselineInfo{OS: "windows", Arch: "amd64", X64Level: 2, HasAVX: true, WindowsMajor: 10, WindowsMinor: 0, WindowsBuild: 17763},
		},
		{
			name: "windows 11 build 26100 accepted",
			info: BaselineInfo{OS: "windows", Arch: "amd64", X64Level: 3, HasAVX: true, WindowsMajor: 10, WindowsMinor: 0, WindowsBuild: 26100},
		},
		{
			name:    "windows 10 1803 build 17134 rejected",
			info:    BaselineInfo{OS: "windows", Arch: "amd64", X64Level: 2, HasAVX: true, WindowsMajor: 10, WindowsMinor: 0, WindowsBuild: 17134},
			wantErr: "17763",
		},
		{
			name:    "windows 7 rejected",
			info:    BaselineInfo{OS: "windows", Arch: "amd64", X64Level: 2, HasAVX: true, WindowsMajor: 6, WindowsMinor: 1, WindowsBuild: 7601},
			wantErr: "17763",
		},
		{
			name:    "i386 rejected",
			info:    BaselineInfo{OS: "linux", Arch: "386"},
			wantErr: "i386",
		},
		{
			name: "linux arm64 glibc 2.31 accepted",
			info: BaselineInfo{OS: "linux", Arch: "arm64", LibcKind: "glibc", GlibcVersion: "2.31"},
		},
		{
			name:    "linux arm64 glibc 2.27 rejected",
			info:    BaselineInfo{OS: "linux", Arch: "arm64", LibcKind: "glibc", GlibcVersion: "2.27"},
			wantErr: "glibc >= 2.28",
		},
		{
			name: "macos 14.0 sonoma arm64 accepted",
			info: BaselineInfo{OS: "darwin", Arch: "arm64", MacOSVersion: "14.0"},
		},
		{
			name: "macos 15.3 sequoia arm64 accepted",
			info: BaselineInfo{OS: "darwin", Arch: "arm64", MacOSVersion: "15.3.1"},
		},
		{
			name:    "macos 13.6 ventura arm64 rejected",
			info:    BaselineInfo{OS: "darwin", Arch: "arm64", MacOSVersion: "13.6.9"},
			wantErr: "macOS 14.0 (Sonoma)",
		},
		{
			name:    "macos amd64 intel rejected",
			info:    BaselineInfo{OS: "darwin", Arch: "amd64", MacOSVersion: "14.5"},
			wantErr: "Apple Silicon (arm64)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := EvaluateBaseline(tc.info)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("expected nil error, got %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			typed, ok := apperrors.As(err)
			if !ok || typed.Code != apperrors.E1004 {
				t.Fatalf("expected OMF-E1004, got %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestRuntimeBaselinePassesOnCurrentHost(t *testing.T) {
	if err := CheckRuntimeBaseline(); err != nil {
		t.Fatalf("current host failed runtime baseline check: %v", err)
	}
}
