//go:build windows

package completion

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func readAncestorProcesses() []string {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()

	type procNode struct {
		ppid uint32
		exe  string
	}
	procs := make(map[uint32]procNode, 128)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snapshot, &entry); err != nil {
		return nil
	}
	for {
		procs[entry.ProcessID] = procNode{
			ppid: entry.ParentProcessID,
			exe:  windows.UTF16ToString(entry.ExeFile[:]),
		}
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			break
		}
	}

	const maxHops = 8
	out := make([]string, 0, maxHops)
	pid := uint32(os.Getppid())
	seen := map[uint32]struct{}{}
	for i := 0; i < maxHops && pid > 0; i++ {
		if _, ok := seen[pid]; ok {
			break
		}
		seen[pid] = struct{}{}
		node, ok := procs[pid]
		if !ok {
			break
		}
		if node.exe != "" {
			out = append(out, node.exe)
		}
		if node.ppid == 0 || node.ppid == pid {
			break
		}
		pid = node.ppid
	}
	return out
}
