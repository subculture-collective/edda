package logging

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetup_CreatesDirectory(t *testing.T) {
	original := slog.Default()
	t.Cleanup(func() { slog.SetDefault(original) })

	dir := filepath.Join(t.TempDir(), "sub", "deep")
	logPath := filepath.Join(dir, "game.jsonl")

	result, err := Setup(logPath, slog.LevelDebug)
	if err != nil {
		t.Fatalf("Setup error: %v", err)
	}
	t.Cleanup(result.Cleanup)

	if result.RingBuffer == nil {
		t.Fatal("RingBuffer is nil")
	}

	if _, err := os.Stat(logPath); err != nil {
		t.Fatalf("JSONL file not created: %v", err)
	}
}

func TestSetup_EmptyPath(t *testing.T) {
	_, err := Setup("", slog.LevelInfo)
	if err == nil {
		t.Fatal("Setup with empty path should return error")
	}
}

func TestSetup_WritesJSONL(t *testing.T) {
	original := slog.Default()
	t.Cleanup(func() { slog.SetDefault(original) })

	logPath := filepath.Join(t.TempDir(), "game.jsonl")

	result, err := Setup(logPath, slog.LevelDebug)
	if err != nil {
		t.Fatalf("Setup error: %v", err)
	}
	t.Cleanup(result.Cleanup)

	slog.Info("hello from test", "key1", "val1")

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile error: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, "hello from test") {
		t.Errorf("JSONL file missing logged message, got: %s", content)
	}
}

func TestSetup_Cleanup(t *testing.T) {
	original := slog.Default()
	t.Cleanup(func() { slog.SetDefault(original) })

	logPath := filepath.Join(t.TempDir(), "game.jsonl")

	result, err := Setup(logPath, slog.LevelInfo)
	if err != nil {
		t.Fatalf("Setup error: %v", err)
	}

	// Should not panic.
	result.Cleanup()
}

func TestSetup_LogFileIsPrivate(t *testing.T) {
	original := slog.Default()
	t.Cleanup(func() { slog.SetDefault(original) })

	for name, existing := range map[string]os.FileMode{"new": 0, "world readable": 0644, "read only for others": 0604} {
		t.Run(name, func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "game.jsonl")
			if existing != 0 {
				if err := os.WriteFile(logPath, []byte("old\n"), existing); err != nil {
					t.Fatal(err)
				}
				// The umask can narrow the mode given to WriteFile.
				if err := os.Chmod(logPath, existing); err != nil {
					t.Fatal(err)
				}
			}
			result, err := Setup(logPath, slog.LevelDebug)
			if err != nil {
				t.Fatalf("Setup error: %v", err)
			}
			t.Cleanup(result.Cleanup)

			info, err := os.Stat(logPath)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != 0600 {
				t.Errorf("mode = %o, want 600", got)
			}
		})
	}
}

// The path shown to a person stays the opened file after a change of directory.
func TestFilePath_IsTheOpenedFile(t *testing.T) {
	original := slog.Default()
	t.Cleanup(func() { slog.SetDefault(original) })

	start := t.TempDir()
	t.Chdir(start)
	// The working directory may be reached through a symlink.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	result, err := Setup(DefaultFile, slog.LevelDebug)
	if err != nil {
		t.Fatalf("Setup error: %v", err)
	}
	t.Cleanup(result.Cleanup)
	t.Chdir(t.TempDir())

	if got, want := FilePath(), filepath.Join(wd, DefaultFile); got != want {
		t.Errorf("FilePath() = %q, want %q", got, want)
	}
}
