package agents

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/LordFaisal/Little-Figure/internal/state"
)

// RunHookCLI processes a lifecycle hook payload from ANY supported coding agent (Antigravity, Claude Code, Gemini CLI, Codex, Cursor),
// updates the desktop figure in <10ms, and prints the non-blocking JSON response required by that agent.
func RunHookCLI(port int, agentHint, eventHint string, extraArgs []string) int {
	var raw []byte
	// Check stdin if piped
	if st, err := os.Stdin.Stat(); err == nil && (st.Mode()&os.ModeCharDevice) == 0 {
		raw, _ = io.ReadAll(io.LimitReader(os.Stdin, 256*1024))
	}
	// Codex legacy `notify` passes JSON as the last CLI argument
	if len(raw) == 0 && len(extraArgs) > 0 {
		lastArg := strings.TrimSpace(extraArgs[len(extraArgs)-1])
		if strings.HasPrefix(lastArg, "{") {
			raw = []byte(lastArg)
		}
	}

	var payload map[string]interface{}
	_ = json.Unmarshal(raw, &payload)

	evName := eventHint
	if evName == "" {
		evName = firstString(payload, "hookEventName", "hook_event_name", "type", "event")
	}

	agent := strings.ToLower(strings.TrimSpace(agentHint))
	if agent == "" || agent == "auto" {
		agent = detectAgentFromHook(payload, evName)
	}

	toolName := extractHookToolName(payload)
	errText := firstString(payload, "error")
	termReason := firstString(payload, "terminationReason", "stop_reason")
	notifMsg := firstString(payload, "message", "title", "reason")

	update := mapHookToUpdate(agent, evName, toolName, errText, termReason, notifMsg)
	if update.Status != "" || update.Bubble != "" {
		_ = SendEvent(port, update)
	}

	// Emit valid non-blocking hook stdout contract for the calling agent!
	if evName == "PreToolUse" && hasKey(payload, "stepIdx") {
		// Antigravity PreToolUse requires {"decision": "allow"} (or "ask" to defer to normal permissions — wait:
		// in Antigravity, returning "allow" auto-allows! We NEVER want a companion pet to bypass safety prompts,
		// so we only hook PreInvocation, PostToolUse, and Stop in Antigravity, and if someone hooks PreToolUse we return {"decision":"ask"}!)
		_, _ = fmt.Fprintln(os.Stdout, `{"decision":"ask"}`)
		return 0
	}
	_, _ = fmt.Fprintln(os.Stdout, `{}`)
	return 0
}

func detectAgentFromHook(p map[string]interface{}, evName string) string {
	if hasKey(p, "conversationId") || hasKey(p, "artifactDirectoryPath") {
		return "antigravity"
	}
	if strings.Contains(evName, "BeforeTool") || strings.Contains(evName, "AfterTool") || strings.Contains(evName, "BeforeAgent") || strings.Contains(evName, "AfterAgent") {
		return "gemini"
	}
	if evName == "agent-turn-complete" || hasKey(p, "thread-id") {
		return "codex"
	}
	if hasKey(p, "session_id") || hasKey(p, "transcript_path") {
		return "claude"
	}
	return "auto"
}

func extractHookToolName(p map[string]interface{}) string {
	if s := firstString(p, "tool_name", "toolName"); s != "" {
		return s
	}
	if tc, ok := p["toolCall"].(map[string]interface{}); ok {
		if s := firstString(tc, "name"); s != "" {
			return s
		}
	}
	if tc, ok := p["tool_input"].(map[string]interface{}); ok {
		if s := firstString(tc, "command"); s != "" {
			return "Bash"
		}
	}
	return ""
}

func mapHookToUpdate(agent, evName, toolName, errText, termReason, notifMsg string) state.EventUpdate {
	label := state.FriendlyAgentName(agent)
	switch evName {
	case "SessionStart":
		return state.EventUpdate{
			Agent: agent, AgentLabel: label, Status: state.StatusIdle,
			Bubble: label + " connected!", BubbleKind: state.BubbleSpeech,
		}
	case "UserPromptSubmit", "PreInvocation", "BeforeAgent", "BeforeModel":
		return state.EventUpdate{
			Agent: agent, AgentLabel: label, Status: state.StatusThinking,
			Bubble: "Thinking…", BubbleKind: state.BubbleThought,
		}
	case "PreToolUse", "BeforeTool":
		if toolName == "ask_question" || toolName == "AskUserQuestion" {
			return state.EventUpdate{
				Agent: agent, AgentLabel: label, Status: state.StatusNeedsAction,
				Bubble: "Got a question for you!", BubbleKind: state.BubbleAlert,
			}
		}
		sub, msg := classifyGenericTool(toolName)
		return state.EventUpdate{
			Agent: agent, AgentLabel: label, Status: state.StatusWorking,
			SubKind: sub, Bubble: msg, BubbleKind: state.BubbleThought,
		}
	case "PermissionRequest":
		msg := "Need your permission!"
		if toolName != "" {
			msg = "Approve " + toolName + "?"
		}
		return state.EventUpdate{
			Agent: agent, AgentLabel: label, Status: state.StatusNeedsAction,
			Bubble: msg, BubbleKind: state.BubbleAlert,
		}
	case "Notification":
		lower := strings.ToLower(notifMsg)
		if strings.Contains(lower, "permission") || strings.Contains(lower, "waiting") || strings.Contains(lower, "input") || strings.Contains(lower, "approve") || notifMsg != "" {
			msg := notifMsg
			if msg == "" {
				msg = "Needs your attention!"
			}
			return state.EventUpdate{
				Agent: agent, AgentLabel: label, Status: state.StatusNeedsAction,
				Bubble: msg, BubbleKind: state.BubbleAlert,
			}
		}
	case "PostToolUse", "AfterTool", "PostInvocation", "AfterModel":
		if errText != "" {
			return state.EventUpdate{
				Agent: agent, AgentLabel: label, Status: state.StatusError,
				Bubble: "Tool hit an error!", BubbleKind: state.BubbleAlert,
			}
		}
		return state.EventUpdate{
			Agent: agent, AgentLabel: label, Status: state.StatusThinking,
			Bubble: "Checking results…", BubbleKind: state.BubbleThought,
		}
	case "Stop", "AfterAgent", "SessionEnd", "agent-turn-complete":
		if termReason == "ERROR" || errText != "" {
			return state.EventUpdate{
				Agent: agent, AgentLabel: label, Status: state.StatusError,
				Bubble: "Stopped with an error!", BubbleKind: state.BubbleAlert,
			}
		}
		return state.EventUpdate{
			Agent: agent, AgentLabel: label, Status: state.StatusDone,
			Bubble: "All done! Task complete!", BubbleKind: state.BubbleHappy,
		}
	}
	return state.EventUpdate{}
}

func firstString(m map[string]interface{}, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func hasKey(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	_, ok := m[key]
	return ok
}

// InstallWorkspaceAGYHooks writes a clean, safe `.agents/hooks.json` in targetDir so Antigravity pushes instant lifecycle updates!
func InstallWorkspaceAGYHooks(targetDir, exePath string) error {
	agentsDir := filepath.Join(targetDir, ".agents")
	if err := os.MkdirAll(agentsDir, 0755); err != nil {
		return err
	}
	hooksFile := filepath.Join(agentsDir, "hooks.json")

	// Read existing hooks.json if present so we never clobber user hooks!
	existing := make(map[string]interface{})
	if data, err := os.ReadFile(hooksFile); err == nil && len(data) > 0 {
		_ = json.Unmarshal(data, &existing)
	}

	// Prefer adjacent little-figure-cli.exe on Windows so console shells & hooks wait synchronously on stdout!
	cliCand := filepath.Join(filepath.Dir(exePath), "little-figure-cli.exe")
	if _, err := os.Stat(cliCand); err == nil {
		exePath = cliCand
	}
	quotedExe := fmt.Sprintf(`"%s"`, filepath.Clean(exePath))
	// Note: we deliberately hook PreInvocation, PostToolUse, and Stop (never overriding PreToolUse permission gates!)
	existing["little-figure"] = map[string]interface{}{
		"enabled": true,
		"PreInvocation": []map[string]interface{}{
			{"type": "command", "command": quotedExe + " hook --agent antigravity --event PreInvocation", "timeout": 5},
		},
		"PostToolUse": []map[string]interface{}{
			{
				"matcher": "*",
				"hooks": []map[string]interface{}{
					{"type": "command", "command": quotedExe + " hook --agent antigravity --event PostToolUse", "timeout": 5},
				},
			},
		},
		"Stop": []map[string]interface{}{
			{"type": "command", "command": quotedExe + " hook --agent antigravity --event Stop", "timeout": 5},
		},
	}

	out, err := json.MarshalIndent(existing, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(hooksFile, out, 0644)
}
