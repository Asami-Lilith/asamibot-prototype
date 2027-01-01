package arcade

import "image/color"

func dollHeadHairCap(c *harborCanvas) []bool {
	m := dollHeadMask(c)
	dollHeadAddEllipse(m, c.w, c.h, 48, 20, 19, 8)
	dollHeadAddEllipse(m, c.w, c.h, 33, 24, 7, 5)
	dollHeadAddEllipse(m, c.w, c.h, 63, 24, 7, 5)
	return m
}

func dollHeadHairClump(c *harborCanvas, pts []int, fill, line color.RGBA) []bool {
	m := dollHeadMask(c)
	dollHeadAddPoly(m, c.w, c.h, pts...)
	return dollHeadShape(c, m, fill, line)
}

func dollHeadHairCloud(c *harborCanvas, parts [][4]int, fill, line color.RGBA) []bool {
	m := dollHeadMask(c)
	for _, q := range parts {
		dollHeadAddEllipse(m, c.w, c.h, q[0], q[1], q[2], q[3])
	}
	return dollHeadShape(c, m, fill, line)
}

func dollHeadHairJoin(c *harborCanvas, in []bool, more ...[]bool) []bool {
	for _, b := range more {
		for i := range in {
			in[i] = in[i] || b[i]
		}
	}
	return in
}

func dollHeadHairCrownFill(c *harborCanvas, hp dollHeadPal) []bool {
	m := dollHeadHairCap(c)
	in := dollHeadShape(c, m, hp.base, dollHeadInk)
	for y := 22; y < c.h; y++ {
		for x := 31; x <= 65; x++ {
			if m[y*c.w+x] {
				c.set(x, y, hp.base)
			}
		}
	}
	dollHeadHairSwoosh(c, in, 32, 22, 37, 14, 47, 14, 1, hp.light)
	dollHeadHairSwoosh(c, in, 54, 16, 61, 17, 65, 22, 1, hp.shadow)
	return in
}

func dollHeadFrontHair(c *harborCanvas, d dollSpec, hp dollHeadPal) {
	style := dollHeadIndex(d.Hair, 8)
	dp := dollHeadDyes[dollHeadIndex(d.Dye, len(dollHeadDyes))]
	in := dollHeadHairCrownFill(c, hp)
	switch style {
	case 0:
		dollHeadHairClump(c, []int{46, 16, 37, 17, 30, 22, 32, 26, 40, 23, 43, 20}, hp.shadow, dollHeadInk)
		dollHeadHairClump(c, []int{50, 16, 59, 17, 66, 22, 64, 26, 56, 23, 53, 20}, hp.shadow, dollHeadInk)
		b1 := dollHeadHairClump(c, []int{46, 15, 38, 16, 31, 21, 29, 26, 34, 25, 37, 27, 41, 22, 44, 18}, hp.base, dollHeadInk)
		b2 := dollHeadHairClump(c, []int{46, 16, 42, 21, 40, 25, 42, 28, 45, 25, 46, 21}, hp.base, dollHeadInk)
		b3 := dollHeadHairClump(c, []int{49, 16, 53, 21, 53, 25, 55, 28, 58, 24, 56, 19}, hp.base, dollHeadInk)
		b4 := dollHeadHairClump(c, []int{50, 15, 59, 16, 66, 21, 67, 26, 63, 25, 60, 27, 56, 22, 53, 18}, hp.base, dollHeadInk)
		s1 := dollHeadHairClump(c, []int{29, 25, 33, 24, 32, 32, 33, 38, 30, 41, 27, 37, 28, 30}, hp.base, dollHeadInk)
		s2 := dollHeadHairClump(c, []int{63, 24, 67, 25, 68, 31, 69, 38, 66, 41, 63, 38, 64, 32}, hp.base, dollHeadInk)
		a1 := dollHeadHairClump(c, []int{45, 15, 46, 11, 49, 10, 52, 12, 54, 14, 50, 14, 48, 14}, hp.base, dollHeadInk)
		f1 := dollHeadHairClump(c, []int{30, 22, 24, 20, 21, 16, 26, 17, 31, 20}, hp.base, dollHeadInk)
		in = dollHeadHairJoin(c, in, b1, b2, b3, b4, s1, s2, a1, f1)
		dollHeadHairSwoosh(c, in, 44, 18, 37, 20, 36, 25, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 52, 18, 58, 21, 60, 24, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 30, 29, 28, 35, 31, 39, 0, hp.light)
		dollHeadHairSwoosh(c, in, 66, 29, 68, 35, 65, 39, 0, hp.light)
		dollHeadHairGloss(c, in, 39, 20, hp)
		dollHeadHairDot(c, in, 56, 19, dollHeadRim)
		dollHeadHairBlossom(c, 63, 21, dp)
		dollHeadHairLine(c, in, 58, 28, 62, 26, dp.light)
		c.set(57, 27, dollHeadWhite)
	case 1:
		dollHeadHairClump(c, []int{48, 15, 37, 17, 29, 22, 31, 26, 39, 23, 45, 19}, hp.shadow, dollHeadInk)
		dollHeadHairClump(c, []int{49, 15, 59, 17, 67, 22, 65, 26, 57, 23, 52, 19}, hp.shadow, dollHeadInk)
		b1 := dollHeadHairClump(c, []int{47, 15, 39, 16, 32, 21, 29, 26, 34, 25, 38, 27, 42, 22, 45, 18}, hp.base, dollHeadInk)
		b2 := dollHeadHairClump(c, []int{47, 16, 44, 21, 43, 26, 45, 28, 48, 25, 49, 20, 48, 17}, hp.base, dollHeadInk)
		b3 := dollHeadHairClump(c, []int{49, 16, 53, 21, 55, 26, 58, 28, 59, 23, 56, 18}, hp.base, dollHeadInk)
		b4 := dollHeadHairClump(c, []int{50, 15, 60, 16, 66, 21, 68, 26, 63, 25, 59, 27, 55, 22, 52, 18}, hp.base, dollHeadInk)
		s1 := dollHeadHairClump(c, []int{29, 25, 33, 25, 32, 34, 34, 43, 32, 49, 29, 50, 27, 44, 27, 35}, hp.base, dollHeadInk)
		s2 := dollHeadHairClump(c, []int{63, 25, 67, 25, 69, 35, 69, 44, 67, 50, 64, 49, 62, 43, 64, 34}, hp.base, dollHeadInk)
		a1 := dollHeadHairClump(c, []int{45, 15, 45, 11, 48, 10, 51, 11, 50, 13, 48, 14}, hp.base, dollHeadInk)
		in = dollHeadHairJoin(c, in, b1, b2, b3, b4, s1, s2, a1)
		dollHeadHairSwoosh(c, in, 45, 18, 37, 21, 36, 25, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 52, 18, 59, 21, 61, 25, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 30, 29, 28, 40, 31, 47, 0, hp.light)
		dollHeadHairSwoosh(c, in, 66, 29, 68, 40, 65, 47, 0, hp.light)
		dollHeadHairGloss(c, in, 39, 20, hp)
		dollHeadHairBlossom(c, 62, 21, dp)
		dollHeadHairDot(c, in, 31, 51, dollHeadCool)
		dollHeadHairDot(c, in, 65, 51, dollHeadCool)
	case 2:
		dollHeadHairClump(c, []int{48, 15, 38, 17, 30, 23, 34, 27, 42, 22, 46, 18}, hp.shadow, dollHeadInk)
		dollHeadHairClump(c, []int{49, 15, 59, 18, 66, 24, 62, 27, 55, 23, 51, 18}, hp.shadow, dollHeadInk)
		b1 := dollHeadHairClump(c, []int{47, 15, 41, 17, 35, 21, 31, 26, 35, 25, 40, 28, 44, 22}, hp.base, dollHeadInk)
		b2 := dollHeadHairClump(c, []int{48, 15, 45, 20, 42, 26, 43, 28, 47, 25, 49, 19}, hp.base, dollHeadInk)
		b3 := dollHeadHairClump(c, []int{49, 15, 52, 20, 53, 26, 55, 28, 57, 23, 54, 18}, hp.base, dollHeadInk)
		b4 := dollHeadHairClump(c, []int{50, 16, 58, 16, 65, 20, 68, 25, 64, 24, 61, 27, 57, 24, 55, 20}, hp.base, dollHeadInk)
		s1 := dollHeadHairClump(c, []int{29, 25, 33, 24, 32, 32, 34, 37, 31, 40, 27, 38, 28, 30}, hp.base, dollHeadInk)
		s2 := dollHeadHairClump(c, []int{63, 24, 67, 25, 68, 30, 69, 38, 65, 40, 62, 37, 64, 32}, hp.base, dollHeadInk)
		a1 := dollHeadHairClump(c, []int{46, 15, 45, 11, 48, 10, 50, 12, 49, 14, 54, 13, 51, 15}, hp.base, dollHeadInk)
		in = dollHeadHairJoin(c, in, b1, b2, b3, b4, s1, s2, a1)
		dollHeadHairSwoosh(c, in, 45, 17, 37, 20, 36, 25, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 51, 18, 58, 21, 61, 24, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 30, 30, 29, 35, 32, 38, 0, hp.light)
		dollHeadHairSwoosh(c, in, 66, 30, 67, 35, 64, 38, 0, hp.light)
		dollHeadHairGloss(c, in, 39, 20, hp)
		dollHeadHairBlossom(c, 63, 21, dp)
		dollHeadHairDot(c, in, 57, 18, dollHeadRim)
	case 3:
		dollHeadHairClump(c, []int{49, 15, 39, 17, 32, 22, 35, 26, 43, 22, 47, 18}, hp.shadow, dollHeadInk)
		b1 := dollHeadHairClump(c, []int{48, 15, 41, 17, 34, 21, 30, 26, 35, 25, 39, 28, 44, 22}, hp.base, dollHeadInk)
		b2 := dollHeadHairClump(c, []int{48, 15, 45, 20, 43, 25, 45, 28, 48, 25, 49, 19}, hp.base, dollHeadInk)
		b3 := dollHeadHairClump(c, []int{49, 16, 53, 21, 54, 25, 57, 27, 59, 23, 55, 18}, hp.base, dollHeadInk)
		b4 := dollHeadHairClump(c, []int{51, 15, 60, 16, 66, 21, 67, 25, 63, 24, 60, 26, 56, 22}, hp.base, dollHeadInk)
		s1 := dollHeadHairClump(c, []int{29, 25, 33, 24, 32, 33, 34, 41, 31, 45, 27, 43, 28, 34}, hp.base, dollHeadInk)
		s2 := dollHeadHairClump(c, []int{64, 25, 68, 25, 69, 31, 67, 36, 64, 35, 63, 30}, hp.base, dollHeadInk)
		a1 := dollHeadHairClump(c, []int{46, 15, 47, 11, 50, 9, 53, 11, 51, 13, 48, 14}, hp.base, dollHeadInk)
		in = dollHeadHairJoin(c, in, b1, b2, b3, b4, s1, s2, a1)
		dollHeadHairSwoosh(c, in, 46, 17, 38, 20, 36, 25, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 51, 18, 58, 21, 61, 24, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 30, 29, 29, 39, 31, 43, 0, hp.light)
		dollHeadHairGloss(c, in, 38, 20, hp)
		dollHeadHairBlossom(c, 61, 20, dp)
		dollHeadHairDot(c, in, 57, 18, dollHeadRim)
		dollHeadHairDot(c, in, 69, 44, dollHeadCool)
	case 4:
		dollHeadHairClump(c, []int{47, 15, 37, 17, 31, 23, 34, 26, 42, 22, 45, 18}, hp.shadow, dollHeadInk)
		dollHeadHairClump(c, []int{50, 15, 59, 17, 66, 23, 62, 26, 55, 22, 52, 18}, hp.shadow, dollHeadInk)
		b1 := dollHeadHairClump(c, []int{47, 15, 38, 17, 32, 22, 29, 26, 34, 26, 37, 24, 41, 27, 43, 23}, hp.base, dollHeadInk)
		b2 := dollHeadHairClump(c, []int{46, 15, 42, 21, 41, 25, 44, 28, 47, 25, 48, 20}, hp.base, dollHeadInk)
		b3 := dollHeadHairClump(c, []int{48, 15, 51, 20, 51, 24, 53, 27, 55, 24, 55, 20}, hp.base, dollHeadInk)
		b4 := dollHeadHairClump(c, []int{50, 15, 60, 17, 66, 22, 68, 26, 63, 26, 60, 24, 56, 27, 53, 22}, hp.base, dollHeadInk)
		s1 := dollHeadHairClump(c, []int{29, 25, 33, 24, 32, 31, 34, 36, 31, 38, 26, 36, 24, 32, 27, 28}, hp.base, dollHeadInk)
		s2 := dollHeadHairClump(c, []int{64, 24, 68, 25, 70, 28, 72, 32, 70, 36, 66, 38, 63, 36, 64, 31}, hp.base, dollHeadInk)
		a1 := dollHeadHairClump(c, []int{46, 15, 47, 11, 50, 10, 52, 12, 50, 14}, hp.base, dollHeadInk)
		in = dollHeadHairJoin(c, in, b1, b2, b3, b4, s1, s2, a1)
		dollHeadHairSwoosh(c, in, 45, 18, 37, 20, 36, 25, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 52, 18, 59, 21, 61, 24, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 31, 29, 27, 32, 27, 35, 0, hp.light)
		dollHeadHairSwoosh(c, in, 66, 29, 69, 32, 69, 35, 0, hp.light)
		dollHeadHairGloss(c, in, 38, 20, hp)
		dollHeadHairSwoosh(c, in, 55, 19, 61, 19, 64, 23, 1, hp.light)
		dollHeadHairBlossom(c, 62, 21, dp)
		dollHeadHairDot(c, in, 58, 27, dollHeadRim)
	case 5:
		dollHeadHairClump(c, []int{47, 15, 37, 17, 31, 23, 35, 26, 42, 22, 45, 18}, hp.shadow, dollHeadInk)
		dollHeadHairClump(c, []int{50, 15, 60, 17, 66, 23, 62, 26, 55, 22, 52, 18}, hp.shadow, dollHeadInk)
		b1 := dollHeadHairCloud(c, [][4]int{
			{33, 23, 5, 5}, {37, 25, 5, 5}, {41, 22, 5, 5}, {45, 25, 5, 6},
			{50, 23, 5, 6}, {54, 25, 5, 5}, {58, 22, 5, 5}, {62, 24, 5, 5},
			{39, 27, 3, 2}, {46, 28, 3, 2}, {52, 28, 3, 2}, {59, 27, 3, 2},
		}, hp.base, dollHeadInk)
		s1 := dollHeadHairCloud(c, [][4]int{{29, 26, 5, 5}, {28, 32, 4, 5}, {31, 37, 4, 4}}, hp.base, dollHeadInk)
		s2 := dollHeadHairCloud(c, [][4]int{{67, 26, 5, 5}, {68, 32, 4, 5}, {65, 37, 4, 4}}, hp.base, dollHeadInk)
		a1 := dollHeadHairCloud(c, [][4]int{{47, 13, 3, 3}, {50, 11, 2, 2}, {52, 14, 2, 2}}, hp.base, dollHeadInk)
		in = dollHeadHairJoin(c, in, b1, s1, s2, a1)
		for _, q := range [][6]int{
			{32, 25, 35, 21, 41, 22}, {44, 24, 47, 20, 50, 22}, {55, 24, 59, 21, 63, 23},
		} {
			dollHeadHairSwoosh(c, in, q[0], q[1], q[2], q[3], q[4], q[5], 0, hp.shadow)
		}
		dollHeadHairSwoosh(c, in, 28, 29, 26, 34, 31, 38, 0, hp.light)
		dollHeadHairSwoosh(c, in, 68, 29, 70, 34, 65, 38, 0, hp.light)
		dollHeadHairGloss(c, in, 39, 20, hp)
		dollHeadHairSwoosh(c, in, 55, 20, 60, 19, 64, 22, 1, hp.light)
		dollHeadHairBlossom(c, 62, 21, dp)
		dollHeadHairDot(c, in, 47, 19, dollHeadRim)
		dollHeadHairDot(c, in, 31, 39, dollHeadCool)
		dollHeadHairDot(c, in, 65, 39, dollHeadCool)
	case 6:
		dollHeadHairClump(c, []int{48, 15, 37, 17, 30, 22, 32, 26, 40, 22, 45, 18}, hp.shadow, dollHeadInk)
		dollHeadHairClump(c, []int{50, 15, 60, 17, 66, 22, 64, 26, 56, 22, 52, 18}, hp.shadow, dollHeadInk)
		b1 := dollHeadHairClump(c, []int{47, 15, 39, 17, 33, 22, 30, 26, 35, 25, 38, 27, 42, 22, 45, 18}, hp.base, dollHeadInk)
		b2 := dollHeadHairClump(c, []int{47, 15, 44, 21, 43, 26, 45, 28, 48, 25, 48, 18}, hp.base, dollHeadInk)
		b3 := dollHeadHairClump(c, []int{49, 15, 52, 21, 53, 26, 56, 28, 57, 23, 53, 18}, hp.base, dollHeadInk)
		b4 := dollHeadHairClump(c, []int{50, 15, 60, 16, 65, 21, 67, 26, 63, 25, 60, 27, 56, 22}, hp.base, dollHeadInk)
		s1 := dollHeadHairClump(c, []int{29, 25, 33, 24, 32, 32, 34, 38, 31, 40, 27, 38, 28, 31}, hp.base, dollHeadInk)
		s2 := dollHeadHairClump(c, []int{63, 24, 67, 25, 68, 31, 69, 38, 65, 40, 62, 38, 64, 32}, hp.base, dollHeadInk)
		a1 := dollHeadHairClump(c, []int{46, 15, 48, 11, 51, 11, 53, 14, 49, 14}, hp.base, dollHeadInk)
		in = dollHeadHairJoin(c, in, b1, b2, b3, b4, s1, s2, a1)
		dollHeadHairSwoosh(c, in, 45, 18, 37, 20, 36, 25, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 52, 18, 59, 21, 61, 24, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 30, 29, 28, 35, 31, 38, 0, hp.light)
		dollHeadHairSwoosh(c, in, 66, 29, 68, 35, 65, 38, 0, hp.light)
		dollHeadHairGloss(c, in, 39, 20, hp)
		dollHeadHairBlossom(c, 63, 21, dp)
		dollHeadHairDot(c, in, 57, 18, dollHeadRim)
	case 7:
		dollHeadHairClump(c, []int{48, 15, 37, 17, 30, 22, 33, 26, 41, 22, 45, 18}, hp.shadow, dollHeadInk)
		dollHeadHairClump(c, []int{50, 15, 60, 17, 66, 22, 63, 26, 56, 22, 52, 18}, hp.shadow, dollHeadInk)
		b1 := dollHeadHairClump(c, []int{48, 15, 39, 17, 32, 22, 29, 26, 34, 25, 39, 27, 43, 22, 46, 18}, hp.base, dollHeadInk)
		b2 := dollHeadHairClump(c, []int{48, 15, 44, 21, 42, 26, 45, 29, 48, 25, 49, 19}, hp.base, dollHeadInk)
		b3 := dollHeadHairClump(c, []int{49, 15, 53, 20, 56, 25, 59, 28, 60, 23, 56, 18}, hp.base, dollHeadInk)
		b4 := dollHeadHairClump(c, []int{50, 15, 59, 16, 66, 21, 68, 26, 63, 25, 60, 28, 56, 23, 53, 19}, hp.base, dollHeadInk)
		s1 := dollHeadHairClump(c, []int{29, 25, 33, 25, 32, 34, 34, 42, 31, 48, 29, 55, 25, 54, 25, 46, 27, 40, 26, 33}, hp.base, dollHeadInk)
		s2 := dollHeadHairClump(c, []int{64, 25, 68, 25, 69, 33, 68, 40, 70, 46, 70, 54, 66, 55, 64, 48, 62, 42, 64, 34}, hp.base, dollHeadInk)
		a1 := dollHeadHairClump(c, []int{45, 15, 44, 11, 47, 9, 50, 10, 52, 13, 49, 14, 47, 13}, hp.base, dollHeadInk)
		f1 := dollHeadHairClump(c, []int{28, 22, 22, 19, 24, 23, 29, 25}, hp.base, dollHeadInk)
		f2 := dollHeadHairClump(c, []int{67, 22, 73, 19, 71, 23, 66, 25}, hp.base, dollHeadInk)
		in = dollHeadHairJoin(c, in, b1, b2, b3, b4, s1, s2, a1, f1, f2)
		dollHeadHairSwoosh(c, in, 45, 18, 37, 20, 36, 25, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 52, 18, 59, 21, 61, 25, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 30, 29, 28, 42, 30, 52, 0, hp.light)
		dollHeadHairSwoosh(c, in, 66, 29, 68, 42, 66, 52, 0, hp.light)
		dollHeadHairGloss(c, in, 39, 20, hp)
		dollHeadHairBlossom(c, 62, 21, dp)
		dollHeadHairDot(c, in, 56, 18, dollHeadRim)
		dollHeadHairDot(c, in, 29, 56, dollHeadCool)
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
