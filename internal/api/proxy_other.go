//go:build !windows

package api

import "net/http"

// systemProxy follows the proxy environment variables on Linux and macOS.
var systemProxy = http.ProxyFromEnvironment
