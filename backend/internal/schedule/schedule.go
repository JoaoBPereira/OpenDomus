// Package schedule runs functions on cron expressions. Expressions have 5 fields
// (minute hour day month weekday) or 6 when the first one is seconds; times are local (see TZ).
package schedule

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
)

// Job is a function running on a schedule. A run that is still going when the next one is due makes
// that one skipped, and a panic is logged instead of stopping the process.
type Job struct {
	cron  *cron.Cron
	entry cron.EntryID
}

var parser = cron.NewParser(cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// New starts running the function on the given cron expression
func New(expression string, run func()) (*Job, error) {
	timing, err := parser.Parse(expression)
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression %q: %w", expression, err)
	}
	return start(timing, run), nil
}

func start(timing cron.Schedule, run func()) *Job {
	// Recover is the inner one: SkipIfStillRunning never runs again after a panic goes through it
	jobCron := cron.New(cron.WithChain(cron.SkipIfStillRunning(cronLogger{}), cron.Recover(cronLogger{})))
	entry := jobCron.Schedule(timing, cron.FuncJob(run))
	jobCron.Start()
	return &Job{cron: jobCron, entry: entry}
}

// Run runs the function now, unless it is already running
func (job *Job) Run() {
	job.cron.Entry(job.entry).WrappedJob.Run()
}

// Cancel stops the job. Safe to call on a nil job.
func (job *Job) Cancel() {
	if job == nil {
		return
	}
	job.cron.Stop()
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
func NewFunc(next func(after time.Time) time.Time, run func()) *Job {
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
