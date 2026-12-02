package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/LordFaisal/Little-Figure/internal/config"
	"github.com/LordFaisal/Little-Figure/internal/state"
)

// Server exposes a tiny localhost REST API + file-drop watcher so ANY agent, hook, or script can drive the figure.
type Server struct {
	port    int
	store   *state.Store
	httpSrv *http.Server
}

func NewServer(port int, store *state.Store) *Server {
	if port <= 0 {
		port = 47831
	}
	return &Server{
		port:  port,
		store: store,
	}
}

func (s *Server) Start(ctx context.Context) error {
	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		snap := s.store.Tick(time.Now())
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"agent":  snap.Agent,
			"label":  snap.AgentLabel,
			"status": snap.Status,
			"bubble": snap.BubbleText,
		})
	})

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		var ev state.EventUpdate
		if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.store.Apply(ev)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	mux.HandleFunc("/api/say", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Text       string            `json:"text"`
			Style      state.BubbleStyle `json:"style"`
			DurationMs int               `json:"duration_ms"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		dur := time.Duration(req.DurationMs) * time.Millisecond
		if dur <= 0 {
			dur = 5 * time.Second
		}
		s.store.Say(req.Text, req.Style, dur)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	mux.HandleFunc("/api/ask", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Agent     string   `json:"agent"`
			Prompt    string   `json:"prompt"`
			Choices   []string `json:"choices"`
			TimeoutMs int      `json:"timeout_ms"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		timeout := 90 * time.Second
		if req.TimeoutMs > 0 {
			timeout = time.Duration(req.TimeoutMs) * time.Millisecond
		}
		choice, err := s.store.AskWithChoices(req.Agent, req.Prompt, req.Choices, timeout)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusRequestTimeout)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "choice": choice})
	})

	addr := fmt.Sprintf("127.0.0.1:%d", s.port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// Another instance may already own the port; still watch fallback state file cleanly.
		go s.watchStateFile(ctx)
		return err
	}

	s.httpSrv = &http.Server{Handler: mux}
	go func() {
		<-ctx.Done()
		_ = s.httpSrv.Close()
	}()
	go func() {
		_ = s.httpSrv.Serve(ln)
	}()
	go s.watchStateFile(ctx)
	return nil
}

// watchStateFile polls ~/.little-figure/state.json so sandboxed hooks with no localhost access still work!
func (s *Server) watchStateFile(ctx context.Context) {
	path := config.StateFilePath()
	var lastMod time.Time
	if st, err := os.Stat(path); err == nil {
		lastMod = st.ModTime()
	}

	ticker := time.NewTicker(350 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			st, err := os.Stat(path)
			if err != nil || !st.ModTime().After(lastMod) {
				continue
			}
			lastMod = st.ModTime()
			data, err := os.ReadFile(path)
			if err != nil || len(data) == 0 {
				continue
			}
			var ev state.EventUpdate
			if err := json.Unmarshal(data, &ev); err == nil && (ev.Status != "" || ev.Bubble != "") {
				s.store.Apply(ev)
			}
		}
	}
}

// SendEvent delivers an update to the running desktop figure via fast localhost HTTP, falling back to ~/.little-figure/state.json.
func SendEvent(port int, ev state.EventUpdate) error {
	if port <= 0 {
		port = 47831
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 180 * time.Millisecond}
	url := fmt.Sprintf("http://127.0.0.1:%d/api/state", port)
	resp, err := client.Post(url, "application/json", bytes.NewReader(payload))
	if err == nil {
		_ = resp.Body.Close()
		if resp.StatusCode < 300 {
			return nil
		}
	}

	// Fallback: atomic-ish write to ~/.little-figure/state.json so sandboxed environments still update the figure!
	return os.WriteFile(config.StateFilePath(), payload, 0644)
}
