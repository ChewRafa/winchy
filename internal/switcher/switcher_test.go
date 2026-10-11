package switcher

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeLinkPath(t *testing.T) {
	cases := map[string]string{
		`C:\foo\bar`:           `C:\foo\bar`,
		`\??\C:\foo\bar`:       `C:\foo\bar`,
		`\??\UNC\server\share`: `\\server\share`,
		`\??\Volume{abc}\`:     `\\?\Volume{abc}\`,
		`\??\other`:            `other`,
	}
	for in, want := range cases {
		if got := normalizeLinkPath(in); got != want {
			t.Errorf("normalizeLinkPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVersionsCache(t *testing.T) {
	Invalidate()
	t.Cleanup(Invalidate)

	root := t.TempDir()
	old := filepath.Join(root, "php", "php-8.3.1")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	first, err := Versions(nil, root, "php")
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 {
		t.Fatalf("versions = %v", first)
	}

	next := filepath.Join(root, "php", "php-8.4.0")
	if err := os.MkdirAll(next, 0o755); err != nil {
		t.Fatal(err)
	}
	cached, err := Versions(nil, root, "php")
	if err != nil {
		t.Fatal(err)
	}
	if len(cached) != 1 {
		t.Fatalf("expected cached scan, got %v", cached)
	}

	Invalidate()
	fresh, err := Versions(nil, root, "php")
	if err != nil {
		t.Fatal(err)
	}
	if len(fresh) != 2 {
		t.Fatalf("expected both versions after invalidate, got %v", fresh)
	}
	if filepath.Base(fresh[0]) != "php-8.4.0" {
		t.Fatalf("newest first, got %v", fresh)
	}
}
