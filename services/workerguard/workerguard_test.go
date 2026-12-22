package workerguard_test

import (
	"strings"
	"testing"
	"time"

	"app/services/workerguard"
	"app/tests"

	"go.laravel.com/laraveltest"
)

func TestWorkerLeaseAllowsOneActiveWorkerPerQueue(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CACHE_STORE":      "memory",
		"QUEUE_CONNECTION": "database",
		"DB_QUEUE":         "chatbot",
	}))
	ctx := client.Context()

	lease, err := workerguard.Acquire(ctx, []string{"--queue=chatbot"}, 0)
	if err != nil {
		t.Fatalf("first worker lease: %v", err)
	}
	t.Cleanup(lease.Release)

	if _, err := workerguard.Acquire(ctx, []string{"--sleep", "3", "--queue=chatbot"}, 80*time.Millisecond); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("duplicate chatbot worker lease accepted: %v", err)
	}
	other, err := workerguard.Acquire(ctx, []string{"--queue=catalog"}, 0)
	if err != nil {
		t.Fatalf("distinct queue worker blocked: %v", err)
	}
	other.Release()

	if _, err := workerguard.Acquire(ctx, []string{"--queue=chatbot,alerts"}, 80*time.Millisecond); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("overlapping multi-queue worker lease accepted: %v", err)
	}

	lease.Release()
	reacquired, err := workerguard.Acquire(ctx, []string{"--queue=chatbot"}, 0)
	if err != nil {
		t.Fatalf("released worker lease not reusable: %v", err)
	}
	reacquired.Release()
}
