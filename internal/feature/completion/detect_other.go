//go:build !linux && !windows

package completion

func readAncestorProcesses() []string {
	return nil
}
