package render

import (
	"image"
	"image/color"
	"math"
)

// Premul converts a straight-alpha NRGBA color to premultiplied RGBA.
func Premul(c color.NRGBA) color.RGBA {
	a := uint32(c.A)
	return color.RGBA{
		R: uint8((uint32(c.R)*a + 127) / 255),
		G: uint8((uint32(c.G)*a + 127) / 255),
		B: uint8((uint32(c.B)*a + 127) / 255),
		A: c.A,
	}
}

// BlendPixel alpha-blends a straight NRGBA color scaled by coverage [0..1] onto premultiplied dst.
func BlendPixel(img *image.RGBA, x, y int, c color.NRGBA, cov float64) {
	if cov <= 0 || c.A == 0 {
		return
	}
	if x < img.Rect.Min.X || x >= img.Rect.Max.X || y < img.Rect.Min.Y || y >= img.Rect.Max.Y {
		return
	}
	if cov > 1 {
		cov = 1
	}
	sa := float64(c.A) * cov / 255.0
	if sa <= 0.001 {
		return
	}
	sr := float64(c.R) * sa
	sg := float64(c.G) * sa
	sb := float64(c.B) * sa

	idx := img.PixOffset(x, y)
	dr := float64(img.Pix[idx+0])
	dg := float64(img.Pix[idx+1])
	db := float64(img.Pix[idx+2])
	da := float64(img.Pix[idx+3]) / 255.0

	inv := 1.0 - sa
	outR := sr + dr*inv
	outG := sg + dg*inv
	outB := sb + db*inv
	outA := (sa + da*inv) * 255.0

	img.Pix[idx+0] = clampU8(outR)
	img.Pix[idx+1] = clampU8(outG)
	img.Pix[idx+2] = clampU8(outB)
	img.Pix[idx+3] = clampU8(outA)
}

func clampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func ClearRGBA(img *image.RGBA) {
	clear(img.Pix)
}

// sdfRoundedRect returns signed distance from point (px, py) to rounded box [x, y, x+w, y+h] with corner radius r.
func sdfRoundedRect(px, py, x, y, w, h, r float64) float64 {
	cx := x + w*0.5
	cy := y + h*0.5
	hx := w*0.5 - r
	hy := h*0.5 - r
	if hx < 0 {
		hx = 0
	}
	if hy < 0 {
		hy = 0
	}
	dx := math.Abs(px-cx) - hx
	dy := math.Abs(py-cy) - hy
	ox := math.Max(dx, 0)
	oy := math.Max(dy, 0)
	outside := math.Hypot(ox, oy)
	inside := math.Min(math.Max(dx, dy), 0)
	return outside + inside - r
}

// FillRoundedRect draws a smooth anti-aliased rounded rectangle.
func FillRoundedRect(img *image.RGBA, x, y, w, h, radius float64, fill color.NRGBA) {
	if w <= 0 || h <= 0 || fill.A == 0 {
		return
	}
	minX := int(math.Floor(x - 1))
	maxX := int(math.Ceil(x + w + 1))
	minY := int(math.Floor(y - 1))
	maxY := int(math.Ceil(y + h + 1))

	for py := minY; py <= maxY; py++ {
		fpy := float64(py) + 0.5
		for px := minX; px <= maxX; px++ {
			fpx := float64(px) + 0.5
			d := sdfRoundedRect(fpx, fpy, x, y, w, h, radius)
			cov := 0.5 - d
			if cov > 0 {
				BlendPixel(img, px, py, fill, cov)
			}
		}
	}
}

// StrokeRoundedRect draws an anti-aliased border around a rounded rectangle.
func StrokeRoundedRect(img *image.RGBA, x, y, w, h, radius, thickness float64, stroke color.NRGBA) {
	if w <= 0 || h <= 0 || thickness <= 0 || stroke.A == 0 {
		return
	}
	halfT := thickness * 0.5
	minX := int(math.Floor(x - halfT - 2))
	maxX := int(math.Ceil(x + w + halfT + 2))
	minY := int(math.Floor(y - halfT - 2))
	maxY := int(math.Ceil(y + h + halfT + 2))

	for py := minY; py <= maxY; py++ {
		fpy := float64(py) + 0.5
		for px := minX; px <= maxX; px++ {
			fpx := float64(px) + 0.5
			d := math.Abs(sdfRoundedRect(fpx, fpy, x, y, w, h, radius)) - halfT
			cov := 0.5 - d
			if cov > 0 {
				BlendPixel(img, px, py, stroke, cov)
			}
		}
	}
}

// DrawSoftShadow renders a smooth Gaussian-like drop shadow behind a rounded rectangle.
func DrawSoftShadow(img *image.RGBA, x, y, w, h, radius, spread float64, maxAlpha uint8) {
	if spread <= 0 || maxAlpha == 0 {
		return
	}
	minX := int(math.Floor(x - spread - 1))
	maxX := int(math.Ceil(x + w + spread + 1))
	minY := int(math.Floor(y - spread - 1))
	maxY := int(math.Ceil(y + h + spread + 1))

	for py := minY; py <= maxY; py++ {
		fpy := float64(py) + 0.5
		for px := minX; px <= maxX; px++ {
			fpx := float64(px) + 0.5
			d := sdfRoundedRect(fpx, fpy, x, y, w, h, radius)
			if d >= spread {
				continue
			}
			var t float64
			if d <= 0 {
				t = 1.0
			} else {
				u := 1.0 - d/spread
				t = u * u
			}
			BlendPixel(img, px, py, color.NRGBA{R: 12, G: 18, B: 28, A: maxAlpha}, t)
		}
	}
}

// FillCircle renders an anti-aliased filled circle.
func FillCircle(img *image.RGBA, cx, cy, r float64, fill color.NRGBA) {
	if r <= 0 || fill.A == 0 {
		return
	}
	minX := int(math.Floor(cx - r - 1))
	maxX := int(math.Ceil(cx + r + 1))
	minY := int(math.Floor(cy - r - 1))
	maxY := int(math.Ceil(cy + r + 1))

	for py := minY; py <= maxY; py++ {
		dy := (float64(py) + 0.5) - cy
		for px := minX; px <= maxX; px++ {
			dx := (float64(px) + 0.5) - cx
			d := math.Hypot(dx, dy) - r
			cov := 0.5 - d
			if cov > 0 {
				BlendPixel(img, px, py, fill, cov)
			}
		}
	}
}

// StrokeCircle renders an anti-aliased circle ring.
func StrokeCircle(img *image.RGBA, cx, cy, r, thickness float64, stroke color.NRGBA) {
	if r <= 0 || thickness <= 0 || stroke.A == 0 {
		return
	}
	halfT := thickness * 0.5
	minX := int(math.Floor(cx - r - halfT - 2))
	maxX := int(math.Ceil(cx + r + halfT + 2))
	minY := int(math.Floor(cy - r - halfT - 2))
	maxY := int(math.Ceil(cy + r + halfT + 2))

	for py := minY; py <= maxY; py++ {
		dy := (float64(py) + 0.5) - cy
		for px := minX; px <= maxX; px++ {
			dx := (float64(px) + 0.5) - cx
			d := math.Abs(math.Hypot(dx, dy)-r) - halfT
			cov := 0.5 - d
			if cov > 0 {
				BlendPixel(img, px, py, stroke, cov)
			}
		}
	}
}

// FillEllipse draws a smooth filled ellipse (used for ground shadows and glows).
func FillEllipse(img *image.RGBA, cx, cy, rx, ry float64, fill color.NRGBA) {
	if rx <= 0 || ry <= 0 || fill.A == 0 {
		return
	}
	minX := int(math.Floor(cx - rx - 1))
	maxX := int(math.Ceil(cx + rx + 1))
	minY := int(math.Floor(cy - ry - 1))
	maxY := int(math.Ceil(cy + ry + 1))

	for py := minY; py <= maxY; py++ {
		ny := ((float64(py) + 0.5) - cy) / ry
		for px := minX; px <= maxX; px++ {
			nx := ((float64(px) + 0.5) - cx) / rx
			dist := math.Hypot(nx, ny)
			if dist <= 1.15 {
				// Smooth edge falloff
				edge := (1.0 - dist) * math.Min(rx, ry)
				cov := math.Min(1.0, math.Max(0, edge+0.5))
				BlendPixel(img, px, py, fill, cov)
			}
		}
	}
}

// FillTriangle draws an anti-aliased filled triangle (used for speech bubble tails).
func FillTriangle(img *image.RGBA, x1, y1, x2, y2, x3, y3 float64, fill color.NRGBA) {
	minX := int(math.Floor(math.Min(x1, math.Min(x2, x3)) - 1))
	maxX := int(math.Ceil(math.Max(x1, math.Max(x2, x3)) + 1))
	minY := int(math.Floor(math.Min(y1, math.Min(y2, y3)) - 1))
	maxY := int(math.Ceil(math.Max(y1, math.Max(y2, y3)) + 1))

	edgeFn := func(ax, ay, bx, by, px, py float64) float64 {
		return (px-ax)*(by-ay) - (py-ay)*(bx-ax)
	}
	area := edgeFn(x1, y1, x2, y2, x3, y3)
	if math.Abs(area) < 0.001 {
		return
	}
	if area < 0 {
		x2, x3 = x3, x2
		y2, y3 = y3, y2
	}

	l12 := math.Hypot(x2-x1, y2-y1)
	l23 := math.Hypot(x3-x2, y3-y2)
	l31 := math.Hypot(x1-x3, y1-y3)

	for py := minY; py <= maxY; py++ {
		fpy := float64(py) + 0.5
		for px := minX; px <= maxX; px++ {
			fpx := float64(px) + 0.5
			d1 := edgeFn(x1, y1, x2, y2, fpx, fpy) / l12
			d2 := edgeFn(x2, y2, x3, y3, fpx, fpy) / l23
			d3 := edgeFn(x3, y3, x1, y1, fpx, fpy) / l31
			minD := math.Min(d1, math.Min(d2, d3))
			cov := minD + 0.5
			if cov > 0 {
				BlendPixel(img, px, py, fill, cov)
			}
		}
	}
}

// FillCapsule draws an anti-aliased rounded line segment (capsule) from (x1, y1) to (x2, y2) with radius r.
func FillCapsule(img *image.RGBA, x1, y1, x2, y2, r float64, fill color.NRGBA) {
	if r <= 0 || fill.A == 0 {
		return
	}
	minX := int(math.Floor(math.Min(x1, x2) - r - 1))
	maxX := int(math.Ceil(math.Max(x1, x2) + r + 1))
	minY := int(math.Floor(math.Min(y1, y2) - r - 1))
	maxY := int(math.Ceil(math.Max(y1, y2) + r + 1))

	bx := x2 - x1
	by := y2 - y1
	bLenSq := bx*bx + by*by

	for py := minY; py <= maxY; py++ {
		fpy := float64(py) + 0.5
		pyRel := fpy - y1
		for px := minX; px <= maxX; px++ {
			fpx := float64(px) + 0.5
			pxRel := fpx - x1
			var h float64
			if bLenSq > 1e-6 {
				h = (pxRel*bx + pyRel*by) / bLenSq
				if h < 0 {
					h = 0
				} else if h > 1 {
					h = 1
				}
			}
			dx := pxRel - bx*h
			dy := pyRel - by*h
			d := math.Hypot(dx, dy) - r
			cov := 0.5 - d
			if cov > 0 {
				BlendPixel(img, px, py, fill, cov)
			}
		}
	}
}

// CopyToBGRA writes premultiplied RGBA pixels into a Win32 32-bit top-down DIBSection buffer (BGRA byte order).
func CopyToBGRA(src *image.RGBA, dst []byte) {
	n := len(src.Pix)
	if len(dst) < n {
		n = len(dst)
	}
	for i := 0; i <= n-4; i += 4 {
		dst[i+0] = src.Pix[i+2] // B
		dst[i+1] = src.Pix[i+1] // G
		dst[i+2] = src.Pix[i+0] // R
		dst[i+3] = src.Pix[i+3] // A
	}
}
