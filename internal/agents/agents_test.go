package agents

import (
	"encoding/json"
	"testing"

	"github.com/LordFaisal/Little-Figure/internal/state"
)

func TestParseAGYLineStates(t *testing.T) {
	// 1. User input -> Thinking
	uLine := []byte(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"hello"}`)
	ev, ok := parseAGYLine(uLine)
	if !ok || ev.Status != state.StatusThinking {
		t.Fatalf("expected thinking on USER_INPUT, got ok=%v status=%s", ok, ev.Status)
	}

	// 2. Planner tool calls with update_focus + edit_file -> Working (coding) with focus bubble
	workLine := []byte(`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"update_focus","args":{"focus":"\"Building cute desktop figure\""}},{"name":"edit_file","args":{"Path":"main.go"}}]}`)
	ev, ok = parseAGYLine(workLine)
	if !ok || ev.Status != state.StatusWorking || ev.SubKind != state.WorkCoding {
		t.Fatalf("expected working/coding, got ok=%v status=%s sub=%s", ok, ev.Status, ev.SubKind)
	}
	if ev.Bubble != "Building cute desktop figure" {
		t.Fatalf("unexpected bubble: %q", ev.Bubble)
	}

	// 3. Planner ask_question -> NeedsAction
	askLine := []byte(`{"step_index":3,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"ask_question","args":{}}]}`)
	ev, ok = parseAGYLine(askLine)
	if !ok || ev.Status != state.StatusNeedsAction {
		t.Fatalf("expected needs_action on ask_question, got ok=%v status=%s", ok, ev.Status)
	}

	// 4. Final Planner response with no tool_calls -> Done!
	doneLine := []byte(`{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","content":"Finished everything!"}`)
	ev, ok = parseAGYLine(doneLine)
	if !ok || ev.Status != state.StatusDone {
		t.Fatalf("expected done on final response, got ok=%v status=%s", ok, ev.Status)
	}
}

func TestParseClaudeLineStates(t *testing.T) {
	toolLine := []byte(`{"type":"assistant","message":{"role":"assistant","stop_reason":"tool_use","content":[{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}]}}`)
	ev, waitTool, ok := parseClaudeLine(toolLine)
	if !ok || ev.Status != state.StatusWorking || ev.SubKind != state.WorkTerminal || waitTool != "Bash" {
		t.Fatalf("unexpected claude tool parse: %+v wait=%q ok=%v", ev, waitTool, ok)
	}

	endLine := []byte(`{"type":"assistant","message":{"role":"assistant","stop_reason":"end_turn","content":[{"type":"text","text":"Done!"}]}}`)
	ev, _, ok = parseClaudeLine(endLine)
	if !ok || ev.Status != state.StatusDone {
		t.Fatalf("expected claude done, got %+v ok=%v", ev, ok)
	}
}

func TestHookMappingAndMCPList(t *testing.T) {
	ev := mapHookToUpdate("claude", "PermissionRequest", "Bash", "", "", "")
	if ev.Status != state.StatusNeedsAction || ev.AgentLabel != "Claude Code" {
		t.Fatalf("unexpected permission hook mapping: %+v", ev)
	}

	ev = mapHookToUpdate("gemini", "AfterAgent", "", "", "", "")
	if ev.Status != state.StatusDone || ev.AgentLabel != "Gemini CLI" {
		t.Fatalf("unexpected gemini stop mapping: %+v", ev)
	}

	resp := handleMCPRequest(47831, rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "tools/list",
	})
	if resp.Error != nil || resp.Result == nil {
		t.Fatalf("MCP tools/list failed: %+v", resp)
	}
}
