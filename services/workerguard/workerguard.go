// Package workerguard enforces one active queue:work process per queue on the
// shared cache store. A short-lived renewable lease prevents two workers from
// reserving jobs for the same queue while allowing a replacement worker to
// take over after an abrupt process exit.
package workerguard

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/queue"
)

const (
	leaseTTL     = 6 * time.Second
	refreshEvery = 2 * time.Second
	retryEvery   = 250 * time.Millisecond
)

// Lease holds the active worker locks until Release is called.
type Lease struct {
	mu        sync.Once
	ctx       context.Context
	locks     []*cache.AtomicLock
	names     []string
	stop      chan struct{}
	done      chan struct{}
	lost      chan struct{}
	closeOnce sync.Once
}

// Lost is closed if the lease is definitively lost to another owner.
func (l *Lease) Lost() <-chan struct{} { return l.lost }

// Release stops renewal and frees every queue lock held by the lease.
func (l *Lease) Release() {
	l.mu.Do(func() {
		close(l.stop)
		<-l.done
		releaseCtx := context.WithoutCancel(l.ctx)
		for _, lock := range l.locks {
			_, _ = lock.Release(releaseCtx)
		}
	})
}

// Acquire locks every queue that a queue:work command would process. It waits
// up to wait for a crashed worker's lease to expire, then fails rather than
// allowing a second worker to run the same queue concurrently.
func Acquire(ctx context.Context, args []string, wait time.Duration) (*Lease, error) {
	if wait < 0 {
		wait = 0
	}
	connection, queues := targets(ctx, args)
	deadline := time.Now().Add(wait)
	baseCtx := context.WithoutCancel(ctx)

	for {
		locks := make([]*cache.AtomicLock, 0, len(queues))
		names := make([]string, 0, len(queues))
		conflict := ""
		for _, name := range queues {
			lock := cache.Lock("chichi:worker:"+connection+":"+name, leaseTTL)
			ok, err := lock.Acquire(baseCtx)
			if err != nil {
				releaseAll(baseCtx, locks)
				return nil, errors.New("queue worker lease unavailable; check CACHE_STORE and database connectivity")
			}
			if !ok {
				conflict = name
				break
			}
			locks = append(locks, lock)
			names = append(names, name)
		}
		if conflict == "" {
			lease := &Lease{
				ctx: baseCtx, locks: locks, names: names,
				stop: make(chan struct{}), done: make(chan struct{}), lost: make(chan struct{}),
			}
			go lease.refresh()
			return lease, nil
		}
		releaseAll(baseCtx, locks)
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("another queue worker is already running for %s:%s", connection, conflict)
		}
		timer := time.NewTimer(retryEvery)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func releaseAll(ctx context.Context, locks []*cache.AtomicLock) {
	for _, lock := range locks {
		_, _ = lock.Release(ctx)
	}
}

func (l *Lease) refresh() {
	defer close(l.done)
	ticker := time.NewTicker(refreshEvery)
	defer ticker.Stop()
	for {
		select {
		case <-l.stop:
			return
		case <-ticker.C:
			for _, lock := range l.locks {
				ok, err := lock.Refresh(l.ctx)
				if err == nil && !ok {
					l.closeOnce.Do(func() { close(l.lost) })
					return
				}
			}
		}
	}
}

func targets(ctx context.Context, args []string) (string, []string) {
	q := queue.From(ctx)
	connection := q.DefaultConnection()
	queueArg := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--queue":
			if i+1 < len(args) {
				queueArg = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--queue="):
			queueArg = strings.TrimPrefix(arg, "--queue=")
		case arg == "--sleep" || arg == "--concurrency" || arg == "--max-jobs" || arg == "--max-time" || arg == "--backoff":
			i++
		case strings.HasPrefix(arg, "-"):
			// Boolean flags and global options consume no following value.
		default:
			connection = arg
		}
	}
	own, ok := q.QueueOf(connection)
	if !ok || own == "" {
		own = "default"
	}
	if queueArg == "" {
		return connection, []string{own}
	}
	seen := map[string]bool{}
	queues := make([]string, 0, 2)
	for _, name := range strings.Split(queueArg, ",") {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		queues = append(queues, name)
	}
	if len(queues) == 0 {
		return connection, []string{own}
	}
	return connection, queues
}
