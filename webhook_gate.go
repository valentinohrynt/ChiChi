package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"app/services/webhookgate"
	"go.laravel.com/config"
)

func runtimeEnv() (*config.Env, error) {
	root := config.Root()
	if base := strings.TrimSpace(os.Getenv("APP_BASE_PATH")); base != "" {
		if abs, err := filepath.Abs(base); err == nil {
			if _, err := os.Stat(filepath.Join(abs, ".env")); err == nil {
				root = abs
			}
		}
	}
	env := config.ReadEnv(root)
	if err := env.Err(); err != nil {
		return nil, err
	}
	return env, nil
}

func webhookGateConfigFromEnv(env *config.Env) (webhookgate.Config, bool, error) {
	listen := strings.TrimSpace(env.String("CHICHI_WEBHOOK_GATE_LISTEN", ""))
	if listen == "" {
		return webhookgate.Config{}, false, nil
	}
	upstream := strings.TrimSpace(env.String("CHICHI_WEBHOOK_GATE_UPSTREAM", ""))
	if upstream == "" {
		host := strings.TrimSpace(env.String("SERVER_HOST", "127.0.0.1"))
		port := strings.TrimSpace(env.String("SERVER_PORT", "8081"))
		upstream = "http://" + net.JoinHostPort(host, port)
	}
	cfg := webhookgate.Config{
		Listen:        listen,
		Upstream:      upstream,
		Host:          strings.TrimSpace(env.String("CHICHI_WEBHOOK_GATE_HOST", "host.docker.internal")),
		AllowWildcard: strings.EqualFold(strings.TrimSpace(env.String("CHICHI_CONTAINER_MODE", "false")), "true"),
	}
	if err := cfg.Validate(); err != nil {
		return cfg, true, err
	}
	return cfg, true, nil
}

func webhookGateEnabled() bool {
	env, err := runtimeEnv()
	if err != nil {
		return false
	}
	return strings.TrimSpace(env.String("CHICHI_WEBHOOK_GATE_LISTEN", "")) != ""
}

func runWebhookGate() int {
	env, err := runtimeEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, "webhook gate:", err)
		return 1
	}
	cfg, enabled, err := webhookGateConfigFromEnv(env)
	if err != nil {
		fmt.Fprintln(os.Stderr, "webhook gate:", err)
		return 1
	}
	if !enabled {
		fmt.Fprintln(os.Stderr, "webhook gate: CHICHI_WEBHOOK_GATE_LISTEN is not configured")
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = webhookgate.Run(ctx, cfg, func(addr net.Addr, host string) {
		fmt.Printf("Webhook gate listening on http://%s (accepted host: %s)\n", addr.String(), host)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "webhook gate:", err)
		return 1
	}
	return 0
}
