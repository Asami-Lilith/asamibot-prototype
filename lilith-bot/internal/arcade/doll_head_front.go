package arcade

func dollHeadHairCap(c *harborCanvas) []bool {
	m := dollHeadMask(c)
	dollHeadAddPoly(m, c.w, c.h,
		40, 13, 56, 13, 63, 15, 66, 19, 67, 24, 65, 26,
		56, 25, 48, 25, 40, 26, 31, 26, 29, 24, 30, 18, 34, 14)
	return m
}

func dollHeadFrontHair(c *harborCanvas, d dollSpec, hp dollHeadPal) {
	style := dollHeadIndex(d.Hair, 8)
	m := dollHeadHairCap(c)
	switch style {
	case 0:
		dollHeadAddPoly(m, c.w, c.h, 30, 18, 44, 17, 42, 25, 38, 27, 35, 23, 31, 25)
		dollHeadAddPoly(m, c.w, c.h, 42, 17, 51, 17, 49, 24, 47, 27, 45, 24)
		dollHeadAddPoly(m, c.w, c.h, 50, 17, 64, 18, 66, 25, 61, 23, 58, 27, 54, 24)
		dollHeadAddPoly(m, c.w, c.h, 29, 24, 33, 25, 33, 33, 30, 35, 28, 31)
		dollHeadAddPoly(m, c.w, c.h, 63, 25, 67, 24, 68, 31, 66, 35, 63, 33)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 57, 13, 15, 24, hp.shadow)
		dollHeadHairBand(c, in, 64, 27, 8, 10, hp.dark)
		dollHeadHairLine(c, in, 33, 18, 39, 15, hp.light)
		dollHeadHairLine(c, in, 39, 15, 47, 14, hp.light)
		dollHeadHairLine(c, in, 36, 17, 35, 24, hp.dark)
		dollHeadHairLine(c, in, 46, 17, 46, 25, hp.dark)
		dollHeadHairLine(c, in, 58, 17, 61, 24, hp.dark)
		dollHeadHairDot(c, in, 32, 20, dollHeadRim)
		dollHeadHairDot(c, in, 34, 17, dollHeadRim)
		dollHeadHairDot(c, in, 37, 15, dollHeadRim)
		dollHeadHairDot(c, in, 66, 31, dollHeadCool)
	case 1:
		dollHeadAddPoly(m, c.w, c.h, 48, 14, 48, 24, 45, 27, 41, 25, 36, 27, 30, 22, 36, 16)
		dollHeadAddPoly(m, c.w, c.h, 48, 14, 64, 16, 66, 24, 61, 27, 57, 25, 54, 27, 48, 24)
		dollHeadAddPoly(m, c.w, c.h, 27, 25, 33, 24, 33, 31, 32, 39, 33, 47, 30, 49, 28, 45, 29, 38, 27, 32)
		dollHeadAddPoly(m, c.w, c.h, 64, 24, 70, 25, 69, 32, 68, 38, 69, 45, 67, 49, 64, 47, 63, 39, 64, 31)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 54, 13, 18, 37, hp.shadow)
		dollHeadHairBand(c, in, 67, 22, 8, 30, hp.dark)
		for _, seg := range [][4]int{
			{37, 16, 36, 25}, {44, 15, 43, 25}, {56, 16, 58, 25},
			{30, 27, 30, 44}, {66, 28, 66, 45},
		} {
			dollHeadHairLine(c, in, seg[0], seg[1], seg[2], seg[3], hp.dark)
		}
		dollHeadHairLine(c, in, 32, 18, 38, 15, hp.light)
		dollHeadHairLine(c, in, 38, 15, 46, 14, hp.light)
		dollHeadHairLine(c, in, 28, 27, 28, 40, hp.light)
		dollHeadHairLine(c, in, 28, 41, 30, 47, hp.light)
		for _, p := range [][2]int{{32, 18}, {35, 16}, {39, 15}, {44, 14}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 69, 44, dollHeadCool)
	case 2:
		dollHeadAddPoly(m, c.w, c.h, 31, 20, 44, 18, 40, 27, 36, 23, 32, 26)
		dollHeadAddPoly(m, c.w, c.h, 43, 17, 52, 17, 50, 24, 48, 27, 45, 24)
		dollHeadAddPoly(m, c.w, c.h, 51, 17, 64, 18, 66, 26, 61, 23, 57, 27, 54, 22)
		dollHeadAddPoly(m, c.w, c.h, 27, 29, 32, 27, 33, 34, 31, 42, 27, 41, 25, 35)
		dollHeadAddPoly(m, c.w, c.h, 63, 27, 68, 29, 70, 35, 68, 41, 64, 42, 62, 34)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 56, 13, 16, 26, hp.shadow)
		dollHeadHairBand(c, in, 65, 30, 6, 14, hp.dark)
		dollHeadHairLine(c, in, 32, 21, 40, 19, hp.light)
		dollHeadHairLine(c, in, 40, 19, 45, 17, hp.light)
		dollHeadHairLine(c, in, 35, 20, 37, 25, hp.dark)
		dollHeadHairLine(c, in, 47, 18, 48, 26, hp.dark)
		dollHeadHairLine(c, in, 58, 19, 61, 25, hp.dark)
		dollHeadHairLine(c, in, 29, 30, 28, 38, hp.light)
		dollHeadHairLine(c, in, 66, 31, 67, 38, hp.shadow)
		for _, p := range [][2]int{{33, 20}, {36, 18}, {40, 18}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 68, 40, dollHeadCool)
	case 3:
		dollHeadAddPoly(m, c.w, c.h,
			29, 21, 35, 16, 48, 14, 64, 18, 66, 26, 61, 24, 56, 27,
			51, 23, 46, 27, 40, 23, 35, 26, 31, 24)
		dollHeadAddPoly(m, c.w, c.h, 28, 26, 32, 24, 32, 35, 30, 37, 27, 33)
		dollHeadAddPoly(m, c.w, c.h, 64, 25, 68, 24, 69, 31, 67, 37, 66, 42, 64, 42, 63, 36, 64, 31)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 55, 13, 17, 34, hp.shadow)
		dollHeadHairBand(c, in, 65, 27, 7, 17, hp.dark)
		dollHeadHairLine(c, in, 34, 18, 44, 15, hp.light)
		dollHeadHairLine(c, in, 44, 15, 56, 17, hp.light)
		dollHeadHairLine(c, in, 38, 18, 45, 24, hp.dark)
		dollHeadHairLine(c, in, 51, 18, 57, 24, hp.dark)
		dollHeadHairLine(c, in, 29, 28, 29, 34, hp.light)
		dollHeadHairLine(c, in, 66, 28, 67, 35, hp.shadow)
		for _, p := range [][2]int{{31, 20}, {35, 17}, {40, 15}, {45, 15}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 65, 41, dollHeadCool)
	case 4:
		dollHeadAddPoly(m, c.w, c.h,
			30, 21, 66, 21, 67, 26, 63, 25, 60, 26, 56, 25, 52, 26,
			48, 25, 44, 26, 40, 25, 36, 26, 32, 25, 29, 26)
		dollHeadAddPoly(m, c.w, c.h, 27, 24, 32, 24, 33, 33, 32, 41, 34, 46, 31, 47, 28, 43, 26, 34)
		dollHeadAddPoly(m, c.w, c.h, 64, 24, 69, 24, 70, 34, 68, 43, 65, 47, 62, 46, 64, 41, 63, 33)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 52, 13, 20, 34, hp.shadow)
		dollHeadHairBand(c, in, 65, 29, 7, 20, hp.dark)
		for _, x := range []int{34, 40, 46, 52, 58, 64} {
			dollHeadHairLine(c, in, x, 18, x-1, 25, hp.dark)
		}
		dollHeadHairLine(c, in, 31, 16, 39, 14, hp.light)
		dollHeadHairLine(c, in, 32, 25, 33, 34, hp.light)
		dollHeadHairLine(c, in, 29, 34, 31, 43, hp.light)
		dollHeadHairLine(c, in, 66, 29, 67, 38, hp.shadow)
		for _, p := range [][2]int{{32, 16}, {36, 14}, {41, 14}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 67, 45, dollHeadCool)
	case 5:
		discs := [][3]int{
			{40, 21, 8}, {48, 22, 9}, {56, 21, 8}, {62, 24, 7}, {33, 24, 7},
			{34, 23, 4}, {41, 23, 4}, {48, 22, 4}, {55, 23, 4}, {61, 23, 4},
			{29, 31, 4}, {27, 37, 4}, {29, 43, 3}, {67, 31, 4}, {69, 37, 4}, {67, 43, 3},
		}
		for _, q := range discs {
			dollHeadAddDisc(m, c.w, c.h, q[0], q[1], q[2])
		}
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 51, 13, 20, 34, hp.shadow)
		dollHeadHairBand(c, in, 66, 28, 8, 18, hp.dark)
		for _, seg := range [][4]int{
			{34, 17, 39, 14}, {42, 14, 48, 13}, {53, 14, 59, 16},
			{33, 20, 35, 25}, {41, 19, 43, 25}, {48, 17, 48, 25},
			{56, 20, 57, 25}, {27, 31, 29, 36}, {26, 39, 28, 44},
			{67, 30, 68, 36}, {69, 39, 68, 44},
		} {
			dollHeadHairLine(c, in, seg[0], seg[1], seg[2], seg[3], hp.light)
		}
		for _, seg := range [][4]int{
			{35, 24, 32, 28}, {42, 25, 45, 28}, {55, 25, 53, 28},
			{60, 22, 64, 26}, {30, 32, 28, 37}, {28, 40, 30, 44},
		} {
			dollHeadHairLine(c, in, seg[0], seg[1], seg[2], seg[3], hp.dark)
		}
		for _, p := range [][2]int{{34, 15}, {39, 13}, {44, 13}, {48, 13}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 69, 41, dollHeadCool)
	case 6:
		dollHeadAddPoly(m, c.w, c.h, 29, 22, 40, 17, 44, 25, 39, 27, 35, 24, 31, 26)
		dollHeadAddPoly(m, c.w, c.h, 42, 17, 66, 21, 66, 26, 61, 24, 56, 27, 51, 23, 46, 27)
		dollHeadAddPoly(m, c.w, c.h, 28, 26, 32, 24, 32, 33, 30, 38, 28, 35)
		for _, q := range [][3]int{{68, 25, 3}, {66, 31, 3}, {68, 37, 3}} {
			dollHeadAddDisc(m, c.w, c.h, q[0], q[1], q[2])
		}
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 55, 16, 18, 28, hp.shadow)
		for _, seg := range [][4]int{
			{32, 20, 35, 25}, {38, 17, 41, 23}, {44, 15, 47, 22},
			{50, 15, 53, 22}, {57, 17, 59, 23}, {63, 19, 65, 25},
		} {
			dollHeadHairLine(c, in, seg[0], seg[1], seg[2], seg[3], hp.dark)
			dollHeadHairLine(c, in, seg[0]+1, seg[1]-1, seg[2]+1, seg[3]-1, hp.light)
		}
		dollHeadHairLine(c, in, 35, 24, 45, 25, hp.shadow)
		dollHeadHairLine(c, in, 49, 24, 59, 25, hp.base)
		dollHeadHairLine(c, in, 30, 28, 30, 36, hp.light)
		for _, p := range [][2]int{{32, 18}, {36, 15}, {41, 14}, {46, 13}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 69, 37, dollHeadCool)
	case 7:
		dollHeadAddPoly(m, c.w, c.h,
			29, 23, 34, 17, 49, 14, 64, 18, 66, 26, 60, 24, 55, 27,
			49, 24, 43, 27, 37, 24, 32, 26)
		dollHeadAddPoly(m, c.w, c.h, 64, 24, 68, 26, 69, 35, 67, 43, 65, 48, 62, 45, 64, 39, 63, 31)
		dollHeadAddPoly(m, c.w, c.h, 28, 26, 33, 24, 33, 33, 31, 37, 28, 34)
		for _, q := range [][3]int{{29, 30, 4}, {27, 36, 4}, {29, 42, 4}} {
			dollHeadAddDisc(m, c.w, c.h, q[0], q[1], q[2])
		}
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 54, 13, 18, 39, hp.shadow)
		dollHeadHairBand(c, in, 67, 30, 7, 19, hp.dark)
		for i, cy := range []int{30, 36, 42} {
			co, hl := hp.shadow, hp.base
			if i%2 == 1 {
				co, hl = hp.dark, hp.light
			}
			dollHeadHairLine(c, in, 25, cy+2, 33, cy-2, co)
			dollHeadHairLine(c, in, 26, cy+1, 31, cy-2, hl)
		}
		dollHeadHairLine(c, in, 35, 18, 47, 15, hp.light)
		dollHeadHairLine(c, in, 47, 15, 58, 18, hp.light)
		dollHeadHairLine(c, in, 38, 18, 45, 25, hp.dark)
		dollHeadHairLine(c, in, 52, 18, 58, 25, hp.dark)
		dollHeadHairLine(c, in, 65, 27, 67, 38, hp.shadow)
		dollHeadHairLine(c, in, 65, 39, 66, 45, hp.base)
		for _, p := range [][2]int{{32, 21}, {36, 18}, {41, 15}, {46, 14}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 66, 46, dollHeadCool)
	}
}

func dollHeadStar(c *harborCanvas, cx, cy int, compact bool, dp dollHeadPal) {
	pts := []int{
		cx, cy - 6, cx + 2, cy - 2, cx + 6, cy - 2, cx + 3, cy + 1,
		cx + 4, cy + 5, cx, cy + 2, cx - 4, cy + 5, cx - 3, cy + 1,
		cx - 6, cy - 2, cx - 2, cy - 2,
	}
	if compact {
		pts = []int{
			cx, cy - 4, cx + 2, cy - 2, cx + 4, cy - 2, cx + 2, cy,
			cx + 2, cy + 4, cx, cy + 2, cx - 2, cy + 4, cx - 2, cy,
			cx - 4, cy - 2, cx - 2, cy - 2,
		}
	}
	m := dollHeadMask(c)
	dollHeadAddPoly(m, c.w, c.h, pts...)
	in := dollHeadShape(c, m, dp.light, dollHeadInk)
	if compact {
		dollHeadHairBand(c, in, cx-1, cy-1, 2, 3, dp.base)
	} else {
		dollHeadHairBand(c, in, cx, cy, 2, 4, dp.base)
	}
	c.set(cx-2, cy-1, dollHeadWhite)
	c.set(cx+2, cy+3, dp.shadow)
	c.set(cx, cy, dollHeadRim)
}

func dollHeadShellCrown(c *harborCanvas, compact bool, dp dollHeadPal) {
	m := dollHeadMask(c)
	if compact {
		dollHeadAddDisc(m, c.w, c.h, 48, 11, 4)
		dollHeadAddDisc(m, c.w, c.h, 44, 13, 2)
		dollHeadAddDisc(m, c.w, c.h, 52, 13, 2)
	} else {
		dollHeadAddDisc(m, c.w, c.h, 48, 12, 5)
		dollHeadAddDisc(m, c.w, c.h, 42, 13, 4)
		dollHeadAddDisc(m, c.w, c.h, 54, 13, 4)
	}
	in := dollHeadShape(c, m, dp.light, dollHeadInk)
	segs := [][4]int{
		{48, 8, 48, 15}, {44, 10, 46, 15}, {52, 10, 50, 15},
		{40, 11, 42, 15}, {44, 11, 42, 15}, {56, 11, 54, 15}, {52, 11, 54, 15},
	}
	if compact {
		segs = [][4]int{
			{48, 8, 48, 13}, {45, 10, 46, 13}, {51, 10, 50, 13},
			{43, 12, 44, 14}, {53, 12, 52, 14},
		}
	}
	for _, seg := range segs {
		dollHeadHairLine(c, in, seg[0], seg[1], seg[2], seg[3], dp.shadow)
	}
	pearl := dollHeadMask(c)
	r := 2
	py := 14
	if compact {
		r, py = 1, 13
	}
	dollHeadAddDisc(pearl, c.w, c.h, 48, py, r)
	dollHeadPaint(c, dollHeadIntersect(in, pearl), dollHeadRim)
	c.set(48, py, dollHeadWhite)
	c.set(48, 14, dollHeadWhite)
	c.set(47, 20, dp.base)
	c.set(49, 20, dp.shadow)
}

func dollHeadGlasses(c *harborCanvas, dp dollHeadPal) {
	for _, cx := range []int{38, 58} {
		pts := [][2]int{
			{cx - 4, 30}, {cx - 3, 30}, {cx - 2, 30}, {cx - 1, 30}, {cx, 30}, {cx + 1, 30}, {cx + 2, 30}, {cx + 3, 30}, {cx + 4, 30},
		}
		for _, p := range pts {
			c.set(p[0], p[1], dollHeadInk)
		}
		for _, p := range [][2]int{
			{cx - 5, 31}, {cx + 5, 31}, {cx - 6, 32}, {cx + 6, 32},
			{cx - 6, 33}, {cx - 6, 34}, {cx - 6, 35}, {cx - 6, 36}, {cx - 6, 37}, {cx - 6, 38}, {cx - 6, 39},
			{cx + 6, 33}, {cx + 6, 34}, {cx + 6, 35}, {cx + 6, 36}, {cx + 6, 37}, {cx + 6, 38}, {cx + 6, 39},
			{cx - 5, 40}, {cx + 5, 40}, {cx - 4, 41}, {cx + 4, 41}, {cx - 4, 42}, {cx + 4, 42},
			{cx - 3, 43}, {cx - 2, 43}, {cx - 1, 43}, {cx, 43}, {cx + 1, 43}, {cx + 2, 43}, {cx + 3, 43},
		} {
			c.set(p[0], p[1], dollHeadInk)
		}
		for _, p := range [][2]int{{cx - 3, 30}, {cx - 2, 30}, {cx - 5, 31}, {cx - 5, 40}, {cx + 3, 43}} {
			c.set(p[0], p[1], dp.light)
		}
		c.set(cx-5, 33, dollHeadRim)
		c.set(cx+5, 39, dp.shadow)
	}
	for x := 45; x <= 51; x++ {
		c.set(x, 35, dollHeadInk)
	}
	c.set(46, 34, dp.light)
	c.set(50, 34, dp.light)
	c.line(29, 34, 32, 34, dollHeadInk)
	c.line(64, 34, 67, 34, dollHeadInk)
	c.set(30, 33, dp.light)
	c.set(66, 33, dp.light)
}

func dollHeadFlower(c *harborCanvas, compact bool, dp dollHeadPal) {
	m := dollHeadMask(c)
	petals := [][2]int{{30, 17}, {34, 20}, {33, 24}, {27, 25}, {25, 21}, {27, 17}}
	radius, cx, cy := 3, 30, 21
	if compact {
		petals = [][2]int{{48, 17}, {51, 19}, {50, 23}, {46, 23}, {45, 19}}
		radius, cx, cy = 2, 48, 21
	}
	for _, q := range petals {
		dollHeadAddDisc(m, c.w, c.h, q[0], q[1], radius)
	}
	in := dollHeadShape(c, m, dp.light, dollHeadInk)
	if compact {
		dollHeadHairBand(c, in, 49, 18, 4, 4, dp.base)
	} else {
		dollHeadHairBand(c, in, 31, 19, 7, 8, dp.base)
	}
	for _, p := range [][2]int{{29, 17}, {32, 19}, {26, 21}, {29, 24}} {
		if compact {
			p = [2]int{47 + (p[0] % 3), 17 + (p[1] % 4)}
		}
		if p[0] >= 0 && p[1] >= 0 && p[0] < c.w && p[1] < c.h && in[p[1]*c.w+p[0]] {
			c.set(p[0], p[1], dollHeadWhite)
		}
	}
	cm := dollHeadMask(c)
	centerR := 2
	if compact {
		centerR = 1
	}
	dollHeadAddDisc(cm, c.w, c.h, cx, cy, centerR)
	dollHeadPaint(c, dollHeadIntersect(in, cm), dollHeadRim)
	cm = dollHeadMask(c)
	dollHeadAddDisc(cm, c.w, c.h, cx, cy, 1)
	dollHeadPaint(c, dollHeadIntersect(in, cm), dp.base)
	c.set(cx-1, cy-1, dollHeadWhite)
}

func dollHeadFeather(c *harborCanvas, low bool, dp dollHeadPal) {
	m := dollHeadMask(c)
	pts := []int{63, 28, 65, 19, 72, 12, 80, 8, 79, 16, 74, 20, 69, 28}
	cuts := [][2]int{{79, 14}, {76, 22}, {69, 26}}
	if low {
		pts = []int{68, 37, 77, 39, 84, 45, 88, 53, 82, 54, 77, 49, 69, 44}
		cuts = [][2]int{{85, 48}, {83, 53}, {76, 45}}
	}
	dollHeadAddPoly(m, c.w, c.h, pts...)
	for _, cut := range cuts {
		for y := cut[1] - 2; y <= cut[1]+2; y++ {
			for x := cut[0] - 2; x <= cut[0]+2; x++ {
				if x >= 0 && y >= 0 && x < c.w && y < c.h && (x-cut[0])*(x-cut[0])+(y-cut[1])*(y-cut[1]) <= 2 {
					m[y*c.w+x] = false
				}
			}
		}
	}
	in := dollHeadShape(c, m, dp.light, dollHeadInk)
	if low {
		dollHeadHairLine(c, in, 70, 40, 87, 53, dp.base)
		dollHeadHairLine(c, in, 71, 40, 87, 52, dollHeadRim)
		dollHeadHairLine(c, in, 76, 41, 82, 45, dp.shadow)
		dollHeadHairLine(c, in, 77, 46, 84, 50, dp.shadow)
		dollHeadHairLine(c, in, 74, 48, 79, 50, dp.shadow)
		c.set(69, 44, dollHeadInk)
		c.set(69, 45, dollHeadColor(0xD6A74A))
	} else {
		dollHeadHairLine(c, in, 65, 26, 78, 11, dp.base)
		dollHeadHairLine(c, in, 67, 25, 78, 12, dollHeadRim)
		dollHeadHairLine(c, in, 70, 17, 75, 15, dp.shadow)
		dollHeadHairLine(c, in, 70, 21, 76, 17, dp.shadow)
		dollHeadHairLine(c, in, 68, 24, 73, 22, dp.shadow)
		c.set(66, 27, dollHeadInk)
		c.set(66, 28, dollHeadColor(0xD6A74A))
	}
}

func dollHeadEarrings(c *harborCanvas, race int, dp dollHeadPal) {
	xs, y := []int{27, 69}, 39
	if race == 4 {
		xs, y = []int{22, 74}, 44
	}
	for _, cx := range xs {
		c.set(cx, y, dollHeadInk)
		c.set(cx, y+1, dollHeadRim)
		c.set(cx, y+2, dollHeadRim)
		c.set(cx, y+3, dollHeadInk)
		c.set(cx-1, y+4, dollHeadInk)
		c.set(cx+1, y+4, dollHeadInk)
		c.set(cx, y+4, dp.light)
		c.set(cx, y+5, dp.light)
		c.set(cx-1, y+6, dollHeadInk)
		c.set(cx, y+6, dp.base)
		c.set(cx+1, y+6, dollHeadInk)
		c.set(cx, y+7, dp.light)
		c.set(cx, y+8, dp.light)
		c.set(cx-1, y+9, dollHeadInk)
		c.set(cx, y+9, dp.base)
		c.set(cx+1, y+9, dollHeadInk)
		c.set(cx, y+10, dp.shadow)
		c.set(cx, y+11, dollHeadInk)
		c.set(cx-1, y+7, dollHeadWhite)
		c.set(cx+1, y+8, dp.shadow)
	}
}

func dollHeadHat(c *harborCanvas, compact bool, dp dollHeadPal) {
	m := dollHeadMask(c)
	if compact {
		dollHeadAddRect(m, c.w, c.h, 47, 9, 3, 4)
		dollHeadAddPoly(m, c.w, c.h, 45, 12, 51, 12, 52, 16, 44, 16)
		dollHeadAddRect(m, c.w, c.h, 44, 17, 9, 3)
		in := dollHeadShape(c, m, dp.base, dollHeadInk)
		dollHeadHairBand(c, in, 50, 13, 2, 6, dp.shadow)
		dollHeadHairLine(c, in, 46, 13, 49, 13, dp.light)
		dollHeadHairLine(c, in, 47, 14, 49, 14, dollHeadRim)
		dollHeadHairLine(c, in, 45, 16, 51, 16, dp.shadow)
		dollHeadHairLine(c, in, 45, 18, 51, 18, dp.light)
		return
	}
	dollHeadAddEllipse(m, c.w, c.h, 62, 11, 8, 5)
	dollHeadAddEllipse(m, c.w, c.h, 62, 16, 11, 3)
	dollHeadAddRect(m, c.w, c.h, 64, 4, 2, 4)
	in := dollHeadShape(c, m, dp.base, dollHeadInk)
	dollHeadHairBand(c, in, 64, 6, 9, 11, dp.shadow)
	dollHeadHairLine(c, in, 54, 11, 60, 7, dp.light)
	dollHeadHairLine(c, in, 60, 7, 66, 7, dp.light)
	dollHeadHairLine(c, in, 56, 10, 60, 8, dollHeadRim)
	dollHeadHairLine(c, in, 52, 15, 72, 15, dp.shadow)
	dollHeadHairLine(c, in, 56, 16, 68, 16, dollHeadInk)
	dollHeadHairLine(c, in, 65, 10, 67, 13, dollHeadRim)
	dollHeadHairLine(c, in, 57, 17, 71, 17, dp.light)
	c.set(63, 4, dollHeadRim)
	c.set(70, 17, dollHeadCool)
}

func dollHeadJewelry(c *harborCanvas, d dollSpec, hp, sp, dp dollHeadPal) {
	race := dollHeadIndex(d.Race, 6)
	switch dollHeadIndex(d.Jewel, 8) {
	case 1:
		if race == 1 || race == 2 || race == 3 || race == 5 {
			dollHeadStar(c, 48, 20, true, dp)
		} else {
			dollHeadStar(c, 65, 20, false, dp)
		}
	case 2:
		dollHeadShellCrown(c, race == 1 || race == 2, dp)
	case 3:
		dollHeadGlasses(c, dp)
	case 4:
		dollHeadFlower(c, race == 1 || race == 2 || race == 3 || race == 5, dp)
	case 5:
		dollHeadFeather(c, race == 1 || race == 2 || race == 3 || race == 5, dp)
	case 6:
		dollHeadEarrings(c, race, dp)
	case 7:
		dollHeadHat(c, race == 1 || race == 2 || race == 5, dp)
	}
}
