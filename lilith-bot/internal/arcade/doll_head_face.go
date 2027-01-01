package arcade

import "image/color"

var dollHeadSoftPink = color.RGBA{R: 0xE9, G: 0xA0, B: 0xA8, A: 0xFF}
var dollHeadLens = color.RGBA{R: 0xF8, G: 0xEA, B: 0xE6, A: 0xFF}

func dollHead(c *harborCanvas, d dollSpec, back bool) {
	if c == nil {
		return
	}
	hp := dollHeadHairs[dollHeadIndex(d.Color, len(dollHeadHairs))]
	if back {
		dollHeadBackHair(c, d, hp)
		return
	}
	sp := dollHeadSkins[dollHeadIndex(d.Skin, len(dollHeadSkins))]
	dp := dollHeadDyes[dollHeadIndex(d.Dye, len(dollHeadDyes))]
	dollHeadEars(c, d, hp, sp)
	inner := dollHeadFace(c, d, sp)
	dollHeadFeatures(c, d, hp, sp, inner)
	dollHeadFrontHair(c, d, hp)
	dollHeadJewelry(c, d, hp, sp, dp)
}

func dollHeadFaceHalf(d dollSpec, y int) int {
	w := 0
	switch {
	case y < 18:
		w = 0
	case y == 18:
		w = 10
	case y == 19:
		w = 12
	case y == 20:
		w = 13
	case y == 21:
		w = 15
	case y == 22:
		w = 16
	case y == 23 || y == 24:
		w = 17
	case y <= 41:
		w = 18
	case y <= 43:
		w = 17
	case y <= 45:
		w = 16
	case y <= 47:
		w = 15
	case y == 48:
		w = 13
	case y == 49:
		w = 11
	case y == 50:
		w = 8
	case y == 51:
		w = 5
	}
	g := dollHeadIndex(d.Gender, 3)
	if g == 0 && y >= 44 {
		w--
	} else if g == 1 && y >= 44 {
		w++
	}
	b := dollHeadIndex(d.Build, 3)
	if b == 1 && y >= 43 {
		w++
	} else if b == 2 && y >= 43 {
		w--
	}
	return min(18, max(3, w))
}

func dollHeadFace(c *harborCanvas, d dollSpec, sp dollHeadPal) []bool {
	m := dollHeadMask(c)
	for y := 18; y <= 51; y++ {
		hw := dollHeadFaceHalf(d, y)
		if hw > 0 {
			dollHeadAddRect(m, c.w, c.h, 48-hw, y, hw*2+1, 1)
		}
	}
	inner := dollHeadShape(c, m, sp.base, dollHeadInk)
	for y := 21; y <= 50; y++ {
		left, right := c.w, -1
		for x := 27; x <= 69; x++ {
			if inner[y*c.w+x] {
				left, right = min(left, x), max(right, x)
			}
		}
		if right < 0 {
			continue
		}
		if y <= 26 {
			c.set(left, y, sp.light)
		}
		if y >= 27 {
			c.set(right, y, sp.shadow)
			if y >= 33 {
				c.set(right-1, y, sp.shadow)
			}
			if y >= 46 {
				c.set(right-1, y, sp.dark)
				c.set(left+1, y, sp.shadow)
			}
		}
	}
	c.set(47, 44, sp.shadow)
	c.set(48, 44, sp.dark)
	return inner
}

func dollHeadFeatures(c *harborCanvas, d dollSpec, hp, sp dollHeadPal, inner []bool) {
	face := dollHeadIndex(d.Face, 5)
	g := dollHeadIndex(d.Gender, 3)
	eye := dollHeadIndex(d.Eye, 9)
	leftEye, rightEye := eye, eye
	if eye == 8 {
		leftEye, rightEye = 0, 4
	} else {
		leftEye, rightEye = min(eye, 7), min(eye, 7)
	}
	if face == 2 {
		dollHeadClosedEye(c, 58, g, 1)
	} else {
		dollHeadEye(c, 58, dollHeadEyes[rightEye], g, face, 1)
	}
	dollHeadEye(c, 38, dollHeadEyes[leftEye], g, face, -1)
	dollHeadBrows(c, g, hp, face)
	dollHeadBlush(c, g, face)
	dollHeadMouth(c, g, face, sp)
}

func dollHeadEye(c *harborCanvas, cx int, ep dollHeadPal, gender, face, side int) {
	for x := cx - 3; x <= cx+3; x++ {
		c.set(x, 34, dollHeadLens)
	}
	for y := 35; y <= 40; y++ {
		for x := cx - 4; x <= cx+4; x++ {
			c.set(x, y, dollHeadLens)
		}
	}
	for x := cx - 3; x <= cx+3; x++ {
		c.set(x, 41, dollHeadLens)
	}
	for y := 34; y <= 42; y++ {
		for x := cx - 3; x <= cx+3; x++ {
			dx := x - cx
			co := ep.base
			switch {
			case y == 42:
				co = dollHeadInk
			case dx == -3 || dx == 3:
				co = ep.shadow
			case y == 34:
				co = ep.shadow
			case y == 35 && dx >= -1 && dx <= 1:
				co = ep.light
			case y >= 36 && y <= 39 && dx >= -1 && dx <= 1:
				co = ep.dark
			case y == 40:
				co = ep.light
			case y == 41 && dx >= -2 && dx <= 2:
				co = ep.light
			}
			c.set(x, y, co)
		}
	}
	for _, p := range [][2]int{{cx - 2, 35}, {cx - 1, 35}, {cx - 2, 36}} {
		c.set(p[0], p[1], dollHeadWhite)
	}
	c.set(cx+2, 40, dollHeadWhite)
	c.set(cx-1, 41, dollHeadWhite)
	yLash := 32
	if face == 4 {
		yLash = 33
	}
	for x := cx - 3; x <= cx+3; x++ {
		c.set(x, yLash, dollHeadInk)
	}
	outer := cx + side*4
	wing := cx + side*5
	if gender != 1 {
		for x := cx - 4; x <= cx+4; x++ {
			c.set(x, 33, dollHeadInk)
		}
		c.set(outer, yLash, dollHeadInk)
		if gender == 0 {
			c.set(wing, 31, dollHeadInk)
			c.set(wing, 32, dollHeadInk)
		} else {
			c.set(wing, 32, dollHeadInk)
		}
	} else {
		for x := cx - 4; x <= cx+3; x++ {
			c.set(x, 33, dollHeadInk)
		}
		c.set(outer, yLash, dollHeadInk)
	}
	if face == 4 {
		c.set(wing, 34, dollHeadInk)
		c.set(outer, 34, dollHeadInk)
	}
	if face == 3 {
		c.set(cx-side*3, 34, dollHeadInk)
	}
	for x := cx - 2; x <= cx+2; x++ {
		c.set(x, 42, dollHeadInk)
	}
}

func dollHeadClosedEye(c *harborCanvas, cx, gender, side int) {
	for x := cx - 2; x <= cx+2; x++ {
		c.set(x, 35, dollHeadInk)
	}
	for _, x := range []int{cx - 4, cx - 3, cx + 3, cx + 4} {
		c.set(x, 36, dollHeadInk)
	}
	c.set(cx-side*4, 37, dollHeadInk)
	c.set(cx+side*5, 34, dollHeadInk)
	if gender == 0 {
		c.set(cx+side*6, 33, dollHeadInk)
	}
	for x := cx - 2; x <= cx+2; x++ {
		if x < cx-1 || x > cx+1 {
			c.set(x, 38, dollHeadSoftPink)
		}
	}
}

func dollHeadBrows(c *harborCanvas, gender int, hp dollHeadPal, face int) {
	co := hp.dark
	left := []int{35, 36, 37, 38, 39, 40, 41, 42}
	for i, x := range left {
		y := 28
		if i == 0 || i == len(left)-1 {
			y = 29
		}
		if face == 3 {
			if i >= 5 {
				y++
			}
		}
		c.set(x, y, co)
		if gender == 1 && i > 0 && i < len(left)-1 {
			c.set(x, y+1, co)
		}
		c.set(95-x+1, y, co)
		if gender == 1 && i > 0 && i < len(left)-1 {
			c.set(95-x+1, y+1, co)
		}
	}
}

func dollHeadBlush(c *harborCanvas, gender, face int) {
	alpha := uint8(95)
	if gender == 0 {
		alpha = 145
	} else if gender == 1 {
		alpha = 55
	}
	if face == 3 {
		alpha = min(alpha, uint8(70))
	}
	co := color.RGBA{R: 0xF4, G: 0x87, B: 0x8B, A: alpha}
	for _, p := range [][2]int{{32, 42}, {33, 42}, {32, 43}, {33, 43}, {34, 43}} {
		c.set(p[0], p[1], co)
		c.set(95-p[0], p[1], co)
	}
}

func dollHeadMouth(c *harborCanvas, gender, face int, sp dollHeadPal) {
	lip := dollHeadColor(0x924557)
	soft := dollHeadColor(0xD47A82)
	switch face {
	case 0:
		c.set(47, 47, lip)
		c.set(48, 47, soft)
		c.set(49, 47, lip)
		c.set(47, 48, sp.shadow)
		c.set(49, 48, sp.shadow)
	case 1, 2:
		c.set(45, 46, lip)
		c.set(46, 47, lip)
		for x := 47; x <= 49; x++ {
			c.set(x, 48, lip)
		}
		c.set(50, 47, lip)
		c.set(51, 46, lip)
		c.set(48, 49, soft)
	case 3:
		for x := 46; x <= 50; x++ {
			c.set(x, 47, lip)
		}
		c.set(45, 48, lip)
		c.set(51, 48, lip)
	case 4:
		c.set(47, 47, lip)
		c.set(48, 47, lip)
		c.set(47, 48, soft)
		c.set(48, 48, soft)
	}
	if gender == 1 {
		c.set(48, 49, sp.shadow)
	}
}

func dollHeadEars(c *harborCanvas, d dollSpec, hp, sp dollHeadPal) {
	race := dollHeadIndex(d.Race, 6)
	switch race {
	case 0:
		for _, cx := range []int{27, 69} {
			m := dollHeadMask(c)
			dollHeadAddEllipse(m, c.w, c.h, cx, 36, 3, 6)
			in := dollHeadShape(c, m, sp.base, dollHeadInk)
			im := dollHeadMask(c)
			dollHeadAddEllipse(im, c.w, c.h, cx, 37, 1, 3)
			dollHeadPaint(c, dollHeadIntersect(in, im), sp.shadow)
		}
	case 1:
		for _, flip := range []bool{false, true} {
			pts := []int{25, 23, 31, 6, 43, 19}
			if flip {
				for i := 0; i < len(pts); i += 2 {
					pts[i] = 96 - pts[i]
				}
			}
			m := dollHeadMask(c)
			dollHeadAddPoly(m, c.w, c.h, pts...)
			in := dollHeadShape(c, m, hp.base, dollHeadInk)
			im := dollHeadMask(c)
			if !flip {
				dollHeadAddPoly(im, c.w, c.h, 29, 20, 32, 10, 39, 18)
			} else {
				dollHeadAddPoly(im, c.w, c.h, 67, 20, 64, 10, 57, 18)
			}
			dollHeadPaint(c, dollHeadIntersect(in, im), dollHeadSoftPink)
			c.set(map[bool]int{false: 30, true: 65}[flip], 15, hp.light)
			c.set(map[bool]int{false: 31, true: 64}[flip], 10, hp.light)
		}
	case 2:
		ears := [][2]int{{35, 14}, {61, 14}}
		for i, ec := range ears {
			m := dollHeadMask(c)
			dollHeadAddEllipse(m, c.w, c.h, ec[0], ec[1], 7, 12)
			in := dollHeadShape(c, m, hp.base, dollHeadInk)
			im := dollHeadMask(c)
			dollHeadAddEllipse(im, c.w, c.h, ec[0], ec[1]+2, 3, 8)
			dollHeadPaint(c, dollHeadIntersect(in, im), dollHeadSoftPink)
			for y := 5; y <= 13; y += 3 {
				c.set(ec[0]-3, y, hp.light)
				if i == 0 {
					c.set(ec[0]-4, y+1, hp.shadow)
				}
			}
		}
	case 3:
		for _, flip := range []bool{false, true} {
			pts := []int{31, 28, 30, 37, 23, 34, 17, 21, 26, 27}
			if flip {
				for i := 0; i < len(pts); i += 2 {
					pts[i] = 96 - pts[i]
				}
			}
			m := dollHeadMask(c)
			dollHeadAddPoly(m, c.w, c.h, pts...)
			in := dollHeadShape(c, m, sp.base, dollHeadInk)
			im := dollHeadMask(c)
			if !flip {
				dollHeadAddLine(im, c.w, c.h, 22, 25, 29, 33)
			} else {
				dollHeadAddLine(im, c.w, c.h, 74, 25, 67, 33)
			}
			dollHeadPaint(c, dollHeadIntersect(in, im), sp.light)
			if !flip {
				c.set(20, 23, dollHeadRim)
			} else {
				c.set(76, 23, dollHeadCool)
			}
		}
	case 4:
		for _, flip := range []bool{false, true} {
			pts := []int{31, 29, 23, 31, 17, 38, 22, 39, 20, 44, 27, 43, 31, 39}
			if flip {
				for i := 0; i < len(pts); i += 2 {
					pts[i] = 96 - pts[i]
				}
			}
			m := dollHeadMask(c)
			dollHeadAddPoly(m, c.w, c.h, pts...)
			in := dollHeadShape(c, m, sp.base, dollHeadInk)
			im := dollHeadMask(c)
			dollHeadAddPoly(im, c.w, c.h, pts...)
			painted := dollHeadIntersect(in, im)
			dollHeadPaint(c, painted, sp.shadow)
			if !flip {
				c.line(28, 34, 19, 38, hp.light)
				c.line(29, 37, 22, 41, dollHeadRim)
			} else {
				c.line(68, 34, 77, 38, hp.light)
				c.line(67, 37, 74, 41, dollHeadCool)
			}
		}
	case 5:
		for _, flip := range []bool{false, true} {
			pts := []int{31, 22, 33, 13, 27, 8, 21, 3, 19, 7, 24, 13, 25, 20, 29, 26}
			if flip {
				for i := 0; i < len(pts); i += 2 {
					pts[i] = 96 - pts[i]
				}
			}
			m := dollHeadMask(c)
			dollHeadAddPoly(m, c.w, c.h, pts...)
			dollHeadShape(c, m, dollHeadColor(0x6A567D), dollHeadInk)
			if !flip {
				c.line(29, 19, 21, 5, dollHeadRim)
				c.line(31, 18, 26, 11, hp.light)
				c.set(27, 15, hp.shadow)
				c.set(24, 11, hp.shadow)
			} else {
				c.line(67, 19, 75, 5, dollHeadCool)
				c.line(65, 18, 70, 11, hp.shadow)
				c.set(69, 15, hp.light)
				c.set(72, 11, hp.light)
			}
			// Small swept ear beneath each horn.
			ep := []int{31, 30, 23, 27, 26, 32, 30, 36}
			if flip {
				for i := 0; i < len(ep); i += 2 {
					ep[i] = 96 - ep[i]
				}
			}
			em := dollHeadMask(c)
			dollHeadAddPoly(em, c.w, c.h, ep...)
			dollHeadShape(c, em, sp.base, dollHeadInk)
		}
	}
}
