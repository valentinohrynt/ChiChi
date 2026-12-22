package main

import (
	"testing"

	"go.laravel.com/config"
)

func TestWebhookGateConfigFromEnv(t *testing.T) {
	t.Run("disabled without listen address", func(t *testing.T) {
		env := config.NewEnv(map[string]string{"SERVER_HOST": "127.0.0.2", "SERVER_PORT": "8081"})
		_, enabled, err := webhookGateConfigFromEnv(env)
		if err != nil || enabled {
			t.Fatalf("enabled=%v err=%v", enabled, err)
		}
	})
	t.Run("derives loopback upstream from server host and port", func(t *testing.T) {
		env := config.NewEnv(map[string]string{
			"SERVER_HOST":                  "127.0.0.2",
			"SERVER_PORT":                  "8081",
			"CHICHI_WEBHOOK_GATE_LISTEN":   "127.0.0.1:8082",
			"CHICHI_WEBHOOK_GATE_UPSTREAM": "",
			"CHICHI_WEBHOOK_GATE_HOST":     "",
		})
		cfg, enabled, err := webhookGateConfigFromEnv(env)
		if err != nil || !enabled {
			t.Fatalf("enabled=%v err=%v", enabled, err)
		}
		if cfg.Listen != "127.0.0.1:8082" || cfg.Upstream != "http://127.0.0.2:8081" || cfg.Host != "host.docker.internal" {
			t.Fatalf("unexpected config: %#v", cfg)
		}
	})
	t.Run("rejects non-loopback listen", func(t *testing.T) {
		env := config.NewEnv(map[string]string{
			"CHICHI_WEBHOOK_GATE_LISTEN": "0.0.0.0:8082",
		})
		_, enabled, err := webhookGateConfigFromEnv(env)
		if !enabled || err == nil {
			t.Fatalf("enabled=%v err=%v", enabled, err)
		}
	})
	t.Run("allows wildcard listen only in container mode", func(t *testing.T) {
		env := config.NewEnv(map[string]string{
			"CHICHI_CONTAINER_MODE":        "true",
			"CHICHI_WEBHOOK_GATE_LISTEN":   "0.0.0.0:8082",
			"CHICHI_WEBHOOK_GATE_UPSTREAM": "http://127.0.0.1:8081",
		})
		cfg, enabled, err := webhookGateConfigFromEnv(env)
		if err != nil || !enabled || !cfg.AllowWildcard {
			t.Fatalf("enabled=%v err=%v cfg=%#v", enabled, err, cfg)
		}
	})
	t.Run("rejects non-loopback upstream", func(t *testing.T) {
		env := config.NewEnv(map[string]string{
			"CHICHI_WEBHOOK_GATE_LISTEN":   "127.0.0.1:8082",
			"CHICHI_WEBHOOK_GATE_UPSTREAM": "http://192.168.1.9:8081",
		})
		_, enabled, err := webhookGateConfigFromEnv(env)
		if !enabled || err == nil {
			t.Fatalf("enabled=%v err=%v", enabled, err)
		}
	})
}
