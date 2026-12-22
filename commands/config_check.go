package commands

import (
	"context"
	"flag"
	"fmt"

	"app/services"
	"app/services/configcheck"
	"go.laravel.com/config"
	"go.laravel.com/console"
)

type ConfigCheck struct {
	skipDatabase bool
}

func (*ConfigCheck) Name() string { return "chichi:config-check" }
func (*ConfigCheck) Description() string {
	return "Validate production configuration, dependencies, and database migration state without printing secrets"
}
func (c *ConfigCheck) Flags(f *flag.FlagSet) {
	f.BoolVar(&c.skipDatabase, "skip-database", false, "Skip database connectivity and migration checks")
}
func (c *ConfigCheck) Run(ctx context.Context, out *console.Console) error {
	report := configcheck.Validate(ctx, config.From(ctx), services.From(ctx), configcheck.Options{CheckDatabase: !c.skipDatabase})
	for _, finding := range report.Findings {
		if finding.Severity == configcheck.Error {
			out.Errorf("%s: %s", finding.Code, finding.Message)
		} else {
			out.Warnf("%s: %s", finding.Code, finding.Message)
		}
	}
	if report.Fatal() {
		return fmt.Errorf("configuration validation failed: %d error(s), %d warning(s)", report.Errors(), report.Warnings())
	}
	if report.Warnings() > 0 {
		out.Successf("Configuration is valid with %d warning(s).", report.Warnings())
		return nil
	}
	out.Successf("Configuration is valid.")
	return nil
}
