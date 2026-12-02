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

type agyTranscriptEntry struct {
	StepIndex int    `json:"step_index"`
	Source    string `json:"source"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Content   string `json:"content"`
	Thinking  string `json:"thinking"`
	ToolCalls []struct {
		Name string                 `json:"name"`
		Args map[string]interface{} `json:"args"`
	} `json:"tool_calls"`
}

// WatchAntigravity monitors ~/.gemini/antigravity/brain/*/.system_generated/logs/transcript.jsonl in real time!
// Zero setup required: whenever you use Antigravity, Little Figure reflects its live state & focus automatically.
func WatchAntigravity(ctx context.Context, store *state.Store) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	brainRoot := filepath.Join(home, ".gemini", "antigravity", "brain")

	var activeFile string
	var offset int64
	var initialized bool

	ticker := time.NewTicker(650 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			newest, modTime := findNewestAGYTranscript(brainRoot)
			if newest == "" {
				continue
			}
			// Ignore stale sessions untouched for more than 5 minutes on initial boot
			if !initialized {
				initialized = true
				activeFile = newest
				if st, err := os.Stat(newest); err == nil {
					if time.Since(modTime) > 2*time.Minute {
						offset = st.Size()
						continue
					}
					// Read tail of active conversation so the figure immediately knows current state!
					if st.Size() > 16384 {
						offset = st.Size() - 16384
					}
				}
			} else if newest != activeFile {
				activeFile = newest
				offset = 0
			}

			newOffset, events := readNewAGYLines(activeFile, offset)
			offset = newOffset
			if len(events) > 0 {
				// Apply the latest meaningful state from the new batch of transcript lines
				store.Apply(events[len(events)-1])
			}
		}
	}
}

func findNewestAGYTranscript(brainRoot string) (string, time.Time) {
	entries, err := os.ReadDir(brainRoot)
	if err != nil {
		return "", time.Time{}
	}
	var bestPath string
	var bestTime time.Time
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		cand := filepath.Join(brainRoot, e.Name(), ".system_generated", "logs", "transcript.jsonl")
		st, err := os.Stat(cand)
		if err != nil {
			continue
		}
		if st.ModTime().After(bestTime) {
			bestTime = st.ModTime()
			bestPath = cand
		}
	}
	return bestPath, bestTime
}

func readNewAGYLines(path string, offset int64) (int64, []state.EventUpdate) {
	f, err := os.Open(path)
	if err != nil {
		return offset, nil
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return offset, nil
	}
	if st.Size() < offset {
		offset = 0
	}
	if st.Size() == offset {
		return offset, nil
	}

	if offset > 0 {
		_, _ = f.Seek(offset, 0)
	}

	var updates []state.EventUpdate
	reader := bufio.NewReaderSize(f, 64*1024)
	pos := offset

	// If we jumped mid-file on initial attach, discard partial first line
	if offset > 0 {
		// Check if previous byte was newline
		prev := make([]byte, 1)
		if _, err := f.ReadAt(prev, offset-1); err == nil && prev[0] != '\n' {
			line, err := reader.ReadBytes('\n')
			pos += int64(len(line))
			if err != nil {
				return pos, nil
			}
		}
	}

	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			// Only advance committed offset on complete newline-terminated JSONL lines
			if line[len(line)-1] == '\n' {
				pos += int64(len(line))
				if ev, ok := parseAGYLine(line); ok {
					updates = append(updates, ev)
				}
			}
		}
		if err != nil {
			break
		}
	}
	return pos, updates
}

func parseAGYLine(raw []byte) (state.EventUpdate, bool) {
	var entry agyTranscriptEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		return state.EventUpdate{}, false
	}

	if entry.Type == "USER_INPUT" || entry.Source == "USER_EXPLICIT" {
		return state.EventUpdate{
			Agent:      "antigravity",
			AgentLabel: "Antigravity",
			Status:     state.StatusThinking,
			Bubble:     "Got it! Thinking…",
			BubbleKind: state.BubbleThought,
		}, true
	}

	if entry.Type == "PLANNER_RESPONSE" {
		if len(entry.ToolCalls) == 0 {
			// Final response to the user — task turn complete!
			return state.EventUpdate{
				Agent:      "antigravity",
				AgentLabel: "Antigravity",
				Status:     state.StatusDone,
				Bubble:     "All done! Task complete!",
				BubbleKind: state.BubbleHappy,
			}, true
		}

		var focusMsg string
		var subKind state.WorkSubKind
		var friendlyTool string

		for _, tc := range entry.ToolCalls {
			switch tc.Name {
			case "ask_question":
				return state.EventUpdate{
					Agent:      "antigravity",
					AgentLabel: "Antigravity",
					Status:     state.StatusNeedsAction,
					Bubble:     "Hey! Question for you!",
					BubbleKind: state.BubbleAlert,
				}, true
			case "update_focus":
				if v, ok := tc.Args["focus"]; ok {
					focusMsg = cleanArgString(v)
				}
			case "write_file", "edit_file", "multi_edit":
				subKind = state.WorkCoding
				friendlyTool = "Writing code…"
			case "run_command":
				if subKind == "" {
					subKind = state.WorkTerminal
				}
				if s, ok := tc.Args["toolSummary"]; ok && cleanArgString(s) != "" {
					friendlyTool = cleanArgString(s) + "…"
				} else {
					friendlyTool = "Running command…"
				}
			case "read_file", "search_web", "grep", "script_search":
				if subKind == "" {
					subKind = state.WorkSearch
				}
				if friendlyTool == "" {
					if tc.Name == "search_web" {
						friendlyTool = "Searching the web…"
					} else {
						friendlyTool = "Reading files…"
					}
				}
			case "invoke_subagent", "run_workflow":
				if friendlyTool == "" {
					friendlyTool = "Working with helper agent…"
				}
			}
		}

		bubble := focusMsg
		if bubble == "" {
			bubble = friendlyTool
		}
		if bubble == "" {
			bubble = "Working on your task…"
		}

		return state.EventUpdate{
			Agent:      "antigravity",
			AgentLabel: "Antigravity",
			Status:     state.StatusWorking,
			SubKind:    subKind,
			Bubble:     bubble,
			BubbleKind: state.BubbleThought,
		}, true
	}

	return state.EventUpdate{}, false
}

func cleanArgString(v interface{}) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"`)
	return s
}
