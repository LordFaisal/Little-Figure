package render

import (
	"image"
	"image/color"
	"math"
	"math/rand"
)

type ParticleKind int

const (
	PartSparkle ParticleKind = iota
	PartHeart
	PartZzz
	PartBolt
	PartConfetti
	PartQuestion
	PartSweat
)

type Particle struct {
	Kind    ParticleKind
	X, Y    float64
	VX, VY  float64
	Life    float64
	MaxLife float64
	Size    float64
	Color   color.NRGBA
	Phase   float64
}

type ParticleSystem struct {
	items []Particle
}

func NewParticleSystem() *ParticleSystem {
	return &ParticleSystem{
		items: make([]Particle, 0, 48),
	}
}

func (ps *ParticleSystem) Count() int {
	return len(ps.items)
}

func (ps *ParticleSystem) Spawn(p Particle) {
	if len(ps.items) >= 64 {
		return
	}
	if p.MaxLife <= 0 {
		p.MaxLife = 1.0
	}
	p.Life = p.MaxLife
	ps.items = append(ps.items, p)
}

func (ps *ParticleSystem) BurstHearts(cx, cy float64) {
	palette := []color.NRGBA{
		{255, 94, 138, 255},
		{255, 133, 168, 255},
		{255, 71, 126, 255},
	}
	for i := 0; i < 5; i++ {
		ang := -math.Pi/2 + (rand.Float64()-0.5)*1.3
		spd := 22 + rand.Float64()*24
		ps.Spawn(Particle{
			Kind:    PartHeart,
			X:       cx + (rand.Float64()-0.5)*16,
			Y:       cy,
			VX:      math.Cos(ang) * spd,
			VY:      math.Sin(ang) * spd,
			MaxLife: 0.9 + rand.Float64()*0.4,
			Size:    4.5 + rand.Float64()*2.0,
			Color:   palette[i%len(palette)],
			Phase:   rand.Float64() * 6.28,
		})
	}
}

func (ps *ParticleSystem) BurstCelebration(cx, cy float64) {
	palette := []color.NRGBA{
		{52, 211, 153, 255},  // Emerald
		{251, 191, 36, 255},  // Amber gold
		{96, 165, 250, 255},  // Sky blue
		{244, 114, 182, 255}, // Pink
		{167, 139, 250, 255}, // Violet
	}
	for i := 0; i < 14; i++ {
		ang := -math.Pi/2 + (rand.Float64()-0.5)*2.2
		spd := 35 + rand.Float64()*55
		kind := PartConfetti
		if i%3 == 0 {
			kind = PartSparkle
		}
		ps.Spawn(Particle{
			Kind:    kind,
			X:       cx + (rand.Float64()-0.5)*18,
			Y:       cy,
			VX:      math.Cos(ang) * spd,
			VY:      math.Sin(ang)*spd - 15,
			MaxLife: 1.0 + rand.Float64()*0.6,
			Size:    3.5 + rand.Float64()*2.5,
			Color:   palette[i%len(palette)],
			Phase:   rand.Float64() * 6.28,
		})
	}
}

func (ps *ParticleSystem) Update(dt float64) {
	dst := ps.items[:0]
	for _, p := range ps.items {
		p.Life -= dt
		if p.Life <= 0 {
			continue
		}
		p.X += p.VX * dt
		p.Y += p.VY * dt
		if p.Kind == PartConfetti {
			p.VY += 85.0 * dt // Gravity on confetti!
			p.VX *= 0.97
		} else if p.Kind == PartZzz || p.Kind == PartHeart {
			p.X += math.Sin(p.Phase+p.Life*5.0) * 8.0 * dt
		}
		dst = append(dst, p)
	}
	ps.items = dst
}

func (ps *ParticleSystem) Draw(img *image.RGBA, scale float64) {
	for _, p := range ps.items {
		t := p.Life / p.MaxLife
		alpha := uint8(math.Min(255, t*320))
		c := p.Color
		c.A = alpha
		sz := p.Size * scale

		switch p.Kind {
		case PartSparkle:
			drawStar4(img, p.X, p.Y, sz, c)
		case PartHeart:
			drawHeart(img, p.X, p.Y, sz, c)
		case PartZzz:
			DrawText(img, "z", int(p.X), int(p.Y), int(10*scale+(1-t)*4*scale), true, c)
		case PartBolt:
			FillCircle(img, p.X, p.Y, sz*0.55, c)
		case PartConfetti:
			FillRoundedRect(img, p.X-sz*0.5, p.Y-sz*0.35, sz, sz*0.7, 1.2, c)
		case PartQuestion:
			DrawText(img, "!", int(p.X), int(p.Y), int(13*scale), true, c)
		case PartSweat:
			FillEllipse(img, p.X, p.Y, sz*0.45, sz*0.75, c)
		}
	}
}

func drawStar4(img *image.RGBA, cx, cy, r float64, c color.NRGBA) {
	FillRoundedRect(img, cx-r, cy-r*0.22, r*2, r*0.44, r*0.2, c)
	FillRoundedRect(img, cx-r*0.22, cy-r, r*0.44, r*2, r*0.2, c)
}

func drawHeart(img *image.RGBA, cx, cy, r float64, c color.NRGBA) {
	FillCircle(img, cx-r*0.45, cy-r*0.25, r*0.55, c)
	FillCircle(img, cx+r*0.45, cy-r*0.25, r*0.55, c)
	FillTriangle(img, cx-r*0.98, cy-r*0.05, cx+r*0.98, cy-r*0.05, cx, cy+r*1.05, c)
}
