package logging

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
)

// DefaultFile is the JSONL log that the server and the TUI write and cmd/logs
// reads, relative to the directory the program starts in.
const DefaultFile = ".logs/edda.jsonl"

// openedFile is the absolute path of the file the last Setup opened.
var openedFile atomic.Pointer[string]

// FilePath returns the absolute path of the JSONL log, to show to a person: the
// file the last Setup opened, or before any Setup, DefaultFile under the current
// directory.
func FilePath() string {
	if path := openedFile.Load(); path != nil {
		return *path
	}
	if path, err := filepath.Abs(DefaultFile); err == nil {
		return path
	}
	return DefaultFile
}

// SetupResult holds the outputs of a successful Setup call.
type SetupResult struct {
	RingBuffer   *RingBuffer
	BridgeWriter io.Writer
	Cleanup      func()

	console *consoleWriter
}

// SetConsole turns the stderr copy of log records on or off. A full-screen
// terminal UI turns it off while it runs, because those writes paint over it.
// Records still reach the ring buffer and the JSONL file.
func (r *SetupResult) SetConsole(enabled bool) {
	r.console.muted.Store(!enabled)
}

// Setup initializes the unified logging stack: ring buffer for TUI consumption,
// JSONL file for CLI streaming, and stderr human-readable output. It sets
// slog.Default to the new handler and returns a BridgeWriter suitable for
// charmbracelet/log.
func Setup(logPath string, minLevel slog.Leveler) (*SetupResult, error) {
	if logPath == "" {
		return nil, errors.New("logging: logPath must not be empty")
	}

	// Resolved once, so that a later change of directory does not change the
	// path that FilePath reports.
	logPath, err := filepath.Abs(logPath)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Dir(logPath), 0755); err != nil {
		return nil, err
	}

	file, err := openPrivate(logPath)
	if err != nil {
		return nil, err
	}
	openedFile.Store(&logPath)

	buf := NewRingBuffer(2048)

	console := &consoleWriter{w: os.Stderr}

	handler := NewHandler(HandlerOptions{
		MinLevel:   minLevel,
		RingBuffer: buf,
		Stderr:     console,
		File:       file,
	})

	logger := slog.New(handler)
	slog.SetDefault(logger)

	bridgeWriter := NewBridgeWriter(logger.WithGroup("app"))

	return &SetupResult{
		RingBuffer:   buf,
		BridgeWriter: bridgeWriter,
		Cleanup:      func() { file.Close() },
		console:      console,
	}, nil
}

// openPrivate opens path for appending, readable by its owner only: the log
// holds SQL and error details. The mode given to OpenFile applies only to a new
// file, so an existing file with a wider mode is tightened.
func openPrivate(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&^0600 != 0 {
		err = file.Chmod(0600)
	}
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("logging: make %s private: %w", path, err)
	}
	return file, nil
}
