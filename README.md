# Little Figure

A tiny, ultra-lightweight **AI Agent Desktop Companion** for Windows built in pure Go + Win32 (`UpdateLayeredWindow`).

**Little Figure** lives directly on your Windows desktop (walking along your taskbar or roaming freely across your wallpaper & shortcuts) and visually reflects the live state of whichever AI coding agent or LLM you are using—**not locked to a single model or vendor**.

---

## Highlights

- **Featherweight Native Footprint**: Single standalone `.exe` (~8 MB), **~6–10 MB RAM**, **0% WebView/Electron bloat**, and adaptive frame pacing (~30 FPS while active, ~8 FPS while resting/sleeping).
- **Universal Multi-Agent Support**:
  - **Zero-Config Live Watchers**: Automatically detects and follows active **Antigravity**, **Claude Code**, and **Gemini CLI** sessions out of the box.
  - **Universal Lifecycle Hook CLI (`little-figure.exe hook`)**: Works with **Antigravity**, **Claude Code**, **Gemini CLI**, **Codex CLI**, and **Cursor** hooks in `<10ms`.
  - **Built-in Stdio MCP Server (`little-figure.exe mcp`)**: Lets any MCP-capable model directly change the figure's mood, speak through its speech bubble, or pop **clickable multiple-choice questions** on your desktop and receive your clicked answer!
  - **Open Local REST + File API (`127.0.0.1:47831`)**: Connect any custom Python, Node.js, Ollama, LangChain, or shell agent with a single JSON `POST` (or file write to `~/.little-figure/state.json`).
- **Expressive States & Thinking/Talking Bubbles**:
  - **Thinking (`thinking`)**: Hand on chin, pulsing aura, cloud thought bubble (`o O`) showing simple focus words.
  - **Doing the Job (`working`)**: Pulls out a glowing mini-laptop (`coding`), terminal (`terminal`), or magnifying glass (`searching`) with flying sparks.
  - **Needs User Action (`needs_action`)**: Stops, hops, and waves both arms with a golden `!` badge and highlighted alert bubble (plus optional clickable buttons!).
  - **Task Completed (`done`)**: Celebrates with happy `^ ‿ ^` eyes,confetti/sparkle bursts, and a green completion bubble before strolling again.
  - **Idle & Sleeping (`idle` / `sleeping`)**: Waddles around your desktop, tracks your mouse cursor with its eyes, and curls up with floating `z z z` after inactivity.
- **4 Built-In Character Skins**: Defaults to **Little Human** (chibi human in a cozy hoodie), with optional **Chibi Fox**, **Cozy Cat**, and **Jelly Slime** skins in the right-click menu.
- **3 Desktop Layer Modes**:
  - **Smart Overlay**: Visible above apps (automatically yields to fullscreen games/videos).
  - **Desktop Wallpaper + Pop Up on Alert**: Sits peacefully on your main desktop wallpaper behind windows, popping up whenever your agent works or needs you.
  - **Desktop Wallpaper Only**: Strictly anchored on your main Windows desktop layer alongside your shortcuts.
- **Walks on your app windows**: In Taskbar mode the figure can also land on and stroll along the top edge of ordinary (non-maximized) windows, and rides along if you drag the window. Toggle it with right-click, **Walk on App Windows** (on by default). The agent badge moves beside the figure while it stands on a window.
- **Interactive**:
  - **Left-Click (Pet)**: Headpats with floating hearts!
  - **Drag & Drop**: Pick up and place anywhere (with gravity bounce in Taskbar mode).
  - **Clickable Bubble Choices**: Answer multiple-choice agent prompts right on the alert bubble.
  - **Right-Click (or System Tray icon)**: Switch skins, connected agent filter, movement mode, desktop layer, size, or preview states.

---

## Install with your AI agent (copy & paste)

Paste this into Claude Code, Gemini CLI, Antigravity, Codex, Cursor or any coding agent that can run commands on your PC:

```text
Install Little Figure on my Windows PC by following the instructions at https://raw.githubusercontent.com/LordFaisal/little-figure/main/INSTALL_FOR_AGENTS.md - ask me before installing any missing tools or changing my global agent settings.
```

The agent instructions live in [`INSTALL_FOR_AGENTS.md`](./INSTALL_FOR_AGENTS.md).

---

## Requirements

| | |
|---|---|
| **OS** | **Windows 10 or 11, 64-bit** |
| **To build from source** | [Go 1.27+](https://go.dev/dl/) and Git. No C compiler, CGO, Node.js, Electron or WebView2 needed. |
| **To run** | Just the built `little-figure.exe` (about 8 MB, roughly 16-20 MB RAM) |
| **Fonts** | Uses Segoe UI from Windows (falls back to a built-in font) |
| **Optional** | An AI agent to watch: Antigravity, Claude Code, Gemini CLI, Codex CLI, Cursor, an MCP client, or any script that can call a local HTTP API |

### Does it work on Linux or macOS?

**No, not currently.** The desktop window, taskbar walking, window-top walking, tray icon and menus are built directly on Windows Win32 APIs. The state machine, renderer and agent connectors are plain Go and could be reused for a port, but there is no Linux or macOS window layer yet. It also will not run under Wine in any supported way.

---

## Quick Start

### 1. Download (Prebuilt `.exe`)

Download the latest Windows binaries directly from [**GitHub Releases**](https://github.com/LordFaisal/Little-Figure/releases/latest):

- **`little-figure.exe`** — the desktop companion (double-click to run, no Go installation required)
- **`little-figure-cli.exe`** — optional CLI tool for hooks, MCP, and `send`

### 2. Or Build from Source

```powershell
go build -ldflags="-s -w -H=windowsgui" -o little-figure.exe ./cmd/little-figure
go build -ldflags="-s -w" -o little-figure-cli.exe ./cmd/little-figure-cli
.\little-figure.exe
```

Once launched, your character appears above the bottom-right taskbar (and adds an icon to your Windows System Tray). If you are actively chatting in **Antigravity**, **Claude Code**, or **Gemini CLI**, it connects automatically!

---

## Connecting Any Agent

### A. Antigravity (Zero-Config + Optional Hooks)
Little Figure automatically tails active Antigravity transcripts (`~/.gemini/antigravity/brain/`).  
To also enable instant lifecycle hooks in a workspace:
```powershell
.\little-figure.exe install-hooks
```
*(Or right-click the figure → **Auto-Connect Local Agent Hooks**).*

### B. Claude Code / Gemini CLI / Codex Hooks
One command wires up both Claude Code and Gemini CLI globally (backs up your settings first, keeps your existing hooks, safe to re-run):
```powershell
.\little-figure-cli.exe install-global
```
Or do it by hand with these snippets (the right-click **Auto-Connect Local Agent Hooks** item also runs it):
See ready-to-use snippets in [`examples/hooks/`](./examples/hooks/):
- [`claude_code_settings.json`](./examples/hooks/claude_code_settings.json) → `~/.claude/settings.json`
- [`gemini_cli_settings.json`](./examples/hooks/gemini_cli_settings.json) → `~/.gemini/settings.json`

### C. MCP Server (Antigravity, Claude Desktop, Cursor, Windsurf, Cline)
Add [`examples/hooks/mcp_config.json`](./examples/hooks/mcp_config.json) to your agent's MCP config:
```json
{
  "mcpServers": {
    "little-figure": {
      "command": "C:\\path\\to\\little-figure.exe",
      "args": ["mcp"]
    }
  }
}
```
Exposes 3 MCP tools to the connected model:
- `set_figure_state(status, bubble, sub_kind, agent)`
- `figure_say(message, style, duration_ms)`
- `ask_user_on_desktop(prompt, choices)` — waits for the user to click a choice button right on the desktop figure!

### D. CLI & Custom Scripts (Python / JS / Curl)
Push any state from terminal or scripts:
```powershell
.\little-figure.exe send --agent "my-bot" --status working --kind coding --bubble "Building feature..."
.\little-figure.exe send --agent "my-bot" --status needs_action --bubble "Approve deploy?"
.\little-figure.exe send --agent "my-bot" --status done --bubble "All done!"
```
Or `POST` JSON directly to `http://127.0.0.1:47831/api/state` — see [`examples/python_agent_demo.py`](./examples/python_agent_demo.py).

---

## Project Structure

```text
cmd/little-figure/main.go       # Entrypoint: Win32 companion, `send`, `install-hooks`
cmd/little-figure-cli/main.go   # Console CLI: `hook`, `mcp`, `send`, `install-hooks`, `install-global`
internal/state/state.go         # Thread-safe agent state machine, dialogue, interactive choices
internal/config/config.go       # Persistent preferences (~/.little-figure/config.json)
internal/render/                # Pure-Go anti-aliased 2D SDF renderer, Segoe UI/GoFont text, 4 skins, particles
internal/win32/                 # Pure-Go Win32 UpdateLayeredWindow, physics, input, and tray/context menu
internal/agents/                # Local HTTP + file server, live watchers (AGY/Claude/Gemini), hooks, MCP server
examples/                       # Python demo & hook/MCP config snippets
```

---

## License

This project is licensed under the **GNU General Public License v3.0 (GPL-3.0)** — see the [`LICENSE`](./LICENSE) file for details.
