package render

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"

	"github.com/LordFaisal/Little-Figure/internal/config"
	"github.com/LordFaisal/Little-Figure/internal/state"
)

func TestRenderAllSkinsAndStates(t *testing.T) {
	cases := []struct {
		skin  config.SkinID
		snap  state.Snapshot
		burst bool
	}{
		{
			skin: config.SkinHuman,
			snap: state.Snapshot{
				Agent: "antigravity", AgentLabel: "Antigravity",
				Status: state.StatusThinking, BubbleText: "Planning desktop figure…",
				BubbleStyle: state.BubbleThought, BubbleVisible: true,
			},
		},
		{
			skin: config.SkinFox,
			snap: state.Snapshot{
				Agent: "claude", AgentLabel: "Claude Code",
				Status: state.StatusWorking, SubKind: state.WorkCoding,
				BubbleText: "Writing Go code…", BubbleStyle: state.BubbleThought, BubbleVisible: true,
			},
		},
		{
			skin: config.SkinCat,
			snap: state.Snapshot{
				Agent: "gemini", AgentLabel: "Gemini CLI",
				Status: state.StatusNeedsAction, BubbleText: "Approve shell command?",
				BubbleStyle: state.BubbleAlert, BubbleVisible: true,
				Choices: []string{"Approve", "Later"},
			},
		},
		{
			skin: config.SkinSlime,
			snap: state.Snapshot{
				Agent: "codex", AgentLabel: "Codex",
				Status: state.StatusDone, BubbleText: "All done! Task complete!",
				BubbleStyle: state.BubbleHappy, BubbleVisible: true,
			},
			burst: true,
		},
	}

	w, h := WindowSize(1.25)
	sheet := image.NewRGBA(image.Rect(0, 0, w*2, h*2))
	// Fill sheet with a cozy dark-blue desktop wallpaper backdrop so alpha & shadows are clearly visible in preview
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{color.RGBA{30, 41, 59, 255}}, image.Point{}, draw.Src)

	for i, tc := range cases {
		cell := image.NewRGBA(image.Rect(0, 0, w, h))
		ps := NewParticleSystem()
		if tc.burst {
			ps.BurstCelebration(float64(w)*0.5, float64(h)*0.65)
			ps.Update(0.15)
		}
		pose := Pose{
			Skin:    tc.skin,
			Status:  tc.snap.Status,
			SubKind: tc.snap.SubKind,
			TimeSec: 1.2,
			Scale:   1.25,
			PillSide: []int{0, 1, 0, -1}[i],
		}
		hits := RenderFrame(cell, tc.snap, pose, ps, -1)
		if hits.CharRect.Empty() || hits.BubbleRect.Empty() {
			t.Fatalf("case %d (%s) produced empty hit rects: %+v", i, tc.skin, hits)
		}

		ox := (i % 2) * w
		oy := (i / 2) * h
		draw.Draw(sheet, image.Rect(ox, oy, ox+w, oy+h), cell, image.Point{}, draw.Over)
	}

	if outPath := os.Getenv("PREVIEW_OUT"); outPath != "" {
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatalf("create preview: %v", err)
		}
		defer f.Close()
		if err := png.Encode(f, sheet); err != nil {
			t.Fatalf("encode png: %v", err)
		}
	}
}

func TestRenderHumanPosesPreview(t *testing.T) {
	poses := []struct {
		snap      state.Snapshot
		walking   bool
		walkPhase float64
		burst     bool
	}{
		{
			snap: state.Snapshot{
				Agent: "antigravity", AgentLabel: "Antigravity",
				Status: state.StatusIdle, BubbleText: "Hi! Ready whenever you are~",
				BubbleStyle: state.BubbleSpeech, BubbleVisible: true,
			},
			walking: true, walkPhase: 0.9,
		},
		{
			snap: state.Snapshot{
				Agent: "antigravity", AgentLabel: "Antigravity",
				Status: state.StatusThinking, BubbleText: "Hmm, planning steps…",
				BubbleStyle: state.BubbleThought, BubbleVisible: true,
			},
		},
		{
			snap: state.Snapshot{
				Agent: "claude", AgentLabel: "Claude Code",
				Status: state.StatusWorking, SubKind: state.WorkCoding,
				BubbleText: "Writing desktop code…", BubbleStyle: state.BubbleThought, BubbleVisible: true,
			},
		},
		{
			snap: state.Snapshot{
				Agent: "gemini", AgentLabel: "Gemini CLI",
				Status: state.StatusNeedsAction, BubbleText: "Approve shell command?",
				BubbleStyle: state.BubbleAlert, BubbleVisible: true,
				Choices: []string{"Approve", "Later"},
			},
		},
		{
			snap: state.Snapshot{
				Agent: "antigravity", AgentLabel: "Antigravity",
				Status: state.StatusDone, BubbleText: "All done! Task complete!",
				BubbleStyle: state.BubbleHappy, BubbleVisible: true,
			},
			burst: true,
		},
		{
			snap: state.Snapshot{
				Agent: "antigravity", AgentLabel: "Antigravity",
				Status: state.StatusSleeping,
			},
		},
	}

	w, h := WindowSize(1.25)
	sheet := image.NewRGBA(image.Rect(0, 0, w*3, h*2))
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{color.RGBA{30, 41, 59, 255}}, image.Point{}, draw.Src)

	for i, tc := range poses {
		cell := image.NewRGBA(image.Rect(0, 0, w, h))
		ps := NewParticleSystem()
		if tc.burst {
			ps.BurstCelebration(float64(w)*0.5, float64(h)*0.65)
			ps.Update(0.15)
		}
		if tc.snap.Status == state.StatusSleeping {
			ps.Spawn(Particle{Kind: PartZzz, X: float64(w)*0.5 + 18, Y: float64(h) - 72, MaxLife: 2.0, Size: 4.5, Color: color.NRGBA{148, 163, 184, 235}})
		}
		pose := Pose{
			Skin:      config.SkinHuman,
			Status:    tc.snap.Status,
			SubKind:   tc.snap.SubKind,
			TimeSec:   1.2,
			IsWalking: tc.walking,
			WalkPhase: tc.walkPhase,
			Scale:     1.25,
		}
		hits := RenderFrame(cell, tc.snap, pose, ps, -1)
		if hits.CharRect.Empty() {
			t.Fatalf("human pose %d produced empty CharRect", i)
		}
		ox := (i % 3) * w
		oy := (i / 3) * h
		draw.Draw(sheet, image.Rect(ox, oy, ox+w, oy+h), cell, image.Point{}, draw.Over)
	}

	if outPath := os.Getenv("HUMAN_PREVIEW_OUT"); outPath != "" {
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatalf("create human preview: %v", err)
		}
		defer f.Close()
		if err := png.Encode(f, sheet); err != nil {
			t.Fatalf("encode human png: %v", err)
		}
	}
}
