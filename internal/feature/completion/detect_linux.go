//go:build linux

package completion

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func readAncestorProcesses() []string {
	const maxHops = 8
	out := make([]string, 0, maxHops)
	pid := os.Getppid()
	seen := map[int]struct{}{}
	for i := 0; i < maxHops && pid > 1; i++ {
		if _, ok := seen[pid]; ok {
			break
		}
		seen[pid] = struct{}{}
		name, ppid := readProcEntry(pid)
		if name != "" {
			out = append(out, name)
		}
		if ppid <= 1 || ppid == pid {
			break
		}
		pid = ppid
	}
	return out
}

func readProcEntry(pid int) (name string, ppid int) {
	if exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid)); err == nil && exe != "" {
		name = filepath.Base(exe)
	}
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return name, 0
	}
	for line := range strings.SplitSeq(string(status), "\n") {
		if name == "" && strings.HasPrefix(line, "Name:") {
			name = strings.TrimSpace(strings.TrimPrefix(line, "Name:"))
		}
		if strings.HasPrefix(line, "PPid:") {
			raw := strings.TrimSpace(strings.TrimPrefix(line, "PPid:"))
			if parsed, convErr := strconv.Atoi(raw); convErr == nil {
				ppid = parsed
			}
		}
	}
	return name, ppid
}
