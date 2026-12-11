//go:build windows

package api

import (
	"net/http"
	"net/url"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// systemProxy follows the environment proxy when one is set, else the proxy
// configured in Windows' Internet Settings. Go's ProxyFromEnvironment reads
// only the environment, so the registry lookup is what makes "跟随系统"
// mean the same thing it does in browsers.
func systemProxy(req *http.Request) (*url.URL, error) {
	if proxyEnvSet() {
		return http.ProxyFromEnvironment(req)
	}
	raw, override := windowsProxySettings()
	if raw == "" {
		return nil, nil
	}
	if bypassesProxy(req.URL.Hostname(), override) {
		return nil, nil
	}
	raw = proxyForScheme(raw, req.URL.Scheme)
	if raw == "" {
		return nil, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, nil
	}
	return u, nil
}

func proxyEnvSet() bool {
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		if strings.TrimSpace(os.Getenv(name)) != "" {
			return true
		}
	}
	return false
}

// windowsProxySettings reads ProxyEnable, ProxyServer and ProxyOverride.
func windowsProxySettings() (server, override string) {
	key, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return "", ""
	}
	defer key.Close()
	enabled, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return "", ""
	}
	server, _, _ = key.GetStringValue("ProxyServer")
	override, _, _ = key.GetStringValue("ProxyOverride")
	return strings.TrimSpace(server), override
}

// proxyForScheme picks the entry for a scheme from "http=a;https=b" or
// returns the single address.
func proxyForScheme(server, scheme string) string {
	if !strings.Contains(server, "=") {
		return server
	}
	fallback := ""
	for _, entry := range strings.Split(server, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		name, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		name = strings.TrimSpace(strings.ToLower(name))
		value = strings.TrimSpace(value)
		if name == strings.ToLower(scheme) {
			return value
		}
		if name == "http" && fallback == "" {
			fallback = value
		}
	}
	return fallback
}

// bypassesProxy implements the common ProxyOverride forms: exact hosts,
// domain suffixes, wildcards and <local>.
func bypassesProxy(host, override string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" {
		return false
	}
	for _, pattern := range strings.Split(override, ";") {
		pattern = strings.ToLower(strings.TrimSpace(pattern))
		if pattern == "" {
			continue
		}
		if pattern == "<local>" {
			if !strings.Contains(host, ".") {
				return true
			}
			continue
		}
		pattern = strings.TrimPrefix(pattern, "*")
		pattern = strings.TrimPrefix(pattern, ".")
		if host == pattern || strings.HasSuffix(host, "."+pattern) {
			return true
		}
	}
	return false
}
