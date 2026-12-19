//go:build windows

package netpolicy

import (
	"golang.org/x/sys/windows/registry"
)

const internetSettingsKeyPath = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

func loadPlatformSystemProxy() systemProxyConfig {
	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return systemProxyConfig{}
	}
	defer func() { _ = key.Close() }()

	enabled, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return systemProxyConfig{}
	}
	server, _, err := key.GetStringValue("ProxyServer")
	if err != nil || server == "" {
		return systemProxyConfig{}
	}
	override, _, _ := key.GetStringValue("ProxyOverride")
	return systemProxyConfig{
		enabled:  true,
		server:   server,
		override: override,
	}
}
