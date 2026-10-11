package services

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestImageMatches(t *testing.T) {
	if !imageMatches("httpd.exe", "") {
		t.Fatal("empty expected image should match")
	}
	if !imageMatches("HTTPD.EXE", "httpd.exe") {
		t.Fatal("match should be case-insensitive")
	}
	if imageMatches("nginx.exe", "httpd.exe") {
		t.Fatal("different images should not match")
	}
}

func TestPartial(t *testing.T) {
	if Partial(nil) != nil {
		t.Fatal("nil error")
	}
	if Partial(fmt.Errorf("boom")) != nil {
		t.Fatal("plain error is a hard failure")
	}
	err := &partial{issues: []error{fmt.Errorf("a"), fmt.Errorf("b")}}
	got := Partial(err)
	if len(got) != 2 || err.Error() != "a; b" {
		t.Fatalf("got %v %q", got, err.Error())
	}
	wrapped := fmt.Errorf("wrapped: %w", err)
	if len(Partial(wrapped)) != 2 {
		t.Fatal("wrapped partial should unwrap")
	}
	if !errors.Is(wrapped, err) && Partial(wrapped) == nil {
		t.Fatal("expected partial issues")
	}
}

func TestPIDAliveSelf(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("process image query is Windows-only")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image := filepath.Base(exe)
	if !pidAlive(os.Getpid(), image) {
		t.Fatal("current process should look alive")
	}
	if pidAlive(os.Getpid(), "definitely-not-the-image.exe") {
		t.Fatal("image mismatch should not count as alive")
	}
	if pidAlive(0, image) {
		t.Fatal("pid 0 should not be alive")
	}
}
