package arcade

import "image/color"

var (
	dollHeadSoftPink = dollHeadColor(0xF2A6B8)
	dollHeadLens     = dollHeadColor(0xFFF8F2)
	dollHeadFaceLine = dollHeadColor(0x5E405C)
	dollHeadLash     = dollHeadColor(0x452D49)
	dollHeadCream    = dollHeadColor(0xFFF0DA)
	dollHeadMilk     = dollHeadColor(0xFFF9EE)
	dollHeadMint     = dollHeadColor(0xBCEBD9)
	dollHeadGlass    = dollHeadColor(0xECFFF8)
	dollHeadPupil    = dollHeadColor(0x34253F)
	dollHeadSpark    = dollHeadColor(0xFFFFFF)
)

func dollHeadMix(a, b color.RGBA, t int) color.RGBA {
	t = min(255, max(0, t))
	inv := 255 - t
	return color.RGBA{
		R: uint8((int(a.R)*inv + int(b.R)*t) / 255),
		G: uint8((int(a.G)*inv + int(b.G)*t) / 255),
		B: uint8((int(a.B)*inv + int(b.B)*t) / 255),
		A: 255,
	}
}

func dollHeadAlpha(co color.RGBA, a uint8) color.RGBA {
	co.A = a
	return co
}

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
	profiles := [5][]int{
		{3, 6, 10, 14, 16, 18, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19,
			19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 18, 17, 15, 13, 11, 9, 7, 5, 3},
		{3, 6, 9, 11, 13, 15, 16, 17, 18, 18, 18, 18, 18, 19, 19, 19,
			19, 19, 19, 18, 18, 18, 18, 18, 17, 17, 16, 16, 15, 14, 13, 11, 9, 7, 5, 3},
		{4, 8, 11, 13, 14, 15, 16, 16, 17, 17, 17, 17, 17, 18, 18, 18,
			18, 19, 19, 19, 19, 19, 18, 17, 16, 15, 14, 12, 11, 9, 7, 5, 4, 3, 3},
		{5, 9, 12, 14, 16, 17, 18, 19, 19, 19, 19, 19, 19, 19, 19, 19,
			19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 19, 18, 17, 15, 12, 8, 5},
		{3, 6, 9, 11, 13, 15, 16, 17, 17, 17, 17, 17, 17, 17, 17, 17,
			17, 17, 17, 17, 17, 17, 16, 16, 15, 14, 13, 12, 11, 10, 8, 6, 5, 4, 3},
	}
	profile := profiles[dollHeadIndex(d.Shape, len(profiles))]
	i := y - 17
	if i < 0 || i >= len(profile) {
		return 0
	}
	w := profile[i]
	b := dollHeadIndex(d.Build, 3)
	if y >= 38 && y <= 40 && b == 1 {
		w++
	} else if y >= 38 && y <= 40 && b == 2 {
		w--
	}
	return min(19, max(3, w))
}

func dollHeadFace(c *harborCanvas, d dollSpec, sp dollHeadPal) []bool {
	m := dollHeadMask(c)
	for y := 17; y <= 52; y++ {
		hw := dollHeadFaceHalf(d, y)
		if hw > 0 {
			dollHeadAddRect(m, c.w, c.h, 48-hw, y, hw*2+1, 1)
		}
	}
	inner := dollHeadShape(c, m, sp.base, dollHeadFaceLine)
	for y := 20; y <= 51; y++ {
		left, right := c.w, -1
		for x := 27; x <= 69; x++ {
			if inner[y*c.w+x] {
				left, right = min(left, x), max(right, x)
			}
		}
		if right < 0 {
			continue
		}
		if y <= 35 {
			c.set(left, y, sp.light)
		}
		if y >= 26 {
			c.set(right, y, sp.shadow)
			if y >= 32 && y <= 47 {
				c.set(right-1, y, sp.shadow)
			}
		}
		if y >= 46 {
			c.set(right, y, sp.dark)
			c.set(right-1, y, sp.shadow)
			c.set(left, y, sp.light)
		}
		if y >= 49 {
			c.set(left+1, y, sp.light)
		}
	}
	c.set(47, 44, sp.light)
	c.set(48, 44, dollHeadAlpha(sp.shadow, 170))
	c.set(48, 45, dollHeadAlpha(sp.shadow, 55))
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
	dollHeadBlush(c, g, face, inner)
	dollHeadMouth(c, g, face, sp)
}

func dollHeadEye(c *harborCanvas, cx int, ep dollHeadPal, gender, face, side int) {
	irisDeep := dollHeadMix(ep.shadow, dollHeadPupil, 82)
	irisTop := dollHeadMix(ep.shadow, ep.base, 48)
	irisGlow := dollHeadMix(ep.base, ep.light, 155)
	irisLow := dollHeadMix(ep.light, ep.base, 65)
	irisCrescent := dollHeadMix(ep.light, dollHeadGlass, 170)
	pupilEdge := dollHeadMix(dollHeadPupil, ep.shadow, 72)

	sclera := map[int]int{34: 3, 35: 4, 36: 4, 37: 4, 38: 4, 39: 4, 40: 4, 41: 3}
	for y, hw := range sclera {
		for u := -hw; u <= hw; u++ {
			c.set(cx+u*side, y, dollHeadLens)
		}
	}
	for y := 34; y <= 41; y++ {
		hw := 3
		if y == 34 {
			hw = 1
		} else if y == 35 || y == 41 {
			hw = 2
		}
		for u := -hw; u <= hw; u++ {
			au := u
			if au < 0 {
				au = -au
			}
			co := ep.base
			switch {
			case y == 34:
				co = irisDeep
			case y == 35:
				if au == 2 {
					co = irisDeep
				} else {
					co = irisTop
				}
			case y == 36:
				if au == 3 {
					co = irisDeep
				} else if au == 2 {
					co = irisTop
				} else {
					co = ep.shadow
				}
			case y == 37:
				if au == 3 {
					co = ep.shadow
				} else if au == 2 {
					co = irisTop
				} else if au == 1 {
					co = ep.base
				}
			case y == 38:
				if au == 3 {
					co = irisTop
				} else if au == 2 {
					co = ep.base
				}
			case y == 39:
				if au == 3 {
					co = ep.base
				} else if au == 2 {
					co = irisGlow
				}
			case y == 40:
				if au == 3 {
					co = irisGlow
				} else {
					co = irisLow
				}
			case y == 41:
				if au == 2 {
					co = irisLow
				} else {
					co = irisCrescent
				}
			}
			c.set(cx+u*side, y, co)
		}
	}
	c.set(cx, 37, dollHeadPupil)
	for _, u := range []int{-1, 1} {
		c.set(cx+u, 38, pupilEdge)
		c.set(cx+u, 39, pupilEdge)
	}
	c.set(cx, 38, dollHeadPupil)
	c.set(cx, 39, dollHeadPupil)
	c.set(cx, 40, dollHeadPupil)

	for dy := 0; dy < 2; dy++ {
		for dx := 0; dx < 2; dx++ {
			c.set(cx-2+dx, 36+dy, dollHeadSpark)
		}
	}
	c.set(cx+2, 40, dollHeadGlass)
	for u := -1; u <= 1; u++ {
		c.set(cx+u*side, 41, dollHeadGlass)
	}

	if face == 4 {
		for u := -3; u <= 3; u++ {
			c.set(cx+u*side, 34, dollHeadLash)
		}
		for u := -3; u <= 3; u++ {
			c.set(cx+u*side, 35, dollHeadLash)
		}
	} else {
		for u := -2; u <= 2; u++ {
			c.set(cx+u*side, 32, dollHeadLash)
		}
		for u := -3; u <= 3; u++ {
			c.set(cx+u*side, 33, dollHeadLash)
		}
	}
	c.set(cx+side*4, 33, dollHeadLash)
	c.set(cx+side*5, 32, dollHeadLash)
	if face != 3 {
		if gender == 0 {
			c.set(cx+side*5, 31, dollHeadLash)
			c.set(cx+side*6, 31, dollHeadLash)
		} else if gender == 2 {
			c.set(cx+side*5, 31, dollHeadLash)
		}
	}
	for u := -2; u <= 2; u++ {
		c.set(cx+u*side, 42, dollHeadMix(dollHeadFaceLine, ep.shadow, 72))
	}
}

func dollHeadClosedEye(c *harborCanvas, cx, gender, side int) {
	for u := -1; u <= 1; u++ {
		c.set(cx+u*side, 35, dollHeadLash)
	}
	for _, u := range []int{-2, 2} {
		c.set(cx+u*side, 36, dollHeadLash)
	}
	for _, u := range []int{-3, 3} {
		c.set(cx+u*side, 37, dollHeadLash)
	}
	c.set(cx+side*4, 36, dollHeadLash)
	c.set(cx+side*5, 35, dollHeadLash)
	if gender == 0 {
		c.set(cx+side*5, 34, dollHeadLash)
		c.set(cx+side*6, 34, dollHeadLash)
	} else if gender == 2 {
		c.set(cx+side*5, 34, dollHeadLash)
	}
	for u := -1; u <= 1; u++ {
		c.set(cx+u*side, 38, dollHeadAlpha(dollHeadSoftPink, 135))
	}
}

func dollHeadBrows(c *harborCanvas, gender int, hp dollHeadPal, face int) {
	co := dollHeadMix(hp.dark, dollHeadFaceLine, 105)
	ys := []int{29, 28, 28, 28, 28, 29, 29, 29}
	switch face {
	case 1, 2:
		ys = []int{29, 28, 27, 27, 28, 28, 29, 29}
	case 3:
		ys = []int{28, 28, 28, 29, 29, 29, 30, 30}
	case 4:
		ys = []int{30, 29, 29, 29, 29, 30, 30, 30}
	}
	for i, y := range ys {
		x := 35 + i
		c.set(x, y, co)
		c.set(96-x, y, co)
	}
}

func dollHeadInnerLeft(inner []bool, w, y int) int {
	if y < 0 || w <= 0 || (y+1)*w > len(inner) {
		return -1
	}
	for x := 24; x <= 48; x++ {
		if inner[y*w+x] {
			return x
		}
	}
	return -1
}

func dollHeadBlush(c *harborCanvas, gender, face int, inner []bool) {
	alpha := uint8(145)
	if gender == 0 {
		alpha = 155
	} else if gender == 1 {
		alpha = 118
	} else {
		alpha = 142
	}
	if face == 3 {
		alpha = 112
	} else if face == 4 {
		alpha = 105
	}
	pink := dollHeadAlpha(dollHeadSoftPink, alpha)
	for _, p := range [][2]int{
		{5, 43}, {4, 44}, {2, 45},
		{3, 43}, {2, 44}, {0, 45},
		{1, 43}, {0, 44},
	} {
		left := dollHeadInnerLeft(inner, c.w, p[1])
		if left < 0 {
			continue
		}
		x := left + p[0]
		if x < c.w && inner[p[1]*c.w+x] && inner[p[1]*c.w+(96-x)] {
			c.set(x, p[1], pink)
			c.set(96-x, p[1], pink)
		}
	}
	for _, p := range [][2]int{{3, 42}, {2, 43}} {
		left := dollHeadInnerLeft(inner, c.w, p[1])
		if left < 0 {
			continue
		}
		x := left + p[0]
		milk := dollHeadAlpha(dollHeadMilk, 150)
		if x < c.w && inner[p[1]*c.w+x] && inner[p[1]*c.w+(96-x)] {
			c.set(x, p[1], milk)
			c.set(96-x, p[1], milk)
		}
	}
}

func dollHeadMouth(c *harborCanvas, gender, face int, sp dollHeadPal) {
	lip := dollHeadColor(0x8A4E68)
	soft := dollHeadColor(0xD97892)
	fill := dollHeadColor(0xC75F7C)
	tongue := dollHeadColor(0xF4AEC0)
	switch face {
	case 0:
		for _, x := range []int{44, 48, 52} {
			c.set(x, 46, lip)
		}
		for _, x := range []int{45, 47, 49, 51} {
			c.set(x, 47, lip)
		}
		c.set(46, 48, soft)
		c.set(50, 48, soft)
	case 1, 2:
		for _, x := range []int{45, 48, 51} {
			c.set(x, 46, lip)
		}
		for _, x := range []int{44, 46, 48, 50, 52} {
			c.set(x, 47, lip)
		}
		c.set(45, 48, lip)
		c.set(51, 48, lip)
		for _, x := range []int{46, 47, 49, 50} {
			c.set(x, 48, fill)
		}
		for x := 47; x <= 49; x++ {
			c.set(x, 48, tongue)
		}
		for x := 47; x <= 49; x++ {
			c.set(x, 49, lip)
		}
	case 3:
		c.set(45, 46, lip)
		c.set(51, 46, lip)
		c.set(46, 47, lip)
		c.set(50, 47, lip)
		for x := 47; x <= 49; x++ {
			c.set(x, 48, lip)
		}
	case 4:
		c.set(47, 47, lip)
		c.set(48, 47, lip)
		c.set(47, 48, fill)
		c.set(48, 48, fill)
	}
}

func dollHeadEars(c *harborCanvas, d dollSpec, hp, sp dollHeadPal) {
	race := dollHeadIndex(d.Race, 6)
	switch race {
	case 0:
		for _, cx := range []int{27, 69} {
			m := dollHeadMask(c)
			dollHeadAddEllipse(m, c.w, c.h, cx, 36, 3, 6)
			in := dollHeadShape(c, m, sp.base, dollHeadFaceLine)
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
			in := dollHeadShape(c, m, hp.base, dollHeadFaceLine)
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
			in := dollHeadShape(c, m, hp.base, dollHeadFaceLine)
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
			in := dollHeadShape(c, m, sp.base, dollHeadFaceLine)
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
			in := dollHeadShape(c, m, sp.base, dollHeadFaceLine)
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
			dollHeadShape(c, m, dollHeadColor(0x6A567D), dollHeadFaceLine)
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
			dollHeadShape(c, em, sp.base, dollHeadFaceLine)
		}
	}
}
