// Package scaffold creates new projects in the www root.
package scaffold

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"winchy/internal/config"
	"winchy/internal/hide"
	"winchy/internal/switcher"
)

func validName(name string) error {
	if name == "" {
		return fmt.Errorf("empty project name")
	}
	if name == "." || name == ".." {
		return fmt.Errorf("invalid project name %q", name)
	}
	for _, r := range name {
		if r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' {
			return fmt.Errorf("invalid project name %q", name)
		}
	}
	if strings.Contains(name, "..") {
		return fmt.Errorf("invalid project name %q", name)
	}
	return nil
}

func destExistsNonEmpty(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	return len(entries) > 0
}

func Blank(c *config.Config, name string) error {
	if err := validName(name); err != nil {
		return err
	}
	dir := filepath.Join(c.WWW, name)
	if _, err := os.Stat(filepath.Join(dir, "index.php")); err == nil {
		return fmt.Errorf("%s already contains an index.php", dir)
	}
	if destExistsNonEmpty(dir) {
		return fmt.Errorf("%s already exists and is not empty", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	idx := filepath.Join(dir, "index.php")
	if _, err := os.Stat(idx); err == nil {
		return fmt.Errorf("%s already contains an index.php", dir)
	}
	return os.WriteFile(idx, []byte(`<?php
phpinfo();
`), 0o644)
}

func Laravel(c *config.Config, name string) error {
	if err := validName(name); err != nil {
		return err
	}
	php := switcher.Current(c.Bin, c.BinRoot(), "php")
	if php == "" {
		return fmt.Errorf("no PHP installation found")
	}
	phar := findComposer(filepath.Join(c.BinRoot(), "composer"))
	if phar == "" {
		return fmt.Errorf("composer.phar not found under %s", filepath.Join(c.BinRoot(), "composer"))
	}
	dest := filepath.Join(c.WWW, name)
	preExisted := destExistsNonEmpty(dest)
	if _, err := os.Stat(filepath.Join(dest, "artisan")); err == nil {
		return fmt.Errorf("%s already looks like a Laravel app", dest)
	}
	if preExisted {
		// Refuse to run create-project into a non-empty dir: composer would
		// fail anyway and we must not delete user data on failure.
		return fmt.Errorf("%s already exists and is not empty", dest)
	}
	cmd := hide.Command(filepath.Join(php, "php.exe"), phar, "create-project", "laravel/laravel", name, "--no-interaction")
	cmd.Dir = c.WWW
	out, err := cmd.CombinedOutput()
	if err != nil {
		if !preExisted {
			os.RemoveAll(dest)
		}
		return fmt.Errorf("composer failed: %s", tail(string(out)))
	}
	return nil
}

func WordPress(c *config.Config, name string) error {
	if err := validName(name); err != nil {
		return err
	}
	dir := filepath.Join(c.WWW, name)
	if destExistsNonEmpty(dir) {
		return fmt.Errorf("%s already exists and is not empty", dir)
	}
	// Unique temp files per invocation so concurrent scaffolds don't clash
	// and a failed run never corrupts another run's download/extract.
	tmpZipFile, err := os.CreateTemp(os.TempDir(), "winchy-wordpress-*.zip")
	if err != nil {
		return err
	}
	tmpZip := tmpZipFile.Name()
	tmpZipFile.Close()
	defer os.Remove(tmpZip)
	extractDir, err := os.MkdirTemp(c.Tmp, "wordpress-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(extractDir)
	resp, err := http.Get("https://wordpress.org/latest.zip")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(tmpZip)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, resp.Body)
	f.Close()
	if err != nil {
		return err
	}
	if err := unzip(tmpZip, extractDir); err != nil {
		return err
	}
	src := filepath.Join(extractDir, "wordpress")
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("unexpected archive layout")
	}
	if destExistsNonEmpty(dir) {
		return fmt.Errorf("%s already exists and is not empty", dir)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dir); err != nil {
		// cross-device rename fallback: copy
		if cerr := copyDir(src, dir); cerr != nil {
			return cerr
		}
	}
	return nil
}

func findComposer(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if strings.EqualFold(e.Name(), "composer.phar") {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

func unzip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		target := filepath.Join(dest, f.Name)
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) {
			continue
		}
		if f.FileInfo().IsDir() {
			os.MkdirAll(target, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(target), 0o755)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, f.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		io.Copy(w, rc)
		w.Close()
		rc.Close()
	}
	return nil
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		t := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		os.MkdirAll(filepath.Dir(t), 0o755)
		out, err := os.OpenFile(t, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

func tail(s string) string {
	s = strings.TrimSpace(s)
	lines := strings.Split(s, "\n")
	if len(lines) > 8 {
		lines = lines[len(lines)-8:]
	}
	return strings.Join(lines, "\n")
}
