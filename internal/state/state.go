package state

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
)

// AgentStatus represents the universal state of any connected AI model/agent.
type AgentStatus string

const (
	StatusIdle        AgentStatus = "idle"
	StatusSleeping    AgentStatus = "sleeping"
	StatusThinking    AgentStatus = "thinking"     // Reasoning, planning, reading prompt
	StatusWorking     AgentStatus = "working"      // Executing tools: coding, commands, searching
	StatusNeedsAction AgentStatus = "needs_action" // Waiting on user approval, permission, or question
	StatusDone        AgentStatus = "done"         // Finished the required task!
	StatusError       AgentStatus = "error"        // Hit an error or failed step
)

// WorkSubKind refines StatusWorking so the figure can hold cute matching props.
type WorkSubKind string

const (
	WorkGeneric  WorkSubKind = ""
	WorkCoding   WorkSubKind = "coding"    // Writing/editing files
	WorkTerminal WorkSubKind = "terminal"  // Running commands/tests
	WorkSearch   WorkSubKind = "searching" // Reading files / searching web
)

// BubbleStyle controls whether the bubble is a thought cloud, speech bubble, or alert.
type BubbleStyle string

const (
	BubbleNone    BubbleStyle = "none"
	BubbleThought BubbleStyle = "thought" // Cloud bubble with o O dots
	BubbleSpeech  BubbleStyle = "speech"  // Crisp talking bubble with pointer tail
	BubbleAlert   BubbleStyle = "alert"   // Highlighted action/approval bubble
	BubbleHappy   BubbleStyle = "happy"   // Celebratory task-done bubble
)

// EventUpdate is sent by watchers, hooks, HTTP clients, or MCP tools.
type EventUpdate struct {
	Agent      string      `json:"agent"`                 // e.g. "antigravity", "claude", "gemini", "codex", "custom"
	AgentLabel string      `json:"agent_label,omitempty"` // Display name, e.g. "Antigravity", "Claude Code"
	SessionID  string      `json:"session_id,omitempty"`
	Status     AgentStatus `json:"status"`
	SubKind    WorkSubKind `json:"sub_kind,omitempty"`
	Bubble     string      `json:"bubble,omitempty"`
	BubbleKind BubbleStyle `json:"bubble_kind,omitempty"`
	Choices    []string    `json:"choices,omitempty"` // Optional interactive quick-reply buttons!
	RequestID  string      `json:"request_id,omitempty"`
	DurationMs int         `json:"duration_ms,omitempty"`
}

// Snapshot is a read-only view consumed by the renderer & physics loop each frame.
type Snapshot struct {
	Agent         string
	AgentLabel    string
	Status        AgentStatus
	SubKind       WorkSubKind
	BubbleText    string
	BubbleStyle   BubbleStyle
	BubbleVisible bool
	Choices       []string
	RequestID     string
	UpdatedAt     time.Time
	StateEntered  time.Time
}

type Store struct {
	mu           sync.RWMutex
	snap         Snapshot
	agentFilter  string
	mutedIdle    bool
	bubbleExpiry time.Time
	doneExpiry   time.Time

	// Interactive prompt channels when an MCP/HTTP agent asks the user via the figure
	choiceWaiters map[string]chan string
	onStateChange func(Snapshot)
}

func NewStore(agentFilter string, mutedIdle bool) *Store {
	now := time.Now()
	s := &Store{
		agentFilter:   agentFilter,
		mutedIdle:     mutedIdle,
		choiceWaiters: make(map[string]chan string),
		snap: Snapshot{
			Agent:         "antigravity",
			AgentLabel:    "Ready",
			Status:        StatusIdle,
			BubbleText:    "Hi! I'm here on your desktop~",
			BubbleStyle:   BubbleSpeech,
			BubbleVisible: true,
			UpdatedAt:     now,
			StateEntered:  now,
		},
		bubbleExpiry: now.Add(7 * time.Second),
	}
	return s
}

func (s *Store) SetOnChange(fn func(Snapshot)) {
	s.mu.Lock()
	s.onStateChange = fn
	s.mu.Unlock()
}

func (s *Store) SetFilter(filter string, mutedIdle bool) {
	s.mu.Lock()
	s.agentFilter = strings.ToLower(strings.TrimSpace(filter))
	s.mutedIdle = mutedIdle
	s.mu.Unlock()
}

// FriendlyAgentName turns raw agent IDs into clean display labels.
func FriendlyAgentName(id string) string {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "antigravity", "agy":
		return "Antigravity"
	case "claude", "claude-code", "claudecode":
		return "Claude Code"
	case "gemini", "gemini-cli", "geminicli":
		return "Gemini CLI"
	case "codex", "codex-cli":
		return "Codex"
	case "cursor":
		return "Cursor"
	case "mcp":
		return "MCP Agent"
	case "", "auto":
		return "AI Agent"
	default:
		if len(id) > 16 {
			return id[:16]
		}
		return strings.Title(id)
	}
}

// SimplifyBubble keeps bubble text short, warm, and free of unsupported emoji boxes in standard TTF fonts.
func SimplifyBubble(text string, maxRunes int) string {
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "\r\n", " ")
	text = strings.ReplaceAll(text, "\n", " ")
	var clean []rune
	for _, r := range text {
		// Keep ASCII, Latin/Arabic/CJK scripts, and standard punctuation (like '…', '—', '•'),
		// while skipping supplemental/dingbat emoji blocks that standard Segoe UI lacks.
		if (r >= 0x1F000 && r <= 0x1FFFF) || (r >= 0x2600 && r <= 0x27BF) || r == 0xFE0F {
			continue
		}
		clean = append(clean, r)
	}
	fields := strings.Fields(string(clean))
	text = strings.Join(fields, " ")
	if maxRunes <= 0 {
		maxRunes = 54
	}
	runes := []rune(text)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes-1]) + "…"
	}
	return text
}

func (s *Store) Apply(ev EventUpdate) {
	s.mu.Lock()
	now := time.Now()

	agentKey := strings.ToLower(strings.TrimSpace(ev.Agent))
	if agentKey == "" {
		agentKey = s.snap.Agent
	}
	// Respect user's agent filter unless "auto" or user-triggered interaction ("user" / "demo")
	if s.agentFilter != "" && s.agentFilter != "auto" &&
		agentKey != "user" && agentKey != "demo" && agentKey != "mcp" &&
		agentKey != s.agentFilter {
		s.mu.Unlock()
		return
	}

	if agentKey != "user" && agentKey != "demo" {
		s.snap.Agent = agentKey
		if ev.AgentLabel != "" {
			s.snap.AgentLabel = ev.AgentLabel
		} else {
			s.snap.AgentLabel = FriendlyAgentName(agentKey)
		}
	} else if ev.AgentLabel != "" {
		s.snap.AgentLabel = ev.AgentLabel
	}

	prevStatus := s.snap.Status
	if ev.Status != "" {
		s.snap.Status = ev.Status
		if ev.Status != prevStatus {
			s.snap.StateEntered = now
		}
	}
	s.snap.SubKind = ev.SubKind
	s.snap.UpdatedAt = now
	s.snap.Choices = ev.Choices
	s.snap.RequestID = ev.RequestID

	// Choose clean default bubble style & short friendly words if omitted
	bubble := SimplifyBubble(ev.Bubble, 64)
	style := ev.BubbleKind

	switch s.snap.Status {
	case StatusThinking:
		if style == "" {
			style = BubbleThought
		}
		if bubble == "" {
			bubble = "Hmm, thinking…"
		}
		s.bubbleExpiry = now.Add(45 * time.Second)
		s.doneExpiry = time.Time{}

	case StatusWorking:
		if style == "" {
			style = BubbleThought
		}
		if bubble == "" {
			switch s.snap.SubKind {
			case WorkCoding:
				bubble = "Writing code…"
			case WorkTerminal:
				bubble = "Running command…"
			case WorkSearch:
				bubble = "Checking files…"
			default:
				bubble = "Working on it…"
			}
		}
		s.bubbleExpiry = now.Add(45 * time.Second)
		s.doneExpiry = time.Time{}

	case StatusNeedsAction:
		if style == "" {
			style = BubbleAlert
		}
		if bubble == "" {
			bubble = "Hey! Need your action!"
		}
		// Keep alert visible until state changes or user interacts!
		s.bubbleExpiry = now.Add(10 * time.Minute)
		s.doneExpiry = time.Time{}

	case StatusDone:
		if style == "" {
			style = BubbleHappy
		}
		if bubble == "" {
			bubble = "All done! Task complete!"
		}
		dur := 12 * time.Second
		if ev.DurationMs > 0 {
			dur = time.Duration(ev.DurationMs) * time.Millisecond
		}
		s.bubbleExpiry = now.Add(dur)
		s.doneExpiry = now.Add(dur)

	case StatusError:
		if style == "" {
			style = BubbleAlert
		}
		if bubble == "" {
			bubble = "Oops, ran into an error!"
		}
		s.bubbleExpiry = now.Add(14 * time.Second)
		s.doneExpiry = now.Add(14 * time.Second)

	case StatusSleeping:
		if bubble == "" {
			style = BubbleNone
		} else if style == "" {
			style = BubbleThought
		}
		s.bubbleExpiry = now.Add(5 * time.Second)

	default: // StatusIdle
		if bubble != "" {
			if style == "" {
				style = BubbleSpeech
			}
			dur := 6 * time.Second
			if ev.DurationMs > 0 {
				dur = time.Duration(ev.DurationMs) * time.Millisecond
			}
			s.bubbleExpiry = now.Add(dur)
		} else {
			style = BubbleNone
		}
	}

	if ev.DurationMs > 0 {
		s.bubbleExpiry = now.Add(time.Duration(ev.DurationMs) * time.Millisecond)
	}

	s.snap.BubbleText = bubble
	s.snap.BubbleStyle = style
	s.snap.BubbleVisible = bubble != "" && style != BubbleNone

	snapCopy := s.snap
	cb := s.onStateChange
	s.mu.Unlock()

	if cb != nil {
		cb(snapCopy)
	}
}

// Say displays a quick talking/thinking bubble without losing the active agent state.
func (s *Store) Say(text string, style BubbleStyle, duration time.Duration) {
	s.mu.Lock()
	now := time.Now()
	s.snap.BubbleText = SimplifyBubble(text, 72)
	if style == "" {
		style = BubbleSpeech
	}
	s.snap.BubbleStyle = style
	s.snap.BubbleVisible = s.snap.BubbleText != ""
	if duration <= 0 {
		duration = 5 * time.Second
	}
	s.bubbleExpiry = now.Add(duration)
	snapCopy := s.snap
	cb := s.onStateChange
	s.mu.Unlock()
	if cb != nil {
		cb(snapCopy)
	}
}

// WaitChoice registers an interactive question and blocks until the user clicks a choice or timeout expires.
func (s *Store) AskWithChoices(agent, prompt string, choices []string, timeout time.Duration) (string, error) {
	if len(choices) == 0 {
		choices = []string{"Approve", "Later"}
	}
	reqID := fmt.Sprintf("req-%d", time.Now().UnixNano())
	ch := make(chan string, 1)

	s.mu.Lock()
	s.choiceWaiters[reqID] = ch
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.choiceWaiters, reqID)
		s.mu.Unlock()
	}()

	s.Apply(EventUpdate{
		Agent:      agent,
		Status:     StatusNeedsAction,
		Bubble:     prompt,
		BubbleKind: BubbleAlert,
		Choices:    choices,
		RequestID:  reqID,
		DurationMs: int(timeout.Milliseconds()),
	})

	select {
	case ans := <-ch:
		s.Apply(EventUpdate{
			Agent:      agent,
			Status:     StatusWorking,
			Bubble:     "Got it: " + ans + "!",
			BubbleKind: BubbleSpeech,
			DurationMs: 3500,
		})
		return ans, nil
	case <-time.After(timeout):
		return "", fmt.Errorf("timed out waiting for user response")
	}
}

// SubmitChoice resolves an interactive button click on the speech bubble.
func (s *Store) SubmitChoice(choice string) bool {
	s.mu.Lock()
	reqID := s.snap.RequestID
	var ch chan string
	if reqID != "" {
		ch = s.choiceWaiters[reqID]
	}
	s.snap.Choices = nil
	s.snap.RequestID = ""
	if s.snap.Status == StatusNeedsAction {
		s.snap.Status = StatusIdle
		s.snap.BubbleText = "Sent: " + choice
		s.snap.BubbleStyle = BubbleSpeech
		s.bubbleExpiry = time.Now().Add(3 * time.Second)
	}
	s.mu.Unlock()

	if ch != nil {
		select {
		case ch <- choice:
			return true
		default:
		}
	}
	return false
}

// Tick updates time-based transitions (bubble fadeout, Done -> Idle, Idle -> Sleeping, occasional cute thoughts).
func (s *Store) Tick(now time.Time) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Transition DONE or ERROR back to calm IDLE after celebration finishes
	if (s.snap.Status == StatusDone || s.snap.Status == StatusError) &&
		!s.doneExpiry.IsZero() && now.After(s.doneExpiry) {
		s.snap.Status = StatusIdle
		s.snap.StateEntered = now
		s.doneExpiry = time.Time{}
	}

	// Expire speech/thought bubble when timer elapses (except NeedsAction which stays visible)
	if s.snap.BubbleVisible && s.snap.Status != StatusNeedsAction &&
		!s.bubbleExpiry.IsZero() && now.After(s.bubbleExpiry) {
		s.snap.BubbleVisible = false
		s.snap.Choices = nil
	}

	// Fall asleep after 75s of calm inactivity
	if s.snap.Status == StatusIdle && now.Sub(s.snap.UpdatedAt) > 75*time.Second && now.Sub(s.snap.StateEntered) > 75*time.Second {
		s.snap.Status = StatusSleeping
		s.snap.StateEntered = now
		s.snap.BubbleVisible = false
	}

	// Occasional cozy ambient thought when awake & idle (unless muted)
	if s.snap.Status == StatusIdle && !s.snap.BubbleVisible && !s.mutedIdle {
		if rand.Intn(950) == 0 {
			lines := []string{
				"Ready whenever you are~",
				"*stretches*",
				"Nice wallpaper!",
				"Watching your code~",
				"Click me anytime!",
				"Hmm hm~ ♪",
			}
			s.snap.BubbleText = lines[rand.Intn(len(lines))]
			s.snap.BubbleStyle = BubbleThought
			s.snap.BubbleVisible = true
			s.bubbleExpiry = now.Add(4500 * time.Millisecond)
		}
	}

	return s.snap
}
