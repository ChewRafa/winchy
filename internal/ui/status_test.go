package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"winchy/internal/config"
)

func TestFormatStatus(t *testing.T) {
	if got := formatStatus("Creating shop (laravel)...", "old error", "Apache running"); got != "Creating shop (laravel)..." {
		t.Fatal(got)
	}
	if got := formatStatus("", "apache failed", "Apache running"); got != "apache failed" {
		t.Fatal(got)
	}
	if got := formatStatus("", "", "MySQL running"); got != "MySQL running" {
		t.Fatal(got)
	}
	if got := formatStatus("", "", ""); got != "All stopped" {
		t.Fatal(got)
	}
}

func TestFormatRunning(t *testing.T) {
	if got := formatRunning(nil); got != "All stopped" {
		t.Fatal(got)
	}
	if got := formatRunning([]string{"Apache", "MySQL"}); got != "Apache, MySQL running" {
		t.Fatal(got)
	}
}

func TestSitePortAndURL(t *testing.T) {
	if sitePort(true, true, 80, 8082) != 80 {
		t.Fatal("apache should win when both are up")
	}
	if sitePort(false, true, 80, 8082) != 8082 {
		t.Fatal("nginx port when apache is down")
	}
	if sitePort(false, false, 8080, 8082) != 8080 {
		t.Fatal("apache port when nothing is running")
	}
	if got := formatSiteURL("blog", ".test", 80); got != "http://blog.test" {
		t.Fatal(got)
	}
	if got := formatSiteURL("blog", ".test", 8080); got != "http://blog.test:8080" {
		t.Fatal(got)
	}
}

func TestSiteSlots(t *testing.T) {
	sites := []string{"a", "b", "c"}
	shown, extra := siteSlots(sites, 3)
	if extra != 0 || len(shown) != 3 {
		t.Fatalf("shown %v extra %d", shown, extra)
	}
	shown, extra = siteSlots(sites, 2)
	if extra != 2 || len(shown) != 1 || shown[0] != "a" {
		t.Fatalf("shown %v extra %d", shown, extra)
	}
}

func TestSiteURLStopped(t *testing.T) {
	c := &config.Config{
		HostSuffix: ".test",
		Tmp:        t.TempDir(),
		Ports:      map[string]int{"apache": 8080, "nginx": 8082},
	}
	if got := SiteURL(c, "blog"); got != "http://blog.test:8080" {
		t.Fatal(got)
	}
}

func TestSiteURLNginxProcess(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("pid check is Windows-only")
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(dir, "nginx.pid")
	body := fmt.Sprintf("%d|%s", os.Getpid(), filepath.Base(exe))
	if err := os.WriteFile(pidFile, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &config.Config{
		HostSuffix: ".local",
		Tmp:        dir,
		Ports:      map[string]int{"apache": 80, "nginx": 8082},
	}
	if got := SiteURL(c, "shop"); got != "http://shop.local:8082" {
		t.Fatal(got)
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("abcdef", 10); got != "abcdef" {
		t.Fatal(got)
	}
	if got := truncate("abcdef", 5); got != "ab..." {
		t.Fatal(got)
	}
}
