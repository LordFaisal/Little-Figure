package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const hookMarker = "little-figure-cli"

// InstallGlobalHooks wires Little Figure into the user's global Claude Code
// (~/.claude/settings.json) and Gemini CLI (~/.gemini/settings.json) configs.
// Existing settings are preserved: the file is backed up once per run, any
// previous Little Figure entries are replaced (idempotent), and everything else is kept.
// Only agents whose config directory exists are touched. Returns a human summary.
func InstallGlobalHooks(exePath string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	cli := resolveCLI(exePath)
	var done []string

	if dirExists(filepath.Join(home, ".claude")) {
		events := map[string]string{
			"UserPromptSubmit":  "",
			"PreToolUse":        "*",
			"PermissionRequest": "*",
			"Notification":      "",
			"Stop":              "",
		}
		if err := mergeHooks(filepath.Join(home, ".claude", "settings.json"), cli, "claude", events, false, false); err != nil {
			return "", fmt.Errorf("claude: %w", err)
		}
		done = append(done, "Claude Code")
	}
	if dirExists(filepath.Join(home, ".gemini")) {
		events := map[string]string{
			"BeforeAgent": "",
			"BeforeTool":  "*",
			"AfterAgent":  "",
		}
		if err := mergeHooks(filepath.Join(home, ".gemini", "settings.json"), cli, "gemini", events, true, true); err != nil {
			return "", fmt.Errorf("gemini: %w", err)
		}
		done = append(done, "Gemini CLI")
	}
	if len(done) == 0 {
		return "No Claude Code or Gemini CLI config found.", nil
	}
	return "Connected globally: " + strings.Join(done, " + "), nil
}

func resolveCLI(exePath string) string {
	cand := filepath.Join(filepath.Dir(exePath), "little-figure-cli.exe")
	if _, err := os.Stat(cand); err == nil {
		exePath = cand
	}
	// Forward slashes work in cmd, PowerShell and the bash shells agents may use.
	return filepath.ToSlash(filepath.Clean(exePath))
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func mergeHooks(file, cli, agent string, events map[string]string, named, withMCP bool) error {
	root := map[string]interface{}{}
	if data, err := os.ReadFile(file); err == nil {
		if len(strings.TrimSpace(string(data))) > 0 {
			if err := json.Unmarshal(data, &root); err != nil {
				return fmt.Errorf("%s is not valid JSON, refusing to modify: %w", file, err)
			}
		}
		backup := fmt.Sprintf("%s.little-figure-backup-%s", file, time.Now().Format("20060102-150405"))
		if err := os.WriteFile(backup, data, 0600); err != nil {
			return err
		}
	}

	hooks, _ := root["hooks"].(map[string]interface{})
	if hooks == nil {
		hooks = map[string]interface{}{}
	}
	for ev, matcher := range events {
		groups, _ := hooks[ev].([]interface{})
		groups = stripOurs(groups)
		entry := map[string]interface{}{"type": "command", "command": fmt.Sprintf(`"%s" hook --agent %s --event %s`, cli, agent, ev)}
		if named {
			entry["name"] = "little-figure-" + strings.ToLower(ev)
		}
		group := map[string]interface{}{"hooks": []interface{}{entry}}
		if matcher != "" {
			group["matcher"] = matcher
		}
		hooks[ev] = append(groups, group)
	}
	root["hooks"] = hooks

	if withMCP {
		servers, _ := root["mcpServers"].(map[string]interface{})
		if servers == nil {
			servers = map[string]interface{}{}
		}
		servers["little-figure"] = map[string]interface{}{"command": cli, "args": []string{"mcp"}}
		root["mcpServers"] = servers
	}

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, out, 0644)
}

// stripOurs removes previously installed Little Figure hook commands from a list of hook groups.
func stripOurs(groups []interface{}) []interface{} {
	var kept []interface{}
	for _, g := range groups {
		gm, ok := g.(map[string]interface{})
		if !ok {
			kept = append(kept, g)
			continue
		}
		inner, _ := gm["hooks"].([]interface{})
		var rest []interface{}
		for _, h := range inner {
			if hm, ok := h.(map[string]interface{}); ok {
				if cmd, _ := hm["command"].(string); strings.Contains(cmd, hookMarker) {
					continue
				}
			}
			rest = append(rest, h)
		}
		if len(rest) == 0 && len(inner) > 0 {
			continue
		}
		gm["hooks"] = rest
		kept = append(kept, gm)
	}
	return kept
}
