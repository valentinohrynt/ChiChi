package gateways

import (
	"net"
	"net/url"
	"strings"

	"app/services/runtimeoptions"
)

// containerModeEnabled reports whether ChiChi explicitly runs inside a
// container. Native launches never rewrite stored gateway addresses.
func containerModeEnabled() bool {
	value := strings.ToLower(strings.TrimSpace(runtimeoptions.Get("CHICHI_CONTAINER_MODE")))
	return value == "true" || value == "1"
}

// rewriteLoopbackForContainer keeps one stored gateway configuration usable in
// both native and Docker deployments. Loopback REST endpoints live on the
// Windows/Linux host and are reachable from a container through Docker's host
// gateway alias.
func rewriteLoopbackForContainer(raw string) string {
	if !containerModeEnabled() {
		return raw
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return raw
	}
	host := u.Hostname()
	if host != "localhost" && host != "::1" && !strings.HasPrefix(host, "127.") {
		return raw
	}
	const target = "host.docker.internal"
	if port := u.Port(); port != "" {
		u.Host = net.JoinHostPort(target, port)
	} else {
		u.Host = target
	}
	return u.String()
}

// RemoteURL returns the base URL used for outbound gateway HTTP requests.
func (c Connection) RemoteURL() string {
	return strings.TrimRight(rewriteLoopbackForContainer(c.URL), "/")
}
