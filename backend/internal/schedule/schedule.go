// Package schedule runs functions on cron expressions. Expressions have 5 fields
// (minute hour day month weekday) or 6 when the first one is seconds; times are local (see TZ).
package schedule

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

// Job is a function running on a schedule. A run that is still going when the next one is due makes
// that one skipped, and a panic is logged instead of stopping the process.
type Job struct {
	cron    *cron.Cron
	entry   cron.EntryID
	ctx     context.Context // given to every run; Cancel ends it
	cancel  context.CancelFunc
	running sync.Mutex // held during a run
}

// stopTimeout is how long Stop waits for a run that does not notice its context has ended
const stopTimeout = 5 * time.Second

var parser = cron.NewParser(cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// New starts running the function on the given cron expression
func New(expression string, run func(ctx context.Context)) (*Job, error) {
	timing, err := parser.Parse(expression)
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression %q: %w", expression, err)
	}
	return start(timing, run), nil
}

func start(timing cron.Schedule, run func(ctx context.Context)) *Job {
	job := &Job{}
	job.ctx, job.cancel = context.WithCancel(context.Background())
	// Recover is the inner one: SkipIfStillRunning never runs again after a panic goes through it
	job.cron = cron.New(cron.WithChain(cron.SkipIfStillRunning(cronLogger{}), cron.Recover(cronLogger{})))
	job.entry = job.cron.Schedule(timing, cron.FuncJob(func() {
		job.running.Lock()
		defer job.running.Unlock()
		if job.ctx.Err() == nil {
			run(job.ctx)
		}
	}))
	job.cron.Start()
	return job
}

// Run runs the function now, unless it is already running or the job was cancelled
func (job *Job) Run() {
	job.cron.Entry(job.entry).WrappedJob.Run()
}

// Cancel stops the job and ends the context of a run that is going, without waiting for it. Safe to
// call on a nil job.
func (job *Job) Cancel() {
	if job == nil {
		return
	}
	job.cron.Stop()
	job.cancel()
}

// Stop is Cancel, and waits a moment for the run that is going. The caller must not hold a lock that
// the run needs.
func (job *Job) Stop() {
	if job == nil {
		return
	}
	job.Cancel()
	ended := make(chan struct{})
	go func() {
		job.running.Lock()
		defer job.running.Unlock()
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(stopTimeout):
		slog.Warn("schedule: a job is still running after it was stopped")
	}
}

// Validate checks a cron expression without scheduling it
func Validate(expression string) error {
	if _, err := parser.Parse(expression); err != nil {
		return fmt.Errorf("invalid cron expression %q: %w", expression, err)
	}
	return nil
}

// nextFunc is a cron schedule computed by a function; a zero time means no next run
type nextFunc func(time.Time) time.Time

// Next implements cron.Schedule
func (next nextFunc) Next(after time.Time) time.Time {
	return next(after)
}

// NewFunc starts running the function at the times returned by next (for times that change
// every day, like sunrise)
func NewFunc(next func(after time.Time) time.Time, run func(ctx context.Context)) *Job {
	return start(nextFunc(next), run)
}

// cronLogger sends what the job wrappers report (skipped runs and panics) to slog
type cronLogger struct{}

func (cronLogger) Info(message string, keysAndValues ...any) {
	slog.Debug("schedule: "+message, keysAndValues...)
}

func (cronLogger) Error(err error, message string, keysAndValues ...any) {
	slog.Error("schedule: "+message, append(keysAndValues, "err", err)...)
}
