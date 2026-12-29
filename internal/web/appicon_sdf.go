package web

import (
	"image"
	"image/color"
	"math"
	"strings"
	"unicode"
)

func blendAlpha(img *image.RGBA, x, y int, fg color.RGBA) {
	if !image.Pt(x, y).In(img.Bounds()) || fg.A == 0 {
		return
	}
	if fg.A == 0xff {
		img.SetRGBA(x, y, fg)
		return
	}
	bg := img.RGBAAt(x, y)
	a := float64(fg.A) / 255.0
	inv := 1.0 - a
	img.SetRGBA(x, y, color.RGBA{
		R: uint8(math.Round(float64(fg.R)*a + float64(bg.R)*inv)),
		G: uint8(math.Round(float64(fg.G)*a + float64(bg.G)*inv)),
		B: uint8(math.Round(float64(fg.B)*a + float64(bg.B)*inv)),
		A: 0xff,
	})
}

func lerpRGBA(a, b color.RGBA, t float64) color.RGBA {
	return color.RGBA{
		R: uint8(math.Round(float64(a.R)*(1-t) + float64(b.R)*t)),
		G: uint8(math.Round(float64(a.G)*(1-t) + float64(b.G)*t)),
		B: uint8(math.Round(float64(a.B)*(1-t) + float64(b.B)*t)),
		A: 0xff,
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func sdRoundedBox(px, py, bx, by, r float64) float64 {
	qx := math.Abs(px) - bx + r
	qy := math.Abs(py) - by + r
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	if denom == 0 {
		return math.Hypot(pax, pay)
	}
	h := clamp01((pax*bax + pay*bay) / denom)
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func tintIndexGo(key string) int {
	var h int32
	for _, r := range key {
		h = (h<<5 - h + r)
	}
	if h < 0 {
		h = -h
	}
	return int(h) % len(appIconPalettes)
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func firstASCIIUpper(s string) rune {
	for _, r := range strings.TrimSpace(s) {
		u := unicode.ToUpper(r)
		if (u >= 'A' && u <= 'Z') || (u >= '0' && u <= '9') {
			return u
		}
	}
	return 0
}

// vecStroke defines a rounded-cap stroke segment in normalized glyph coordinates [0..1, 0..1].
type vecStroke struct {
	x1, y1, x2, y2 float64
}

func drawVectorGlyph(img *image.RGBA, strokes []vecStroke, fg color.RGBA) {
	size := img.Bounds().Dx()
	fSize := float64(size)
	boxW := fSize * 0.34
	boxH := fSize * 0.42
	ox := (fSize - boxW) / 2
	oy := (fSize - boxH) / 2
	radius := fSize * 0.044
	shOff := fSize * 0.022
	shBlur := fSize * 0.035

	minX := int(math.Max(0, math.Floor(ox-radius-shBlur-2)))
	maxX := int(math.Min(fSize-1, math.Ceil(ox+boxW+radius+shBlur+2)))
	minY := int(math.Max(0, math.Floor(oy-radius-shBlur-2)))
	maxY := int(math.Min(fSize-1, math.Ceil(oy+boxH+radius+shOff+shBlur+2)))

	distToGlyph := func(px, py float64) float64 {
		best := math.MaxFloat64
		for _, s := range strokes {
			d := sdSegment(px, py, ox+s.x1*boxW, oy+s.y1*boxH, ox+s.x2*boxW, oy+s.y2*boxH)
			if d < best {
				best = d
			}
		}
		return best - radius
	}

	for y := minY; y <= maxY; y++ {
		fy := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			fx := float64(x) + 0.5
			// Soft ambient shadow pass.
			sdSh := distToGlyph(fx, fy-shOff)
			if sdSh < shBlur {
				shCov := clamp01(1.0 - math.Max(0, sdSh)/shBlur)
				shA := uint8(math.Round(shCov * shCov * 0.28 * 255))
				blendAlpha(img, x, y, color.RGBA{0, 0, 0, shA})
			}
			// Crisp anti-aliased foreground glyph with subtle top specular lift.
			sd := distToGlyph(fx, fy)
			if sd < 1.0 {
				cov := clamp01(0.5 - sd)
				shade := clamp01((fy - oy) / boxH)
				c := lerpRGBA(color.RGBA{255, 255, 255, 255}, fg, shade*0.55)
				c.A = uint8(math.Round(cov * 255))
				blendAlpha(img, x, y, c)
			}
		}
	}
}

// drawCrystalEmblem draws a smooth anti-aliased sculptural 4-point diamond aperture
// for non-ASCII service names (e.g. Chinese app titles without a preset icon).
func drawCrystalEmblem(img *image.RGBA, fg color.RGBA) {
	size := img.Bounds().Dx()
	fSize := float64(size)
	cx, cy := fSize/2, fSize/2
	rOut := fSize * 0.21
	rIn := fSize * 0.085
	thick := fSize * 0.036
	shOff := fSize * 0.022

	for y := range size {
		fy := float64(y) + 0.5
		for x := range size {
			fx := float64(x) + 0.5
			// Rotated rounded square (diamond) ring + central luminous orb.
			rx := (fx - cx + fy - cy) * 0.70710678
			ry := (fy - cy - fx + cx) * 0.70710678
			sdRing := math.Abs(sdRoundedBox(rx, ry, rOut*0.72, rOut*0.72, fSize*0.045)) - thick/2
			sdDot := math.Hypot(fx-cx, fy-cy) - rIn
			sd := math.Min(sdRing, sdDot)

			// Shadow
			rxS := (fx - cx + fy - shOff - cy) * 0.70710678
			ryS := (fy - shOff - cy - fx + cx) * 0.70710678
			sdSh := math.Min(
				math.Abs(sdRoundedBox(rxS, ryS, rOut*0.72, rOut*0.72, fSize*0.045))-thick/2,
				math.Hypot(fx-cx, fy-shOff-cy)-rIn,
			)
			if sdSh < fSize*0.03 {
				shA := clamp01(1.0-math.Max(0, sdSh)/(fSize*0.03)) * 0.24
				blendAlpha(img, x, y, color.RGBA{0, 0, 0, uint8(math.Round(shA * 255))})
			}

			if sd < 1.0 {
				cov := clamp01(0.5 - sd)
				c := fg
				c.A = uint8(math.Round(cov * 255))
				blendAlpha(img, x, y, c)
			}
		}
	}
}

// Smooth geometric sans-serif vector strokes (normalized to [0..1, 0..1]) — replaces blocky 5x7 dot-matrix glyphs.
var vectorGlyphs = map[rune][]vecStroke{
	'A': {{0.10, 1.0, 0.50, 0.0}, {0.50, 0.0, 0.90, 1.0}, {0.24, 0.68, 0.76, 0.68}},
	'B': {{0.14, 0.0, 0.14, 1.0}, {0.14, 0.0, 0.68, 0.0}, {0.68, 0.0, 0.84, 0.14}, {0.84, 0.14, 0.84, 0.34}, {0.84, 0.34, 0.66, 0.48}, {0.14, 0.48, 0.72, 0.48}, {0.72, 0.48, 0.88, 0.62}, {0.88, 0.62, 0.88, 0.86}, {0.88, 0.86, 0.70, 1.0}, {0.14, 1.0, 0.70, 1.0}},
	'C': {{0.86, 0.18, 0.68, 0.0}, {0.68, 0.0, 0.32, 0.0}, {0.32, 0.0, 0.12, 0.22}, {0.12, 0.22, 0.12, 0.78}, {0.12, 0.78, 0.32, 1.0}, {0.32, 1.0, 0.68, 1.0}, {0.68, 1.0, 0.86, 0.82}},
	'D': {{0.14, 0.0, 0.14, 1.0}, {0.14, 0.0, 0.58, 0.0}, {0.58, 0.0, 0.86, 0.24}, {0.86, 0.24, 0.86, 0.76}, {0.86, 0.76, 0.58, 1.0}, {0.58, 1.0, 0.14, 1.0}},
	'E': {{0.16, 0.0, 0.16, 1.0}, {0.16, 0.0, 0.84, 0.0}, {0.16, 0.48, 0.74, 0.48}, {0.16, 1.0, 0.84, 1.0}},
	'F': {{0.18, 0.0, 0.18, 1.0}, {0.18, 0.0, 0.84, 0.0}, {0.18, 0.48, 0.74, 0.48}},
	'G': {{0.86, 0.18, 0.66, 0.0}, {0.66, 0.0, 0.30, 0.0}, {0.30, 0.0, 0.12, 0.22}, {0.12, 0.22, 0.12, 0.78}, {0.12, 0.78, 0.30, 1.0}, {0.30, 1.0, 0.72, 1.0}, {0.72, 1.0, 0.88, 0.82}, {0.88, 0.82, 0.88, 0.52}, {0.52, 0.52, 0.88, 0.52}},
	'H': {{0.14, 0.0, 0.14, 1.0}, {0.86, 0.0, 0.86, 1.0}, {0.14, 0.48, 0.86, 0.48}},
	'I': {{0.26, 0.0, 0.74, 0.0}, {0.50, 0.0, 0.50, 1.0}, {0.26, 1.0, 0.74, 1.0}},
	'J': {{0.28, 0.0, 0.82, 0.0}, {0.68, 0.0, 0.68, 0.76}, {0.68, 0.76, 0.48, 1.0}, {0.48, 1.0, 0.26, 1.0}, {0.26, 1.0, 0.14, 0.82}},
	'K': {{0.16, 0.0, 0.16, 1.0}, {0.84, 0.0, 0.18, 0.52}, {0.36, 0.40, 0.86, 1.0}},
	'L': {{0.18, 0.0, 0.18, 1.0}, {0.18, 1.0, 0.84, 1.0}},
	'M': {{0.08, 1.0, 0.08, 0.0}, {0.08, 0.0, 0.50, 0.56}, {0.50, 0.56, 0.92, 0.0}, {0.92, 0.0, 0.92, 1.0}},
	'N': {{0.14, 1.0, 0.14, 0.0}, {0.14, 0.0, 0.86, 1.0}, {0.86, 1.0, 0.86, 0.0}},
	'O': {{0.30, 0.0, 0.70, 0.0}, {0.70, 0.0, 0.88, 0.22}, {0.88, 0.22, 0.88, 0.78}, {0.88, 0.78, 0.70, 1.0}, {0.70, 1.0, 0.30, 1.0}, {0.30, 1.0, 0.12, 0.78}, {0.12, 0.78, 0.12, 0.22}, {0.12, 0.22, 0.30, 0.0}},
	'P': {{0.16, 0.0, 0.16, 1.0}, {0.16, 0.0, 0.66, 0.0}, {0.66, 0.0, 0.86, 0.16}, {0.86, 0.16, 0.86, 0.38}, {0.86, 0.38, 0.66, 0.54}, {0.66, 0.54, 0.16, 0.54}},
	'Q': {{0.30, 0.0, 0.70, 0.0}, {0.70, 0.0, 0.88, 0.22}, {0.88, 0.22, 0.88, 0.74}, {0.88, 0.74, 0.70, 0.96}, {0.70, 0.96, 0.30, 0.96}, {0.30, 0.96, 0.12, 0.74}, {0.12, 0.74, 0.12, 0.22}, {0.12, 0.22, 0.30, 0.0}, {0.58, 0.72, 0.92, 1.0}},
	'R': {{0.16, 0.0, 0.16, 1.0}, {0.16, 0.0, 0.66, 0.0}, {0.66, 0.0, 0.86, 0.16}, {0.86, 0.16, 0.86, 0.36}, {0.86, 0.36, 0.66, 0.52}, {0.66, 0.52, 0.16, 0.52}, {0.52, 0.52, 0.86, 1.0}},
	'S': {{0.84, 0.16, 0.66, 0.0}, {0.66, 0.0, 0.30, 0.0}, {0.30, 0.0, 0.14, 0.16}, {0.14, 0.16, 0.14, 0.32}, {0.14, 0.32, 0.32, 0.46}, {0.32, 0.46, 0.68, 0.54}, {0.68, 0.54, 0.86, 0.68}, {0.86, 0.68, 0.86, 0.84}, {0.86, 0.84, 0.68, 1.0}, {0.68, 1.0, 0.30, 1.0}, {0.30, 1.0, 0.14, 0.84}},
	'T': {{0.10, 0.0, 0.90, 0.0}, {0.50, 0.0, 0.50, 1.0}},
	'U': {{0.14, 0.0, 0.14, 0.74}, {0.14, 0.74, 0.34, 1.0}, {0.34, 1.0, 0.66, 1.0}, {0.66, 1.0, 0.86, 0.74}, {0.86, 0.74, 0.86, 0.0}},
	'V': {{0.10, 0.0, 0.50, 1.0}, {0.50, 1.0, 0.90, 0.0}},
	'W': {{0.06, 0.0, 0.26, 1.0}, {0.26, 1.0, 0.50, 0.38}, {0.50, 0.38, 0.74, 1.0}, {0.74, 1.0, 0.94, 0.0}},
	'X': {{0.12, 0.0, 0.88, 1.0}, {0.88, 0.0, 0.12, 1.0}},
	'Y': {{0.12, 0.0, 0.50, 0.48}, {0.88, 0.0, 0.50, 0.48}, {0.50, 0.48, 0.50, 1.0}},
	'Z': {{0.14, 0.0, 0.86, 0.0}, {0.86, 0.0, 0.14, 1.0}, {0.14, 1.0, 0.86, 1.0}},
	'0': {{0.30, 0.0, 0.70, 0.0}, {0.70, 0.0, 0.86, 0.22}, {0.86, 0.22, 0.86, 0.78}, {0.86, 0.78, 0.70, 1.0}, {0.70, 1.0, 0.30, 1.0}, {0.30, 1.0, 0.14, 0.78}, {0.14, 0.78, 0.14, 0.22}, {0.14, 0.22, 0.30, 0.0}, {0.24, 0.78, 0.76, 0.22}},
	'1': {{0.26, 0.20, 0.52, 0.0}, {0.52, 0.0, 0.52, 1.0}, {0.24, 1.0, 0.80, 1.0}},
	'2': {{0.16, 0.22, 0.34, 0.0}, {0.34, 0.0, 0.68, 0.0}, {0.68, 0.0, 0.84, 0.18}, {0.84, 0.18, 0.84, 0.36}, {0.84, 0.36, 0.14, 1.0}, {0.14, 1.0, 0.86, 1.0}},
	'3': {{0.16, 0.14, 0.34, 0.0}, {0.34, 0.0, 0.68, 0.0}, {0.68, 0.0, 0.84, 0.18}, {0.84, 0.18, 0.84, 0.34}, {0.84, 0.34, 0.64, 0.48}, {0.42, 0.48, 0.68, 0.48}, {0.68, 0.48, 0.86, 0.64}, {0.86, 0.64, 0.86, 0.82}, {0.86, 0.82, 0.68, 1.0}, {0.68, 1.0, 0.32, 1.0}, {0.32, 1.0, 0.14, 0.86}},
	'4': {{0.68, 1.0, 0.68, 0.0}, {0.68, 0.0, 0.12, 0.68}, {0.12, 0.68, 0.88, 0.68}},
	'5': {{0.82, 0.0, 0.20, 0.0}, {0.20, 0.0, 0.16, 0.44}, {0.16, 0.44, 0.66, 0.44}, {0.66, 0.44, 0.86, 0.60}, {0.86, 0.60, 0.86, 0.82}, {0.86, 0.82, 0.66, 1.0}, {0.66, 1.0, 0.28, 1.0}, {0.28, 1.0, 0.14, 0.86}},
	'6': {{0.76, 0.06, 0.56, 0.0}, {0.56, 0.0, 0.26, 0.14}, {0.26, 0.14, 0.14, 0.46}, {0.14, 0.46, 0.14, 0.80}, {0.14, 0.80, 0.32, 1.0}, {0.32, 1.0, 0.68, 1.0}, {0.68, 1.0, 0.86, 0.80}, {0.86, 0.80, 0.86, 0.60}, {0.86, 0.60, 0.68, 0.44}, {0.68, 0.44, 0.28, 0.44}, {0.28, 0.44, 0.14, 0.58}},
	'7': {{0.14, 0.0, 0.86, 0.0}, {0.86, 0.0, 0.36, 1.0}},
	'8': {{0.32, 0.0, 0.68, 0.0}, {0.68, 0.0, 0.84, 0.16}, {0.84, 0.16, 0.84, 0.32}, {0.84, 0.32, 0.68, 0.48}, {0.68, 0.48, 0.32, 0.48}, {0.32, 0.48, 0.16, 0.32}, {0.16, 0.32, 0.16, 0.16}, {0.16, 0.16, 0.32, 0.0}, {0.32, 0.48, 0.14, 0.66}, {0.14, 0.66, 0.14, 0.84}, {0.14, 0.84, 0.32, 1.0}, {0.32, 1.0, 0.68, 1.0}, {0.68, 1.0, 0.86, 0.84}, {0.86, 0.84, 0.86, 0.66}, {0.86, 0.66, 0.68, 0.48}},
	'9': {{0.24, 0.94, 0.44, 1.0}, {0.44, 1.0, 0.74, 0.86}, {0.74, 0.86, 0.86, 0.54}, {0.86, 0.54, 0.86, 0.20}, {0.86, 0.20, 0.68, 0.0}, {0.68, 0.0, 0.32, 0.0}, {0.32, 0.0, 0.14, 0.20}, {0.14, 0.20, 0.14, 0.40}, {0.14, 0.40, 0.32, 0.56}, {0.32, 0.56, 0.72, 0.56}, {0.72, 0.56, 0.86, 0.42}},
}
