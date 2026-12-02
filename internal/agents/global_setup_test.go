package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergeHooksPreservesAndIsIdempotent(t *testing.T) {
	f := filepath.Join(t.TempDir(), "settings.json")
	orig := `{"model":"haiku","hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo mine"}]}]}}`
	_ = os.WriteFile(f, []byte(orig), 0644)
	events := map[string]string{"Stop": "", "PreToolUse": "*"}
	for i := 0; i < 2; i++ {
		if err := mergeHooks(f, "C:/x/little-figure-cli.exe", "claude", events, false, true); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(f)
	var root map[string]interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	if root["model"] != "haiku" {
		t.Fatal("lost existing setting")
	}
	stop := root["hooks"].(map[string]interface{})["Stop"].([]interface{})
	if len(stop) != 2 || strings.Count(string(data), "echo mine") != 1 || strings.Count(string(data), "--event Stop") != 1 {
		t.Fatalf("expected user hook + one ours, got %s", data)
	}
	if _, ok := root["mcpServers"]; !ok {
		t.Fatal("mcp missing")
	}
}
