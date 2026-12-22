package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"app/services"
	"app/services/configcheck"
	"go.laravel.com/config"
)

func preflightNeeded(args []string) bool {
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "start", "queue:work", "schedule:work":
		return true
	}
	return false
}

// productionPreflight fails production server/worker startup before any
// listener or worker begins when critical configuration is unsafe. Local and
// staging development remains unchanged.
func productionPreflight() error {
	root := config.Root()
	if base := strings.TrimSpace(os.Getenv("APP_BASE_PATH")); base != "" {
		if abs, err := filepath.Abs(base); err == nil {
			if _, err := os.Stat(filepath.Join(abs, ".env")); err == nil {
				root = abs
			}
		}
	}
	env := config.ReadEnv(root)
	cfg := config.FromEnv(env)
	if err := env.Err(); err != nil {
		return err
	}
	if cfg.App.Env != config.Production {
		return nil
	}
	svc := services.New(env, nil)
	report := configcheck.ValidateConfig(cfg, &svc, true)
	if !report.Fatal() {
		return nil
	}
	var out strings.Builder
	out.WriteString("production configuration check failed")
	for _, finding := range report.Findings {
		if finding.Severity == configcheck.Error {
			out.WriteString("\n- ")
			out.WriteString(finding.Code)
			out.WriteString(": ")
			out.WriteString(finding.Message)
		}
	}
	return errors.New(out.String())
}
