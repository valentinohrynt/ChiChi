package gateways

import (
	"testing"

	"app/services/runtimeoptions"
)

func TestRemoteURLNativeAndContainerModes(t *testing.T) {
	t.Cleanup(func() { runtimeoptions.SetOverrides(nil) })
	runtimeoptions.SetOverrides(map[string]string{"CHICHI_CONTAINER_MODE": "false"})
	native := Connection{Type: "gowa", URL: "http://127.0.0.1:3000"}
	if got := native.RemoteURL(); got != "http://127.0.0.1:3000" {
		t.Fatalf("native URL changed: %q", got)
	}
	runtimeoptions.SetOverrides(map[string]string{"CHICHI_CONTAINER_MODE": "true"})
	if got := native.RemoteURL(); got != "http://host.docker.internal:3000" {
		t.Fatalf("container loopback URL = %q", got)
	}
	for _, tc := range []struct{ input, want string }{
		{"http://localhost:18743/base/", "http://host.docker.internal:18743/base"},
		{"http://127.0.0.2:8081", "http://host.docker.internal:8081"},
		{"https://api.example.com:8443", "https://api.example.com:8443"},
		{"", ""},
	} {
		connection := Connection{URL: tc.input}
		if got := connection.RemoteURL(); got != tc.want {
			t.Errorf("RemoteURL(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
