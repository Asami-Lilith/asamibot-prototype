package arcade

import (
	"image/color"
	"math"
	"sort"
)

type dollHeadPal struct {
	base, light, shadow, dark color.RGBA
}

var (
	dollHeadInk   = dollHeadColor(0x4A2D45)
	dollHeadRim   = dollHeadColor(0xFFEADF)
	dollHeadCool  = dollHeadColor(0x7D5C7A)
	dollHeadWhite = dollHeadColor(0xFFFBF4)

	dollHeadSkins = [5]dollHeadPal{
		{dollHeadColor(0xFFE2D0), dollHeadColor(0xFFF0E1), dollHeadColor(0xF1BFA9), dollHeadColor(0xCF8E75)},
		{dollHeadColor(0xFFC5A7), dollHeadColor(0xFFDAC3), dollHeadColor(0xE8A080), dollHeadColor(0xC47A63)},
		{dollHeadColor(0xD99A70), dollHeadColor(0xEDB58E), dollHeadColor(0xB97A57), dollHeadColor(0x955B44)},
		{dollHeadColor(0xAE7055), dollHeadColor(0xC98A6A), dollHeadColor(0x89523F), dollHeadColor(0x663B31)},
		{dollHeadColor(0x734638), dollHeadColor(0x8D5945), dollHeadColor(0x543127), dollHeadColor(0x3B211F)},
	}
	dollHeadHairs = [10]dollHeadPal{
		{dollHeadColor(0x9C7068), dollHeadColor(0xE6B79B), dollHeadColor(0x70515B), dollHeadColor(0x503744)},
		{dollHeadColor(0xEFE2DB), dollHeadColor(0xFFFBF2), dollHeadColor(0xC0A9B8), dollHeadColor(0x8F7990)},
		{dollHeadColor(0xBE8B74), dollHeadColor(0xF4CBA9), dollHeadColor(0x8B6266), dollHeadColor(0x644552)},
		{dollHeadColor(0xEE95AF), dollHeadColor(0xFFD2DE), dollHeadColor(0xC66F92), dollHeadColor(0x96486D)},
		{dollHeadColor(0xCF806F), dollHeadColor(0xF6B79C), dollHeadColor(0x985F69), dollHeadColor(0x704454)},
		{dollHeadColor(0xAF99D8), dollHeadColor(0xE2D2F5), dollHeadColor(0x7D69A8), dollHeadColor(0x59477E)},
		{dollHeadColor(0x82C8B8), dollHeadColor(0xC6F1DF), dollHeadColor(0x508F95), dollHeadColor(0x386570)},
		{dollHeadColor(0xE4BF78), dollHeadColor(0xFFE7AA), dollHeadColor(0xAB805F), dollHeadColor(0x7C5754)},
		{dollHeadColor(0x9BC3DE), dollHeadColor(0xD6F0F5), dollHeadColor(0x6C8FB6), dollHeadColor(0x4E6792)},
		{dollHeadColor(0x9B82BC), dollHeadColor(0xCDB7E2), dollHeadColor(0x6D578F), dollHeadColor(0x504070)},
	}
	dollHeadEyes = [8]dollHeadPal{
		{dollHeadColor(0x45A8D8), dollHeadColor(0xA8ECF7), dollHeadColor(0x2B6AA3), dollHeadInk},
		{dollHeadColor(0xF2B04B), dollHeadColor(0xFFE7A0), dollHeadColor(0xC47A2C), dollHeadInk},
		{dollHeadColor(0x54C79B), dollHeadColor(0xA5F3CE), dollHeadColor(0x2E8A73), dollHeadInk},
		{dollHeadColor(0x9A7AD8), dollHeadColor(0xD6B8F5), dollHeadColor(0x6850A5), dollHeadInk},
		{dollHeadColor(0xE56D92), dollHeadColor(0xFFADC2), dollHeadColor(0xAC4872), dollHeadInk},
		{dollHeadColor(0xA9B9D1), dollHeadColor(0xEEF5FC), dollHeadColor(0x7685A3), dollHeadInk},
		{dollHeadColor(0xECC655), dollHeadColor(0xFFF3A8), dollHeadColor(0xB48E37), dollHeadInk},
		{dollHeadColor(0x9B6A55), dollHeadColor(0xDDB08A), dollHeadColor(0x6B463F), dollHeadInk},
	}
	dollHeadDyes = [8]dollHeadPal{
		{dollHeadColor(0xC99C8C), dollHeadColor(0xF3D5BE), dollHeadColor(0x997068), dollHeadColor(0x6E4C58)},
		{dollHeadColor(0xF09BB5), dollHeadColor(0xFFD4DF), dollHeadColor(0xC66D92), dollHeadColor(0x8E4569)},
		{dollHeadColor(0x7FCBBE), dollHeadColor(0xBCF0DF), dollHeadColor(0x4F9698), dollHeadColor(0x376D78)},
		{dollHeadColor(0xB398D6), dollHeadColor(0xDEC8EF), dollHeadColor(0x8166A8), dollHeadColor(0x57467B)},
		{dollHeadColor(0xECE4E0), dollHeadColor(0xFFF9F2), dollHeadColor(0xB7A8B5), dollHeadColor(0x806E85)},
		{dollHeadColor(0xD8A781), dollHeadColor(0xF7D2A8), dollHeadColor(0xA27A72), dollHeadColor(0x72525E)},
		{dollHeadColor(0x654960), dollHeadColor(0x97738A), dollHeadColor(0x463146), dollHeadColor(0x342433)},
		{dollHeadColor(0xCB7898), dollHeadColor(0xECA7BC), dollHeadColor(0x8E4F77), dollHeadColor(0x623653)},
	}
)

func dollHeadColor(rgb uint32) color.RGBA {
	return color.RGBA{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 255}
}

func dollHeadIndex(v, n int) int {
	if v < 0 {
		return 0
	}
	if v >= n {
		return n - 1
	}
	return v
}

func dollHeadMask(c *harborCanvas) []bool {
	return make([]bool, c.w*c.h)
}

func dollHeadMark(m []bool, w, h, x, y int) {
	if x >= 0 && y >= 0 && x < w && y < h {
		m[y*w+x] = true
	}
}

func dollHeadAddRect(m []bool, w, h, x, y, rw, rh int) {
	x0, y0 := max(0, x), max(0, y)
	x1, y1 := min(w, x+rw), min(h, y+rh)
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			m[yy*w+xx] = true
		}
	}
}

func dollHeadAddDisc(m []bool, w, h, cx, cy, r int) {
	dollHeadAddEllipse(m, w, h, cx, cy, r, r)
}

func dollHeadAddEllipse(m []bool, w, h, cx, cy, rx, ry int) {
	if rx <= 0 || ry <= 0 {
		return
	}
	rx2, ry2 := rx*rx, ry*ry
	for y := cy - ry; y <= cy+ry; y++ {
		for x := cx - rx; x <= cx+rx; x++ {
			dx, dy := x-cx, y-cy
			if dx*dx*ry2+dy*dy*rx2 <= rx2*ry2 {
				dollHeadMark(m, w, h, x, y)
			}
		}
	}
}

func dollHeadAddLine(m []bool, w, h, x0, y0, x1, y1 int) {
	dx, dy := x1-x0, y0-y1
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	dy = -dy
	sx, sy := -1, -1
	if x0 < x1 {
		sx = 1
	}
	if y0 < y1 {
		sy = 1
	}
	err := dx + dy
	for {
		dollHeadMark(m, w, h, x0, y0)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func dollHeadAddPoly(m []bool, w, h int, pts ...int) {
	if len(pts) < 6 || len(pts)%2 != 0 {
		return
	}
	minY, maxY := h-1, 0
	for i := 1; i < len(pts); i += 2 {
		minY, maxY = min(minY, pts[i]), max(maxY, pts[i])
	}
	xs := make([]float64, 0, len(pts))
	for y := max(0, minY); y <= min(h-1, maxY); y++ {
		scan := float64(y) + 0.5
		xs = xs[:0]
		for i := 0; i < len(pts); i += 2 {
			j := (i + 2) % len(pts)
			x0, y0 := float64(pts[i]), float64(pts[i+1])
			x1, y1 := float64(pts[j]), float64(pts[j+1])
			if (y0 <= scan && y1 > scan) || (y1 <= scan && y0 > scan) {
				xs = append(xs, x0+(scan-y0)*(x1-x0)/(y1-y0))
			}
		}
		sort.Float64s(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			x0 := int(math.Ceil(xs[i] - 0.5))
			x1 := int(math.Floor(xs[i+1] - 0.5))
			for x := x0; x <= x1; x++ {
				dollHeadMark(m, w, h, x, y)
			}
		}
	}
}

func dollHeadErode(m []bool, w, h int) []bool {
	out := make([]bool, len(m))
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			if m[i] && m[i-1] && m[i+1] && m[i-w] && m[i+w] {
				out[i] = true
			}
		}
	}
	return out
}

func dollHeadPaint(c *harborCanvas, m []bool, co color.RGBA) {
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			if m[y*c.w+x] {
				c.set(x, y, co)
			}
		}
	}
}

func dollHeadShape(c *harborCanvas, m []bool, fill, line color.RGBA) []bool {
	dollHeadPaint(c, m, line)
	inner := dollHeadErode(m, c.w, c.h)
	dollHeadPaint(c, inner, fill)
	return inner
}

func dollHeadIntersect(a, b []bool) []bool {
	out := make([]bool, len(a))
	for i := range a {
		out[i] = a[i] && b[i]
	}
	return out
}
