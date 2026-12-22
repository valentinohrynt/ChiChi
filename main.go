package main

import (
	"fmt"
	"os"
	laravel "go.laravel.com"
	"app/bootstrap"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "workspace" {
		if err := workspaceCommand(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := prepareRuntime(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(os.Args) > 1 && os.Args[1] == "init" {
		if err := initRuntime(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if preflightNeeded(os.Args[1:]) {
		if err := productionPreflight(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "start" {
		if err := supervise(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "queue:work" {
		os.Exit(runGuardedQueueWorker())
	}
	if len(os.Args) > 1 && os.Args[1] == "webhook:gate" {
		os.Exit(runWebhookGate())
	}
	laravel.Run(bootstrap.Options())
}
