// Package logger installs the slog handler of the application. Every record goes to the console
// (level colorized), to a daily rotating od-YYYY-MM-DD.log file kept for 14 days (one JSON object
// per line) and, once SetDatabase was called, to the public.log table.
package logger

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const maxLogFileAgeDays = 14

// Execer is the part of the database the log sink needs
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (int64, error)
}

var (
	fileMutex       sync.Mutex
	currentLogFile  *os.File
	currentFileDate string

	databaseMutex sync.RWMutex // held for reading while sending to the queue, so it is never closed under a sender
	databaseQueue chan logRow  // nil: the records are not written to the database
	databaseDone  chan struct{}
)

const (
	databaseQueueSize = 1000
	databaseDrainTime = 5 * time.Second
)

type logRow struct {
	at      time.Time
	level   string
	message string
}

// minLevel is info, or debug when LOG_LEVEL=debug (e.g. the per-node automation decisions)
var minLevel = slog.LevelInfo

// Setup makes the handler of this package the default slog logger
func Setup() {
	if strings.EqualFold(os.Getenv("LOG_LEVEL"), "debug") {
		minLevel = slog.LevelDebug
	}
	slog.SetDefault(slog.New(&handler{}))
}

// SetDatabase starts writing the records to the public.log table. nil stops it, after waiting a
// moment for the records still in the queue.
func SetDatabase(execer Execer) {
	databaseMutex.Lock()
	queue, done := databaseQueue, databaseDone
	databaseQueue = nil
	if execer != nil {
		databaseQueue, databaseDone = make(chan logRow, databaseQueueSize), make(chan struct{})
		go writeToDatabase(execer, databaseQueue, databaseDone)
	}
	databaseMutex.Unlock()

	if queue == nil {
		return
	}
	close(queue)
	select {
	case <-done:
	case <-time.After(databaseDrainTime):
		fmt.Fprintln(os.Stderr, "[logger] gave up saving the last logs to the database")
	}
}

type handler struct {
	attrs []slog.Attr
}

// Enabled implements slog.Handler
func (h *handler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= minLevel
}

// Handle implements slog.Handler
func (h *handler) Handle(_ context.Context, record slog.Record) error {
	level := strings.ToLower(record.Level.String())
	message := h.format(record)

	fmt.Println(colorize(level) + ": " + message)
	writeToFile(level, message, record.Time)

	databaseMutex.RLock()
	defer databaseMutex.RUnlock()
	if databaseQueue == nil {
		return nil
	}
	select {
	case databaseQueue <- logRow{at: record.Time, level: level, message: message}:
	default: // the database is down or too slow; the console and the file have the record
		fmt.Fprintln(os.Stderr, "[logger] queue full, a log was not saved to the database")
	}
	return nil
}

// WithAttrs implements slog.Handler
func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &handler{attrs: append(slices.Clone(h.attrs), attrs...)}
}

// WithGroup is accepted but the groups are flattened: the log table has one message column
func (h *handler) WithGroup(string) slog.Handler {
	return h
}

// format renders "[Package - File][Method] - message key=value key=value"
func (h *handler) format(record slog.Record) string {
	var builder strings.Builder
	builder.WriteString(source(record.PC))
	builder.WriteString(record.Message)
	write := func(attr slog.Attr) bool {
		builder.WriteString(" ")
		builder.WriteString(attr.Key)
		builder.WriteString("=")
		builder.WriteString(attr.Value.String())
		return true
	}
	for _, attr := range h.attrs {
		write(attr)
	}
	record.Attrs(write)
	return builder.String()
}

// source turns the caller slog recorded into "[Package - File][Method] - ",
// e.g. internal/managers/devices.go (*DevicesManager).Start -> "[Managers - Devices][Start] - "
func source(pc uintptr) string {
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	if frame.File == "" {
		return ""
	}
	pkg := camel(path.Base(path.Dir(filepath.ToSlash(frame.File))))
	file := camel(strings.TrimSuffix(path.Base(filepath.ToSlash(frame.File)), ".go"))
	return "[" + pkg + " - " + file + "][" + method(frame.Function) + "] - "
}

// method keeps the function or method name: "od/internal/managers.(*DevicesManager).Start.func1" -> "Start"
func method(function string) string {
	parts := strings.Split(function[strings.LastIndex(function, "/")+1:], ".")
	name := parts[len(parts)-1]
	for _, part := range parts[1:] {
		// skip the receiver "(*Type)", closures "func1" and nested closure numbers "1"
		if strings.HasPrefix(part, "(") || strings.HasPrefix(part, "func") || strings.Trim(part, "0123456789") == "" {
			continue
		}
		name = part
	}
	return name
}

// camel turns "weather_ipma" into "WeatherIpma"
func camel(name string) string {
	words := strings.Split(name, "_")
	for i, word := range words {
		if word != "" {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return strings.Join(words, "")
}

func colorize(level string) string {
	switch level {
	case "error":
		return "\033[31m" + level + "\033[39m"
	case "warn":
		return "\033[33m" + level + "\033[39m"
	case "info":
		return "\033[32m" + level + "\033[39m"
	default:
		return level
	}
}

func writeToFile(level string, message string, at time.Time) {
	fileMutex.Lock()
	defer fileMutex.Unlock()

	timestamp := at.UTC().Format("2006-01-02T15:04:05.000Z")
	today := timestamp[:10]
	if currentLogFile == nil || currentFileDate != today {
		rotateLogFile(today)
	}
	if currentLogFile == nil {
		return
	}
	line, _ := json.Marshal(map[string]string{"level": level, "message": message, "timestamp": timestamp})
	currentLogFile.Write(append(line, '\n'))
}

func rotateLogFile(today string) {
	if currentLogFile != nil {
		currentLogFile.Close()
		currentLogFile = nil
	}
	file, err := os.OpenFile("od-"+today+".log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[logger] failed to open log file: "+err.Error())
		return
	}
	currentLogFile = file
	currentFileDate = today
	deleteOldLogFiles()
}

func deleteOldLogFiles() {
	oldestAllowed := time.Now().AddDate(0, 0, -maxLogFileAgeDays)
	logFiles, _ := filepath.Glob("od-*.log")
	for _, logFile := range logFiles {
		dateText := strings.TrimSuffix(strings.TrimPrefix(logFile, "od-"), ".log")
		fileDate, err := time.Parse("2006-01-02", dateText)
		if err == nil && fileDate.Before(oldestAllowed) {
			os.Remove(logFile)
		}
	}
}

// writeToDatabase saves the records one after the other until the queue is closed
func writeToDatabase(execer Execer, queue <-chan logRow, done chan<- struct{}) {
	defer close(done)
	for row := range queue {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if _, err := execer.Exec(ctx, "INSERT INTO log (date, level, message) VALUES ($1::timestamptz, $2, $3)", row.at, row.level, row.message); err != nil {
			// Straight to stderr: logging this through slog would try the database again
			fmt.Fprintln(os.Stderr, "[logger] failed to save log to database: "+err.Error())
		}
		cancel()
	}
}
