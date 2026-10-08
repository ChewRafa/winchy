// Package config loads and saves winchy.ini.
package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	ExeDir     string
	Root       string // portable binaries root (bin\ layout)
	WWW        string
	Etc        string // generated configs dir
	Tmp        string // pid files dir
	LogFile    string
	HostSuffix string
	Bin        map[string]string // per-tool path overrides
	Ports      map[string]int

	path string
}

func ExePath() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return exe
}

func Load() (*Config, error) {
	exe := ExePath()
	dir := filepath.Dir(exe)
	c := &Config{
		ExeDir:     dir,
		HostSuffix: ".test",
		Bin:        map[string]string{},
		Ports: map[string]int{
			"apache":    80,
			"nginx":     8082,
			"php-cgi":   9100,
			"mysql":     3306,
			"redis":     6379,
			"memcached": 11211,
			"mailpit":   8025,
			"smtp":      1025,
		},
	}
	c.Root = dir
	c.WWW = filepath.Join(c.Root, "www")
	c.Etc = filepath.Join(dir, "etc")
	c.Tmp = filepath.Join(dir, "tmp")
	c.LogFile = filepath.Join(dir, "winchy.log")

	c.path = filepath.Join(dir, "winchy.ini")
	// Auto-migrate from DevDeck-era files: if winchy.ini is missing but a
	// sibling devdeck.ini exists, copy it over once so existing users keep
	// their settings. Same for the log file (best-effort, history only).
	if _, err := os.Stat(c.path); os.IsNotExist(err) {
		if old, err := os.ReadFile(filepath.Join(dir, "devdeck.ini")); err == nil {
			_ = os.WriteFile(c.path, old, 0o644)
		}
	}
	if _, err := os.Stat(c.LogFile); os.IsNotExist(err) {
		if old, err := os.ReadFile(filepath.Join(dir, "devdeck.log")); err == nil {
			_ = os.WriteFile(c.LogFile, old, 0o644)
		}
	}
	if _, err := os.Stat(c.path); err == nil {
		if err := c.readFile(); err != nil {
			return c, err
		}
	} else {
		c.Save()
	}
	for _, d := range []string{c.Etc, c.Tmp} {
		os.MkdirAll(d, 0o755)
	}
	return c, nil
}

func (c *Config) Path() string { return c.path }

func (c *Config) readFile() error {
	f, err := os.Open(c.path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch k {
		case "root":
			c.Root = v
		case "www":
			c.WWW = v
		case "etc":
			c.Etc = v
		case "tmp":
			c.Tmp = v
		case "suffix":
			c.HostSuffix = v
		case "bin.apache":
			c.Bin["apache"] = v
		case "bin.nginx":
			c.Bin["nginx"] = v
		case "bin.php":
			c.Bin["php"] = v
		case "bin.mysql":
			c.Bin["mysql"] = v
		case "bin.nodejs":
			c.Bin["nodejs"] = v
		case "bin.redis":
			c.Bin["redis"] = v
		case "bin.mailpit":
			c.Bin["mailpit"] = v
		case "bin.memcached":
			c.Bin["memcached"] = v
		default:
			if strings.HasPrefix(k, "port.") {
				var n int
				fmt.Sscanf(v, "%d", &n)
				if n > 0 {
					c.Ports[strings.TrimPrefix(k, "port.")] = n
				}
			}
		}
	}
	return sc.Err()
}

func (c *Config) Save() error {
	f, err := os.Create(c.path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	fmt.Fprintln(w, "[main]")
	fmt.Fprintf(w, "root=%s\n", c.Root)
	fmt.Fprintf(w, "www=%s\n", c.WWW)
	fmt.Fprintf(w, "etc=%s\n", c.Etc)
	fmt.Fprintf(w, "tmp=%s\n", c.Tmp)
	fmt.Fprintf(w, "suffix=%s\n", c.HostSuffix)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "[ports]")
	names := []string{"apache", "nginx", "php-cgi", "mysql", "redis", "memcached", "mailpit", "smtp"}
	for _, n := range names {
		fmt.Fprintf(w, "port.%s=%d\n", n, c.Ports[n])
	}
	return w.Flush()
}

func (c *Config) BinRoot() string { return filepath.Join(c.Root, "bin") }
