package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// LayerMode controls how the figure sits relative to desktop & application windows.
type LayerMode string

const (
	LayerSmartOverlay LayerMode = "overlay"      // Always visible on desktop/apps (hides on fullscreen games/videos)
	LayerDesktopAlert LayerMode = "desktop_peek" // Sits on desktop wallpaper behind apps, pops up when agent works/needs action
	LayerDesktopOnly  LayerMode = "desktop_only" // Strictly on the main desktop wallpaper & shortcuts layer
)

// MoveMode controls how the figure moves around your screen.
type MoveMode string

const (
	MoveTaskbar  MoveMode = "taskbar"   // Walks, hops, and naps along the taskbar / bottom edge
	MoveFreeRoam MoveMode = "free_roam" // Walks freely around the desktop wallpaper area
	MovePinned   MoveMode = "pinned"    // Stays at the spot where you drop it
)

// SkinID selects the character visual persona.
type SkinID string

const (
	SkinHuman SkinID = "human"
	SkinFox   SkinID = "fox"
	SkinCat   SkinID = "cat"
	SkinSlime SkinID = "slime"
)

// Config stores lightweight user preferences in ~/.little-figure/config.json.
type Config struct {
	mu             sync.RWMutex `json:"-"`
	Skin           SkinID       `json:"skin"`
	Layer          LayerMode    `json:"layer"`
	Movement       MoveMode     `json:"movement"`
	AgentFilter    string       `json:"agent_filter"` // "auto", "antigravity", "claude", "gemini", "codex", "custom"
	Scale          float64      `json:"scale"`        // 1.0, 1.25, 1.5
	Port           int          `json:"port"`         // Default 47831
	SavedX         int          `json:"saved_x"`
	SavedY         int          `json:"saved_y"`
	HasPosition    bool         `json:"has_position"`
	WindowSurfaces bool         `json:"window_surfaces"` // Taskbar mode: also walk on top of app windows
	MutedBubble    bool         `json:"muted_bubble"`    // Hide routine idle chatter while keeping important agent bubbles
}

func Default() *Config {
	return &Config{
		Skin:           SkinHuman,
		Layer:          LayerSmartOverlay,
		Movement:       MoveTaskbar,
		AgentFilter:    "auto",
		Scale:          1.0,
		Port:           47831,
		WindowSurfaces: true,
	}
}

func DataDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	dir := filepath.Join(home, ".little-figure")
	_ = os.MkdirAll(dir, 0755)
	return dir
}

func ConfigPath() string {
	return filepath.Join(DataDir(), "config.json")
}

func StateFilePath() string {
	return filepath.Join(DataDir(), "state.json")
}

func Load() *Config {
	cfg := Default()
	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, cfg)
	if cfg.Scale < 0.75 || cfg.Scale > 2.5 {
		cfg.Scale = 1.0
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		cfg.Port = 47831
	}
	if cfg.Skin == "" || cfg.Skin == "mochi" || cfg.Skin == "robot" {
		cfg.Skin = SkinHuman
	}
	if cfg.Layer == "" {
		cfg.Layer = LayerSmartOverlay
	}
	if cfg.Movement == "" {
		cfg.Movement = MoveTaskbar
	}
	if cfg.AgentFilter == "" {
		cfg.AgentFilter = "auto"
	}
	return cfg
}

func (c *Config) Save() error {
	c.mu.RLock()
	data, err := json.MarshalIndent(c, "", "  ")
	c.mu.RUnlock()
	if err != nil {
		return err
	}
	return os.WriteFile(ConfigPath(), data, 0644)
}

func (c *Config) Update(fn func(cfg *Config)) {
	c.mu.Lock()
	fn(c)
	c.mu.Unlock()
	_ = c.Save()
}

// Snapshot is a lock-free copy of user preferences safe to pass by value.
type Snapshot struct {
	Skin           SkinID
	Layer          LayerMode
	Movement       MoveMode
	AgentFilter    string
	Scale          float64
	Port           int
	SavedX         int
	SavedY         int
	HasPosition    bool
	MutedBubble    bool
	WindowSurfaces bool
}

func (c *Config) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return Snapshot{
		Skin:           c.Skin,
		Layer:          c.Layer,
		Movement:       c.Movement,
		AgentFilter:    c.AgentFilter,
		Scale:          c.Scale,
		Port:           c.Port,
		SavedX:         c.SavedX,
		SavedY:         c.SavedY,
		HasPosition:    c.HasPosition,
		MutedBubble:    c.MutedBubble,
		WindowSurfaces: c.WindowSurfaces,
	}
}
