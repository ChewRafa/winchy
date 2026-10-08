// Package ui wires the systray menu.
package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/getlantern/systray"

	"winchy/internal/config"
	"winchy/internal/hide"
	"winchy/internal/scaffold"
	"winchy/internal/services"
	"winchy/internal/switcher"
	"winchy/internal/vhost"
)

var cfg *config.Config

func Run(c *config.Config) {
	cfg = c
	systray.Run(onReady, onExit)
}

func logf(format string, a ...any) {
	f, err := os.OpenFile(cfg.LogFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", a...)
}

const (
	maxVersions = 16
	maxSites    = 32
)

var (
	mStartAll, mStopAll    *systray.MenuItem
	serviceItems           = map[string]*systray.MenuItem{}
	versionItems           []*systray.MenuItem // php versions pool
	siteItems              []*systray.MenuItem // sites pool
	siteNames              []string            // parallel to siteItems, guarded by siteMu
	siteMu                 sync.RWMutex
	mBlank, mLaravel, mWP  *systray.MenuItem
	mOpenWWW, mPrefs, mLog *systray.MenuItem
	mReload, mAbout, mQuit *systray.MenuItem
)

func onExit() {}

func onReady() {
	systray.SetIcon(IconBytes())
	systray.SetTooltip("Winchy - local dev environment manager")

	mStartAll = systray.AddMenuItem("Start All", "Start every service")
	mStopAll = systray.AddMenuItem("Stop All", "Stop every service")
	systray.AddSeparator()

	for _, name := range services.All {
		it := systray.AddMenuItemCheckbox(strings.Title(name), "Toggle "+name, false)
		serviceItems[name] = it
	}
	systray.AddSeparator()

	php := systray.AddMenuItem("PHP Version", "Active PHP version")
	for i := 0; i < maxVersions; i++ {
		sub := php.AddSubMenuItemCheckbox("", "", false)
		versionItems = append(versionItems, sub)
	}
	systray.AddSeparator()

	quick := systray.AddMenuItem("Quick app", "Scaffold a new project")
	mBlank = quick.AddSubMenuItem("Blank PHP", "Create a blank PHP project")
	mLaravel = quick.AddSubMenuItem("Laravel (composer)", "Requires composer.phar")
	mWP = quick.AddSubMenuItem("WordPress (download)", "Downloads latest.zip")

	sites := systray.AddMenuItem("Sites", "Open a site in the browser")
	for i := 0; i < maxSites; i++ {
		sub := sites.AddSubMenuItem("", "")
		siteItems = append(siteItems, sub)
	}
	mOpenWWW = systray.AddMenuItem("Open www folder", "")

	systray.AddSeparator()
	mPrefs = systray.AddMenuItem("Preferences (winchy.ini)", "")
	mLog = systray.AddMenuItem("Open log", "")
	mReload = systray.AddMenuItem("Regenerate configs", "Rewrite vhosts and hosts entries")
	mAbout = systray.AddMenuItem("About Winchy", "About this app")
	mQuit = systray.AddMenuItem("Quit", "Winchy keeps running services")

	go loop()
}

func loop() {
	go on(mStartAll.ClickedCh, func() {
		// services.StartAll already regenerates vhosts/hosts and returns
		// those errors alongside service start errors.
		for _, e := range services.StartAll(cfg) {
			logf("start-all: %v", e)
		}
		refresh()
	})
	go on(mStopAll.ClickedCh, func() {
		for _, e := range services.StopAll(cfg) {
			logf("stop-all: %v", e)
		}
		refresh()
	})
	for name, it := range serviceItems {
		name := name
		go on(it.ClickedCh, func() { toggle(name) })
	}
	for i, it := range versionItems {
		i := i
		go on(it.ClickedCh, func() { usePHP(i) })
	}
	for i := range siteItems {
		i := i
		go on(siteItems[i].ClickedCh, func() {
			siteMu.RLock()
			name := ""
			if i < len(siteNames) {
				name = siteNames[i]
			}
			siteMu.RUnlock()
			if name != "" {
				openSite(name)
			}
		})
	}
	go on(mBlank.ClickedCh, func() { quickApp("blank") })
	go on(mLaravel.ClickedCh, func() { quickApp("laravel") })
	go on(mWP.ClickedCh, func() { quickApp("wordpress") })
	go on(mOpenWWW.ClickedCh, func() {
		if err := os.MkdirAll(cfg.WWW, 0o755); err != nil {
			logf("open www failed: %v", err)
			return
		}
		open(cfg.WWW)
	})
	go on(mPrefs.ClickedCh, func() { editFile(cfg.Path()) })
	go on(mLog.ClickedCh, func() { editFile(cfg.LogFile) })
	go on(mReload.ClickedCh, func() {
		for _, e := range vhost.UpdateHostsSites(cfg) {
			logf("regenerate: %v", e)
		}
		refresh()
	})
	go on(mQuit.ClickedCh, func() { systray.Quit() })
	go on(mAbout.ClickedCh, func() { showAbout() })

	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for range tick.C {
		refresh()
	}
}

func on(ch <-chan struct{}, fn func()) {
	for range ch {
		fn()
	}
}

func toggle(name string) {
	if services.Running(cfg, name) {
		if err := services.Stop(cfg, name); err != nil {
			logf("%s stop failed: %v", name, err)
		} else {
			logf("%s stopped", name)
		}
	} else {
		if err := services.Start(cfg, name); err != nil {
			logf("%s start failed: %v", name, err)
		} else {
			logf("%s started", name)
		}
	}
	refresh()
}

func usePHP(i int) {
	binRoot := cfg.BinRoot()
	versions, _ := switcher.Versions(cfg.Bin, binRoot, "php")
	if i >= len(versions) {
		return
	}
	dir := versions[i]
	if dir == switcher.Current(cfg.Bin, binRoot, "php") {
		return
	}
	wasRunningApache := services.Running(cfg, "apache")
	wasRunningCGI := services.Running(cfg, "php-cgi")
	if wasRunningApache {
		services.Stop(cfg, "apache")
	}
	if wasRunningCGI {
		services.Stop(cfg, "php-cgi")
	}
	if err := switcher.Use(binRoot, "php", dir); err != nil {
		logf("php switch failed: %v", err)
		return
	}
	logf("PHP switched to %s", filepath.Base(dir))
	if wasRunningApache {
		if err := services.Start(cfg, "apache"); err != nil {
			logf("apache restart failed: %v", err)
		}
	}
	if wasRunningCGI || services.Running(cfg, "nginx") {
		if err := services.Start(cfg, "php-cgi"); err != nil {
			logf("php-cgi start failed: %v", err)
		}
	}
	refresh()
}

func quickApp(kind string) {
	name := prompt("Project name:", "Winchy - Quick app")
	name = strings.TrimSpace(strings.ToLower(name))
	if name == "" {
		return
	}
	var err error
	switch kind {
	case "blank":
		err = scaffold.Blank(cfg, name)
	case "laravel":
		err = scaffold.Laravel(cfg, name)
	case "wordpress":
		err = scaffold.WordPress(cfg, name)
	}
	if err != nil {
		logf("quick app %s (%s) failed: %v", name, kind, err)
		return
	}
	for _, e := range vhost.UpdateHostsSites(cfg) {
		logf("quick app %s hosts/vhosts: %v", name, e)
	}
	refresh()
	open(fmt.Sprintf("http://%s%s", name, cfg.HostSuffix))
}

func openSite(name string) {
	if name == "" {
		return
	}
	open(fmt.Sprintf("http://%s%s", name, cfg.HostSuffix))
}

func open(target string) {
	if err := hide.Command("cmd", "/c", "start", "", target).Start(); err != nil {
		logf("open %s failed: %v", target, err)
	}
}

func editFile(path string) {
	if err := hide.CommandGUI("notepad.exe", path).Start(); err != nil {
		logf("open %s failed: %v", path, err)
	}
}

// prompt shows a modal input box via PowerShell and returns the text.
func prompt(msg, title string) string {
	ps := fmt.Sprintf(
		`Add-Type -AssemblyName Microsoft.VisualBasic; [Microsoft.VisualBasic.Interaction]::InputBox('%s','%s')`,
		strings.ReplaceAll(msg, "'", "''"), strings.ReplaceAll(title, "'", "''"))
	out, err := hide.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-STA", "-Command", ps).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// showAbout shows a modal about box via PowerShell.
func showAbout() {
	body := fmt.Sprintf(
		"Winchy`nPortable, popup-free local dev environment manager for Windows.`n`nCreated by Rafael Ramirez`nhttps://codeberg.org/chewrafa/winchy`n`nMIT License - Copyright (c) %d Winchy Contributors`nmade with <3",
		time.Now().Year())
	ps := fmt.Sprintf(
		`Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.MessageBox]::Show("%s","Winchy")`,
		body)
	if err := hide.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-STA", "-Command", ps).Run(); err != nil {
		logf("about failed: %v", err)
	}
}

func refresh() {
	for name, it := range serviceItems {
		run := services.Running(cfg, name)
		checked := it.Checked()
		if run && !checked {
			it.Check()
		} else if !run && checked {
			it.Uncheck()
		}
	}
	refreshVersions()
	refreshSites()
}

func refreshVersions() {
	binRoot := cfg.BinRoot()
	versions, _ := switcher.Versions(cfg.Bin, binRoot, "php")
	cur := switcher.Current(cfg.Bin, binRoot, "php")
	for _, it := range versionItems {
		it.Hide()
	}
	for i, v := range versions {
		if i >= len(versionItems) {
			break
		}
		it := versionItems[i]
		it.SetTitle(filepath.Base(v))
		it.Show()
		if v == cur {
			it.Check()
		} else {
			it.Uncheck()
		}
	}
}

func refreshSites() {
	sites := vhost.Sites(cfg)
	siteMu.Lock()
	defer siteMu.Unlock()
	for _, it := range siteItems {
		it.Hide()
	}
	siteNames = siteNames[:0]
	for i, s := range sites {
		if i >= len(siteItems) {
			break
		}
		it := siteItems[i]
		it.SetTitle(s + cfg.HostSuffix)
		it.Show()
		siteNames = append(siteNames, s)
	}
}
