// Package runtimeoptions carries installation-specific opt-in settings
// read by Laravel's Env loader, without exporting secrets to child processes.
package runtimeoptions

import (
	"os"
	"sync"
)

var mu sync.RWMutex
var base = map[string]string{}
var overrides = map[string]string{}

func Configure(values map[string]string) {
	mu.Lock()
	defer mu.Unlock()
	base = clone(values)
	overrides = map[string]string{}
}

// SetOverrides replaces runtime overrides layered on top of the environment
// defaults. An empty map restores pure environment behavior.
func SetOverrides(values map[string]string) {
	mu.Lock()
	defer mu.Unlock()
	overrides = clone(values)
}

func Get(key string) string {
	mu.RLock()
	if v, ok := overrides[key]; ok {
		mu.RUnlock()
		return v
	}
	if v, ok := base[key]; ok {
		mu.RUnlock()
		return v
	}
	mu.RUnlock()
	return os.Getenv(key)
}

func clone(values map[string]string) map[string]string {
	out := make(map[string]string, len(values))
	for k, v := range values {
		out[k] = v
	}
	return out
}
