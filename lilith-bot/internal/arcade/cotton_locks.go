package arcade

import "image/color"

type cottonLPal struct {
	hair, shadow, deep, hi, line color.RGBA
	ribbon, ribbonSh, ribbonHi   color.RGBA
	cream, gold                  color.RGBA
	race                         int
}

type cottonLGuard func(x, y int) bool

func cottonLRGB(hex uint32) color.RGBA {
	return color.RGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}

var cottonLHair = [10]struct {
	base, shade, deep, hi uint32
}{
	{0x293C68, 0x182747, 0x101C33, 0x5F7FB0},
	{0xE9EDF4, 0xB3BFD0, 0x8997B1, 0xFFFFFF},
	{0x805447, 0x573933, 0x3E282A, 0xB77E65},
	{0xDF719A, 0xAF547B, 0x85375F, 0xF7B1C8},
	{0xB65338, 0x7B3429, 0x59252A, 0xE1805B},
	{0x9279C2, 0x5E4E8D, 0x413966, 0xCCB6F2},
	{0x3C9A84, 0x246558, 0x173F45, 0x7BD0B5},
	{0xD8A43E, 0x9B662D, 0x6D492B, 0xFFDC7E},
	{0x78BCE8, 0x447FAF, 0x2D5F85, 0xC1EAFF},
	{0x68436F, 0x422747, 0x2D1B36, 0x9F72A6},
}

var cottonLDye = [8]struct {
	base, shade, hi uint32
}{
	{0x34466B, 0x202B47, 0x7893B7},
	{0xB83E4B, 0x7C2736, 0xEA8588},
	{0x23877A, 0x145A57, 0x70CBB5},
	{0x6B5385, 0x443555, 0xAD94CB},
	{0xE7E7EC, 0xB7B7C5, 0xFFFFFF},
	{0xA66A3D, 0x71452D, 0xDCA670},
	{0x2D2B36, 0x191820, 0x625D74},
	{0xC95779, 0x8D3557, 0xF7A1B7},
}

func cottonLPalette(d dollSpec) cottonLPal {
	hairIdx := harborClamp(d.Color, 0, len(cottonLHair)-1)
	h := cottonLHair[hairIdx]
	if d.Color == 3 && d.Race == 0 {
		// Human sakura uses the pale milk-pink bob palette.
		h = struct{ base, shade, deep, hi uint32 }{0xE7C5C8, 0xBDA3C8, 0x9278A8, 0xFFF0E7}
	}
	dyeIdx := harborClamp(d.Dye, 0, len(cottonLDye)-1)
	dye := cottonLDye[dyeIdx]
	head := cottonHeadColors(d)
	return cottonLPal{
		hair: head.hair, shadow: head.hairShadow,
		deep: cottonLRGB(h.deep), hi: cottonLRGB(h.hi), line: cottonLRGB(0x49364D),
		ribbon: cottonLRGB(dye.base), ribbonSh: cottonLRGB(dye.shade), ribbonHi: cottonLRGB(dye.hi),
		cream: cottonLRGB(0xFFF3DE), gold: cottonLRGB(0xF5CA62),
		race: d.Race,
	}
}

func cottonLAllow(x, y int) bool { return true }

var cottonLEarRows = [6][][3]int{
	nil,
	{
		{2, 12, 14}, {3, 11, 15}, {4, 10, 16}, {5, 10, 17},
		{6, 9, 18}, {7, 9, 19}, {8, 8, 20}, {9, 8, 21},
		{10, 7, 22}, {11, 7, 23}, {12, 7, 24}, {13, 8, 25}, {14, 9, 25},
	},
	{
		{1, 12, 14}, {2, 11, 15}, {3, 10, 16}, {4, 9, 17},
		{5, 9, 17}, {6, 8, 18}, {7, 8, 18}, {8, 8, 18},
		{9, 8, 18}, {10, 8, 19}, {11, 8, 19}, {12, 9, 19},
		{13, 10, 18}, {14, 11, 17},
	},
	{
		{19, 5, 8}, {20, 4, 10}, {21, 4, 12}, {22, 5, 12},
		{23, 6, 12}, {24, 7, 12}, {25, 8, 12}, {26, 9, 12}, {27, 10, 12},
	},
	{
		{17, 10, 10}, {18, 8, 11}, {19, 6, 12}, {20, 4, 12},
		{21, 3, 12}, {22, 5, 12}, {23, 4, 12}, {24, 6, 12},
		{25, 8, 12}, {26, 10, 12},
	},
	{
		{4, 11, 12}, {5, 10, 13}, {6, 9, 14}, {7, 8, 15},
		{8, 8, 16}, {9, 9, 17}, {10, 10, 18}, {11, 11, 19},
		{12, 12, 20}, {13, 13, 21}, {14, 15, 22},
	},
}

// cottonLEarAt matches the race ear silhouettes, including the 46-x mirror
// center used by the head renderer. Front locks preserve every such pixel.
func cottonLEarAt(race, x, y int) bool {
	if race < 1 || race >= len(cottonLEarRows) {
		return false
	}
	for _, row := range cottonLEarRows[race] {
		if row[0] != y {
			continue
		}
		return (x >= row[1] && x <= row[2]) ||
			(x >= 46-row[2] && x <= 46-row[1])
	}
	return false
}

func cottonLFrontGuardFor(race, x, y int) bool {
	if cottonLEarAt(race, x, y) {
		return false
	}
	if y >= 25 && y <= 30 && ((x >= 15 && x <= 19) || (x >= 27 && x <= 31)) {
		return false
	}
	if y >= 31 && y <= 32 && ((x >= 13 && x <= 14) || (x >= 32 && x <= 33)) {
		return false
	}
	return !(x == 23 && y == 33)
}

func (p cottonLPal) guard(x, y int) bool {
	return cottonLFrontGuardFor(p.race, x, y)
}

func cottonLMask(c *harborCanvas) []bool {
	if c == nil || c.w <= 0 || c.h <= 0 {
		return nil
	}
	return make([]bool, c.w*c.h)
}

func cottonLRows(m []bool, w, h int, rows ...[3]int) []bool {
	if len(m) != w*h {
		return m
	}
	for _, row := range rows {
		y, x0, x1 := row[0], row[1], row[2]
		if y < 0 || y >= h {
			continue
		}
		if x0 < 0 {
			x0 = 0
		}
		if x1 >= w {
			x1 = w - 1
		}
		for x := x0; x <= x1; x++ {
			m[y*w+x] = true
		}
	}
	return m
}

func cottonLMirror(m []bool, w, h int, rows ...[3]int) []bool {
	flipped := make([][3]int, 0, len(rows))
	for _, row := range rows {
		flipped = append(flipped, [3]int{row[0], w - 1 - row[2], w - 1 - row[1]})
	}
	return cottonLRows(m, w, h, flipped...)
}

func cottonLPut(c *harborCanvas, m []bool, x, y int, co color.RGBA) {
	if c == nil || x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	if m != nil && !m[y*c.w+x] {
		return
	}
	c.set(x, y, co)
}

func cottonLPaintMask(c *harborCanvas, m []bool, fill, line color.RGBA, guard cottonLGuard) []bool {
	if c == nil || len(m) != c.w*c.h {
		return nil
	}
	if guard == nil {
		guard = cottonLAllow
	}
	inner := make([]bool, len(m))
	w, h := c.w, c.h
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if !m[i] || !guard(x, y) {
				continue
			}
			edge := x == 0 || y == 0 || x == w-1 || y == h-1 ||
				!m[i-1] || !m[i+1] || !m[i-w] || !m[i+w]
			if edge {
				c.set(x, y, line)
			} else {
				inner[i] = true
				c.set(x, y, fill)
			}
		}
	}
	return inner
}

func cottonLPaintAttached(c *harborCanvas, m []bool, fill, line color.RGBA, guard cottonLGuard, blendY int) []bool {
	if c == nil || len(m) != c.w*c.h {
		return nil
	}
	if guard == nil {
		guard = cottonLAllow
	}
	inner := make([]bool, len(m))
	w, h := c.w, c.h
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if !m[i] || !guard(x, y) {
				continue
			}
			if y <= blendY {
				inner[i] = true
				c.set(x, y, fill)
				continue
			}
			edge := x == 0 || y == 0 || x == w-1 || y == h-1 ||
				!m[i-1] || !m[i+1] || !m[i-w] || !m[i+w]
			if edge {
				c.set(x, y, line)
			} else {
				inner[i] = true
				c.set(x, y, fill)
			}
		}
	}
	return inner
}

func cottonLRect(c *harborCanvas, m []bool, x, y, w, h int, co color.RGBA) {
	if c == nil || len(m) != c.w*c.h {
		return
	}
	for yy := harborMax(0, y); yy < harborMin(c.h, y+h); yy++ {
		for xx := harborMax(0, x); xx < harborMin(c.w, x+w); xx++ {
			if m[yy*c.w+xx] {
				c.set(xx, yy, co)
			}
		}
	}
}

func cottonLPath(c *harborCanvas, m []bool, co color.RGBA, pts ...[2]int) {
	if c == nil || len(m) != c.w*c.h || len(pts) == 0 {
		return
	}
	put := func(x, y int) {
		if x >= 0 && y >= 0 && x < c.w && y < c.h && m[y*c.w+x] {
			c.set(x, y, co)
		}
	}
	for i := 1; i < len(pts); i++ {
		x0, y0 := pts[i-1][0], pts[i-1][1]
		x1, y1 := pts[i][0], pts[i][1]
		dx, dy := harborAbs(x1-x0), harborAbs(y1-y0)
		sx, sy := -1, -1
		if x0 < x1 {
			sx = 1
		}
		if y0 < y1 {
			sy = 1
		}
		err := dx - dy
		for {
			put(x0, y0)
			if x0 == x1 && y0 == y1 {
				break
			}
			e2 := 2 * err
			if e2 > -dy {
				err -= dy
				x0 += sx
			}
			if e2 < dx {
				err += dx
				y0 += sy
			}
		}
	}
}

func cottonLocks(c *harborCanvas, d dollSpec, back bool) {
	if c == nil || c.w <= 0 || c.h <= 0 {
		return
	}
	d = dollNormalize(d)
	p := cottonLPalette(d)
	style := harborClamp(d.Hair, 0, 7)
	if back {
		switch style {
		case 0:
			cottonLShortBack(c, p)
		case 1:
			cottonLPrincessBack(c, p)
		case 2:
			cottonLTwinBack(c, p)
		case 3:
			cottonLTailBack(c, p)
		case 4:
			cottonLBobBack(c, p)
		case 5:
			cottonLWaveBack(c, p)
		case 6:
			cottonLBraidBack(c, p)
		case 7:
			cottonLSideBraidBack(c, p)
		}
		return
	}
	cottonLDrawCrown(c, p, style)
	switch style {
	case 0:
		cottonLShortFront(c, p)
	case 1:
		cottonLPrincessFront(c, p)
	case 2:
		cottonLTwinFront(c, p)
	case 3:
		cottonLTailFront(c, p)
	case 4:
		cottonLBobFront(c, p)
	case 5:
		cottonLWaveFront(c, p)
	case 6:
		cottonLBraidFront(c, p)
	case 7:
		cottonLSideBraidFront(c, p)
	}
	cottonLDrawAhoge(c, p)
}
