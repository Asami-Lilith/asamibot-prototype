package arcade

import "image/color"

// dollBody paints the neck, body, limbs, tails and held props in canvas space.
// It never paints above the chin so the head layers remain independent.
func dollBody(c *harborCanvas, d dollSpec) {
	if c == nil {
		return
	}
	d = dollNormalize(d)
	bp := dollBodyPalette(d)
	skin := dollHeadSkins[dollHeadIndex(d.Skin, len(dollHeadSkins))]
	build := dollHeadIndex(d.Build, 3)
	dollBodyRace(c, d, bp, skin, build)
	dollBodyLegs(c, d, bp, skin, build)
	dollBodyTorso(c, d, bp, skin, build)
	dollBodySleeves(c, d, bp, skin, build)
	dollBodyOutfit(c, d, bp, skin, build)
	dollBodyHands(c, d, bp, skin, build)
	dollBodyProp(c, d, bp, skin, build)
}

type dollBodyPal struct {
	base, light, shadow, deep, trim, accent color.RGBA
}

var dollBodyDyes = [8]dollBodyPal{
	{dollHeadColor(0x2C466F), dollHeadColor(0x5679AD), dollHeadColor(0x1D2D4F), dollHeadColor(0x24213A), dollHeadColor(0xE0B76A), dollHeadColor(0xF2D9A0)},
	{dollHeadColor(0xB43D55), dollHeadColor(0xF1757B), dollHeadColor(0x75253F), dollHeadColor(0x24213A), dollHeadColor(0xF0C772), dollHeadColor(0xFFE3A6)},
	{dollHeadColor(0x24847C), dollHeadColor(0x64C4B2), dollHeadColor(0x165259), dollHeadColor(0x24213A), dollHeadColor(0xE6C777), dollHeadColor(0xFFF0B5)},
	{dollHeadColor(0x74528E), dollHeadColor(0xB38DC5), dollHeadColor(0x493261), dollHeadColor(0x24213A), dollHeadColor(0xE5BC79), dollHeadColor(0xF5D9B4)},
	{dollHeadColor(0xDAD5DD), dollHeadColor(0xFFF7EE), dollHeadColor(0x9790AA), dollHeadColor(0x24213A), dollHeadColor(0xD7A75D), dollHeadColor(0xFFF0C6)},
	{dollHeadColor(0xB97B4C), dollHeadColor(0xE9B47D), dollHeadColor(0x7B4B34), dollHeadColor(0x24213A), dollHeadColor(0x78B6A4), dollHeadColor(0xF6D598)},
	{dollHeadColor(0x32303C), dollHeadColor(0x615A72), dollHeadColor(0x1D1C28), dollHeadColor(0x24213A), dollHeadColor(0xD6AF68), dollHeadColor(0x9E6D91)},
	{dollHeadColor(0xB95777), dollHeadColor(0xEE8CA4), dollHeadColor(0x792F57), dollHeadColor(0x24213A), dollHeadColor(0xF2D2A2), dollHeadColor(0xFFE9C4)},
}

func dollBodyPalette(d dollSpec) dollBodyPal {
	p := dollBodyDyes[dollHeadIndex(d.Dye, len(dollBodyDyes))]
	shift := []color.RGBA{
		p.base, p.light, p.shadow, p.deep, p.trim, p.accent,
	}
	switch d.Outfit {
	case 0:
		shift[5] = dollHeadColor(0xF4E8D8)
	case 1:
		shift[5] = dollHeadColor(0xFFF6E8)
	case 2:
		shift[0], shift[2] = shift[3], shift[0]
		shift[1] = p.light
		shift[5] = dollHeadColor(0xD9B9F0)
	case 3:
		shift[1] = dollHeadColor(0xF5E5D1)
		shift[5] = dollHeadColor(0x9A94A8)
	case 4:
		shift[5] = dollHeadColor(0xFFF3DF)
	case 5:
		shift[5] = dollHeadColor(0x6E7486)
	case 6:
		shift[5] = dollHeadColor(0xFFF0E6)
	case 7:
		shift[5] = dollHeadColor(0x9A7B56)
	}
	return dollBodyPal{shift[0], shift[1], shift[2], shift[3], shift[4], shift[5]}
}

func dollBodySkinPal(skin dollHeadPal) dollBodyPal {
	return dollBodyPal{base: skin.base, light: skin.light, shadow: skin.shadow, deep: skin.dark, trim: dollHeadRim, accent: dollHeadWhite}
}

func dollBodyMask(w, h int) []bool { return make([]bool, w*h) }

func dollBodyMark(m []bool, w, h, x, y int) {
	if x >= 0 && y >= 0 && x < w && y < h {
		m[y*w+x] = true
	}
}

func dollBodyRectM(m []bool, w, h, x, y, rw, rh int) {
	for yy := y; yy < y+rh; yy++ {
		for xx := x; xx < x+rw; xx++ {
			dollBodyMark(m, w, h, xx, yy)
		}
	}
}

func dollBodyEllipseM(m []bool, w, h, cx, cy, rx, ry int) {
	if rx <= 0 || ry <= 0 {
		return
	}
	for y := cy - ry; y <= cy+ry; y++ {
		for x := cx - rx; x <= cx+rx; x++ {
			dx, dy := x-cx, y-cy
			if dx*dx*ry*ry+dy*dy*rx*rx <= rx*rx*ry*ry {
				dollBodyMark(m, w, h, x, y)
			}
		}
	}
}

func dollBodyLineM(m []bool, w, h, x0, y0, x1, y1, thick int) {
	dx, dy := harborAbs(x1-x0), -harborAbs(y1-y0)
	sx, sy := -1, -1
	if x0 < x1 {
		sx = 1
	}
	if y0 < y1 {
		sy = 1
	}
	err := dx + dy
	for {
		if thick <= 1 {
			dollBodyMark(m, w, h, x0, y0)
		} else {
			dollBodyEllipseM(m, w, h, x0, y0, thick/2, thick/2)
		}
		if x0 == x1 && y0 == y1 {
			return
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

func dollBodyPaintM(c *harborCanvas, m []bool, co color.RGBA) {
	for i, on := range m {
		if on {
			c.px[i] = co
		}
	}
}

// dollBodyShape gives a sprite mask a single-pixel ink edge and two-step volume.
func dollBodyShape(c *harborCanvas, m []bool, p dollBodyPal, lightFromLeft, shadeFromRight bool) {
	w, h := c.w, c.h
	light, shadow := dollBodyMask(w, h), dollBodyMask(w, h)
	for y := 1; y < h-2; y++ {
		for x := 2; x < w-2; x++ {
			if !m[y*w+x] {
				continue
			}
			n := m[(y-1)*w+x] && m[(y+1)*w+x] && m[y*w+x-1] && m[y*w+x+1]
			if lightFromLeft && !m[y*w+x-2] && !m[(y-1)*w+x-1] {
				light[y*w+x] = true
			}
			if shadeFromRight && (!m[y*w+x+2] || !m[(y+1)*w+x+1] || !m[(y+2)*w+x]) {
				shadow[y*w+x] = true
			}
			if n && x < 35 && lightFromLeft {
				light[y*w+x+1] = false
			}
		}
	}
	dollBodyPaintM(c, m, p.base)
	dollBodyIntersectPaint(c, m, light, p.light)
	dollBodyIntersectPaint(c, m, shadow, p.shadow)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !m[y*w+x] {
				continue
			}
			if x == 0 || y == 0 || x == w-1 || y == h-1 ||
				!m[y*w+x-1] || !m[y*w+x+1] || !m[(y-1)*w+x] || !m[(y+1)*w+x] {
				c.px[y*w+x] = dollHeadInk
			}
		}
	}
}

func dollBodyIntersectPaint(c *harborCanvas, a, b []bool, co color.RGBA) {
	for i := range a {
		if a[i] && b[i] {
			c.px[i] = co
		}
	}
}
