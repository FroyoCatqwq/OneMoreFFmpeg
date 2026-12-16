//go:build !windows

package output

func isPlatformBrokenPipe(error) bool {
	return false
}
