//go:build windows

package switcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestJunctionTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Fatalf("mklink: %v\n%s", err, out)
	}

	got, err := junctionTarget(link)
	if err != nil {
		t.Fatal(err)
	}
	if !samePath(got, target) {
		t.Fatalf("junctionTarget = %q, want %q", got, target)
	}

	raw, err := readReparsePoint(link)
	if err != nil {
		t.Fatal(err)
	}
	if !samePath(raw, target) {
		t.Fatalf("readReparsePoint = %q, want %q", raw, target)
	}
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
