// Winchy - a portable, popup-free local dev environment manager for Windows.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"winchy/internal/config"
	"winchy/internal/console"
	"winchy/internal/scaffold"
	"winchy/internal/services"
	"winchy/internal/ui"
	"winchy/internal/vhost"
)

func main() {
	console.AttachForCLI()
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config error:", err)
	}
	if len(os.Args) > 1 {
		cli(cfg)
		return
	}
	console.HideForTray()
	ui.Run(cfg, err)
}

// cli offers a headless control surface (also used for testing).
func cli(cfg *config.Config) {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
		return
	}
	switch args[0] {
	case "status":
		fmt.Printf("%-10s %-6s %s\n", "SERVICE", "STATE", "PID")
		names := make([]string, 0, len(services.All)+1)
		names = append(names, services.All...)
		names = append(names, "php-cgi")
		for _, n := range names {
			state := "stopped"
			pid := ""
			if services.Running(cfg, n) {
				state = "running"
				pid = strconv.Itoa(services.PID(cfg, n))
			}
			fmt.Printf("%-10s %-6s %s\n", n, state, pid)
		}
	case "start", "stop", "restart":
		if len(args) < 2 {
			fmt.Println("usage: winchy start|stop|restart <service> [service...]")
			os.Exit(2)
		}
		failed := false
		for _, name := range args[1:] {
			var err error
			switch args[0] {
			case "start":
				err = services.Start(cfg, name)
			case "stop":
				err = services.Stop(cfg, name)
			case "restart":
				err = services.Restart(cfg, name)
			}
			if issues := services.Partial(err); len(issues) > 0 {
				for _, e := range issues {
					fmt.Fprintln(os.Stderr, "warning:", e)
				}
				fmt.Printf("%s %s OK\n", name, args[0])
				continue
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				failed = true
				continue
			}
			fmt.Printf("%s %s OK\n", name, args[0])
		}
		if failed {
			os.Exit(1)
		}
	case "start-all":
		for _, e := range services.StartAll(cfg) {
			fmt.Fprintln(os.Stderr, e)
		}
	case "stop-all":
		for _, e := range services.StopAll(cfg) {
			fmt.Fprintln(os.Stderr, e)
		}
	case "vhosts":
		fatal(vhost.GenerateApache(cfg))
		fatal(vhost.GenerateNginx(cfg))
		for _, e := range services.ReloadServers(cfg) {
			fatal(e)
		}
		fmt.Println("configs written to", cfg.Etc)
	case "hosts":
		n, err := vhost.UpdateHosts(cfg)
		fatal(err)
		fmt.Printf("hosts updated: %d entries added\n", n)
	case "sites":
		for _, s := range vhost.Sites(cfg) {
			fmt.Println(s + cfg.HostSuffix)
		}
	case "new":
		if len(args) < 3 {
			fmt.Println("usage: winchy new blank|laravel|wordpress <name>")
			os.Exit(2)
		}
		name := strings.ToLower(args[2])
		var err error
		switch args[1] {
		case "blank":
			err = scaffold.Blank(cfg, name)
		case "laravel":
			err = scaffold.Laravel(cfg, name)
		case "wordpress":
			err = scaffold.WordPress(cfg, name)
		default:
			fmt.Println("unknown kind", args[1])
			os.Exit(2)
		}
		fatal(err)
		vhost.UpdateHosts(cfg)
		fmt.Printf("created %s -> http://%s%s\n", name, name, cfg.HostSuffix)
	default:
		usage()
	}
}

func fatal(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`Winchy - portable local dev environment manager

Usage:
  winchy                 launch tray app
  winchy status          show service states
  winchy start|stop|restart <service> [service...]
  winchy start-all | stop-all
  winchy vhosts          regenerate apache/nginx configs
  winchy hosts           add missing hosts entries
  winchy sites           list configured sites
  winchy new blank|laravel|wordpress <name>

Services: ` + strings.Join(services.All, ", ") + "\n")
}
