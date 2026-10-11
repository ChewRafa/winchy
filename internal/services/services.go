// Package services manages the lifecycle of local dev services.
package services

import (
	"errors"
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

// DisplayName is the label shown in the tray and status line.
func DisplayName(name string) string {
	switch name {
	case "apache":
		return "Apache"
	case "nginx":
		return "Nginx"
	case "mysql":
		return "MySQL"
	case "redis":
		return "Redis"
	case "memcached":
		return "Memcached"
	case "mailpit":
		return "Mailpit"
	case "php-cgi":
		return "PHP-CGI"
	default:
		return name
	}
}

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

// imageMatches reports whether the running process image is the one we launched.
// An empty expected name accepts any live process.
func imageMatches(got, want string) bool {
	if want == "" {
		return true
	}
	return strings.EqualFold(got, want)
}

// partial is a successful start/stop of the named service that still has
// follow-up issues (for example Nginx is up but php-cgi.exe is missing).
type partial struct {
	issues []error
}

func (p *partial) Error() string {
	msgs := make([]string, len(p.issues))
	for i, e := range p.issues {
		msgs[i] = e.Error()
	}
	return strings.Join(msgs, "; ")
}

// Partial returns follow-up issues when the primary service action succeeded.
// A nil result means err is a hard failure or there was no error.
func Partial(err error) []error {
	var p *partial
	if errors.As(err, &p) {
		return p.issues
	}
	return nil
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
			alt := filepath.Join(dir, "memcachedd.exe")
			if _, err2 := os.Stat(alt); err2 != nil {
				return Spec{}, fmt.Errorf("memcached.exe not found in %s", dir)
			}
			exe = alt
		}
		return Spec{name, exe, []string{"-p", strconv.Itoa(c.Ports["memcached"])}}, nil
	case "mailpit":
		dir := switcher.Current(c.Bin, root, "mailpit")
		if dir == "" {
			return Spec{}, fmt.Errorf("no Mailpit installation found")
		}
		exe := filepath.Join(dir, "mailpit.exe")
		if _, err := os.Stat(exe); err != nil {
			exe = ""
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				p := filepath.Join(dir, e.Name(), "mailpit.exe")
				if _, err2 := os.Stat(p); err2 == nil {
					exe = p
					break
				}
			}
			if exe == "" {
				return Spec{}, fmt.Errorf("mailpit.exe not found in %s", dir)
			}
		}
		return Spec{name, exe, []string{}}, nil
	}
	return Spec{}, fmt.Errorf("unknown service %q", name)
}

// Available reports whether the service binary can be launched.
func Available(c *config.Config, name string) bool {
	_, err := SpecFor(c, name)
	return err == nil
}

// Start launches a service (writing configs first for apache/nginx/mysql).
// Starting Nginx also starts php-cgi when that binary exists. A missing
// php-cgi.exe does not fail the Nginx start; Partial reports it instead.
func Start(c *config.Config, name string) error {
	return startService(c, name, true)
}

func startService(c *config.Config, name string, writeConfig bool) error {
	if !Running(c, name) {
		if writeConfig {
			if err := prepareConfig(c, name); err != nil {
				return err
			}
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
	}
	return afterStart(c, name)
}

func prepareConfig(c *config.Config, name string) error {
	switch name {
	case "apache":
		return vhost.GenerateApache(c)
	case "nginx":
		return vhost.GenerateNginx(c)
	case "mysql":
		return writeMySQLIni(c)
	default:
		return nil
	}
}

// afterStart brings up companions. Nginx without php-cgi still counts as started.
func afterStart(c *config.Config, name string) error {
	if name != "nginx" || Running(c, "php-cgi") {
		return nil
	}
	if _, err := SpecFor(c, "php-cgi"); err != nil {
		return &partial{issues: []error{fmt.Errorf("Nginx is running without PHP: %w", err)}}
	}
	if err := startService(c, "php-cgi", false); err != nil {
		return &partial{issues: []error{fmt.Errorf("Nginx is running but php-cgi failed: %w", err)}}
	}
	return nil
}

// Stop terminates a service, preferring its native stop command.
// Stopping Nginx also stops php-cgi.
func Stop(c *config.Config, name string) error {
	err := stopOne(c, name)
	if name != "nginx" {
		return err
	}
	if err2 := stopOne(c, "php-cgi"); err2 != nil {
		if err != nil && Partial(err) == nil {
			return err
		}
		issues := Partial(err)
		issues = append(issues, err2)
		return &partial{issues: issues}
	}
	return err
}

func stopOne(c *config.Config, name string) error {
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
		if err := Stop(c, name); err != nil && Partial(err) == nil {
			return err
		}
		waitGone(c, name)
	}
	return Start(c, name)
}

// Regenerate rewrites hosts entries and vhost configs, then reloads any
// running web server whose config was written. Tools that are not installed
// are skipped so a partial stack does not look like a failure.
func Regenerate(c *config.Config) []error {
	var errs []error
	if _, err := vhost.UpdateHosts(c); err != nil {
		errs = append(errs, err)
	}
	root := c.BinRoot()
	if switcher.Current(c.Bin, root, "apache") != "" {
		if err := vhost.GenerateApache(c); err != nil {
			errs = append(errs, err)
		} else if err := reloadApache(c); err != nil {
			errs = append(errs, err)
		}
	}
	if switcher.Current(c.Bin, root, "nginx") != "" {
		if err := vhost.GenerateNginx(c); err != nil {
			errs = append(errs, err)
		} else if err := reloadNginx(c); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// ReloadServers asks running Apache and Nginx processes to pick up configs
// already written on disk. A graceful reload that fails falls back to restart.
func ReloadServers(c *config.Config) []error {
	var errs []error
	if err := reloadApache(c); err != nil {
		errs = append(errs, err)
	}
	if err := reloadNginx(c); err != nil {
		errs = append(errs, err)
	}
	return errs
}

func reloadApache(c *config.Config) error {
	if !Running(c, "apache") {
		return nil
	}
	spec, err := SpecFor(c, "apache")
	if err != nil {
		return err
	}
	args := append(append([]string{}, spec.Args...), "-k", "graceful")
	if err := runTool(spec.Exe, args...); err != nil {
		if rerr := Restart(c, "apache"); rerr != nil {
			return fmt.Errorf("apache reload failed: %w", rerr)
		}
	}
	return nil
}

func reloadNginx(c *config.Config) error {
	if !Running(c, "nginx") {
		return nil
	}
	spec, err := SpecFor(c, "nginx")
	if err != nil {
		return err
	}
	args := append(append([]string{}, spec.Args...), "-s", "reload")
	if err := runTool(spec.Exe, args...); err != nil {
		if rerr := Restart(c, "nginx"); rerr != nil {
			return fmt.Errorf("nginx reload failed: %w", rerr)
		}
	}
	return nil
}

func runTool(exe string, args ...string) error {
	if exe == "" {
		return fmt.Errorf("missing executable")
	}
	if _, err := os.Stat(exe); err != nil {
		return err
	}
	cmd := hide.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	return cmd.Run()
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

// StartAll rewrites configs once, then starts every installed service.
// Apache and Nginx configs are not generated a second time inside each start.
func StartAll(c *config.Config) []error {
	errs := Regenerate(c)
	for _, n := range All {
		if !Available(c, n) {
			continue
		}
		write := n != "apache" && n != "nginx"
		if err := startService(c, n, write); err != nil {
			if p := Partial(err); p != nil {
				errs = append(errs, p...)
			} else {
				errs = append(errs, err)
			}
		}
	}
	return errs
}

func StopAll(c *config.Config) []error {
	var errs []error
	for _, n := range All {
		if err := Stop(c, n); err != nil {
			if p := Partial(err); p != nil {
				errs = append(errs, p...)
			} else {
				errs = append(errs, err)
			}
		}
	}
	if err := stopOne(c, "php-cgi"); err != nil {
		errs = append(errs, err)
	}
	return errs
}
