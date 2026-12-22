package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"app/bootstrap"
	"app/services/workerguard"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// runGuardedQueueWorker runs queue:work with a shared one-worker-per-queue
// lease. Multiple workers on the same conversation queue can reserve jobs out
// of order and exhaust retries against the earlier-turn guard, so production
// intentionally permits one active worker per queue.
func runGuardedQueueWorker() int {
	app, err := laravel.New(bootstrap.Options())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	ctx := context.Background()
	lease, err := workerguard.Acquire(app.Context(ctx), os.Args[2:], 8*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		_ = app.Close()
		return 1
	}
	go func() {
		<-lease.Lost()
		fmt.Fprintln(os.Stderr, "queue worker lease lost; exiting worker")
		os.Exit(1)
	}()
	runErr := app.Run(ctx)
	lease.Release()
	_ = app.Close()
	if runErr != nil {
		code := 1
		if exit, ok := errors.AsType[*console.ExitError](runErr); ok {
			code, runErr = exit.Code, exit.Err
		}
		if runErr != nil {
			fmt.Fprintln(os.Stderr, runErr.Error())
		}
		return code
	}
	return 0
}
