package ui

import (
	"fmt"
	"strings"

	"winchy/internal/config"
	"winchy/internal/services"
)

func formatStatus(busy, lastErr, running string) string {
	if busy != "" {
		return busy
	}
	if lastErr != "" {
		return lastErr
	}
	if running == "" {
		return "All stopped"
	}
	return running
}

func formatRunning(names []string) string {
	if len(names) == 0 {
		return "All stopped"
	}
	return strings.Join(names, ", ") + " running"
}

func runningNames(c *config.Config) []string {
	var names []string
	for _, n := range services.All {
		if services.Running(c, n) {
			names = append(names, services.DisplayName(n))
		}
	}
	if services.Running(c, "php-cgi") {
		names = append(names, services.DisplayName("php-cgi"))
	}
	return names
}

// sitePort picks the port the browser should open. Apache wins when it is
// running; otherwise an Nginx-only stack uses the Nginx port.
func sitePort(apacheUp, nginxUp bool, apachePort, nginxPort int) int {
	if apacheUp || !nginxUp {
		return apachePort
	}
	return nginxPort
}

func formatSiteURL(name, suffix string, port int) string {
	host := name + suffix
	if port <= 0 || port == 80 {
		return "http://" + host
	}
	return fmt.Sprintf("http://%s:%d", host, port)
}

// SiteURL is the browser address for a site folder.
func SiteURL(c *config.Config, name string) string {
	port := sitePort(
		services.Running(c, "apache"),
		services.Running(c, "nginx"),
		c.Ports["apache"],
		c.Ports["nginx"],
	)
	return formatSiteURL(name, c.HostSuffix, port)
}

// siteSlots reserves the last menu row for an overflow note when there are
// more sites than the tray can show.
func siteSlots(sites []string, max int) (shown []string, overflow int) {
	if max < 2 {
		if len(sites) <= max {
			return sites, 0
		}
		return nil, len(sites)
	}
	if len(sites) <= max {
		return sites, 0
	}
	keep := max - 1
	return sites[:keep], len(sites) - keep
}

func truncate(s string, n int) string {
	if n < 0 || len(s) <= n {
		return s
	}
	if n <= 3 {
		return s[:n]
	}
	return s[:n-3] + "..."
}

func joinErrs(errs []error) string {
	parts := make([]string, 0, len(errs))
	for _, e := range errs {
		if e != nil {
			parts = append(parts, e.Error())
		}
	}
	return strings.Join(parts, "; ")
}
