package render

import (
	"image"
	"image/color"
	"math"

	"github.com/LordFaisal/Little-Figure/internal/config"
	"github.com/LordFaisal/Little-Figure/internal/state"
)

// Pose describes the live physical animation state of the character on a frame.
type Pose struct {
	Skin       config.SkinID
	Status     state.AgentStatus
	SubKind    state.WorkSubKind
	TimeSec    float64
	WalkPhase  float64
	IsWalking  bool
	IsDragging bool
	IsSitting  bool
	PetTimer   float64 // > 0 right after user clicks/pets the character
	FacingLeft bool
	LookX      float64 // [-1..1] normalized cursor eye-tracking offset
	LookY      float64 // [-1..1]
	Scale      float64
	PillSide   int // 0 = badge under feet; -1/+1 = beside the figure (left/right) when standing on a window
}

var outlineCol = color.NRGBA{30, 35, 48, 255}

func statusAccent(st state.AgentStatus) color.NRGBA {
	switch st {
	case state.StatusThinking:
		return color.NRGBA{167, 139, 250, 255} // Soft violet
	case state.StatusWorking:
		return color.NRGBA{56, 189, 248, 255} // Electric cyan-blue
	case state.StatusNeedsAction:
		return color.NRGBA{251, 191, 36, 255} // Warm amber alert
	case state.StatusDone:
		return color.NRGBA{52, 211, 153, 255} // Emerald green
	case state.StatusError:
		return color.NRGBA{248, 113, 113, 255} // Coral red
	case state.StatusSleeping:
		return color.NRGBA{148, 163, 184, 255} // Cozy slate
	default:
		return color.NRGBA{45, 212, 191, 255} // Teal ready
	}
}

func computeMotion(p Pose, s float64) (bobY, squashX, squashY, dir float64) {
	bobY = 0.0
	squashX = 1.0
	squashY = 1.0

	switch {
	case p.IsDragging:
		bobY = -6 * s
		squashX = 0.95
		squashY = 1.05
	case p.PetTimer > 0:
		wave := math.Sin(p.PetTimer * 22.0)
		squashX = 1.0 + 0.06*wave
		squashY = 1.0 - 0.06*wave
		bobY = -math.Abs(math.Sin(p.PetTimer*12.0)) * 5 * s
	case p.Status == state.StatusNeedsAction:
		hop := math.Abs(math.Sin(p.TimeSec * 6.8))
		bobY = -hop * 8.0 * s
		squashY = 1.0 + 0.04*hop
		squashX = 1.0 - 0.03*hop
	case p.Status == state.StatusDone:
		hop := math.Abs(math.Sin(p.TimeSec * 6.0))
		bobY = -hop * 6.8 * s
		squashY = 1.0 + 0.04*hop
	case p.Status == state.StatusSleeping:
		breath := math.Sin(p.TimeSec * 1.9)
		squashX = 1.0 + 0.025*breath
		squashY = 0.96 - 0.025*breath
	case p.IsWalking:
		bobY = -math.Abs(math.Sin(p.WalkPhase)) * 3.5 * s
		squashY = 1.0 + 0.02*math.Cos(p.WalkPhase*2)
	default:
		breath := math.Sin(p.TimeSec * 2.8)
		squashY = 1.0 + 0.016*breath
		squashX = 1.0 - 0.012*breath
	}

	dir = 1.0
	if p.FacingLeft {
		dir = -1.0
	}
	return
}

// DrawCharacter renders the desktop figure centered horizontally at cx, with feet resting at groundY.
// Returns the bounding rectangle of the character for mouse hit-testing.
func DrawCharacter(img *image.RGBA, cx, groundY float64, p Pose) image.Rectangle {
	s := p.Scale
	if s <= 0 {
		s = 1.0
	}

	if p.Skin == "" || p.Skin == config.SkinHuman || p.Skin == "mochi" {
		return drawHumanCharacter(img, cx, groundY, p, s)
	}
	return drawCompanionPet(img, cx, groundY, p, s)
}

// drawHumanCharacter renders a cute, expressive chibi human figure (cozy hoodie, jeans, sneakers, fluffy hair).
func drawHumanCharacter(img *image.RGBA, cx, groundY float64, p Pose, s float64) image.Rectangle {
	bobY, squashX, squashY, dir := computeMotion(p, s)
	accent := statusAccent(p.Status)

	// Palette for chibi human
	skinCol := color.NRGBA{255, 223, 196, 255}
	skinShade := color.NRGBA{240, 195, 162, 255}
	hairDark := color.NRGBA{52, 33, 25, 255}
	hairMain := color.NRGBA{79, 51, 38, 255}
	hairLight := color.NRGBA{122, 82, 62, 255}
	hoodieCol := color.NRGBA{59, 130, 246, 255}
	hoodieDark := color.NRGBA{37, 99, 235, 255}
	hoodieTrim := color.NRGBA{241, 245, 249, 255}
	pantsCol := color.NRGBA{51, 65, 85, 255}
	shoeCol := color.NRGBA{30, 41, 59, 255}

	// Ground contact shadow
	shadowScale := math.Max(0.55, 1.0+bobY/(42.0*s))
	FillEllipse(img, cx, groundY-1.8*s, 19*s*shadowScale, 5.0*s*shadowScale, color.NRGBA{15, 23, 42, 84})

	// Subtle state aura behind human when active
	if p.Status == state.StatusNeedsAction || p.Status == state.StatusWorking || p.Status == state.StatusThinking || p.Status == state.StatusDone {
		pulse := 0.65 + 0.35*math.Sin(p.TimeSec*5.0)
		glow := accent
		glow.A = uint8(36.0 * pulse)
		FillCircle(img, cx, groundY-32*s+bobY, 28*s, glow)
	}

	sleeping := p.Status == state.StatusSleeping

	// 1. Legs & Sneakers
	legH := 10.5 * s
	if sleeping {
		legH = 4.0 * s
	}

	if sleeping {
		// Sitting peacefully with sneakers resting forward
		sy := groundY - 5.2*s + bobY
		for _, side := range []float64{-1, 1} {
			sx := cx + side*8.0*s - 5.0*s
			FillRoundedRect(img, sx-1.3*s, sy-1.3*s, 10.0*s+2.6*s, 5.4*s+2.6*s, 3.2*s, outlineCol)
			FillRoundedRect(img, sx, sy, 10.0*s, 5.4*s, 2.5*s, shoeCol)
			FillRoundedRect(img, sx+0.8*s, sy+3.5*s, 8.4*s, 1.6*s, 0.8*s, hoodieTrim)
		}
	} else {
		leftLift := 0.0
		rightLift := 0.0
		leftShiftX := 0.0
		rightShiftX := 0.0
		if p.IsDragging {
			kick := math.Sin(p.TimeSec * 15.0)
			leftLift = (1.5 + kick*2.5) * s
			rightLift = (1.5 - kick*2.5) * s
		} else if p.IsWalking {
			leftLift = math.Max(0, math.Sin(p.WalkPhase)) * 4.2 * s
			rightLift = math.Max(0, -math.Sin(p.WalkPhase)) * 4.2 * s
			leftShiftX = math.Cos(p.WalkPhase) * 1.6 * s * dir
			rightShiftX = -leftShiftX
		}

		drawHumanLeg := func(lx, lift float64) {
			// Pants leg
			pw, ph := 7.2*s, 9.0*s
			px := lx - pw*0.5
			py := groundY - 4.5*s - ph + bobY - lift*0.65
			FillRoundedRect(img, px-1.3*s, py-1.0*s, pw+2.6*s, ph+2.0*s, 2.8*s, outlineCol)
			FillRoundedRect(img, px, py, pw, ph, 2.0*s, pantsCol)

			// Sneaker + crisp white sole
			sw, sh := 10.2*s, 5.4*s
			sx := lx - sw*0.5 + dir*1.0*s
			sy := groundY - sh + bobY - lift
			FillRoundedRect(img, sx-1.3*s, sy-1.3*s, sw+2.6*s, sh+2.6*s, 2.8*s, outlineCol)
			FillRoundedRect(img, sx, sy, sw, sh, 2.2*s, shoeCol)
			FillRoundedRect(img, sx+0.6*s, sy+sh-1.7*s, sw-1.2*s, 1.5*s, 0.7*s, hoodieTrim)
		}

		drawHumanLeg(cx-6.4*s+leftShiftX, leftLift)
		drawHumanLeg(cx+6.4*s+rightShiftX, rightLift)
	}

	// 2. Cozy Hoodie Torso
	torsoW := 24.5 * s * squashX
	torsoH := 18.5 * s * squashY
	if sleeping {
		torsoW = 26.0 * s * squashX
		torsoH = 15.5 * s * squashY
	}
	torsoLeft := cx - torsoW*0.5
	torsoTop := groundY - legH - torsoH + bobY

	// Hoodie collar/hood bunched behind neck
	FillEllipse(img, cx-dir*1.0*s, torsoTop+2.0*s, torsoW*0.44, 4.8*s, outlineCol)
	FillEllipse(img, cx-dir*1.0*s, torsoTop+2.0*s, torsoW*0.44-1.3*s, 3.6*s, hoodieDark)

	// Main torso body
	FillRoundedRect(img, torsoLeft-1.5*s, torsoTop-1.5*s, torsoW+3.0*s, torsoH+3.0*s, 8.2*s, outlineCol)
	FillRoundedRect(img, torsoLeft, torsoTop, torsoW, torsoH, 6.8*s, hoodieCol)

	// Kangaroo pocket & bottom ribbed hem
	pocketW := torsoW * 0.62
	pocketH := 5.5 * s
	pocketX := cx - pocketW*0.5 + dir*0.8*s
	pocketY := torsoTop + torsoH - pocketH - 2.0*s
	FillRoundedRect(img, pocketX, pocketY, pocketW, pocketH, 2.6*s, hoodieDark)
	FillRoundedRect(img, torsoLeft+1.5*s, torsoTop+torsoH-2.2*s, torsoW-3.0*s, 2.0*s, 1.0*s, hoodieDark)

	// Neck & white tee collar + hoodie drawstrings
	FillRoundedRect(img, cx-3.6*s, torsoTop-3.2*s, 7.2*s, 5.2*s, 2.5*s, skinShade)
	FillEllipse(img, cx+dir*0.6*s, torsoTop+1.8*s, 4.4*s, 2.2*s, hoodieTrim)
	FillCapsule(img, cx-2.6*s+dir*0.8*s, torsoTop+2.5*s, cx-2.8*s+dir*0.8*s, torsoTop+7.2*s, 0.85*s, hoodieTrim)
	FillCapsule(img, cx+2.6*s+dir*0.8*s, torsoTop+2.5*s, cx+2.8*s+dir*0.8*s, torsoTop+7.2*s, 0.85*s, hoodieTrim)

	// 3. Back Hair & Chibi Human Head
	headW := 32.0 * s * squashX
	headH := 28.0 * s * squashY
	headLeft := cx - headW*0.5
	headTop := torsoTop - headH + 1.8*s
	if sleeping {
		headTop += 2.2 * s
	}
	headCX := cx

	// Rounded fluffy back-hair silhouette behind head & ears
	FillEllipse(img, headCX, headTop+headH*0.44, headW*0.56+1.5*s, headH*0.56+1.5*s, outlineCol)
	FillEllipse(img, headCX, headTop+headH*0.44, headW*0.56, headH*0.56, hairDark)

	// Cute human ears on both sides of head
	earY := headTop + headH*0.58
	for _, side := range []float64{-1, 1} {
		ex := cx + side*(headW*0.5+0.6*s)
		FillCircle(img, ex, earY, 4.0*s, outlineCol)
		FillCircle(img, ex, earY, 2.8*s, skinCol)
		FillCircle(img, ex-side*0.4*s, earY+0.2*s, 1.3*s, skinShade)
	}

	// Head face base
	headCorner := 13.5 * s
	FillRoundedRect(img, headLeft-1.5*s, headTop-1.5*s, headW+3.0*s, headH+3.0*s, headCorner+1.4*s, outlineCol)
	FillRoundedRect(img, headLeft, headTop, headW, headH, headCorner, skinCol)
	// Subtle warm chin shadow
	FillEllipse(img, headCX, headTop+headH-2.2*s, headW*0.30, 1.8*s, color.NRGBA{242, 198, 165, 105})

	// 4. Expressive Human Face (Eyes, Eyebrows, Cheeks, Nose & Mouth)
	faceX := headCX + dir*1.4*s + p.LookX*2.0*s
	faceY := headTop + headH*0.58 + p.LookY*1.4*s
	eyeGap := 6.8 * s
	blushCol := color.NRGBA{251, 113, 133, 145}
	eyeIris := color.NRGBA{38, 28, 24, 255}
	eyeWarm := color.NRGBA{138, 92, 66, 255}

	isBlinking := math.Mod(p.TimeSec, 4.1) > 3.94

	// Eyebrows
	browY := faceY - 5.4*s
	switch {
	case sleeping:
		FillCapsule(img, faceX-eyeGap-2.2*s, browY+1.2*s, faceX-eyeGap+2.2*s, browY+1.0*s, 0.8*s, hairDark)
		FillCapsule(img, faceX+eyeGap-2.2*s, browY+1.0*s, faceX+eyeGap+2.2*s, browY+1.2*s, 0.8*s, hairDark)
	case p.Status == state.StatusError:
		FillCapsule(img, faceX-eyeGap-2.5*s, browY+1.1*s, faceX-eyeGap+2.2*s, browY-0.7*s, 0.85*s, hairDark)
		FillCapsule(img, faceX+eyeGap-2.2*s, browY-0.7*s, faceX+eyeGap+2.5*s, browY+1.1*s, 0.85*s, hairDark)
	case p.Status == state.StatusThinking:
		FillCapsule(img, faceX-eyeGap-2.3*s, browY+0.3*s, faceX-eyeGap+2.3*s, browY+0.1*s, 0.8*s, hairDark)
		FillCapsule(img, faceX+eyeGap-2.3*s, browY-1.1*s, faceX+eyeGap+2.3*s, browY-0.5*s, 0.8*s, hairDark)
	case p.Status == state.StatusWorking:
		FillCapsule(img, faceX-eyeGap-2.4*s, browY-0.1*s, faceX-eyeGap+2.2*s, browY+0.6*s, 0.85*s, hairDark)
		FillCapsule(img, faceX+eyeGap-2.2*s, browY+0.6*s, faceX+eyeGap+2.4*s, browY-0.1*s, 0.85*s, hairDark)
	default:
		lift := -0.4 * s
		if p.Status == state.StatusNeedsAction || p.Status == state.StatusDone || p.IsDragging {
			lift = -1.2 * s
		}
		FillCapsule(img, faceX-eyeGap-2.2*s, browY+0.5*s+lift, faceX-eyeGap+2.2*s, browY+lift, 0.8*s, hairDark)
		FillCapsule(img, faceX+eyeGap-2.2*s, browY+lift, faceX+eyeGap+2.2*s, browY+0.5*s+lift, 0.8*s, hairDark)
	}

	// Eyes
	switch {
	case sleeping:
		drawClosedEye(img, faceX-eyeGap, faceY+0.8*s, s*0.92, hairDark, false)
		drawClosedEye(img, faceX+eyeGap, faceY+0.8*s, s*0.92, hairDark, false)
		FillEllipse(img, faceX-eyeGap-2.8*s, faceY+3.8*s, 2.8*s, 1.5*s, color.NRGBA{251, 113, 133, 95})
		FillEllipse(img, faceX+eyeGap+2.8*s, faceY+3.8*s, 2.8*s, 1.5*s, color.NRGBA{251, 113, 133, 95})

	case p.Status == state.StatusDone || p.PetTimer > 0:
		drawClosedEye(img, faceX-eyeGap, faceY, s*0.95, hairDark, true)
		drawClosedEye(img, faceX+eyeGap, faceY, s*0.95, hairDark, true)
		FillEllipse(img, faceX-eyeGap-3.0*s, faceY+4.0*s, 3.4*s, 1.9*s, blushCol)
		FillEllipse(img, faceX+eyeGap+3.0*s, faceY+4.0*s, 3.4*s, 1.9*s, blushCol)

	case p.Status == state.StatusError:
		drawCrossEye(img, faceX-eyeGap, faceY, s*0.95, hairDark, true)
		drawCrossEye(img, faceX+eyeGap, faceY, s*0.95, hairDark, false)
		FillEllipse(img, headLeft+headW-3.5*s, headTop+11*s, 2.1*s, 3.6*s, color.NRGBA{56, 189, 248, 235})

	case isBlinking && !p.IsDragging:
		FillCapsule(img, faceX-eyeGap-2.8*s, faceY+0.4*s, faceX-eyeGap+2.8*s, faceY+0.4*s, 0.95*s, hairDark)
		FillCapsule(img, faceX+eyeGap-2.8*s, faceY+0.4*s, faceX+eyeGap+2.8*s, faceY+0.4*s, 0.95*s, hairDark)

	default:
		eyeR := 3.15 * s
		if p.IsDragging || p.Status == state.StatusNeedsAction {
			eyeR = 3.5 * s
		}
		lookUp := 0.0
		if p.Status == state.StatusThinking {
			lookUp = -1.1 * s
		}
		for _, side := range []float64{-1, 1} {
			ex := faceX + side*eyeGap
			ey := faceY + lookUp
			// Bright round chibi eye with warm iris crescent and lively twin catchlights
			FillCircle(img, ex, ey, eyeR, eyeIris)
			FillEllipse(img, ex, ey+eyeR*0.42, eyeR*0.64, eyeR*0.36, eyeWarm)
			FillCircle(img, ex-1.0*s, ey-1.05*s, 1.2*s, color.NRGBA{255, 255, 255, 250})
			FillCircle(img, ex+1.0*s, ey+0.95*s, 0.58*s, color.NRGBA{255, 255, 255, 215})
		}
		FillEllipse(img, faceX-eyeGap-2.8*s, faceY+4.0*s, 2.9*s, 1.6*s, color.NRGBA{251, 113, 133, 115})
		FillEllipse(img, faceX+eyeGap+2.8*s, faceY+4.0*s, 2.9*s, 1.6*s, color.NRGBA{251, 113, 133, 115})
	}

	// Tiny human nose hint
	FillCircle(img, faceX+dir*0.4*s, faceY+2.2*s, 0.9*s, skinShade)

	// Mouth expressions
	mouthY := faceY + 5.3*s
	switch {
	case p.IsDragging || p.Status == state.StatusNeedsAction:
		FillCircle(img, faceX, mouthY, 2.3*s, outlineCol)
		FillCircle(img, faceX, mouthY, 1.35*s, color.NRGBA{225, 98, 108, 255})
	case p.Status == state.StatusDone || p.PetTimer > 0:
		FillRoundedRect(img, faceX-3.2*s, mouthY-1.2*s, 6.4*s, 3.4*s, 1.7*s, outlineCol)
		FillRoundedRect(img, faceX-2.2*s, mouthY-0.4*s, 4.4*s, 1.9*s, 1.0*s, color.NRGBA{238, 108, 118, 255})
	case p.Status == state.StatusThinking:
		FillCapsule(img, faceX-1.4*s, mouthY, faceX+1.8*s, mouthY-0.3*s, 0.8*s, outlineCol)
	case p.Status == state.StatusError:
		drawSmileCurve(img, faceX, mouthY+0.8*s, 2.4*s, s, outlineCol, false)
	case sleeping:
		FillCircle(img, faceX, mouthY+0.2*s, 1.1*s, color.NRGBA{185, 130, 115, 220})
	default:
		drawSmileCurve(img, faceX, mouthY-0.2*s, 2.6*s, s, outlineCol, true)
	}

	// 5. Rounded Fluffy Front Hair, Swept Bangs & Cowlick
	// Smooth dome crown (no boxy corners!)
	FillEllipse(img, headCX, headTop+2.6*s, headW*0.54+1.5*s, 8.2*s, outlineCol)
	FillEllipse(img, headCX, headTop+3.0*s, headW*0.53, 6.8*s, hairMain)

	// Soft swept bangs high enough to leave bright expressive eyes & brows clear
	bangY := headTop + 4.8*s
	FillTriangle(img, cx-14*s, bangY-1.5*s, cx-4*s, bangY-1.5*s, cx-9.5*s, bangY+4.2*s, hairMain)
	FillTriangle(img, cx-5.5*s, bangY-1.5*s, cx+4.5*s, bangY-1.5*s, cx-0.2*s+dir*0.8*s, bangY+4.8*s, hairMain)
	FillTriangle(img, cx+3.5*s, bangY-1.5*s, cx+14*s, bangY-1.5*s, cx+9.5*s, bangY+4.0*s, hairMain)

	// Side hair locks framing temples just inside ears
	FillCapsule(img, headLeft+0.8*s, headTop+3.5*s, headLeft+0.5*s, headTop+12.2*s, 2.1*s, hairMain)
	FillCapsule(img, headLeft+headW-0.8*s, headTop+3.5*s, headLeft+headW-0.5*s, headTop+12.2*s, 2.1*s, hairMain)

	// Warm curved hair shine highlight
	FillCapsule(img, cx-7.5*s, headTop+0.8*s, cx-1.5*s, headTop+0.1*s, 1.25*s, hairLight)
	FillCircle(img, cx+3.0*s, headTop+0.5*s, 1.15*s, hairLight)

	// Playful cowlick tuft on top of hair
	sway := math.Sin(p.TimeSec*3.8) * 1.6 * s
	FillCapsule(img, cx+0.5*s, headTop-4.0*s, cx+5.0*s+sway, headTop-8.2*s, 2.2*s, outlineCol)
	FillCapsule(img, cx+0.5*s, headTop-3.8*s, cx+4.8*s+sway, headTop-7.9*s, 1.25*s, hairMain)

	// 6. Sleeves, Human Hands & State Props
	drawHumanArmsAndProps(img, cx, torsoTop, torsoW, torsoH, headTop, headH, s, dir, hoodieCol, skinCol, accent, p)

	// 7. Floating '!' badge directly over head when StatusNeedsAction
	topBound := headTop - 8*s
	if p.Status == state.StatusNeedsAction {
		badgeY := headTop - 15*s - math.Abs(math.Sin(p.TimeSec*8.0))*4*s
		FillCircle(img, cx, badgeY, 8.0*s, outlineCol)
		FillCircle(img, cx, badgeY, 6.6*s, color.NRGBA{251, 191, 36, 255})
		DrawText(img, "!", int(cx-2.5*s), int(badgeY+4.5*s), int(12*s), true, outlineCol)
		topBound = badgeY - 9*s
	}

	pad := int(10 * s)
	return image.Rect(
		int(headLeft)-pad,
		int(topBound)-4,
		int(headLeft+headW)+pad,
		int(groundY)+4,
	)
}

func drawSmileCurve(img *image.RGBA, cx, cy, halfW, s float64, col color.NRGBA, happy bool) {
	sign := 1.0
	if !happy {
		sign = -1.0
	}
	for i := -4; i <= 4; i++ {
		t := float64(i) / 4.0
		px := cx + t*halfW
		py := cy + sign*(1.0-t*t)*1.35*s
		FillCircle(img, px, py, 0.85*s, col)
	}
}

func drawSleevedArm(img *image.RGBA, sx, sy, hx, hy, s float64, sleeveCol, handCol color.NRGBA) {
	// Outlined hoodie sleeve capsule + skin-toned human hand
	FillCapsule(img, sx, sy, hx, hy, 3.6*s, outlineCol)
	FillCapsule(img, sx, sy, hx, hy, 2.4*s, sleeveCol)
	FillCircle(img, hx, hy, 3.5*s, outlineCol)
	FillCircle(img, hx, hy, 2.4*s, handCol)
}

func drawHumanArmsAndProps(
	img *image.RGBA,
	cx, torsoTop, torsoW, torsoH, headTop, headH, s, dir float64,
	sleeveCol, handCol, accent color.NRGBA,
	p Pose,
) {
	lShoulderX := cx - torsoW*0.46
	rShoulderX := cx + torsoW*0.46
	shoulderY := torsoTop + 4.5*s

	switch {
	case p.Status == state.StatusNeedsAction || p.Status == state.StatusDone:
		// Both arms raised high waving!
		wave := math.Sin(p.TimeSec*12.0) * 3.2 * s
		drawSleevedArm(img, lShoulderX, shoulderY, lShoulderX-6.5*s, headTop+headH*0.62+wave, s, sleeveCol, handCol)
		drawSleevedArm(img, rShoulderX, shoulderY, rShoulderX+6.5*s, headTop+headH*0.62-wave, s, sleeveCol, handCol)

	case p.IsDragging:
		// Playful dangling/flailing arms when picked up by cursor
		flap := math.Sin(p.TimeSec*15.0) * 2.5 * s
		drawSleevedArm(img, lShoulderX, shoulderY, lShoulderX-7.0*s, shoulderY-3.0*s+flap, s, sleeveCol, handCol)
		drawSleevedArm(img, rShoulderX, shoulderY, rShoulderX+7.0*s, shoulderY-3.0*s-flap, s, sleeveCol, handCol)

	case p.Status == state.StatusThinking:
		// One arm relaxed at side, other hand resting thoughtfully under chin!
		if dir >= 0 {
			drawSleevedArm(img, lShoulderX, shoulderY, lShoulderX-2.2*s, torsoTop+torsoH*0.72, s, sleeveCol, handCol)
			drawSleevedArm(img, rShoulderX, shoulderY, cx+4.8*s, headTop+headH+0.5*s, s, sleeveCol, handCol)
		} else {
			drawSleevedArm(img, rShoulderX, shoulderY, rShoulderX+2.2*s, torsoTop+torsoH*0.72, s, sleeveCol, handCol)
			drawSleevedArm(img, lShoulderX, shoulderY, cx-4.8*s, headTop+headH+0.5*s, s, sleeveCol, handCol)
		}

	case p.Status == state.StatusWorking:
		switch p.SubKind {
		case state.WorkSearch:
			// Holding magnifying glass up to inspect!
			if dir >= 0 {
				drawSleevedArm(img, lShoulderX, shoulderY, lShoulderX-2.0*s, torsoTop+torsoH*0.72, s, sleeveCol, handCol)
				scan := math.Sin(p.TimeSec*4.5) * 2.6 * s
				gx := cx + 16*s + scan
				gy := headTop + headH*0.75
				drawSleevedArm(img, rShoulderX, shoulderY, gx-1.5*s, gy+6.5*s, s, sleeveCol, handCol)
				FillRoundedRect(img, gx-1.5*s, gy+4*s, 3.0*s, 7.5*s, 1.2*s, outlineCol)
				FillCircle(img, gx, gy, 6.8*s, outlineCol)
				FillCircle(img, gx, gy, 5.0*s, color.NRGBA{186, 230, 253, 230})
			} else {
				drawSleevedArm(img, rShoulderX, shoulderY, rShoulderX+2.0*s, torsoTop+torsoH*0.72, s, sleeveCol, handCol)
				scan := math.Sin(p.TimeSec*4.5) * 2.6 * s
				gx := cx - 16*s + scan
				gy := headTop + headH*0.75
				drawSleevedArm(img, lShoulderX, shoulderY, gx+1.5*s, gy+6.5*s, s, sleeveCol, handCol)
				FillRoundedRect(img, gx-1.5*s, gy+4*s, 3.0*s, 7.5*s, 1.2*s, outlineCol)
				FillCircle(img, gx, gy, 6.8*s, outlineCol)
				FillCircle(img, gx, gy, 5.0*s, color.NRGBA{186, 230, 253, 230})
			}
		default:
			// Typing away on a glowing mini-laptop in front of torso!
			typo := math.Sin(p.TimeSec*20.0) * 1.6 * s
			drawSleevedArm(img, lShoulderX, shoulderY, cx-7.5*s, torsoTop+torsoH*0.62+typo, s, sleeveCol, handCol)
			drawSleevedArm(img, rShoulderX, shoulderY, cx+7.5*s, torsoTop+torsoH*0.62-typo, s, sleeveCol, handCol)

			lw, lh := 22.0*s, 13.5*s
			lx := cx - lw*0.5 + dir*1.5*s
			ly := torsoTop + torsoH*0.42
			FillRoundedRect(img, lx-1.5*s, ly-1.5*s, lw+3*s, lh+3*s, 3.5*s, outlineCol)
			scrBg := color.NRGBA{30, 41, 59, 255}
			if p.SubKind == state.WorkCoding {
				scrBg = color.NRGBA{15, 23, 42, 255}
			}
			FillRoundedRect(img, lx, ly, lw, lh, 2.5*s, scrBg)
			FillRoundedRect(img, lx+3*s, ly+3*s, 9*s, 2*s, 1*s, accent)
			FillRoundedRect(img, lx+3*s, ly+6.5*s, 14*s, 2*s, 1*s, color.NRGBA{52, 211, 153, 255})
			FillRoundedRect(img, lx+3*s, ly+10*s, 6*s, 1.8*s, 0.9*s, color.NRGBA{251, 191, 36, 255})
		}

	case p.Status == state.StatusSleeping:
		// Hands resting peacefully in lap
		drawSleevedArm(img, lShoulderX, shoulderY, cx-5.5*s, torsoTop+torsoH*0.78, s, sleeveCol, handCol)
		drawSleevedArm(img, rShoulderX, shoulderY, cx+5.5*s, torsoTop+torsoH*0.78, s, sleeveCol, handCol)

	default:
		swing := 0.0
		if p.IsWalking {
			swing = math.Sin(p.WalkPhase) * 3.5 * s
		}
		drawSleevedArm(img, lShoulderX, shoulderY, lShoulderX-2.2*s-swing*0.5, torsoTop+torsoH*0.72+swing*0.4, s, sleeveCol, handCol)
		drawSleevedArm(img, rShoulderX, shoulderY, rShoulderX+2.2*s+swing*0.5, torsoTop+torsoH*0.72-swing*0.4, s, sleeveCol, handCol)
	}
}

// drawCompanionPet renders the optional animal/slime skins (Chibi Fox, Cozy Cat, Jelly Slime).
func drawCompanionPet(img *image.RGBA, cx, groundY float64, p Pose, s float64) image.Rectangle {
	bobY, squashX, squashY, dir := computeMotion(p, s)

	shadowScale := math.Max(0.55, 1.0+bobY/(38.0*s))
	FillEllipse(img, cx, groundY-2*s, 21*s*shadowScale, 5.5*s*shadowScale, color.NRGBA{15, 23, 42, 82})

	accent := statusAccent(p.Status)
	if p.Status == state.StatusNeedsAction || p.Status == state.StatusWorking || p.Status == state.StatusThinking || p.Status == state.StatusDone {
		pulse := 0.65 + 0.35*math.Sin(p.TimeSec*5.0)
		glow := accent
		glow.A = uint8(38.0 * pulse)
		FillCircle(img, cx, groundY-28*s+bobY, 27*s, glow)
	}

	bodyW := 40.0 * s * squashX
	bodyH := 36.0 * s * squashY
	if p.Skin == config.SkinSlime {
		bodyW = 44.0 * s * squashX
		bodyH = 33.0 * s * squashY
	}

	footH := 6.5 * s
	if p.Skin == config.SkinSlime || p.Status == state.StatusSleeping {
		footH = 2.0 * s
	}

	bodyLeft := cx - bodyW*0.5
	bodyTop := groundY - footH - bodyH + bobY

	// 1. Tail (behind body for Fox & Cat)
	if p.Skin == config.SkinFox || p.Skin == config.SkinCat {
		wagSpeed := 4.2
		if p.Status == state.StatusDone || p.PetTimer > 0 {
			wagSpeed = 10.0
		} else if p.Status == state.StatusSleeping {
			wagSpeed = 1.2
		}
		wag := math.Sin(p.TimeSec*wagSpeed) * 5.0 * s
		tailX := cx - dir*bodyW*0.48
		tailY := bodyTop + bodyH*0.68 + wag*0.4
		if p.Skin == config.SkinFox {
			FillEllipse(img, tailX-dir*6*s, tailY-3*s, 10*s, 6.5*s, outlineCol)
			FillEllipse(img, tailX-dir*6*s, tailY-3*s, 8.5*s, 5.0*s, color.NRGBA{249, 115, 22, 255})
			FillCircle(img, tailX-dir*11*s, tailY-4.5*s, 4.0*s, color.NRGBA{255, 251, 235, 255})
		} else {
			FillEllipse(img, tailX-dir*7*s, tailY-5*s+wag*0.4, 8.5*s, 4.0*s, outlineCol)
			FillEllipse(img, tailX-dir*7*s, tailY-5*s+wag*0.4, 7.0*s, 2.8*s, color.NRGBA{51, 65, 85, 255})
		}
	}

	// 2. Stubby feet
	if p.Skin != config.SkinSlime && p.Status != state.StatusSleeping {
		leftFootLift := 0.0
		rightFootLift := 0.0
		if p.IsDragging {
			leftFootLift = math.Sin(p.TimeSec*16.0) * 3.5 * s
			rightFootLift = -leftFootLift
		} else if p.IsWalking {
			leftFootLift = math.Max(0, math.Sin(p.WalkPhase)) * 4.5 * s
			rightFootLift = math.Max(0, -math.Sin(p.WalkPhase)) * 4.5 * s
		}
		footCol := color.NRGBA{67, 38, 22, 255}
		if p.Skin == config.SkinCat {
			footCol = color.NRGBA{248, 250, 252, 255}
		}

		fw, fh := 9.5*s, 6.5*s
		fyBase := groundY - fh + bobY
		FillRoundedRect(img, cx-11.5*s-fw*0.5, fyBase-leftFootLift, fw, fh, 3.2*s, outlineCol)
		FillRoundedRect(img, cx-11.5*s-fw*0.5+1.2*s, fyBase-leftFootLift+1.2*s, fw-2.4*s, fh-2.2*s, 2.4*s, footCol)
		FillRoundedRect(img, cx+11.5*s-fw*0.5, fyBase-rightFootLift, fw, fh, 3.2*s, outlineCol)
		FillRoundedRect(img, cx+11.5*s-fw*0.5+1.2*s, fyBase-rightFootLift+1.2*s, fw-2.4*s, fh-2.2*s, 2.4*s, footCol)
	}

	// 3. Ears
	switch p.Skin {
	case config.SkinFox:
		drawEar(img, cx-12*s, bodyTop+3*s, -4*s, -11*s, s, color.NRGBA{249, 115, 22, 255}, color.NRGBA{254, 243, 199, 255})
		drawEar(img, cx+12*s, bodyTop+3*s, 4*s, -11*s, s, color.NRGBA{249, 115, 22, 255}, color.NRGBA{254, 243, 199, 255})
	case config.SkinCat:
		drawEar(img, cx-12*s, bodyTop+3*s, -3*s, -10*s, s, color.NRGBA{51, 65, 85, 255}, color.NRGBA{251, 146, 180, 255})
		drawEar(img, cx+12*s, bodyTop+3*s, 3*s, -10*s, s, color.NRGBA{51, 65, 85, 255}, color.NRGBA{251, 146, 180, 255})
	}

	// 4. Main Body
	cornerR := 14.5 * s
	var bodyFill, bellyFill color.NRGBA
	switch p.Skin {
	case config.SkinFox:
		bodyFill = color.NRGBA{249, 115, 22, 255}
		bellyFill = color.NRGBA{255, 247, 237, 255}
	case config.SkinCat:
		bodyFill = color.NRGBA{51, 65, 85, 255}
		bellyFill = color.NRGBA{248, 250, 252, 255}
	default: // SkinSlime
		bodyFill = color.NRGBA{94, 234, 212, 235}
		bellyFill = color.NRGBA{204, 251, 241, 160}
		cornerR = 16.5 * s
	}

	FillRoundedRect(img, bodyLeft-1.6*s, bodyTop-1.6*s, bodyW+3.2*s, bodyH+3.2*s, cornerR+1.5*s, outlineCol)
	FillRoundedRect(img, bodyLeft, bodyTop, bodyW, bodyH, cornerR, bodyFill)

	if p.Skin == config.SkinSlime {
		FillEllipse(img, bodyLeft+bodyW*0.30, bodyTop+bodyH*0.26, 5.5*s, 3.2*s, color.NRGBA{255, 255, 255, 210})
	} else {
		FillEllipse(img, cx+dir*1.0*s, bodyTop+bodyH*0.72, bodyW*0.34, bodyH*0.24, bellyFill)
	}

	// 5. Eyes, Cheeks & Mouth
	faceX := cx + dir*1.5*s + p.LookX*2.2*s
	faceY := bodyTop + bodyH*0.44 + p.LookY*1.6*s
	eyeGap := 7.8 * s
	eyeCol := outlineCol
	blushCol := color.NRGBA{251, 113, 133, 165}
	isBlinking := math.Mod(p.TimeSec, 4.1) > 3.94

	switch {
	case p.Status == state.StatusSleeping:
		drawClosedEye(img, faceX-eyeGap, faceY+1*s, s, eyeCol, false)
		drawClosedEye(img, faceX+eyeGap, faceY+1*s, s, eyeCol, false)
	case p.Status == state.StatusDone || p.PetTimer > 0:
		drawClosedEye(img, faceX-eyeGap, faceY, s, eyeCol, true)
		drawClosedEye(img, faceX+eyeGap, faceY, s, eyeCol, true)
		FillEllipse(img, faceX-eyeGap-3.5*s, faceY+4.2*s, 3.6*s, 2.0*s, blushCol)
		FillEllipse(img, faceX+eyeGap+3.5*s, faceY+4.2*s, 3.6*s, 2.0*s, blushCol)
	case p.Status == state.StatusError:
		drawCrossEye(img, faceX-eyeGap, faceY, s, eyeCol, true)
		drawCrossEye(img, faceX+eyeGap, faceY, s, eyeCol, false)
		FillEllipse(img, bodyLeft+bodyW-4*s, bodyTop+10*s, 2.2*s, 3.8*s, color.NRGBA{56, 189, 248, 235})
	case isBlinking && !p.IsDragging:
		FillRoundedRect(img, faceX-eyeGap-3*s, faceY, 6*s, 1.8*s, 0.9*s, eyeCol)
		FillRoundedRect(img, faceX+eyeGap-3*s, faceY, 6*s, 1.8*s, 0.9*s, eyeCol)
	default:
		eyeR := 3.1 * s
		if p.IsDragging || p.Status == state.StatusNeedsAction {
			eyeR = 3.6 * s
		}
		lookUp := 0.0
		if p.Status == state.StatusThinking {
			lookUp = -1.8 * s
		}
		FillCircle(img, faceX-eyeGap, faceY+lookUp, eyeR, eyeCol)
		FillCircle(img, faceX+eyeGap, faceY+lookUp, eyeR, eyeCol)
		FillCircle(img, faceX-eyeGap-1.0*s, faceY+lookUp-1.0*s, 1.15*s, color.NRGBA{255, 255, 255, 240})
		FillCircle(img, faceX+eyeGap-1.0*s, faceY+lookUp-1.0*s, 1.15*s, color.NRGBA{255, 255, 255, 240})
		FillEllipse(img, faceX-eyeGap-3.2*s, faceY+4.5*s, 3.0*s, 1.7*s, color.NRGBA{251, 113, 133, 110})
		FillEllipse(img, faceX+eyeGap+3.2*s, faceY+4.5*s, 3.0*s, 1.7*s, color.NRGBA{251, 113, 133, 110})
	}

	if p.IsDragging {
		StrokeCircle(img, faceX, faceY+5.2*s, 2.1*s, 1.5*s, eyeCol)
	} else if p.Skin == config.SkinFox || p.Skin == config.SkinCat {
		FillCircle(img, faceX, faceY+3.6*s, 1.5*s, outlineCol)
	} else if p.Skin == config.SkinSlime {
		FillRoundedRect(img, faceX-2.2*s, faceY+4.5*s, 4.4*s, 1.6*s, 0.8*s, outlineCol)
	}

	drawPetArmsAndProps(img, cx, bodyTop, bodyW, bodyH, s, dir, bodyFill, accent, p)

	if p.Status == state.StatusNeedsAction {
		badgeY := bodyTop - 16*s - math.Abs(math.Sin(p.TimeSec*8.0))*4*s
		FillCircle(img, cx, badgeY, 8.0*s, outlineCol)
		FillCircle(img, cx, badgeY, 6.6*s, color.NRGBA{251, 191, 36, 255})
		DrawText(img, "!", int(cx-2.5*s), int(badgeY+4.5*s), int(12*s), true, outlineCol)
	}

	pad := int(12 * s)
	return image.Rect(
		int(bodyLeft)-pad,
		int(bodyTop)-pad,
		int(bodyLeft+bodyW)+pad,
		int(groundY)+4,
	)
}

func drawEar(img *image.RGBA, bx, by, tipDX, tipDY, s float64, outerCol, innerCol color.NRGBA) {
	FillTriangle(img, bx-6.5*s, by+2*s, bx+6.5*s, by+2*s, bx+tipDX, by+tipDY-1.8*s, outlineCol)
	FillTriangle(img, bx-5.0*s, by+2*s, bx+5.0*s, by+2*s, bx+tipDX*0.92, by+tipDY, outerCol)
	FillTriangle(img, bx-2.8*s, by+1.5*s, bx+2.8*s, by+1.5*s, bx+tipDX*0.75, by+tipDY*0.65, innerCol)
}

func drawClosedEye(img *image.RGBA, ex, ey, s float64, col color.NRGBA, happyUp bool) {
	sign := 1.0
	if happyUp {
		sign = -1.0
	}
	for i := -4; i <= 4; i++ {
		t := float64(i) / 4.0
		px := ex + t*3.4*s
		py := ey + sign*(1.0-t*t)*2.2*s - sign*0.8*s
		FillCircle(img, px, py, 1.15*s, col)
	}
}

func drawCrossEye(img *image.RGBA, ex, ey, s float64, col color.NRGBA, pointRight bool) {
	dir := 1.0
	if !pointRight {
		dir = -1.0
	}
	FillCircle(img, ex-dir*2.2*s, ey-2.0*s, 1.1*s, col)
	FillCircle(img, ex+dir*1.5*s, ey, 1.2*s, col)
	FillCircle(img, ex-dir*2.2*s, ey+2.0*s, 1.1*s, col)
}

func drawPetArmsAndProps(img *image.RGBA, cx, bodyTop, bodyW, bodyH, s, dir float64, armCol, accent color.NRGBA, p Pose) {
	leftArmX := cx - bodyW*0.5 - 2.5*s
	rightArmX := cx + bodyW*0.5 + 2.5*s
	armY := bodyTop + bodyH*0.58

	switch {
	case p.Status == state.StatusNeedsAction || p.Status == state.StatusDone:
		wave := math.Sin(p.TimeSec*12.0) * 3.0 * s
		drawHand(img, leftArmX+2*s, bodyTop+bodyH*0.22+wave, 4.2*s, armCol)
		drawHand(img, rightArmX-2*s, bodyTop+bodyH*0.22-wave, 4.2*s, armCol)

	case p.Status == state.StatusThinking:
		drawHand(img, leftArmX+2*s, armY, 3.8*s, armCol)
		drawHand(img, cx+dir*6.5*s, bodyTop+bodyH*0.78, 3.8*s, armCol)

	case p.Status == state.StatusWorking:
		switch p.SubKind {
		case state.WorkSearch:
			drawHand(img, leftArmX+2*s, armY, 3.8*s, armCol)
			scan := math.Sin(p.TimeSec*4.5) * 3.0 * s
			gx := cx + dir*15*s + scan
			gy := bodyTop + bodyH*0.48
			FillRoundedRect(img, gx-1.5*s, gy+4*s, 3.0*s, 7.5*s, 1.2*s, outlineCol)
			FillCircle(img, gx, gy, 6.8*s, outlineCol)
			FillCircle(img, gx, gy, 5.0*s, color.NRGBA{186, 230, 253, 230})
		default:
			typo := math.Sin(p.TimeSec*20.0) * 1.8 * s
			drawHand(img, cx-8*s, bodyTop+bodyH*0.76+typo, 3.6*s, armCol)
			drawHand(img, cx+8*s, bodyTop+bodyH*0.76-typo, 3.6*s, armCol)

			lw, lh := 22.0*s, 13.5*s
			lx := cx - lw*0.5 + dir*2*s
			ly := bodyTop + bodyH*0.66
			FillRoundedRect(img, lx-1.5*s, ly-1.5*s, lw+3*s, lh+3*s, 3.5*s, outlineCol)
			scrBg := color.NRGBA{30, 41, 59, 255}
			if p.SubKind == state.WorkCoding {
				scrBg = color.NRGBA{15, 23, 42, 255}
			}
			FillRoundedRect(img, lx, ly, lw, lh, 2.5*s, scrBg)
			FillRoundedRect(img, lx+3*s, ly+3*s, 9*s, 2*s, 1*s, accent)
			FillRoundedRect(img, lx+3*s, ly+6.5*s, 14*s, 2*s, 1*s, color.NRGBA{52, 211, 153, 255})
			FillRoundedRect(img, lx+3*s, ly+10*s, 6*s, 1.8*s, 0.9*s, color.NRGBA{251, 191, 36, 255})
		}

	default:
		if p.Status != state.StatusSleeping {
			swing := 0.0
			if p.IsWalking {
				swing = math.Sin(p.WalkPhase) * 3.0 * s
			}
			drawHand(img, leftArmX+2*s, armY+swing, 3.8*s, armCol)
			drawHand(img, rightArmX-2*s, armY-swing, 3.8*s, armCol)
		}
	}
}

func drawHand(img *image.RGBA, x, y, r float64, fill color.NRGBA) {
	FillCircle(img, x, y, r+1.3, outlineCol)
	FillCircle(img, x, y, r, fill)
}
