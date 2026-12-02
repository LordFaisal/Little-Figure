package render

import (
	"image"
	"image/color"
	"math"

	"github.com/LordFaisal/Little-Figure/internal/state"
)

type ChoiceButton struct {
	Label string
	Rect  image.Rectangle
}

// HitMap tells the Win32 input handler what clickable regions exist in the current window frame.
type HitMap struct {
	CharRect   image.Rectangle
	BubbleRect image.Rectangle
	Choices    []ChoiceButton
}

// WindowSize returns the fixed layered-window canvas dimensions for a given scale.
// Keeping a generous transparent canvas lets bubbles, thought clouds, and confetti animate smoothly without resizing jitter.
func WindowSize(scale float64) (int, int) {
	if scale <= 0 {
		scale = 1.0
	}
	w := int(math.Round(256 * scale))
	h := int(math.Round(216 * scale))
	return w, h
}

// RenderFrame draws the complete desktop figure + particles + thinking/talking bubble + agent status pill.
func RenderFrame(img *image.RGBA, snap state.Snapshot, pose Pose, particles *ParticleSystem, hoverChoice int) HitMap {
	ClearRGBA(img)

	s := pose.Scale
	if s <= 0 {
		s = 1.0
	}
	W := float64(img.Bounds().Dx())
	H := float64(img.Bounds().Dy())

	cx := W * 0.5
	groundY := H - 22.0*s // Leave room at bottom for subtle connected-agent badge on hover / active

	var hits HitMap

	// 1. Draw the cute small character figure
	hits.CharRect = DrawCharacter(img, cx, groundY, pose)

	// 2. Draw particles (hearts, Zzz, sparkles, confetti)
	if particles != nil {
		particles.Draw(img, s)
	}

	// 3. Draw small connected-agent indicator pill beneath feet when working/alert/done
	if snap.AgentLabel != "" && (snap.Status != state.StatusSleeping) {
		if pose.PillSide == 0 {
			drawAgentPill(img, cx, groundY+3*s, s, snap, 0, W)
		} else {
			// Standing on an app window: put the badge beside the figure, above the window edge,
			// so it never covers the window's content.
			half := float64(hits.CharRect.Dx())*0.5 - 6*s
			drawAgentPill(img, cx+float64(pose.PillSide)*half, groundY-17*s, s, snap, pose.PillSide, W)
		}
	}

	// 4. Draw Thinking Cloud or Speech Bubble above the character!
	if snap.BubbleVisible && snap.BubbleText != "" {
		hits.BubbleRect, hits.Choices = drawBubble(img, W, cx, float64(hits.CharRect.Min.Y), s, snap, pose.TimeSec, hoverChoice)
	}

	return hits
}

// drawAgentPill draws the agent badge. side 0 centers it on cx; -1 right-aligns it to end at cx; +1 starts it at cx.
func drawAgentPill(img *image.RGBA, cx, topY, s float64, snap state.Snapshot, side int, canvasW float64) {
	fontPx := int(math.Max(9, math.Round(10*s)))
	tw := MeasureText(snap.AgentLabel, fontPx, true)
	pw := float64(tw) + 20*s
	ph := 15.0 * s
	px := cx - pw*0.5
	switch side {
	case -1:
		px = cx - pw
	case 1:
		px = cx
	}
	px = math.Max(2, math.Min(px, canvasW-pw-2))

	FillRoundedRect(img, px, topY, pw, ph, ph*0.5, color.NRGBA{15, 23, 42, 195})
	StrokeRoundedRect(img, px, topY, pw, ph, ph*0.5, 1.0, color.NRGBA{71, 85, 105, 180})

	dotCol := statusAccent(snap.Status)
	FillCircle(img, px+7.5*s, topY+ph*0.5, 3.0*s, dotCol)
	DrawText(img, snap.AgentLabel, int(px+13.5*s), int(topY+ph*0.74), fontPx, true, color.NRGBA{226, 232, 240, 240})
}

func drawBubble(
	img *image.RGBA,
	canvasW, cx, charTopY, s float64,
	snap state.Snapshot,
	timeSec float64,
	hoverChoice int,
) (image.Rectangle, []ChoiceButton) {
	fontPx := int(math.Max(11, math.Round(12*s)))
	maxTextW := int(canvasW - 40*s)
	bold := snap.Status == state.StatusNeedsAction || snap.Status == state.StatusDone
	lines := WrapText(snap.BubbleText, maxTextW, fontPx, bold, 3)
	if len(lines) == 0 {
		return image.Rectangle{}, nil
	}

	textW := 0
	for _, ln := range lines {
		w := MeasureText(ln, fontPx, bold)
		if w > textW {
			textW = w
		}
	}

	lineH := float64(fontPx) + 4*s
	padX := 13.0 * s
	padY := 9.0 * s

	// Reserve space for interactive choice buttons if present
	choiceRowH := 0.0
	choicesMinW := 0.0
	if len(snap.Choices) > 0 {
		choiceRowH = 22.0 * s
		btnFont := int(math.Max(10, math.Round(10.5*s)))
		for idx, label := range snap.Choices {
			if idx >= 3 {
				break
			}
			if idx > 0 {
				choicesMinW += 6 * s
			}
			choicesMinW += float64(MeasureText(label, btnFont, true)) + 14*s
		}
	}

	contentW := math.Max(float64(textW), choicesMinW)
	bw := math.Max(contentW+padX*2, 74*s)
	if bw > canvasW-12*s {
		bw = canvasW - 12*s
	}
	bh := float64(len(lines))*lineH + padY*2 - 3*s + choiceRowH

	// Gentle floating animation (extra clearance when floating '!' badge is active)
	extraLift := 14.0 * s
	if snap.Status == state.StatusNeedsAction {
		extraLift = 24.0 * s
	} else if snap.Status == state.StatusDone {
		extraLift = 18.0 * s
	}
	floatY := math.Sin(timeSec*3.2) * 1.8 * s
	bx := math.Max(6*s, math.Min(canvasW-bw-6*s, cx-bw*0.5))
	by := math.Max(6*s, charTopY-bh-extraLift+floatY)

	// Pick palette by bubble style
	bgCol := color.NRGBA{255, 255, 255, 246}
	borderCol := color.NRGBA{30, 41, 59, 235}
	textCol := color.NRGBA{15, 23, 42, 255}
	borderThick := 1.6 * s
	cornerR := 12.0 * s

	switch snap.BubbleStyle {
	case state.BubbleThought:
		bgCol = color.NRGBA{248, 250, 252, 242}
		borderCol = color.NRGBA{100, 116, 139, 220}
		cornerR = 15.0 * s
	case state.BubbleAlert:
		bgCol = color.NRGBA{255, 251, 235, 250}
		borderCol = color.NRGBA{217, 119, 6, 255}
		borderThick = 2.2 * s
	case state.BubbleHappy:
		bgCol = color.NRGBA{236, 253, 245, 250}
		borderCol = color.NRGBA{16, 185, 129, 245}
		borderThick = 2.0 * s
	}

	// Soft drop shadow
	DrawSoftShadow(img, bx, by+2*s, bw, bh, cornerR, 6*s, 68)

	// Tail: either thought-cloud dots `o O` or crisp speech pointer triangle!
	if snap.BubbleStyle == state.BubbleThought {
		// Cute trailing thought cloud bubbles leading up from head!
		d1x, d1y := cx+5*s, by+bh+9*s
		d2x, d2y := cx+1*s, by+bh+4*s
		FillCircle(img, d1x, d1y, 3.0*s, borderCol)
		FillCircle(img, d1x, d1y, 2.0*s, bgCol)
		FillCircle(img, d2x, d2y, 4.4*s, borderCol)
		FillCircle(img, d2x, d2y, 3.3*s, bgCol)
	} else {
		// Speech pointer triangle
		tx := math.Max(bx+16*s, math.Min(bx+bw-16*s, cx))
		FillTriangle(img, tx-6.5*s, by+bh-1*s, tx+6.5*s, by+bh-1*s, tx, by+bh+8.5*s, borderCol)
		FillRoundedRect(img, bx, by, bw, bh, cornerR, bgCol)
		StrokeRoundedRect(img, bx, by, bw, bh, cornerR, borderThick, borderCol)
		FillTriangle(img, tx-5.0*s, by+bh-2*s, tx+5.0*s, by+bh-2*s, tx, by+bh+6.2*s, bgCol)
	}

	if snap.BubbleStyle == state.BubbleThought {
		FillRoundedRect(img, bx, by, bw, bh, cornerR, bgCol)
		StrokeRoundedRect(img, bx, by, bw, bh, cornerR, borderThick, borderCol)
	}

	// Draw wrapped text lines
	curY := by + padY + float64(fontPx) - 1*s
	for _, ln := range lines {
		DrawText(img, ln, int(bx+padX), int(curY), fontPx, bold, textCol)
		curY += lineH
	}

	// Draw interactive choice buttons if an agent asked a question!
	var choiceBtns []ChoiceButton
	if len(snap.Choices) > 0 {
		btnFont := int(math.Max(10, math.Round(10.5*s)))
		curX := bx + padX
		btnY := by + bh - choiceRowH + 2*s
		btnH := 17.5 * s
		for idx, label := range snap.Choices {
			if idx >= 3 {
				break
			}
			cw := float64(MeasureText(label, btnFont, true)) + 14*s
			if curX+cw > bx+bw-8*s {
				break
			}
			cFill := color.NRGBA{245, 158, 11, 255}
			cTxt := color.NRGBA{255, 255, 255, 255}
			if idx > 0 {
				cFill = color.NRGBA{226, 232, 240, 255}
				cTxt = color.NRGBA{30, 41, 59, 255}
			}
			if hoverChoice == idx {
				cFill = color.NRGBA{14, 165, 233, 255}
				cTxt = color.NRGBA{255, 255, 255, 255}
			}
			FillRoundedRect(img, curX, btnY, cw, btnH, 6*s, cFill)
			DrawText(img, label, int(curX+7*s), int(btnY+btnH*0.74), btnFont, true, cTxt)
			choiceBtns = append(choiceBtns, ChoiceButton{
				Label: label,
				Rect:  image.Rect(int(curX), int(btnY), int(curX+cw), int(btnY+btnH)),
			})
			curX += cw + 6*s
		}
	}

	bubRect := image.Rect(int(bx), int(by), int(bx+bw), int(by+bh))
	return bubRect, choiceBtns
}
