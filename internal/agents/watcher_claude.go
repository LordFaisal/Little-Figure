package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LordFaisal/Little-Figure/internal/state"
)

type claudeLogEntry struct {
	Type    string `json:"type"`
	Message struct {
		Role       string          `json:"role"`
		StopReason string          `json:"stop_reason"`
		Content    json.RawMessage `json:"content"`
	} `json:"message"`
}

type claudeContentBlock struct {
	Type  string                 `json:"type"`
	Name  string                 `json:"name"`
	Text  string                 `json:"text"`
	Input map[string]interface{} `json:"input"`
}

// WatchClaudeCode monitors ~/.claude/projects/**/*.jsonl in real time so Claude Code works zero-config!
func WatchClaudeCode(ctx context.Context, store *state.Store) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	projectsRoot := filepath.Join(home, ".claude", "projects")

	var activeFile string
	var offset int64
	var initialized bool
	var pendingApprovalAt time.Time
	var pendingTool string

	ticker := time.NewTicker(800 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			newest, modTime := findNewestJSONLRecursive(projectsRoot)
			if newest == "" {
				continue
			}
			if !initialized {
				initialized = true
				activeFile = newest
				if st, err := os.Stat(newest); err == nil {
					if time.Since(modTime) > 90*time.Second {
						offset = st.Size()
						continue
					}
					if st.Size() > 16384 {
						offset = st.Size() - 16384
					}
				}
			} else if newest != activeFile {
				activeFile = newest
				offset = 0
				pendingApprovalAt = time.Time{}
			}

			newOffset, updates, awaitingTool := readNewClaudeLines(activeFile, offset)
			offset = newOffset
			if len(updates) > 0 {
				last := updates[len(updates)-1]
				store.Apply(last)
				if awaitingTool != "" {
					pendingTool = awaitingTool
					pendingApprovalAt = time.Now().Add(7 * time.Second)
				} else {
					pendingApprovalAt = time.Time{}
					pendingTool = ""
				}
			} else if !pendingApprovalAt.IsZero() && time.Now().After(pendingApprovalAt) {
				// If Claude emitted a tool_use and nothing came back after 7s, it may be waiting on user tool permission!
				pendingApprovalAt = time.Time{}
				store.Apply(state.EventUpdate{
					Agent:      "claude",
					AgentLabel: "Claude Code",
					Status:     state.StatusNeedsAction,
					Bubble:     "Check Claude (" + pendingTool + ")!",
					BubbleKind: state.BubbleAlert,
				})
			}
		}
	}
}

func findNewestJSONLRecursive(root string) (string, time.Time) {
	var bestPath string
	var bestTime time.Time
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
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

func readNewClaudeLines(path string, offset int64) (int64, []state.EventUpdate, string) {
	f, err := os.Open(path)
	if err != nil {
		return offset, nil, ""
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return offset, nil, ""
	}
	if st.Size() < offset {
		offset = 0
	}
	if st.Size() == offset {
		return offset, nil, ""
	}
	if offset > 0 {
		_, _ = f.Seek(offset, 0)
	}

	reader := bufio.NewReaderSize(f, 64*1024)
	pos := offset
	if offset > 0 {
		prev := make([]byte, 1)
		if _, err := f.ReadAt(prev, offset-1); err == nil && prev[0] != '\n' {
			line, err := reader.ReadBytes('\n')
			pos += int64(len(line))
			if err != nil {
				return pos, nil, ""
			}
		}
	}

	var updates []state.EventUpdate
	var lastPendingTool string

	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			pos += int64(len(line))
			if ev, toolWait, ok := parseClaudeLine(line); ok {
				updates = append(updates, ev)
				lastPendingTool = toolWait
			}
		}
		if err != nil {
			break
		}
	}
	return pos, updates, lastPendingTool
}

func parseClaudeLine(raw []byte) (state.EventUpdate, string, bool) {
	var entry claudeLogEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		return state.EventUpdate{}, "", false
	}

	switch entry.Type {
	case "user":
		return state.EventUpdate{
			Agent:      "claude",
			AgentLabel: "Claude Code",
			Status:     state.StatusThinking,
			Bubble:     "Thinking…",
			BubbleKind: state.BubbleThought,
		}, "", true

	case "assistant":
		var blocks []claudeContentBlock
		_ = json.Unmarshal(entry.Message.Content, &blocks)

		for _, b := range blocks {
			if b.Type == "tool_use" {
				if b.Name == "AskUserQuestion" {
					return state.EventUpdate{
						Agent:      "claude",
						AgentLabel: "Claude Code",
						Status:     state.StatusNeedsAction,
						Bubble:     "Claude has a question!",
						BubbleKind: state.BubbleAlert,
					}, "", true
				}
				sub, label := classifyGenericTool(b.Name)
				return state.EventUpdate{
					Agent:      "claude",
					AgentLabel: "Claude Code",
					Status:     state.StatusWorking,
					SubKind:    sub,
					Bubble:     label,
					BubbleKind: state.BubbleThought,
				}, b.Name, true
			}
		}

		if entry.Message.StopReason == "end_turn" {
			return state.EventUpdate{
				Agent:      "claude",
				AgentLabel: "Claude Code",
				Status:     state.StatusDone,
				Bubble:     "Claude finished!",
				BubbleKind: state.BubbleHappy,
			}, "", true
		}

		for _, b := range blocks {
			if b.Type == "thinking" {
				return state.EventUpdate{
					Agent:      "claude",
					AgentLabel: "Claude Code",
					Status:     state.StatusThinking,
					Bubble:     "Reasoning…",
					BubbleKind: state.BubbleThought,
				}, "", true
			}
		}
	}

	return state.EventUpdate{}, "", false
}

func classifyGenericTool(toolName string) (state.WorkSubKind, string) {
	lower := strings.ToLower(toolName)
	switch {
	case strings.Contains(lower, "edit") || strings.Contains(lower, "write") || strings.Contains(lower, "replace") || strings.Contains(lower, "patch"):
		return state.WorkCoding, "Writing code…"
	case strings.Contains(lower, "bash") || strings.Contains(lower, "cmd") || strings.Contains(lower, "command") || strings.Contains(lower, "shell") || strings.Contains(lower, "exec"):
		return state.WorkTerminal, "Running command…"
	case strings.Contains(lower, "read") || strings.Contains(lower, "grep") || strings.Contains(lower, "glob") || strings.Contains(lower, "search") || strings.Contains(lower, "fetch"):
		return state.WorkSearch, "Searching & reading…"
	default:
		if toolName != "" {
			return state.WorkGeneric, "Using " + toolName + "…"
		}
		return state.WorkGeneric, "Working on it…"
	}
}
