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
	dollHeadInk   = dollHeadColor(0x24213A)
	dollHeadRim   = dollHeadColor(0xFFE0C2)
	dollHeadCool  = dollHeadColor(0x594B7C)
	dollHeadWhite = dollHeadColor(0xFFF8EE)

	dollHeadSkins = [5]dollHeadPal{
		{dollHeadColor(0xFFE2D0), dollHeadColor(0xFFF0E1), dollHeadColor(0xF1BFA9), dollHeadColor(0xCF8E75)},
		{dollHeadColor(0xFFC5A7), dollHeadColor(0xFFDAC3), dollHeadColor(0xE8A080), dollHeadColor(0xC47A63)},
		{dollHeadColor(0xD99A70), dollHeadColor(0xEDB58E), dollHeadColor(0xB97A57), dollHeadColor(0x955B44)},
		{dollHeadColor(0xAE7055), dollHeadColor(0xC98A6A), dollHeadColor(0x89523F), dollHeadColor(0x663B31)},
		{dollHeadColor(0x734638), dollHeadColor(0x8D5945), dollHeadColor(0x543127), dollHeadColor(0x3B211F)},
	}
	dollHeadHairs = [10]dollHeadPal{
		{dollHeadColor(0x273650), dollHeadColor(0x42658B), dollHeadColor(0x1A243D), dollHeadColor(0x161A31)},
		{dollHeadColor(0xD9D4DF), dollHeadColor(0xFFF5E8), dollHeadColor(0x9E98B0), dollHeadColor(0x655D7D)},
		{dollHeadColor(0x8F6244), dollHeadColor(0xC79469), dollHeadColor(0x593C36), dollHeadColor(0x3E2930)},
		{dollHeadColor(0xE97F9D), dollHeadColor(0xFFC0C8), dollHeadColor(0xA24F78), dollHeadColor(0x70385F)},
		{dollHeadColor(0xBA6043), dollHeadColor(0xE89662), dollHeadColor(0x753B3C), dollHeadColor(0x512B32)},
		{dollHeadColor(0x9A84C6), dollHeadColor(0xD1B8E6), dollHeadColor(0x65518F), dollHeadColor(0x453B6C)},
		{dollHeadColor(0x4DA89A), dollHeadColor(0x8DDCC3), dollHeadColor(0x2B6B70), dollHeadColor(0x254B5B)},
		{dollHeadColor(0xD6AA4E), dollHeadColor(0xFFE08A), dollHeadColor(0x8D6638), dollHeadColor(0x604437)},
		{dollHeadColor(0x8BBDDB), dollHeadColor(0xD2EFF3), dollHeadColor(0x5279A7), dollHeadColor(0x3E5683)},
		{dollHeadColor(0x765A92), dollHeadColor(0xB292BF), dollHeadColor(0x453860), dollHeadColor(0x342B4D)},
	}
	dollHeadEyes = [8]dollHeadPal{
		{dollHeadColor(0x2F86C8), dollHeadColor(0x77D8EE), dollHeadColor(0x1F568A), dollHeadInk},
		{dollHeadColor(0xD88821), dollHeadColor(0xFFD060), dollHeadColor(0x985117), dollHeadInk},
		{dollHeadColor(0x2C9B68), dollHeadColor(0x7DE0A5), dollHeadColor(0x1B654E), dollHeadInk},
		{dollHeadColor(0x7D58BC), dollHeadColor(0xC698EB), dollHeadColor(0x4D377F), dollHeadInk},
		{dollHeadColor(0xC44768), dollHeadColor(0xF18BA0), dollHeadColor(0x842D52), dollHeadInk},
		{dollHeadColor(0x8A96AC), dollHeadColor(0xDCE4EE), dollHeadColor(0x566076), dollHeadInk},
		{dollHeadColor(0xD3A12F), dollHeadColor(0xFFE47A), dollHeadColor(0x8E651F), dollHeadInk},
		{dollHeadColor(0x61402E), dollHeadColor(0xA56D4A), dollHeadColor(0x3D271F), dollHeadInk},
	}
	dollHeadDyes = [8]dollHeadPal{
		{dollHeadColor(0x2C466F), dollHeadColor(0x5679AD), dollHeadColor(0x1D2D4F), dollHeadColor(0x24213A)},
		{dollHeadColor(0xB43D55), dollHeadColor(0xF1757B), dollHeadColor(0x75253F), dollHeadColor(0x24213A)},
		{dollHeadColor(0x24847C), dollHeadColor(0x64C4B2), dollHeadColor(0x165259), dollHeadColor(0x24213A)},
		{dollHeadColor(0x74528E), dollHeadColor(0xB38DC5), dollHeadColor(0x493261), dollHeadColor(0x24213A)},
		{dollHeadColor(0xDAD5DD), dollHeadColor(0xFFF7EE), dollHeadColor(0x9790AA), dollHeadColor(0x24213A)},
		{dollHeadColor(0xB97B4C), dollHeadColor(0xE9B47D), dollHeadColor(0x7B4B34), dollHeadColor(0x24213A)},
		{dollHeadColor(0x32303C), dollHeadColor(0x615A72), dollHeadColor(0x1D1C28), dollHeadColor(0x24213A)},
		{dollHeadColor(0xB95777), dollHeadColor(0xEE8CA4), dollHeadColor(0x792F57), dollHeadColor(0x24213A)},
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
