package switcher

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"winchy/internal/hide"
)

// Versions returns candidate install dirs for a tool, newest first.
// A tool dir lives under <root>\bin\<tool>\<version-dir>.
func Versions(cfgBin map[string]string, binRoot, tool string) ([]string, error) {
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
func Current(cfgBin map[string]string, binRoot, tool string) string {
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
	out, err := hide.Command("cmd", "/c", "dir", "/AL", filepath.Dir(link)).CombinedOutput()
	if err != nil {
		return "", err
	}
	base := filepath.Base(link)
	for _, line := range strings.Split(string(out), "\n") {
		if i := strings.Index(line, base); i >= 0 {
			if j := strings.Index(line[i:], "["); j >= 0 {
				t := line[i+j+1:]
				if k := strings.LastIndex(t, "]"); k >= 0 {
					return strings.TrimSpace(t[:k]), nil
				}
			}
		}
	}
	return "", errors.New("junction target not found")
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
