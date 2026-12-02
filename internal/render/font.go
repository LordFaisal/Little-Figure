package render

import (
	"image"
	"image/color"
	"os"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type FontBank struct {
	mu      sync.Mutex
	regFont *opentype.Font
	bldFont *opentype.Font
	faces   map[faceKey]font.Face
}

type faceKey struct {
	bold bool
	size int
}

var defaultBank *FontBank
var bankOnce sync.Once

func Fonts() *FontBank {
	bankOnce.Do(func() {
		defaultBank = newFontBank()
	})
	return defaultBank
}

func newFontBank() *FontBank {
	fb := &FontBank{
		faces: make(map[faceKey]font.Face),
	}
	// Prefer crisp native Windows Segoe UI if present, falling back to embedded GoFont.
	if data, err := os.ReadFile(`C:\Windows\Fonts\segoeui.ttf`); err == nil {
		if f, err := opentype.Parse(data); err == nil {
			fb.regFont = f
		}
	}
	if data, err := os.ReadFile(`C:\Windows\Fonts\segoeuib.ttf`); err == nil {
		if f, err := opentype.Parse(data); err == nil {
			fb.bldFont = f
		}
	}
	if fb.regFont == nil {
		fb.regFont, _ = opentype.Parse(goregular.TTF)
	}
	if fb.bldFont == nil {
		fb.bldFont, _ = opentype.Parse(gobold.TTF)
	}
	return fb
}

func (fb *FontBank) Face(sizePx int, bold bool) font.Face {
	if sizePx < 8 {
		sizePx = 8
	}
	fb.mu.Lock()
	defer fb.mu.Unlock()

	k := faceKey{bold: bold, size: sizePx}
	if fc, ok := fb.faces[k]; ok {
		return fc
	}
	src := fb.regFont
	if bold && fb.bldFont != nil {
		src = fb.bldFont
	}
	fc, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    float64(sizePx),
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil
	}
	fb.faces[k] = fc
	return fc
}

// MeasureText returns pixel width of a single line.
func MeasureText(text string, sizePx int, bold bool) int {
	fb := Fonts()
	fb.mu.Lock()
	defer fb.mu.Unlock()

	fc := fb.faceUnlocked(sizePx, bold)
	if fc == nil {
		return len(text) * sizePx / 2
	}
	adv := font.MeasureString(fc, text)
	return adv.Ceil()
}

func (fb *FontBank) faceUnlocked(sizePx int, bold bool) font.Face {
	if sizePx < 8 {
		sizePx = 8
	}
	k := faceKey{bold: bold, size: sizePx}
	if fc, ok := fb.faces[k]; ok {
		return fc
	}
	src := fb.regFont
	if bold && fb.bldFont != nil {
		src = fb.bldFont
	}
	fc, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    float64(sizePx),
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil
	}
	fb.faces[k] = fc
	return fc
}

// DrawText renders anti-aliased text onto premultiplied RGBA at baseline (x, y).
func DrawText(dst *image.RGBA, text string, x, y, sizePx int, bold bool, col color.NRGBA) int {
	if text == "" || col.A == 0 {
		return 0
	}
	fb := Fonts()
	fb.mu.Lock()
	defer fb.mu.Unlock()

	fc := fb.faceUnlocked(sizePx, bold)
	if fc == nil {
		return 0
	}
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(Premul(col)),
		Face: fc,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
	return (d.Dot.X - fixed.I(x)).Ceil()
}

// WrapText splits text into at most maxLines lines within maxWidthPx.
func WrapText(text string, maxWidthPx, sizePx int, bold bool, maxLines int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	cur := words[0]
	for _, w := range words[1:] {
		cand := cur + " " + w
		if MeasureText(cand, sizePx, bold) <= maxWidthPx {
			cur = cand
		} else {
			lines = append(lines, cur)
			cur = w
			if maxLines > 0 && len(lines) >= maxLines-1 {
				break
			}
		}
	}
	// If remaining words didn't fit on the final allowed line, append & truncate gracefully
	if maxLines > 0 && len(lines) == maxLines-1 {
		usedWords := 0
		for _, ln := range lines {
			usedWords += len(strings.Fields(ln))
		}
		rem := strings.Join(words[usedWords:], " ")
		for len([]rune(rem)) > 4 && MeasureText(rem, sizePx, bold) > maxWidthPx {
			r := []rune(rem)
			rem = string(r[:len(r)-2]) + "…"
		}
		lines = append(lines, rem)
		return lines
	}
	lines = append(lines, cur)
	return lines
}
