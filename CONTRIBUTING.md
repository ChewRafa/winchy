# Contributing to Winchy

## Setup

```powershell
git clone <repo-url> winchy
cd winchy
copy winchy.ini.example winchy.ini   # gitignored; or auto-created on first run
go build ./...
```

Requires Windows 10/11 64-bit, Go >= 1.24, GNU make (Git Bash / MSYS2 / WSL).

## Workflow

```powershell
make fmt      # format before committing
make check    # vet + test, must pass
make build    # GUI-subsystem exe
```

## Commits

Conventional Commits: `feat:`, `fix:`, `chore:`, `docs:`, `refactor:`, `test:`.
Example: `fix(vhost): quote paths with spaces in httpd.conf`.
Keep commits scoped; run `go fmt` before committing.

## PR checklist

- [ ] `make check` passes
- [ ] `git status --ignored` shows no runtime artifacts staged
- [ ] No machine-specific content: `winchy.ini`, `etc/`, `tmp/`, `*.exe`, `winchy.log`
- [ ] `winchy.ini.example` updated if config keys changed

## Never commit

`winchy.exe`, `winchy.ini` (only `.example`), `winchy.log`, legacy
`devdeck.ini` / `devdeck.log` (migration sources), `etc/`,
`tmp/*.pid`, `vendor/`, `dist/`, `bin/`, `coverage*`, `go.work*`,
`.vscode/`, `.idea/`, OS files (`Thumbs.db`, `.DS_Store`). All are gitignored;
`etc/`, `tmp/` and the log are auto-recreated at startup.
