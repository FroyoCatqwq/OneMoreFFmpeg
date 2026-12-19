//go:build darwin

package netpolicy

import (
	"context"
	"net"
	"os/exec"
	"strings"
	"time"
)

func loadPlatformSystemProxy() systemProxyConfig {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "scutil", "--proxy").Output()
	if err != nil {
		return systemProxyConfig{}
	}
	kv := make(map[string]string)
	var exceptions []string
	inExceptions := false
	for line := range strings.SplitSeq(string(out), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "ExceptionsList") && strings.Contains(trimmed, "{") {
			inExceptions = true
			continue
		}
		if inExceptions {
			if trimmed == "}" {
				inExceptions = false
				continue
			}
			if _, val, ok := strings.Cut(trimmed, ":"); ok {
				if v := strings.TrimSpace(val); v != "" {
					exceptions = append(exceptions, v)
				}
			}
			continue
		}
		if k, v, ok := strings.Cut(trimmed, ":"); ok {
			kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}

	var cfg systemProxyConfig
	if kv["HTTPEnable"] == "1" && kv["HTTPProxy"] != "" && kv["HTTPPort"] != "" {
		cfg.httpURL = "http://" + net.JoinHostPort(kv["HTTPProxy"], kv["HTTPPort"])
		cfg.enabled = true
	}
	if kv["HTTPSEnable"] == "1" && kv["HTTPSProxy"] != "" && kv["HTTPSPort"] != "" {
		cfg.httpsURL = "http://" + net.JoinHostPort(kv["HTTPSProxy"], kv["HTTPSPort"])
		cfg.enabled = true
	}
	if kv["SOCKSEnable"] == "1" && kv["SOCKSProxy"] != "" && kv["SOCKSPort"] != "" {
		cfg.socksURL = "socks5://" + net.JoinHostPort(kv["SOCKSProxy"], kv["SOCKSPort"])
		cfg.enabled = true
	}
	cfg.override = strings.Join(exceptions, ";")
	return cfg
}
