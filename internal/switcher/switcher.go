package switcher

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"winchy/internal/hide"
)

const cacheTTL = 30 * time.Second

type cacheKey struct {
	kind string
	tool string
	root string
	pin  string
}

type cacheEntry struct {
	at       time.Time
	versions []string
	err      error
	current  string
}

var (
	cacheMu sync.Mutex
	cache   = map[cacheKey]cacheEntry{}
)

// Invalidate drops cached tool locations. Call after switching versions or
// when a scan must see directories that appeared since the last lookup.
func Invalidate() {
	cacheMu.Lock()
	cache = map[cacheKey]cacheEntry{}
	cacheMu.Unlock()
}

func pinOf(cfgBin map[string]string, tool string) string {
	if cfgBin == nil {
		return ""
	}
	return cfgBin[tool]
}

func clone(s []string) []string {
	if s == nil {
		return nil
	}
	return append([]string(nil), s...)
}

// Versions returns candidate install dirs for a tool, newest first.
// A tool dir lives under <root>\bin\<tool>\<version-dir>.
// Results are cached for a short time; Invalidate drops the cache.
func Versions(cfgBin map[string]string, binRoot, tool string) ([]string, error) {
	key := cacheKey{kind: "versions", tool: tool, root: binRoot, pin: pinOf(cfgBin, tool)}
	cacheMu.Lock()
	if e, ok := cache[key]; ok && time.Since(e.at) < cacheTTL {
		v, err := clone(e.versions), e.err
		cacheMu.Unlock()
		return v, err
	}
	cacheMu.Unlock()

	v, err := scanVersions(cfgBin, binRoot, tool)
	cacheMu.Lock()
	cache[key] = cacheEntry{at: time.Now(), versions: clone(v), err: err}
	cacheMu.Unlock()
	return clone(v), err
}

func scanVersions(cfgBin map[string]string, binRoot, tool string) ([]string, error) {
	if p, ok := cfgBin[tool]; ok {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return []string{p}, nil
		}
	}
	base := filepath.Join(binRoot, tool)
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	var dirs []string
	var cur string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			if strings.EqualFold(name, "_current") {
				if t, err := os.Readlink(filepath.Join(base, name)); err == nil {
					cur = t
				} else if t2, err2 := junctionTarget(filepath.Join(base, name)); err2 == nil {
					cur = t2
				}
				continue
			}
			lower := strings.ToLower(name)
			if tool == "composer" || tool == "git" || tool == "cmder" || tool == "notepad++" ||
				tool == "heidisql" || tool == "cronical" {
				continue // support tools without version dirs
			}
			if tool == "nodejs" && !strings.HasPrefix(lower, "node") {
				continue
			}
			if tool == "apache" && !strings.HasPrefix(lower, "httpd") {
				continue
			}
			if tool == "nginx" && !strings.HasPrefix(lower, "nginx") {
				continue
			}
			if tool == "php" && !strings.HasPrefix(lower, "php") {
				continue
			}
			if tool == "mysql" && !strings.Contains(lower, "mysql") {
				continue
			}
			if tool == "python" && !strings.HasPrefix(lower, "python") {
				continue
			}
			dirs = append(dirs, filepath.Join(base, name))
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return versionLess(dirs[j], dirs[i]) })
	if cur != "" {
		out := []string{cur}
		for _, d := range dirs {
			if d != cur {
				out = append(out, d)
			}
		}
		return out, nil
	}
	return dirs, nil
}

// Current returns the active dir for a tool: _current junction if present,
// otherwise the newest detected version. Empty string if none.
// Results are cached for a short time; Invalidate drops the cache.
func Current(cfgBin map[string]string, binRoot, tool string) string {
	key := cacheKey{kind: "current", tool: tool, root: binRoot, pin: pinOf(cfgBin, tool)}
	cacheMu.Lock()
	if e, ok := cache[key]; ok && time.Since(e.at) < cacheTTL {
		cur := e.current
		cacheMu.Unlock()
		return cur
	}
	cacheMu.Unlock()

	cur := resolveCurrent(cfgBin, binRoot, tool)
	cacheMu.Lock()
	cache[key] = cacheEntry{at: time.Now(), current: cur}
	cacheMu.Unlock()
	return cur
}

func resolveCurrent(cfgBin map[string]string, binRoot, tool string) string {
	if p, ok := cfgBin[tool]; ok {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	j := filepath.Join(binRoot, tool, "_current")
	if st, err := os.Stat(j); err == nil && st.IsDir() {
		if t, err := junctionTarget(j); err == nil {
			return t
		}
		return j
	}
	v, err := Versions(cfgBin, binRoot, tool)
	if err != nil || len(v) == 0 {
		return ""
	}
	return v[0]
}

// Use points the _current junction at dir.
func Use(binRoot, tool, dir string) error {
	defer Invalidate()
	j := filepath.Join(binRoot, tool, "_current")
	if _, err := os.Lstat(j); err == nil {
		if err := os.Remove(j); err != nil {
			return err
		}
	}
	return makeJunction(j, dir)
}

func makeJunction(link, target string) error {
	out, err := hide.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		return errors.New(string(out))
	}
	return nil
}

func junctionTarget(link string) (string, error) {
	if t, err := os.Readlink(link); err == nil && t != "" {
		return filepath.Clean(t), nil
	}
	t, err := readReparsePoint(link)
	if err != nil {
		return "", err
	}
	return filepath.Clean(t), nil
}

// normalizeLinkPath turns a Windows NT junction target into a DOS path.
// \??\C:\foo\bar becomes C:\foo\bar, and \??\UNC\server\share becomes \\server\share.
func normalizeLinkPath(path string) string {
	const prefix = `\??\`
	if !strings.HasPrefix(path, prefix) {
		return path
	}
	s := path[len(prefix):]
	if len(s) >= 2 && s[1] == ':' {
		return s
	}
	if strings.HasPrefix(s, `UNC\`) {
		return `\\` + s[len(`UNC\`):]
	}
	if strings.HasPrefix(s, `Volume{`) {
		return `\\?\` + s
	}
	return s
}

func versionLess(a, b string) bool {
	return compareVersion(a, b) < 0
}

// compareVersion extracts numeric tokens from path base names and compares.
func compareVersion(a, b string) int {
	as := nums(filepath.Base(a))
	bs := nums(filepath.Base(b))
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] != bs[i] {
			if as[i] < bs[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(as) < len(bs):
		return -1
	case len(as) > len(bs):
		return 1
	}
	return strings.Compare(a, b)
}

func nums(s string) []int {
	var out []int
	cur := ""
	for _, r := range s {
		if r >= '0' && r <= '9' {
			cur += string(r)
		} else if cur != "" {
			n, _ := strconv.Atoi(cur)
			out = append(out, n)
			cur = ""
		}
	}
	if cur != "" {
		n, _ := strconv.Atoi(cur)
		out = append(out, n)
	}
	return out
}
