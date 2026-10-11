// Package ui wires the systray menu.
package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/getlantern/systray"

	"winchy/internal/config"
	"winchy/internal/hide"
	"winchy/internal/scaffold"
	"winchy/internal/services"
	"winchy/internal/switcher"
	"winchy/internal/vhost"
)

var (
	cfg        atomic.Pointer[config.Config]
	startupErr string
)

func Run(c *config.Config, loadErr error) {
	cfg.Store(c)
	if loadErr != nil {
		startupErr = loadErr.Error()
	}
	systray.Run(onReady, onExit)
}

func current() *config.Config { return cfg.Load() }

func logf(format string, a ...any) {
	c := current()
	if c == nil {
		return
	}
	f, err := os.OpenFile(c.LogFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	stamp := time.Now().Format("2006-01-02 15:04:05")
	fmt.Fprintf(f, "%s "+format+"\n", append([]any{stamp}, a...)...)
}

const (
	maxVersions  = 16
	maxSites     = 32
	slowInterval = 15 * time.Second
)

var (
	mStatus                   *systray.MenuItem
	mStartAll, mStopAll       *systray.MenuItem
	serviceItems              = map[string]*systray.MenuItem{}
	serviceView               = map[string]itemView{}
	versionItems              []*systray.MenuItem
	versionView               []itemView
	siteItems                 []*systray.MenuItem
	siteView                  []itemView
	siteNames                 []string
	siteMu                    sync.RWMutex
	mBlank, mLaravel, mWP     *systray.MenuItem
	mOpenWWW, mPrefs, mLog    *systray.MenuItem
	mReloadCfg, mReload       *systray.MenuItem
	mAbout, mQuit, mQuitStop  *systray.MenuItem
	refreshMu                 sync.Mutex
	busyMsg, lastErr, lastTip string
	statusView                itemView
)

func onExit() {}

func onReady() {
	systray.SetIcon(IconBytes())
	systray.SetTooltip("Winchy")

	mStatus = systray.AddMenuItem("Winchy", "")
	mStatus.Disable()
	statusView = itemView{title: "Winchy", visible: true, disabled: true, known: true}
	systray.AddSeparator()

	mStartAll = systray.AddMenuItem("Start All", "Start every service")
	mStopAll = systray.AddMenuItem("Stop All", "Stop every service")
	systray.AddSeparator()

	for _, name := range services.All {
		it := systray.AddMenuItemCheckbox(services.DisplayName(name), "Toggle "+name, false)
		serviceItems[name] = it
	}
	systray.AddSeparator()

	php := systray.AddMenuItem("PHP Version", "Active PHP version")
	for i := 0; i < maxVersions; i++ {
		sub := php.AddSubMenuItemCheckbox("", "", false)
		sub.Hide()
		versionItems = append(versionItems, sub)
		versionView = append(versionView, itemView{known: true, visible: false})
	}
	systray.AddSeparator()

	quick := systray.AddMenuItem("Quick app", "Scaffold a new project")
	mBlank = quick.AddSubMenuItem("Blank PHP", "Create a blank PHP project")
	mLaravel = quick.AddSubMenuItem("Laravel (composer)", "Requires composer.phar")
	mWP = quick.AddSubMenuItem("WordPress (download)", "Downloads latest.zip")

	sites := systray.AddMenuItem("Sites", "Open a site in the browser")
	for i := 0; i < maxSites; i++ {
		sub := sites.AddSubMenuItem("", "")
		sub.Hide()
		siteItems = append(siteItems, sub)
		siteView = append(siteView, itemView{known: true, visible: false})
	}
	mOpenWWW = systray.AddMenuItem("Open www folder", "")

	systray.AddSeparator()
	mPrefs = systray.AddMenuItem("Preferences (winchy.ini)", "")
	mReloadCfg = systray.AddMenuItem("Reload configuration", "Re-read winchy.ini")
	mLog = systray.AddMenuItem("Open log", "")
	mReload = systray.AddMenuItem("Regenerate configs", "Rewrite vhosts and hosts entries")
	mAbout = systray.AddMenuItem("About Winchy", "About this app")
	mQuitStop = systray.AddMenuItem("Quit and stop services", "Stop every service, then exit")
	mQuit = systray.AddMenuItem("Quit", "Winchy keeps running services")

	go loop()
}

func loop() {
	go on(mStartAll.ClickedCh, func() {
		setBusy("Starting services...")
		errs := services.StartAll(current())
		for _, e := range errs {
			logf("start-all: %v", e)
		}
		finish(errs)
	})
	go on(mStopAll.ClickedCh, func() {
		setBusy("Stopping services...")
		errs := services.StopAll(current())
		for _, e := range errs {
			logf("stop-all: %v", e)
		}
		finish(errs)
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
		c := current()
		if err := os.MkdirAll(c.WWW, 0o755); err != nil {
			logf("open www failed: %v", err)
			note(err)
			return
		}
		open(c.WWW)
	})
	go on(mPrefs.ClickedCh, func() { editFile(current().Path()) })
	go on(mReloadCfg.ClickedCh, func() { reloadConfig() })
	go on(mLog.ClickedCh, func() { editFile(current().LogFile) })
	go on(mReload.ClickedCh, func() {
		setBusy("Regenerating configs...")
		errs := services.Regenerate(current())
		for _, e := range errs {
			logf("regenerate: %v", e)
		}
		finish(errs)
	})
	go on(mQuitStop.ClickedCh, func() {
		setBusy("Stopping services...")
		for _, e := range services.StopAll(current()) {
			logf("quit: %v", e)
		}
		systray.Quit()
	})
	go on(mQuit.ClickedCh, func() { systray.Quit() })
	go on(mAbout.ClickedCh, func() { showAbout() })

	if startupErr != "" {
		refreshMu.Lock()
		lastErr = startupErr
		refreshMu.Unlock()
	}
	refreshForce()

	tick := time.NewTicker(2 * time.Second)
	slow := time.NewTicker(slowInterval)
	defer tick.Stop()
	defer slow.Stop()
	for {
		select {
		case <-tick.C:
			refreshFast()
		case <-slow.C:
			refreshForce()
		}
	}
}

func on(ch <-chan struct{}, fn func()) {
	for range ch {
		fn()
	}
}

func finish(errs []error) {
	if msg := joinErrs(errs); msg != "" {
		note(fmt.Errorf("%s", msg))
	} else {
		note(nil)
	}
	refreshForce()
}

func setBusy(msg string) {
	refreshMu.Lock()
	defer refreshMu.Unlock()
	busyMsg = msg
	paintStatusLocked(current())
}

func note(err error) {
	refreshMu.Lock()
	defer refreshMu.Unlock()
	busyMsg = ""
	switch {
	case err == nil:
		lastErr = ""
	case len(services.Partial(err)) > 0:
		lastErr = joinErrs(services.Partial(err))
	default:
		lastErr = err.Error()
	}
	paintStatusLocked(current())
}

func toggle(name string) {
	c := current()
	var err error
	if services.Running(c, name) {
		err = services.Stop(c, name)
		if err != nil && len(services.Partial(err)) == 0 {
			logf("%s stop failed: %v", name, err)
		} else if p := services.Partial(err); len(p) > 0 {
			logf("%s: %s", name, joinErrs(p))
		} else {
			logf("%s stopped", name)
		}
	} else {
		err = services.Start(c, name)
		if err != nil && len(services.Partial(err)) == 0 {
			logf("%s start failed: %v", name, err)
		} else if p := services.Partial(err); len(p) > 0 {
			logf("%s: %s", name, joinErrs(p))
		} else {
			logf("%s started", name)
		}
	}
	note(err)
	refreshForce()
}

func usePHP(i int) {
	c := current()
	binRoot := c.BinRoot()
	switcher.Invalidate()
	versions, _ := switcher.Versions(c.Bin, binRoot, "php")
	if i >= len(versions) {
		return
	}
	dir := versions[i]
	if dir == switcher.Current(c.Bin, binRoot, "php") {
		return
	}
	setBusy("Switching PHP to " + filepath.Base(dir) + "...")
	wasRunningApache := services.Running(c, "apache")
	wasRunningCGI := services.Running(c, "php-cgi")
	nginxUp := services.Running(c, "nginx")
	if wasRunningApache {
		services.Stop(c, "apache")
	}
	if wasRunningCGI {
		services.Stop(c, "php-cgi")
	}
	if err := switcher.Use(binRoot, "php", dir); err != nil {
		logf("php switch failed: %v", err)
		if wasRunningApache {
			if serr := services.Start(c, "apache"); serr != nil && len(services.Partial(serr)) == 0 {
				logf("apache restart failed: %v", serr)
			}
		}
		if wasRunningCGI || nginxUp {
			if serr := services.Start(c, "php-cgi"); serr != nil {
				logf("php-cgi start failed: %v", serr)
			}
		}
		note(err)
		refreshForce()
		return
	}
	logf("PHP switched to %s", filepath.Base(dir))
	var issues []error
	if wasRunningApache {
		if err := services.Start(c, "apache"); err != nil && len(services.Partial(err)) == 0 {
			logf("apache restart failed: %v", err)
			issues = append(issues, err)
		}
	}
	if wasRunningCGI || nginxUp {
		if err := services.Start(c, "php-cgi"); err != nil {
			logf("php-cgi start failed: %v", err)
			issues = append(issues, err)
		}
	}
	if len(issues) > 0 {
		note(fmt.Errorf("%s", joinErrs(issues)))
	} else {
		note(nil)
	}
	refreshForce()
}

func quickApp(kind string) {
	name := prompt("Project name:", "Winchy - Quick app")
	name = strings.TrimSpace(strings.ToLower(name))
	if name == "" {
		return
	}
	setBusy(fmt.Sprintf("Creating %s (%s)...", name, kind))
	c := current()
	var err error
	switch kind {
	case "blank":
		err = scaffold.Blank(c, name)
	case "laravel":
		err = scaffold.Laravel(c, name)
	case "wordpress":
		err = scaffold.WordPress(c, name)
	}
	if err != nil {
		logf("quick app %s (%s) failed: %v", name, kind, err)
		note(err)
		return
	}
	errs := services.Regenerate(current())
	for _, e := range errs {
		logf("quick app %s hosts/vhosts: %v", name, e)
	}
	finish(errs)
	open(SiteURL(current(), name))
}

func reloadConfig() {
	setBusy("Reloading configuration...")
	next, err := config.Load()
	if err != nil {
		logf("reload config: %v", err)
		note(err)
		return
	}
	cfg.Store(next)
	switcher.Invalidate()
	logf("configuration reloaded")
	note(nil)
	refreshForce()
}

func openSite(name string) {
	if name == "" {
		return
	}
	open(SiteURL(current(), name))
}

func open(target string) {
	if err := hide.Command("cmd", "/c", "start", "", target).Start(); err != nil {
		logf("open %s failed: %v", target, err)
		note(err)
	}
}

func editFile(path string) {
	if err := hide.CommandGUI("notepad.exe", path).Start(); err != nil {
		logf("open %s failed: %v", path, err)
		note(err)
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

func refreshFast() {
	refreshMu.Lock()
	defer refreshMu.Unlock()
	refreshLocked(false)
}

func refreshForce() {
	refreshMu.Lock()
	defer refreshMu.Unlock()
	refreshLocked(true)
}

func refreshLocked(slow bool) {
	c := current()
	if c == nil {
		return
	}
	if slow {
		switcher.Invalidate()
		refreshServices(c)
		refreshVersions(c)
		refreshSites(c)
	} else {
		refreshRunning(c)
	}
	paintStatusLocked(c)
}

func paintStatusLocked(c *config.Config) {
	if c == nil || mStatus == nil {
		return
	}
	text := formatStatus(busyMsg, lastErr, formatRunning(runningNames(c)))
	tip := truncate(text, 120)
	title := truncate(text, 200)
	statusView = applyView(mStatus, statusView, itemView{
		title:    title,
		visible:  true,
		disabled: true,
	})
	if tip != lastTip {
		systray.SetTooltip("Winchy - " + tip)
		lastTip = tip
	}
}

func refreshServices(c *config.Config) {
	for _, name := range services.All {
		ok := services.Available(c, name)
		title := services.DisplayName(name)
		if !ok {
			title += " (not installed)"
		}
		next := itemView{
			title:    title,
			checked:  ok && services.Running(c, name),
			visible:  true,
			disabled: !ok,
		}
		serviceView[name] = applyView(serviceItems[name], serviceView[name], next)
	}
}

func refreshRunning(c *config.Config) {
	for _, name := range services.All {
		prev := serviceView[name]
		if !prev.known || !prev.visible || prev.disabled {
			continue
		}
		next := prev
		next.checked = services.Running(c, name)
		serviceView[name] = applyView(serviceItems[name], prev, next)
	}
}

func refreshVersions(c *config.Config) {
	binRoot := c.BinRoot()
	versions, _ := switcher.Versions(c.Bin, binRoot, "php")
	cur := switcher.Current(c.Bin, binRoot, "php")
	for i, it := range versionItems {
		next := itemView{visible: false}
		if i < len(versions) {
			next = itemView{
				title:   filepath.Base(versions[i]),
				checked: versions[i] == cur,
				visible: true,
			}
		}
		versionView[i] = applyView(it, versionView[i], next)
	}
}

func refreshSites(c *config.Config) {
	shown, overflow := siteSlots(vhost.Sites(c), maxSites)
	siteMu.Lock()
	siteNames = append(siteNames[:0], shown...)
	siteMu.Unlock()
	for i, it := range siteItems {
		next := itemView{visible: false}
		switch {
		case i < len(shown):
			next = itemView{title: shown[i] + c.HostSuffix, visible: true}
		case overflow > 0 && i == len(shown):
			next = itemView{
				title:    fmt.Sprintf("%d more sites not shown", overflow),
				visible:  true,
				disabled: true,
			}
		}
		siteView[i] = applyView(it, siteView[i], next)
	}
}
