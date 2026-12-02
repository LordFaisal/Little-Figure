package agents

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/LordFaisal/Little-Figure/internal/state"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  interface{}     `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// RunMCPServer runs a lightweight Stdio Model Context Protocol (MCP) server (`little-figure mcp`).
// Any MCP-capable AI agent (Antigravity, Claude, Gemini CLI, Cursor, Windsurf, Cline) can directly speak through
// or ask interactive questions via your desktop figure!
func RunMCPServer(port int) int {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}
		// Notifications have no ID and expect no response
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}

		resp := handleMCPRequest(port, req)
		out, err := json.Marshal(resp)
		if err != nil {
			continue
		}
		_, _ = fmt.Fprintf(os.Stdout, "%s\n", out)
	}
	return 0
}

func handleMCPRequest(port int, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]interface{}{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]interface{}{
					"tools": map[string]interface{}{},
				},
				"serverInfo": map[string]interface{}{
					"name":    "little-figure",
					"version": "1.0.0",
				},
			},
		}

	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]interface{}{}}

	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]interface{}{
				"tools": []map[string]interface{}{
					{
						"name":        "set_figure_state",
						"description": "Update the user's desktop character figure to reflect your current state (thinking, working, needs_action, done, error, idle) and thinking/speech bubble.",
						"inputSchema": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"agent":    map[string]interface{}{"type": "string", "description": "Agent name, e.g. Antigravity, Claude, Gemini"},
								"status":   map[string]interface{}{"type": "string", "enum": []string{"thinking", "working", "needs_action", "done", "error", "idle"}},
								"sub_kind": map[string]interface{}{"type": "string", "enum": []string{"coding", "terminal", "searching"}},
								"bubble":   map[string]interface{}{"type": "string", "description": "Short friendly words shown in the bubble over the figure"},
							},
							"required": []string{"status"},
						},
					},
					{
						"name":        "figure_say",
						"description": "Display a talking or thinking bubble over the desktop character figure to communicate with the user.",
						"inputSchema": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"message":     map[string]interface{}{"type": "string", "description": "Short message for the user"},
								"style":       map[string]interface{}{"type": "string", "enum": []string{"speech", "thought", "happy", "alert"}},
								"duration_ms": map[string]interface{}{"type": "integer", "description": "How long to show the bubble in milliseconds (default 6000)"},
							},
							"required": []string{"message"},
						},
					},
					{
						"name":        "ask_user_on_desktop",
						"description": "Ask the user a quick question with clickable choice buttons directly over their desktop figure and return their clicked answer.",
						"inputSchema": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"prompt":  map[string]interface{}{"type": "string", "description": "Short question shown in the figure's alert bubble"},
								"choices": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "Up to 3 short button labels, e.g. ['Yes', 'Skip']"},
							},
							"required": []string{"prompt"},
						},
					},
				},
			},
		}

	case "tools/call":
		var call struct {
			Name      string                 `json:"name"`
			Arguments map[string]interface{} `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &call); err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: err.Error()}}
		}
		text, isErr := executeMCPTool(port, call.Name, call.Arguments)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]interface{}{
				"content": []map[string]interface{}{
					{"type": "text", "text": text},
				},
				"isError": isErr,
			},
		}

	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func executeMCPTool(port int, name string, args map[string]interface{}) (string, bool) {
	if port <= 0 {
		port = 47831
	}
	switch name {
	case "set_figure_state":
		agent := firstString(args, "agent")
		if agent == "" {
			agent = "mcp"
		}
		ev := state.EventUpdate{
			Agent:      agent,
			AgentLabel: state.FriendlyAgentName(agent),
			Status:     state.AgentStatus(firstString(args, "status")),
			SubKind:    state.WorkSubKind(firstString(args, "sub_kind")),
			Bubble:     firstString(args, "bubble"),
		}
		if err := SendEvent(port, ev); err != nil {
			return "Failed to update figure: " + err.Error(), true
		}
		return "Desktop figure updated to state '" + string(ev.Status) + "'.", false

	case "figure_say":
		msg := firstString(args, "message")
		style := state.BubbleStyle(firstString(args, "style"))
		dur := 6000
		if d, ok := args["duration_ms"].(float64); ok && d > 0 {
			dur = int(d)
		}
		ev := state.EventUpdate{
			Agent:      "mcp",
			Bubble:     msg,
			BubbleKind: style,
			DurationMs: dur,
		}
		if err := SendEvent(port, ev); err != nil {
			return "Failed to display bubble: " + err.Error(), true
		}
		return "Displayed bubble on desktop figure: " + msg, false

	case "ask_user_on_desktop":
		prompt := firstString(args, "prompt")
		var choices []string
		if raw, ok := args["choices"].([]interface{}); ok {
			for _, item := range raw {
				if s, ok := item.(string); ok && s != "" {
					choices = append(choices, s)
				}
			}
		}
		body, _ := json.Marshal(map[string]interface{}{
			"agent":      "mcp",
			"prompt":     prompt,
			"choices":    choices,
			"timeout_ms": 90000,
		})
		client := &http.Client{Timeout: 95 * time.Second}
		resp, err := client.Post(fmt.Sprintf("http://127.0.0.1:%d/api/ask", port), "application/json", bytes.NewReader(body))
		if err != nil {
			return "Desktop figure is not reachable over localhost HTTP: " + err.Error(), true
		}
		defer resp.Body.Close()
		var res struct {
			OK     bool   `json:"ok"`
			Choice string `json:"choice"`
			Error  string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&res)
		if !res.OK {
			return "No choice selected: " + res.Error, true
		}
		return "User clicked: " + res.Choice, false
	}
	return "Unknown tool: " + name, true
}
