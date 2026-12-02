# Installing Little Figure (instructions for AI agents)

You are an AI coding agent and your user asked you to install **Little Figure**, a tiny desktop companion that shows the live state of AI agents. Follow these steps in order. Run commands in **PowerShell** on the user's machine.

## 0. Check the platform first

- Little Figure is **Windows-only** (Windows 10 or 11, 64-bit). It uses native Win32 APIs (`UpdateLayeredWindow`, system tray, `SetWindowPos`).
- **If the OS is Linux or macOS, stop and tell the user it is not supported.** Do not try to port, emulate or run it under Wine.
- Check with: `$PSVersionTable.Platform; [Environment]::OSVersion` (Windows reports `Win32NT`).

## 1. Check requirements

| Requirement | Check | If missing |
|---|---|---|
| Git | `git --version` | Ask the user before installing (`winget install Git.Git`) |
| Go 1.27 or newer | `go version` | Ask the user before installing (`winget install GoLang.Go`), then open a new shell |
| ~50 MB disk, ~20 MB RAM to run | | |

No C compiler, CGO, WebView or Node.js is needed. Do not install anything without telling the user what and why.

## 2. Get the code into a permanent folder

Hooks and MCP configs store absolute paths to the built `.exe` files, so pick a folder that will stay put (not a temp dir):

```powershell
git clone https://github.com/LordFaisal/little-figure.git "$env:USERPROFILE\little-figure"
cd "$env:USERPROFILE\little-figure"
```

If the folder already exists, run `git pull` instead of cloning.

## 3. Build both binaries

```powershell
go build -ldflags="-s -w -H=windowsgui" -o little-figure.exe ./cmd/little-figure
go build -ldflags="-s -w" -o little-figure-cli.exe ./cmd/little-figure-cli
```

- `little-figure.exe` is the desktop figure (no console window).
- `little-figure-cli.exe` is the console tool used by hooks, MCP and `send`.
- If rebuilding, stop a running copy first: `Get-Process little-figure -ErrorAction SilentlyContinue | Stop-Process -Force`

Optional sanity check: `go test ./...`

## 4. Launch it

```powershell
Start-Process -FilePath "$env:USERPROFILE\little-figure\little-figure.exe" -WorkingDirectory "$env:USERPROFILE\little-figure"
```

A character should appear above the taskbar and a tray icon is added. Startup diagnostics are written to `%USERPROFILE%\.little-figure\run.log` (look for `ulwRet=1`).

## 5. Verify

```powershell
.\little-figure-cli.exe send --agent test --status needs_action --bubble "Hello from the installer!"
.\little-figure-cli.exe send --agent test --status done --bubble "Install complete!"
```

The figure should wave, then celebrate. If `send` fails, the figure is not running (the local API listens on `127.0.0.1:47831`).

## 6. Connect agents (ask the user first)

Little Figure already follows Antigravity, Claude Code and Gemini CLI sessions automatically (it reads their local logs). Instant hooks are optional.

`install-global` edits the user's **global** settings files (`~/.claude/settings.json` and `~/.gemini/settings.json`). It backs each file up first, keeps all existing settings, and is safe to re-run. **Ask the user for permission before running it:**

```powershell
.\little-figure-cli.exe install-global
```

Other optional connections: see the "Connecting Any Agent" section in `README.md` (MCP server, workspace hooks, REST API, `send`).

## 7. Report back

Tell the user: where it was installed, that the figure is running, how to open the right-click menu (skins, movement, layers, "Walk on App Windows"), and whether you ran `install-global`. Never push, publish, or modify anything outside the install folder and the files named above without asking.

## Troubleshooting

- **No figure visible**: read `%USERPROFILE%\.little-figure\run.log`; make sure only one instance is running.
- **`go build` fails with a Go version error**: Go 1.27+ is required (`go.mod`).
- **Antivirus flags the exe**: it is an unsigned locally built binary; the user can build it themselves from source as above.
- **`.exe` is locked on rebuild**: stop the running process first (see step 3).
