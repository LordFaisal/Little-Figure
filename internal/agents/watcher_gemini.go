package agents

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LordFaisal/Little-Figure/internal/state"
)

type geminiChatFile struct {
	Messages []struct {
		Type      string `json:"type"` // "user" or "gemini"
		Content   string `json:"content"`
		ToolCalls []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"toolCalls"`
	} `json:"messages"`
}

// WatchGeminiCLI monitors ~/.gemini/tmp/**/chats/*.json so Gemini CLI sessions update the figure zero-config!
func WatchGeminiCLI(ctx context.Context, store *state.Store) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	tmpRoot := filepath.Join(home, ".gemini", "tmp")

	var lastFile string
	var lastMod time.Time
	var initialized bool

	ticker := time.NewTicker(1100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			newest, mod := findNewestGeminiChat(tmpRoot)
			if newest == "" {
				continue
			}
			if !initialized {
				initialized = true
				lastFile = newest
				lastMod = mod
				if time.Since(mod) > 90*time.Second {
					continue
				}
			} else if newest == lastFile && !mod.After(lastMod) {
				continue
			}

			lastFile = newest
			lastMod = mod
			if ev, ok := parseGeminiChatFile(newest); ok {
				store.Apply(ev)
			}
		}
	}
}

func findNewestGeminiChat(root string) (string, time.Time) {
	var bestPath string
	var bestTime time.Time
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".json") || !strings.Contains(filepath.ToSlash(path), "/chats/") {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(bestTime) {
			bestTime = info.ModTime()
			bestPath = path
		}
		return nil
	})
	return bestPath, bestTime
}

func parseGeminiChatFile(path string) (state.EventUpdate, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return state.EventUpdate{}, false
	}
	var chat geminiChatFile
	if err := json.Unmarshal(data, &chat); err != nil || len(chat.Messages) == 0 {
		return state.EventUpdate{}, false
	}

	last := chat.Messages[len(chat.Messages)-1]
	if last.Type == "user" {
		return state.EventUpdate{
			Agent:      "gemini",
			AgentLabel: "Gemini CLI",
			Status:     state.StatusThinking,
			Bubble:     "Gemini is thinking…",
			BubbleKind: state.BubbleThought,
		}, true
	}

	for _, tc := range last.ToolCalls {
		st := strings.ToLower(tc.Status)
		if strings.Contains(st, "confirm") || strings.Contains(st, "await") {
			return state.EventUpdate{
				Agent:      "gemini",
				AgentLabel: "Gemini CLI",
				Status:     state.StatusNeedsAction,
				Bubble:     "Approve " + tc.Name + " in Gemini!",
				BubbleKind: state.BubbleAlert,
			}, true
		}
		if st == "executing" || st == "scheduled" || st == "validating" {
			sub, label := classifyGenericTool(tc.Name)
			return state.EventUpdate{
				Agent:      "gemini",
				AgentLabel: "Gemini CLI",
				Status:     state.StatusWorking,
				SubKind:    sub,
				Bubble:     label,
				BubbleKind: state.BubbleThought,
			}, true
		}
	}

	return state.EventUpdate{
		Agent:      "gemini",
		AgentLabel: "Gemini CLI",
		Status:     state.StatusDone,
		Bubble:     "Gemini finished!",
		BubbleKind: state.BubbleHappy,
	}, true
}
