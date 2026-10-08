# Winchy

Winchy is a portable, popup-free local development environment manager for
Windows, written in Go. It is an **independent clean-room project**.

It drives the portable web-server binaries you already have (Apache, Nginx,
PHP, MySQL, Redis, memcached, Mailpit) arranged in a `<root>\bin\` directory
layout, and gives you:

- a **system-tray app** to start/stop services and switch PHP versions
- **automatic virtual hosts**: every folder in your `www` root becomes
  `<folder>.test`
- **quick project scaffolding**: blank PHP, Laravel (via composer), WordPress
- a **headless CLI** for scripting
- zero licensing popups. MIT licensed. It's yours.

## Installation

### Requirements

| Requirement | Details |
|---|---|
| OS | Windows 10/11, 64-bit |
| Go | >= 1.24 — only needed to build from source |
| Portable binaries | An existing stack in a `bin\` layout (see below), e.g. portable Apache/PHP/MySQL/Nginx/Redis folders |

Winchy detects tools by scanning these directories under `root\bin\`:

```
<root>\bin\apache\<httpd-*>\bin\httpd.exe
<root>\bin\nginx\<nginx-*>\nginx.exe
<root>\bin\php\<php-*>\php.exe / php-cgi.exe / php8apache2_4.dll
<root>\bin\mysql\<mysql-*>\bin\mysqld.exe
<root>\bin\redis\<redis-*>\redis-server.exe
<root>\bin\memcached\<memcached-*>\memcached.exe
<root>\bin\mailpit\<mailpit-*>\mailpit.exe
```

The newest version found wins; you can pin any tool with a `bin.<tool>` override
(see [Configuration](#configuration)).

### Option A — build from source

```powershell
git clone https://github.com/you/winchy.git
cd winchy
go build -ldflags "-H=windowsgui" -o winchy.exe .
```

> The `-H=windowsgui` flag builds a GUI-subsystem exe so the tray app shows
> no cmd window (not even a flash). CLI output still prints in the parent
> terminal via inherited handles. Note: as with any GUI exe, `cmd.exe`
> does not wait for it — use `start /wait winchy.exe status` (cmd) or
> `Start-Process -Wait` (PowerShell) in scripts that need ordering.

### Option B — prebuilt binary

Drop `winchy.exe` anywhere you like (e.g. `C:\winchy`) — it is fully portable;
it writes only its config, generated configs (`etc\`), pid files (`tmp\`) and a
log next to itself.

### First-run setup

1. Run `winchy.exe` once — it creates a default `winchy.ini` next to the exe.
2. Edit `winchy.ini`:
   - set `root=` to the folder that contains your `bin\` directory
     (e.g. `C:\winchy`)
   - optionally adjust `www=` and the ports
3. Give Winchy write access to the Windows hosts file **once** (it is
   system-protected):
   ```powershell
   # from an elevated PowerShell
   C:\path\to\winchy.exe hosts
   ```
4. Launch `winchy.exe` again — a tray icon appears.

> Upgrading from DevDeck? Just drop `winchy.exe` next to your old
> `devdeck.ini` / `devdeck.log` and run it once — it copies them to
> `winchy.ini` / `winchy.log` automatically. Hosts entries use a new
> `# winchy-managed` marker; you may delete the stale `# devdeck-managed`
> lines from the hosts file.

> Without the hosts entry step, vhosts still work but `<site>.test` names won't
> resolve in the browser; use `winchy.exe hosts` as admin whenever you add new
> sites, or click **Regenerate configs** after running it elevated once.

## Usage

### Tray app

Launch `winchy.exe` with no arguments. The tray menu:

```
Start All            start every detected service
Stop All             stop everything
─────────────────────────────────────────────
Apache        ✓      toggle (click = start/stop)
Nginx                toggle
MySQL                toggle
Redis                toggle
Memcached            toggle
Mailpit              toggle
─────────────────────────────────────────────
PHP Version          submenu of detected versions; click to switch
                     (restarts Apache/php-cgi automatically)
Quick app            Blank PHP | Laravel | WordPress
Sites                one entry per site → opens http://<name>.test
Open www folder
─────────────────────────────────────────────
Preferences          opens winchy.ini in Notepad
Open log             opens winchy.log
Regenerate configs   rewrite Apache/Nginx configs + hosts entries
About Winchy         shows app info
Quit                 exits the tray app; running services keep running
```

Service state check-marks refresh every 2 seconds.

### CLI

```text
Usage:
  winchy                 launch tray app
  winchy status                          show service states + pids
  winchy start|stop|restart <service>    control one service
  winchy start-all                       start every service
  winchy stop-all                        stop every service
  winchy vhosts                          regenerate apache/nginx configs
  winchy hosts                           add missing hosts entries
  winchy sites                           list configured sites
  winchy new blank|laravel|wordpress <name>
```

Services: `apache`, `nginx`, `mysql`, `redis`, `memcached`, `mailpit`
(`php-cgi` is managed automatically alongside nginx).

## Examples

### Example session — first site in three commands

```powershell
C:\winchy\winchy.exe new blank myapp     # creates www\myapp\index.php
C:\winchy\winchy.exe start apache        # generates vhosts, starts :80
# → http://myapp.test is now live (after `winchy.exe hosts` ran elevated once)
```

### WordPress blog

```powershell
winchy.exe new wordpress blog             # downloads latest.zip, extracts, moves into place
winchy.exe hosts                          # (elevated) adds blog.test
winchy.exe start mysql apache             # WP needs a database
# open http://blog.test and run the WP installer
```

### Laravel app (uses composer.phar from bin\composer)

```powershell
winchy.exe new laravel shop
winchy.exe sites
# → shop.test   (docroot auto-points at shop\public)
```

### PHP version switch (CLI-assisted tray flow)

1. Drop another portable PHP into `bin\php\php-8.2.x-Win32...`.
2. Tray → **PHP Version** → pick the new entry.
3. Winchy repoints the `_current` junction, restarts Apache/php-cgi.

### Custom ports and paths — `winchy.ini`

```ini
[main]
root=D:\stacks\portable       ; contains D:\stacks\portable\bin\...
www=E:\projects               ; each subdir becomes <name>.local
suffix=.local
[ports]
port.apache=8080              ; avoid IIS on 80
port.nginx=8083
port.mysql=3307
```

### Headless status check

```text
PS> winchy.exe status
SERVICE     STATE   PID
apache      running 12032
nginx       stopped
mysql       running 5748
...
```

## Configuration

All settings live in `winchy.ini` next to the executable.

| Key | Default | Description |
|---|---|---|
| `root` | exe dir | Folder containing `bin\`, `data\`, `www\` |
| `www` | `<root>\www` | Document root; each subdir becomes a vhost |
| `etc` | exe dir `\etc` | Where generated Apache/Nginx/MySQL configs are written |
| `tmp` | exe dir `\tmp` | PID files |
| `suffix` | `.test` | Hostname suffix appended to site folder names |
| `bin.apache`, `bin.nginx`, `bin.php`, `bin.mysql`, `bin.redis`, `bin.memcached`, `bin.mailpit`, `bin.nodejs` | *(auto-detect)* | Pin a tool to an explicit directory |
| `port.apache` | `80` | Apache listen port |
| `port.nginx` | `8082` | Nginx listen port |
| `port.php-cgi` | `9100` | FastCGI port used by nginx |
| `port.mysql` | `3306` | MySQL port |
| `port.redis` | `6379` | Redis port |
| `port.memcached` | `11211` | memcached port |
| `port.mailpit` | `8025` | Mailpit web UI |
| `port.smtp` | `1025` | Mailpit SMTP |

MySQL data directory resolution: the first initialized-looking dir under
`<root>\data\` whose name contains `mysql` (e.g. `data\mysql-8.4`). If none is
found, Winchy creates and initializes `etc\mysql\data`.

## Development

Prerequisites: Windows 10/11 64-bit, Go >= 1.24, GNU make (Git Bash / MSYS2 / WSL).

```powershell
git clone <repo-url> winchy
cd winchy
copy winchy.ini.example winchy.ini   # machine-specific; gitignored (or auto-created on first run)
make build    # GUI-subsystem exe, no console window
make check    # go vet + go test
make fmt      # go fmt
```

Tracked vs ignored:

| Tracked (commit) | Ignored / generated (never commit) |
|---|---|
| `*.go`, `go.mod`, `go.sum`, `Makefile`, `README.md`, `winchy.ini.example` | `winchy.exe`, `winchy.ini`, `winchy.log`, `etc/`, `tmp/*.pid` |
| `.gitignore`, `.gitattributes`, `LICENSE`, `.editorconfig` | `vendor/`, `dist/`, `bin/`, `coverage*`, `go.work*`, `.vscode/`, `.idea/`, OS files |

`etc/`, `tmp/` and `winchy.log` are auto-recreated on startup; regenerate
configs with `winchy.exe vhosts`. See [CONTRIBUTING.md](CONTRIBUTING.md) for
branch, commit and PR conventions.

## Troubleshooting

**"cannot write hosts file"** — the hosts file needs elevation. Run
`winchy.exe hosts` once from an elevated terminal.

**Site doesn't resolve** — run the elevated hosts step again after adding
sites, or browse via `curl -H "Host: myapp.test" http://localhost/`.

**Port already in use** — change the relevant `port.*` key, then restart the
affected service.

**MySQL won't start** — check that a data dir exists under `<root>\data\`; see
the datadir rules above. A fresh empty datadir is auto-initialized with
`--initialize-insecure` (root has no password).

**Service shows "running" but nothing listens** — kill it and start fresh:
`winchy.exe stop <svc>` then `winchy.exe start <svc>`. PID files are
validated against the expected image name, so stale entries are ignored.

## License

MIT — see [LICENSE](LICENSE).
