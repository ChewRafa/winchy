// Package services manages the lifecycle of local dev services.
package services

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"winchy/internal/config"
	"winchy/internal/hide"
	"winchy/internal/switcher"
	"winchy/internal/vhost"
)

// Names of all managed services in menu order.
var All = []string{"apache", "nginx", "mysql", "redis", "memcached", "mailpit"}

type Spec struct {
	Name string
	Exe  string
	Args []string
}

func pidPath(c *config.Config, name string) string {
	return filepath.Join(c.Tmp, name+".pid")
}

func readPidFile(c *config.Config, name string) (int, string) {
	b, err := os.ReadFile(pidPath(c, name))
	if err != nil {
		return 0, ""
	}
	parts := strings.SplitN(strings.TrimSpace(string(b)), "|", 2)
	pid, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, ""
	}
	img := ""
	if len(parts) == 2 {
		img = parts[1]
	}
	return pid, img
}

func Running(c *config.Config, name string) bool {
	pid, img := readPidFile(c, name)
	if pid == 0 {
		return false
	}
	return pidAlive(pid, img)
}

func PID(c *config.Config, name string) int {
	n, _ := readPidFile(c, name)
	return n
}

func pidAlive(pid int, image string) bool {
	out, err := hide.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH").Output()
	if err != nil {
		return false
	}
	s := strings.TrimSpace(string(out))
	if s == "" || strings.Contains(s, "INFO:") {
		return false
	}
	if image == "" {
		return true
	}
	return strings.Contains(strings.ToLower(s), strings.ToLower(image))
}

// SpecFor builds launch parameters for a service.
func SpecFor(c *config.Config, name string) (Spec, error) {
	root := c.BinRoot()
	switch name {
	case "apache":
		dir := switcher.Current(c.Bin, root, "apache")
		if dir == "" {
			return Spec{}, fmt.Errorf("no Apache installation found under %s", filepath.Join(root, "apache"))
		}
		conf := filepath.Join(c.Etc, "apache", "httpd.conf")
		return Spec{name, filepath.Join(dir, "bin", "httpd.exe"), []string{"-f", conf}}, nil
	case "nginx":
		dir := switcher.Current(c.Bin, root, "nginx")
		if dir == "" {
			return Spec{}, fmt.Errorf("no nginx installation found")
		}
		conf := filepath.Join(c.Etc, "nginx", "nginx.conf")
		return Spec{name, filepath.Join(dir, "nginx.exe"),
			[]string{"-p", dir + "\\", "-c", conf}}, nil
	case "php-cgi":
		dir := switcher.Current(c.Bin, root, "php")
		if dir == "" {
			return Spec{}, fmt.Errorf("no PHP installation found")
		}
		cgi := filepath.Join(dir, "php-cgi.exe")
		if _, err := os.Stat(cgi); err != nil {
			return Spec{}, fmt.Errorf("php-cgi.exe not found in %s", dir)
		}
		return Spec{name, cgi, []string{"-b", fmt.Sprintf("127.0.0.1:%d", c.Ports["php-cgi"])}}, nil
	case "mysql":
		dir := switcher.Current(c.Bin, root, "mysql")
		if dir == "" {
			return Spec{}, fmt.Errorf("no MySQL installation found")
		}
		myini := filepath.Join(c.Etc, "mysql", "my.ini")
		return Spec{name, filepath.Join(dir, "bin", "mysqld.exe"), []string{"--defaults-file=" + myini}}, nil
	case "redis":
		dir := switcher.Current(c.Bin, root, "redis")
		if dir == "" {
			return Spec{}, fmt.Errorf("no Redis installation found")
		}
		return Spec{name, filepath.Join(dir, "redis-server.exe"),
			[]string{"--port", strconv.Itoa(c.Ports["redis"])}}, nil
	case "memcached":
		dir := switcher.Current(c.Bin, root, "memcached")
		if dir == "" {
			return Spec{}, fmt.Errorf("no memcached installation found")
		}
		exe := filepath.Join(dir, "memcached.exe")
		if _, err := os.Stat(exe); err != nil {
			exe = filepath.Join(dir, "memcachedd.exe")
		}
		return Spec{name, exe, []string{"-p", strconv.Itoa(c.Ports["memcached"])}}, nil
	case "mailpit":
		dir := switcher.Current(c.Bin, root, "mailpit")
		if dir == "" {
			return Spec{}, fmt.Errorf("no Mailpit installation found")
		}
		exe := filepath.Join(dir, "mailpit.exe")
		if _, err := os.Stat(exe); err != nil {
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				p := filepath.Join(dir, e.Name(), "mailpit.exe")
				if _, err2 := os.Stat(p); err2 == nil {
					exe = p
					break
				}
			}
		}
		return Spec{name, exe, []string{}}, nil
	}
	return Spec{}, fmt.Errorf("unknown service %q", name)
}

// Start launches a service (writing configs first for apache/nginx/mysql).
func Start(c *config.Config, name string) error {
	if Running(c, name) {
		return nil
	}
	var err error
	switch name {
	case "apache":
		err = vhost.GenerateApache(c)
	case "nginx":
		err = vhost.GenerateNginx(c)
	case "mysql":
		err = writeMySQLIni(c)
	}
	if err != nil {
		return err
	}
	spec, err := SpecFor(c, name)
	if err != nil {
		return err
	}
	cmd := hide.Command(spec.Exe, spec.Args...)
	cmd.Dir = filepath.Dir(spec.Exe)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s failed to start: %w", name, err)
	}
	os.WriteFile(pidPath(c, name),
		[]byte(fmt.Sprintf("%d|%s", cmd.Process.Pid, filepath.Base(spec.Exe))), 0o644)
	go cmd.Wait()
	return nil
}

// Stop terminates a service, preferring its native stop command.
func Stop(c *config.Config, name string) error {
	if !Running(c, name) {
		os.Remove(pidPath(c, name))
		return nil
	}
	root := c.BinRoot()
	graceful := func(exe string, args ...string) bool {
		if exe == "" {
			return false
		}
		if _, err := os.Stat(exe); err != nil {
			return false
		}
		cmd := hide.Command(exe, args...)
		return cmd.Run() == nil
	}
	ok := false
	switch name {
	case "apache":
		dir := switcher.Current(c.Bin, root, "apache")
		conf := filepath.Join(c.Etc, "apache", "httpd.conf")
		ok = graceful(filepath.Join(dir, "bin", "httpd.exe"), "-f", conf, "-k", "stop")
	case "nginx":
		dir := switcher.Current(c.Bin, root, "nginx")
		conf := filepath.Join(c.Etc, "nginx", "nginx.conf")
		ok = graceful(filepath.Join(dir, "nginx.exe"), "-p", dir+"\\", "-c", conf, "-s", "stop")
	case "mysql":
		dir := switcher.Current(c.Bin, root, "mysql")
		admin := filepath.Join(dir, "bin", "mysqladmin.exe")
		ok = graceful(admin, "--port="+strconv.Itoa(c.Ports["mysql"]), "-u", "root", "shutdown")
	}
	pid, img := readPidFile(c, name)
	if !ok && pid > 0 && pidAlive(pid, img) {
		hide.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run()
	}
	os.Remove(pidPath(c, name))
	return nil
}

func Restart(c *config.Config, name string) error {
	if Running(c, name) {
		if err := Stop(c, name); err != nil {
			return err
		}
		waitGone(c, name)
	}
	return Start(c, name)
}

func waitGone(c *config.Config, name string) {
	for i := 0; i < 30 && Running(c, name); i++ {
		time.Sleep(1 * time.Second)
	}
}

func writeMySQLIni(c *config.Config) error {
	dir := switcher.Current(c.Bin, c.BinRoot(), "mysql")
	if dir == "" {
		return fmt.Errorf("no MySQL installation found")
	}
	datadir := findDatadir(c)
	if datadir == "" {
		datadir = filepath.Join(c.Etc, "mysql", "data")
		initializeMySQL(filepath.Join(dir, "bin", "mysqld.exe"), datadir)
	}
	os.MkdirAll(datadir, 0o755)
	content := fmt.Sprintf(`[mysqld]
port=%d
basedir=%s
datadir=%s
character-set-server=utf8mb4
collation-server=utf8mb4_general_ci

[client]
port=%d
`, c.Ports["mysql"], fwd(dir), fwd(datadir), c.Ports["mysql"])
	os.MkdirAll(filepath.Join(c.Etc, "mysql"), 0o755)
	return os.WriteFile(filepath.Join(c.Etc, "mysql", "my.ini"), []byte(content), 0o644)
}

func fwd(p string) string { return strings.ReplaceAll(p, `\`, `/`) }

// findDatadir locates an existing MySQL data dir under <root>\data.
func findDatadir(c *config.Config) string {
	dataRoot := filepath.Join(c.Root, "data")
	entries, err := os.ReadDir(dataRoot)
	if err != nil {
		return ""
	}
	candidates := []string{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(dataRoot, e.Name())
		lower := strings.ToLower(e.Name())
		if strings.Contains(lower, "mysql") {
			// prefer dirs that look initialized (contain the mysql schema)
			if st, err := os.Stat(filepath.Join(p, "mysql")); err == nil && st.IsDir() {
				return p
			}
			candidates = append(candidates, p)
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

func initializeMySQL(mysqld, datadir string) {
	cmd := hide.Command(mysqld, "--initialize-insecure", "--datadir="+fwd(datadir))
	cmd.Run()
}

// StartAll / StopAll with simple error collection.
func StartAll(c *config.Config) []error {
	var errs []error
	errs = append(errs, vhost.UpdateHostsSites(c)...) // best-effort hosts entries + vhosts
	for _, n := range All {
		if err := Start(c, n); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func StopAll(c *config.Config) []error {
	var errs []error
	for _, n := range All {
		if err := Stop(c, n); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}
