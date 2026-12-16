//go:build windows

package platform

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func probeOSBaseline(info *BaselineInfo) {
	major, minor, build := windows.RtlGetNtVersionNumbers()
	// RtlGetNtVersionNumbers stores build number in the low 16 bits.
	build &= 0xFFFF
	info.WindowsMajor = major
	info.WindowsMinor = minor
	info.WindowsBuild = build
	info.Requirement = fmt.Sprintf("Windows >= 10.0.%d (1809 / Server 2019)", MinWindowsBuild)
	info.Detected = fmt.Sprintf("Windows %d.%d.%d", major, minor, build)
}
