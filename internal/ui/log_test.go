package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"winchy/internal/config"
)

func TestLogfTimestamp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "winchy.log")
	cfg.Store(&config.Config{LogFile: path})
	t.Cleanup(func() { cfg.Store(nil) })

	logf("hello %s", "world")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if !strings.Contains(got, "hello world") {
		t.Fatal(got)
	}
	if len(got) < len("2006-01-02 15:04:05 hello world\n") {
		t.Fatalf("expected a timestamp prefix, got %q", got)
	}
}
