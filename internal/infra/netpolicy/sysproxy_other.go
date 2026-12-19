//go:build !windows && !darwin

package netpolicy

func loadPlatformSystemProxy() systemProxyConfig {
	return systemProxyConfig{}
}
