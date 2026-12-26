package notifier

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Job represents a single asynchronous background task (DB log + Telegram alert).
type Job func(ctx context.Context)

// WorkerPool runs async jobs using a fixed number of goroutines to prevent goroutine leaks.
type WorkerPool struct {
	jobs   chan Job
	wg     sync.WaitGroup
	logger *slog.Logger
	closed bool
	mu     sync.RWMutex
}

// NewWorkerPool spawns `workers` background goroutines reading from a buffered channel.
func NewWorkerPool(workers, queueSize int, logger *slog.Logger) *WorkerPool {
	wp := &WorkerPool{
		jobs:   make(chan Job, queueSize),
		logger: logger,
	}

	for range workers {
		wp.wg.Add(1)
		go wp.run()
	}

	return wp
}

func (wp *WorkerPool) run() {
	defer wp.wg.Done()
	for job := range wp.jobs {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		func() {
			defer cancel()
			defer func() {
				if r := recover(); r != nil {
					wp.logger.Error("async worker recovered from panic", slog.Any("panic", r))
				}
			}()
			job(ctx)
		}()
	}
}

// Submit enqueues a job without blocking the HTTP response. If the queue is full, it drops the job and logs a warning.
func (wp *WorkerPool) Submit(job Job) {
	wp.mu.RLock()
	defer wp.mu.RUnlock()

	if wp.closed {
		return
	}

	select {
	case wp.jobs <- job:
	default:
		wp.logger.Warn("async worker queue full, dropping background job")
	}
}

// Shutdown closes the job queue and waits for all in-flight jobs to complete (up to ctx deadline).
func (wp *WorkerPool) Shutdown(ctx context.Context) {
	wp.mu.Lock()
	if !wp.closed {
		wp.closed = true
		close(wp.jobs)
	}
	wp.mu.Unlock()

	done := make(chan struct{})
	go func() {
		wp.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		wp.logger.Warn("worker pool shutdown timed out with jobs still running")
	}
}
