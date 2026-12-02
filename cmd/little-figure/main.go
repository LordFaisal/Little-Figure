package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/LordFaisal/Little-Figure/internal/agents"
	"github.com/LordFaisal/Little-Figure/internal/config"
	"github.com/LordFaisal/Little-Figure/internal/state"
	"github.com/LordFaisal/Little-Figure/internal/win32"
)

func main() {
	cfg := config.Load()

	if len(os.Args) > 1 {
		sub := strings.ToLower(strings.TrimSpace(os.Args[1]))
		switch sub {
		case "hook":
			fs := flag.NewFlagSet("hook", flag.ContinueOnError)
			agent := fs.String("agent", "auto", "Agent type (auto, antigravity, claude, gemini, codex)")
			event := fs.String("event", "", "Optional explicit hook event name")
			port := fs.Int("port", cfg.Port, "Local HTTP port of Little Figure")
			_ = fs.Parse(os.Args[2:])
			os.Exit(agents.RunHookCLI(*port, *agent, *event, fs.Args()))

		case "mcp":
			fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
			port := fs.Int("port", cfg.Port, "Local HTTP port of Little Figure")
			_ = fs.Parse(os.Args[2:])
			os.Exit(agents.RunMCPServer(*port))

		case "send":
			fs := flag.NewFlagSet("send", flag.ContinueOnError)
			agent := fs.String("agent", "custom", "Agent identifier")
			status := fs.String("status", "working", "Status: idle, sleeping, thinking, working, needs_action, done, error")
			subKind := fs.String("kind", "", "Work sub-kind: coding, terminal, searching")
			bubble := fs.String("bubble", "", "Words to display in the figure's bubble")
			style := fs.String("style", "", "Bubble style: thought, speech, alert, happy")
			dur := fs.Int("duration", 0, "Bubble duration in milliseconds")
			port := fs.Int("port", cfg.Port, "Local HTTP port")
			_ = fs.Parse(os.Args[2:])

			err := agents.SendEvent(*port, state.EventUpdate{
				Agent:      *agent,
				AgentLabel: state.FriendlyAgentName(*agent),
				Status:     state.AgentStatus(*status),
				SubKind:    state.WorkSubKind(*subKind),
				Bubble:     *bubble,
				BubbleKind: state.BubbleStyle(*style),
				DurationMs: *dur,
			})
			if err != nil {
				fmt.Fprintf(os.Stderr, "error: %v\n", err)
				os.Exit(1)
			}
			fmt.Println("ok")
			return

		case "install-hooks":
			cwd, _ := os.Getwd()
			exe, _ := os.Executable()
			if err := agents.InstallWorkspaceAGYHooks(cwd, exe); err != nil {
				fmt.Fprintf(os.Stderr, "failed to install hooks: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Installed Antigravity lifecycle hooks in %s\\.agents\\hooks.json\n", cwd)
			return

		case "-h", "--help", "help":
			printUsage()
			return
		}
	}

	// Default mode: Launch the lightweight native Win32 Desktop Figure!
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	snapCfg := cfg.Snapshot()
	store := state.NewStore(snapCfg.AgentFilter, snapCfg.MutedBubble)

	// Start localhost HTTP server + fallback ~/.little-figure/state.json watcher
	srv := agents.NewServer(snapCfg.Port, store)
	_ = srv.Start(ctx)

	// Start zero-config live watchers for Antigravity, Claude Code, and Gemini CLI!
	go agents.WatchAntigravity(ctx, store)
	go agents.WatchClaudeCode(ctx, store)
	go agents.WatchGeminiCLI(ctx, store)

	app := win32.NewApp(cfg, store, func() string {
		cwd, _ := os.Getwd()
		exe, _ := os.Executable()
		if err := agents.InstallWorkspaceAGYHooks(cwd, exe); err != nil {
			return "Hook setup error: " + err.Error()
		}
		msg, gerr := agents.InstallGlobalHooks(exe)
		if gerr != nil {
			return "Global setup error: " + gerr.Error()
		}
		return "Workspace hooks connected! " + msg
	})

	if err := app.Run(); err != nil {
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`Little Figure — Lightweight Multi-Agent Desktop Companion

Usage:
  little-figure.exe                  Launch the desktop character companion
  little-figure.exe send [flags]     Push a state or speech bubble update from any script/agent
  little-figure.exe hook [flags]     Universal lifecycle hook handler (Antigravity, Claude, Gemini, Codex)
  little-figure.exe mcp              Run built-in stdio MCP server for direct AI model control
  little-figure.exe install-hooks    Generate .agents/hooks.json in the current workspace`)
}
