package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/LordFaisal/Little-Figure/internal/agents"
	"github.com/LordFaisal/Little-Figure/internal/config"
	"github.com/LordFaisal/Little-Figure/internal/state"
)

func main() {
	cfg := config.Load()
	if len(os.Args) < 2 {
		fmt.Println("Usage: little-figure-cli <hook|mcp|send|install-hooks> [flags]")
		return
	}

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

		if err := agents.SendEvent(*port, state.EventUpdate{
			Agent:      *agent,
			AgentLabel: state.FriendlyAgentName(*agent),
			Status:     state.AgentStatus(*status),
			SubKind:    state.WorkSubKind(*subKind),
			Bubble:     *bubble,
			BubbleKind: state.BubbleStyle(*style),
			DurationMs: *dur,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("ok")

	case "install-global":
		exe, _ := os.Executable()
		msg, err := agents.InstallGlobalHooks(exe)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(msg)

	case "install-hooks":
		cwd, _ := os.Getwd()
		exe, _ := os.Executable()
		if err := agents.InstallWorkspaceAGYHooks(cwd, exe); err != nil {
			fmt.Fprintf(os.Stderr, "failed to install hooks: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Installed Antigravity lifecycle hooks in %s\\.agents\\hooks.json\n", cwd)
	}
}
