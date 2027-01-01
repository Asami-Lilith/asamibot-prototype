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

var (
	dollBodyInk        = dollHeadColor(0x5B3E58)
	dollBodyCream      = dollHeadColor(0xFFF4E2)
	dollBodyCreamHi    = dollHeadColor(0xFFFBF2)
	dollBodyCreamShade = dollHeadColor(0xE8D0D0)
	dollBodySakura     = dollHeadColor(0xF5A6BC)
	dollBodySakuraHi   = dollHeadColor(0xFFD4E0)
	dollBodySakuraDeep = dollHeadColor(0xC86D8D)
	dollBodyMint       = dollHeadColor(0xA6DDD0)
	dollBodyMintHi     = dollHeadColor(0xDDF5EC)
	dollBodyMintShade  = dollHeadColor(0x6CA59C)
	dollBodyGrape      = dollHeadColor(0x8B6A99)
	dollBodyGrapeHi    = dollHeadColor(0xCBB4D8)
	dollBodyGrapeShade = dollHeadColor(0x5D456D)
	dollBodyGold       = dollHeadColor(0xE9BA72)
	dollBodyGoldHi     = dollHeadColor(0xFFE5AA)
)

var dollBodyDyes = [8]dollBodyPal{
	{dollHeadColor(0x8ECFBF), dollHeadColor(0xC8EFE4), dollHeadColor(0x5D9B94), dollBodyInk, dollBodyGold, dollBodySakuraHi},
	{dollHeadColor(0xE890A8), dollHeadColor(0xFFC6D4), dollHeadColor(0xA75F80), dollBodyInk, dollBodyGoldHi, dollBodyMintHi},
	{dollHeadColor(0x75BDB4), dollHeadColor(0xB6E9DF), dollHeadColor(0x477E84), dollBodyInk, dollBodyCream, dollBodySakuraHi},
	{dollHeadColor(0xAE8BC6), dollHeadColor(0xDFC9EE), dollHeadColor(0x72598E), dollBodyInk, dollBodyGold, dollBodyMintHi},
	{dollHeadColor(0xD6C7DC), dollHeadColor(0xF6EFF8), dollHeadColor(0x9686AA), dollBodyInk, dollBodyGold, dollBodySakuraHi},
	{dollHeadColor(0xDDA77F), dollHeadColor(0xF5CCAF), dollHeadColor(0x956C66), dollBodyInk, dollBodyGold, dollBodyMintHi},
	{dollHeadColor(0x806A92), dollHeadColor(0xBCA7D0), dollHeadColor(0x59416A), dollBodyInk, dollBodyCream, dollBodySakuraHi},
	{dollHeadColor(0xD27A9A), dollHeadColor(0xF6B1C8), dollHeadColor(0x874C78), dollBodyInk, dollBodyGoldHi, dollBodyMintHi},
}

func dollBodyPalette(d dollSpec) dollBodyPal {
	p := dollBodyDyes[dollHeadIndex(d.Dye, len(dollBodyDyes))]
	shift := p
	switch d.Outfit {
	case 0:
		shift.accent = dollBodySakuraHi
	case 1:
		shift.accent = dollBodyMintHi
	case 2:
		shift.accent = dollBodySakuraHi
	case 3:
		shift.accent = dollBodySakuraHi
	case 4:
		shift.accent = dollBodyCreamHi
	case 5:
		shift.accent = dollBodyGoldHi
	case 6:
		shift.accent = dollBodyCreamHi
	case 7:
		shift.accent = dollBodyGoldHi
	}
	shift.deep = dollBodyInk
	return shift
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
				c.px[y*w+x] = dollBodyInk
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

func dollBodyBow(c *harborCanvas, cx, cy, width, height int, base, hi, shade color.RGBA, tails bool) {
	if tails {
		tm := dollBodyMask(c.w, c.h)
		dollBodyLineM(tm, c.w, c.h, cx-1, cy+1, cx-4, cy+7, 3)
		dollBodyLineM(tm, c.w, c.h, cx+1, cy+1, cx+4, cy+7, 3)
		dollBodyShape(c, tm, dollBodyPal{base, hi, shade, dollBodyInk, hi, base}, true, true)
	}
	m := dollBodyMask(c.w, c.h)
	half := max(1, width/4)
	ry := max(1, height/2)
	dollBodyEllipseM(m, c.w, c.h, cx-half, cy, half, ry)
	dollBodyEllipseM(m, c.w, c.h, cx+half, cy, half, ry)
	dollBodyRectM(m, c.w, c.h, cx-2, cy-1, 5, 3)
	dollBodyShape(c, m, dollBodyPal{base, hi, shade, dollBodyInk, hi, base}, true, true)
	c.rect(cx-2, cy-2, 5, 5, dollBodyInk)
	c.rect(cx-1, cy-1, 3, 3, base)
	c.set(cx-1, cy-1, hi)
	c.set(cx+1, cy+1, shade)
	c.set(cx-half-1, cy, hi)
	c.set(cx+half+1, cy+1, shade)
}

func dollBodyLaceHem(c *harborCanvas, x0, x1, y int, base, hi color.RGBA) {
	c.rect(x0, y, x1-x0+1, 1, base)
	for x := x0; x <= x1; x++ {
		switch (x - x0) % 4 {
		case 1, 3:
			c.set(x, y+1, hi)
		case 0, 2:
			c.set(x, y, hi)
		}
	}
}

func dollBodyStarBag(c *harborCanvas, x, y, strapX, strapY int, base, hi, shade color.RGBA) {
	sm := dollBodyMask(c.w, c.h)
	dollBodyLineM(sm, c.w, c.h, strapX, strapY, x, y-5, 2)
	dollBodyShape(c, sm, dollBodyPal{dollBodyGold, dollBodyGoldHi, dollBodySakuraDeep, dollBodyInk, dollBodyGoldHi, dollBodyCream}, true, true)
	bm := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(bm, c.w, c.h, x, y, 5, 4)
	dollBodyEllipseM(bm, c.w, c.h, x, y, 3, 6)
	dollBodyShape(c, bm, dollBodyPal{base, hi, shade, dollBodyInk, hi, base}, true, true)
	c.set(x, y-3, dollBodyCreamHi)
	c.set(x-1, y-2, dollBodyCreamHi)
	c.set(x, y-2, dollBodyGold)
	c.set(x+1, y-2, dollBodyCreamHi)
	c.set(x, y-1, dollBodyGoldHi)
	c.set(x, y+1, dollBodyGold)
	c.rect(x-2, y+3, 5, 1, shade)
	c.set(x, y+2, dollBodyGoldHi)
}
