package netpolicy

import (
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const systemProxyCacheTTL = 5 * time.Second

type systemProxyConfig struct {
	enabled  bool
	server   string
	override string
	httpURL  string
	httpsURL string
	socksURL string
	fetched  time.Time
}

var (
	sysProxyMu    sync.Mutex
	sysProxyCache systemProxyConfig
)

// DetectSystemProxy resolves the OS-configured system proxy for req (Windows
// Internet Settings registry, macOS scutil --proxy, or platform defaults).
// Set OMF_NO_SYSTEM_PROXY=1 to disable automatic OS proxy detection.
func DetectSystemProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	if strings.TrimSpace(os.Getenv("OMF_NO_SYSTEM_PROXY")) == "1" {
		return nil, nil
	}
	host := req.URL.Hostname()
	if host == "" || IsLoopbackHost(host) {
		return nil, nil
	}

	cfg := cachedSystemProxyConfig()
	if !cfg.enabled {
		return nil, nil
	}

	if cfg.override != "" {
		noProxy := ConvertWindowsProxyOverride(cfg.override)
		if bypassNoProxy(host, effectivePort(req.URL), noProxy) {
			return nil, nil
		}
		// "<local>" in Windows ProxyOverride bypasses single-label hostnames.
		if hasLocalBypass(cfg.override) && !strings.Contains(host, ".") {
			return nil, nil
		}
	}

	raw := selectSystemProxyForScheme(req.URL.Scheme, cfg)
	if raw == "" {
		return nil, nil
	}
	parsed, err := ValidateProxyURL(raw)
	if err != nil {
		// Ignore malformed OS proxy entries rather than breaking direct traffic.
		return nil, nil
	}
	return parsed, nil
}

func cachedSystemProxyConfig() systemProxyConfig {
	sysProxyMu.Lock()
	defer sysProxyMu.Unlock()
	if !sysProxyCache.fetched.IsZero() && time.Since(sysProxyCache.fetched) < systemProxyCacheTTL {
		return sysProxyCache
	}
	cfg := loadPlatformSystemProxy()
	cfg.fetched = time.Now()
	sysProxyCache = cfg
	return cfg
}

func selectSystemProxyForScheme(scheme string, cfg systemProxyConfig) string {
	lower := strings.ToLower(strings.TrimSpace(scheme))
	if cfg.server != "" {
		return ParseWindowsProxyServer(lower, cfg.server)
	}
	switch lower {
	case "https":
		if cfg.httpsURL != "" {
			return cfg.httpsURL
		}
		if cfg.httpURL != "" {
			return cfg.httpURL
		}
		return cfg.socksURL
	case "http":
		if cfg.httpURL != "" {
			return cfg.httpURL
		}
		return cfg.socksURL
	default:
		if cfg.socksURL != "" {
			return cfg.socksURL
		}
		if cfg.httpsURL != "" {
			return cfg.httpsURL
		}
		return cfg.httpURL
	}
}

// ParseWindowsProxyServer parses Windows Internet Settings ProxyServer strings,
// which may be either a single "host:port" (applied to all schemes) or
// semicolon-separated per-scheme entries like "http=127.0.0.1:7890;https=127.0.0.1:7890;socks=127.0.0.1:7891".
func ParseWindowsProxyServer(scheme, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if !strings.Contains(trimmed, "=") {
		if !strings.Contains(trimmed, "://") {
			return "http://" + trimmed
		}
		return trimmed
	}

	byScheme := make(map[string]string)
	for entry := range strings.SplitSeq(trimmed, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(entry), "=")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		if key == "" || val == "" {
			continue
		}
		byScheme[key] = val
	}

	normalize := func(key, val string) string {
		if strings.Contains(val, "://") {
			return val
		}
		if key == "socks" || key == "socks5" {
			return "socks5://" + val
		}
		return "http://" + val
	}

	if v, ok := byScheme[scheme]; ok {
		return normalize(scheme, v)
	}
	if scheme == "https" {
		if v, ok := byScheme["http"]; ok {
			return normalize("http", v)
		}
	}
	if v, ok := byScheme["socks"]; ok {
		return normalize("socks", v)
	}
	if v, ok := byScheme["socks5"]; ok {
		return normalize("socks5", v)
	}
	return ""
}

// ConvertWindowsProxyOverride converts semicolon-separated OS proxy bypass
// rules into comma-separated NO_PROXY format understood by bypassNoProxy.
func ConvertWindowsProxyOverride(override string) string {
	var parts []string
	for entry := range strings.SplitSeq(override, ";") {
		item := strings.TrimSpace(entry)
		if item == "" || strings.EqualFold(item, "<local>") {
			continue
		}
		parts = append(parts, item)
	}
	return strings.Join(parts, ",")
}

func hasLocalBypass(override string) bool {
	for entry := range strings.SplitSeq(override, ";") {
		if strings.EqualFold(strings.TrimSpace(entry), "<local>") {
			return true
		}
	}
	return false
}
