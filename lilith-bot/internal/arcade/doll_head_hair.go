package arcade

import "image/color"

func dollHeadHairLine(c *harborCanvas, inner []bool, x0, y0, x1, y1 int, co color.RGBA) {
	m := dollHeadMask(c)
	dollHeadAddLine(m, c.w, c.h, x0, y0, x1, y1)
	dollHeadPaint(c, dollHeadIntersect(inner, m), co)
}

func dollHeadHairDot(c *harborCanvas, inner []bool, x, y int, co color.RGBA) {
	if x >= 0 && y >= 0 && x < c.w && y < c.h && inner[y*c.w+x] {
		c.set(x, y, co)
	}
}

func dollHeadHairBand(c *harborCanvas, inner []bool, x, y, w, h int, co color.RGBA) {
	m := dollHeadMask(c)
	dollHeadAddRect(m, c.w, c.h, x, y, w, h)
	dollHeadPaint(c, dollHeadIntersect(inner, m), co)
}

func dollHeadMirrorPts(pts []int) []int {
	out := append([]int(nil), pts...)
	for i := 0; i < len(out); i += 2 {
		out[i] = 96 - out[i]
	}
	return out
}

func dollHeadHairRibbon(c *harborCanvas, cx, cy int, dp dollHeadPal) {
	m := dollHeadMask(c)
	dollHeadAddPoly(m, c.w, c.h, cx, cy, cx-7, cy-5, cx-6, cy+3, cx-2, cy+1)
	dollHeadAddPoly(m, c.w, c.h, cx, cy, cx+7, cy-5, cx+6, cy+3, cx+2, cy+1)
	dollHeadAddDisc(m, c.w, c.h, cx, cy, 2)
	in := dollHeadShape(c, m, dp.base, dollHeadInk)
	dollHeadHairLine(c, in, cx-5, cy-3, cx-2, cy, dp.light)
	c.set(cx+3, cy+1, dp.shadow)
	c.set(cx, cy, dollHeadRim)
}

func dollHeadHairBandTie(c *harborCanvas, cx, cy int, dp dollHeadPal) {
	m := dollHeadMask(c)
	dollHeadAddRect(m, c.w, c.h, cx-6, cy-2, 13, 5)
	in := dollHeadShape(c, m, dp.base, dollHeadInk)
	dollHeadHairBand(c, in, cx-5, cy-1, 11, 1, dp.light)
	dollHeadHairBand(c, in, cx+2, cy, 3, 2, dp.shadow)
	c.set(cx, cy+1, dollHeadRim)
}

func dollHeadBackHair(c *harborCanvas, d dollSpec, hp dollHeadPal) {
	style := dollHeadIndex(d.Hair, 8)
	dp := dollHeadDyes[dollHeadIndex(d.Dye, len(dollHeadDyes))]
	m := dollHeadMask(c)
	switch style {
	case 0:
		dollHeadAddPoly(m, c.w, c.h,
			36, 14, 60, 14, 68, 22, 71, 34, 68, 45, 63, 52,
			56, 55, 49, 52, 43, 55, 36, 53, 30, 49, 26, 41, 25, 31, 29, 19)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 50, 20, 30, 38, hp.shadow)
		dollHeadHairBand(c, in, 24, 43, 50, 13, hp.dark)
		dollHeadHairLine(c, in, 30, 20, 27, 33, hp.light)
		dollHeadHairDot(c, in, 32, 19, dollHeadRim)
	case 1:
		dollHeadAddPoly(m, c.w, c.h,
			35, 14, 61, 14, 70, 19, 75, 29, 76, 44, 73, 60, 70, 72,
			31, 72, 26, 59, 21, 44, 21, 29, 26, 19)
		for _, e := range [][3]int{{28, 72, 8}, {40, 73, 8}, {56, 73, 8}, {68, 72, 8}} {
			dollHeadAddEllipse(m, c.w, c.h, e[0], e[1], 7, e[2])
		}
		dollHeadAddEllipse(m, c.w, c.h, 34, 78, 7, 5)
		dollHeadAddEllipse(m, c.w, c.h, 62, 78, 7, 5)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 50, 18, 30, 66, hp.shadow)
		dollHeadHairBand(c, in, 69, 18, 10, 68, hp.dark)
		dollHeadHairBand(c, in, 24, 74, 54, 12, hp.dark)
		for _, seg := range [][4]int{
			{29, 20, 25, 33}, {25, 34, 24, 51}, {31, 27, 28, 48},
			{67, 20, 73, 35}, {72, 37, 71, 57}, {66, 30, 66, 55},
		} {
			dollHeadHairLine(c, in, seg[0], seg[1], seg[2], seg[3], hp.dark)
		}
		dollHeadHairLine(c, in, 31, 19, 26, 30, hp.light)
		dollHeadHairLine(c, in, 26, 31, 24, 48, hp.light)
		for _, p := range [][2]int{{29, 18}, {28, 20}, {26, 24}, {25, 28}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 73, 62, dollHeadCool)
	case 2:
		dollHeadAddEllipse(m, c.w, c.h, 48, 30, 23, 17)
		left := []int{26, 23, 19, 27, 13, 38, 9, 52, 10, 66, 16, 76, 24, 73, 25, 62, 21, 52, 24, 42, 29, 34}
		right := dollHeadMirrorPts(left)
		dollHeadAddPoly(m, c.w, c.h, left...)
		dollHeadAddPoly(m, c.w, c.h, right...)
		dollHeadAddEllipse(m, c.w, c.h, 18, 51, 7, 12)
		dollHeadAddEllipse(m, c.w, c.h, 20, 67, 7, 9)
		dollHeadAddEllipse(m, c.w, c.h, 78, 51, 7, 12)
		dollHeadAddEllipse(m, c.w, c.h, 76, 67, 7, 9)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 50, 18, 36, 60, hp.shadow)
		dollHeadHairBand(c, in, 66, 48, 22, 28, hp.dark)
		dollHeadHairLine(c, in, 26, 27, 15, 42, hp.light)
		dollHeadHairLine(c, in, 15, 43, 12, 58, hp.light)
		dollHeadHairLine(c, in, 12, 59, 17, 72, hp.light)
		dollHeadHairLine(c, in, 69, 27, 79, 40, hp.shadow)
		dollHeadHairLine(c, in, 80, 42, 81, 56, hp.base)
		dollHeadHairLine(c, in, 78, 60, 74, 71, hp.base)
		dollHeadHairLine(c, in, 21, 36, 17, 48, hp.dark)
		dollHeadHairLine(c, in, 75, 36, 79, 49, hp.dark)
		for _, p := range [][2]int{{23, 26}, {20, 29}, {17, 34}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 84, 47, dollHeadCool)
		dollHeadHairDot(c, in, 76, 72, dollHeadCool)
		dollHeadHairRibbon(c, 23, 27, dp)
		dollHeadHairRibbon(c, 73, 27, dp)
	case 3:
		dollHeadAddEllipse(m, c.w, c.h, 48, 30, 23, 17)
		dollHeadAddPoly(m, c.w, c.h,
			62, 14, 68, 13, 77, 14, 83, 21, 87, 34, 85, 48, 80, 62,
			75, 73, 68, 79, 63, 74, 68, 65, 72, 54, 73, 41, 70, 31, 64, 24)
		dollHeadAddEllipse(m, c.w, c.h, 70, 71, 7, 10)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 48, 20, 40, 24, hp.shadow)
		dollHeadHairBand(c, in, 77, 28, 12, 40, hp.shadow)
		dollHeadHairBand(c, in, 64, 64, 26, 18, hp.dark)
		dollHeadHairLine(c, in, 66, 14, 76, 15, hp.light)
		dollHeadHairLine(c, in, 76, 14, 82, 21, hp.light)
		dollHeadHairLine(c, in, 83, 23, 84, 34, hp.light)
		dollHeadHairLine(c, in, 76, 24, 79, 45, hp.dark)
		dollHeadHairLine(c, in, 69, 29, 71, 51, hp.dark)
		dollHeadHairLine(c, in, 66, 57, 64, 68, hp.base)
		for _, p := range [][2]int{{66, 14}, {70, 14}, {74, 15}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 84, 47, dollHeadCool)
		dollHeadHairDot(c, in, 74, 66, dollHeadCool)
		dollHeadHairRibbon(c, 64, 18, dp)
	case 4:
		dollHeadAddEllipse(m, c.w, c.h, 48, 34, 25, 21)
		dollHeadAddPoly(m, c.w, c.h,
			24, 38, 23, 49, 26, 56, 34, 60, 48, 62, 62, 60, 70, 56, 73, 49, 72, 38)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 50, 16, 30, 46, hp.shadow)
		dollHeadHairBand(c, in, 24, 52, 54, 12, hp.dark)
		dollHeadHairLine(c, in, 29, 19, 25, 32, hp.light)
		dollHeadHairLine(c, in, 25, 33, 25, 47, hp.light)
		dollHeadHairLine(c, in, 28, 23, 24, 38, dollHeadRim)
		dollHeadHairLine(c, in, 69, 24, 73, 42, hp.dark)
		dollHeadHairLine(c, in, 65, 28, 70, 52, hp.dark)
		dollHeadHairLine(c, in, 31, 50, 37, 58, hp.base)
		dollHeadHairLine(c, in, 64, 51, 58, 59, hp.shadow)
		dollHeadHairDot(c, in, 25, 57, dollHeadCool)
		dollHeadHairDot(c, in, 70, 58, dollHeadCool)
	case 5:
		discs := [][3]int{
			{32, 24, 9}, {43, 23, 10}, {56, 23, 10}, {67, 25, 9},
			{73, 36, 9}, {72, 49, 9}, {65, 59, 9}, {53, 62, 10},
			{41, 61, 10}, {29, 59, 9}, {24, 48, 9}, {25, 38, 9}, {28, 29, 9},
		}
		for _, q := range discs {
			dollHeadAddDisc(m, c.w, c.h, q[0], q[1], q[2])
		}
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 50, 14, 32, 50, hp.shadow)
		dollHeadHairBand(c, in, 22, 55, 58, 17, hp.dark)
		dollHeadHairBand(c, in, 69, 38, 12, 40, hp.dark)
		for _, seg := range [][4]int{
			{30, 18, 34, 16}, {40, 16, 47, 15}, {55, 16, 61, 19},
			{28, 31, 23, 38}, {24, 41, 25, 48}, {28, 53, 33, 58},
			{38, 57, 44, 62}, {51, 61, 57, 57}, {64, 54, 69, 49},
			{69, 42, 73, 36}, {65, 29, 67, 22},
		} {
			dollHeadHairLine(c, in, seg[0], seg[1], seg[2], seg[3], hp.light)
		}
		for _, seg := range [][4]int{
			{32, 22, 35, 27}, {33, 29, 27, 36}, {28, 43, 30, 53},
			{35, 57, 43, 55}, {47, 61, 54, 56}, {60, 56, 67, 49},
			{66, 44, 67, 34}, {59, 28, 62, 24}, {49, 17, 54, 21},
		} {
			dollHeadHairLine(c, in, seg[0], seg[1], seg[2], seg[3], hp.dark)
		}
		for _, p := range [][2]int{{31, 17}, {36, 15}, {42, 14}, {47, 14}} {
			dollHeadHairDot(c, in, p[0], p[1], dollHeadRim)
		}
		dollHeadHairDot(c, in, 77, 48, dollHeadCool)
		dollHeadHairDot(c, in, 68, 63, dollHeadCool)
		dollHeadHairDot(c, in, 48, 68, dollHeadCool)
	case 6:
		dollHeadAddEllipse(m, c.w, c.h, 48, 29, 22, 16)
		for _, x := range []int{27, 69} {
			for _, q := range [][3]int{
				{0, 39, 5}, {-2, 46, 5}, {1, 53, 5}, {-2, 60, 5},
				{1, 67, 5}, {-1, 74, 4}, {0, 79, 3},
			} {
				dx := q[0]
				if x > 48 {
					dx = -dx
				}
				dollHeadAddDisc(m, c.w, c.h, x+dx, q[1], q[2])
			}
		}
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 50, 16, 30, 34, hp.shadow)
		dollHeadHairBand(c, in, 60, 38, 18, 44, hp.dark)
		for _, cx := range []int{27, 69} {
			for i, cy := range []int{39, 46, 53, 60, 67, 74} {
				co := hp.shadow
				hl := hp.base
				if i%2 == 0 {
					co, hl = hp.dark, hp.light
				}
				dollHeadHairLine(c, in, cx-4, cy+2, cx+4, cy-2, co)
				dollHeadHairLine(c, in, cx-3, cy+1, cx+2, cy-2, hl)
			}
		}
		dollHeadHairDot(c, in, 30, 38, dollHeadRim)
		dollHeadHairDot(c, in, 33, 42, dollHeadRim)
		dollHeadHairDot(c, in, 66, 66, dollHeadCool)
		dollHeadHairDot(c, in, 72, 73, dollHeadCool)
		dollHeadHairBandTie(c, 26, 76, dp)
		dollHeadHairBandTie(c, 70, 76, dp)
	case 7:
		main := []int{
			35, 14, 61, 14, 71, 19, 75, 30, 77, 45, 76, 60, 72, 73,
			67, 82, 62, 76, 57, 82, 50, 77, 44, 80, 37, 74, 32, 68,
			26, 64, 25, 50, 22, 44, 22, 33, 25, 23, 30, 18,
		}
		dollHeadAddPoly(m, c.w, c.h, main...)
		for _, q := range [][3]int{
			{29, 39, 5}, {27, 46, 5}, {29, 53, 5}, {26, 60, 5},
			{28, 67, 5}, {25, 74, 5}, {27, 80, 4},
		} {
			dollHeadAddDisc(m, c.w, c.h, q[0], q[1], q[2])
		}
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairBand(c, in, 49, 17, 30, 66, hp.shadow)
		dollHeadHairBand(c, in, 66, 60, 14, 24, hp.dark)
		dollHeadHairBand(c, in, 44, 74, 30, 10, hp.dark)
		for i, cy := range []int{39, 46, 53, 60, 67, 74, 80} {
			cx := 28
			co, hl := hp.shadow, hp.base
			if i%2 == 0 {
				co, hl = hp.dark, hp.light
			}
			dollHeadHairLine(c, in, cx-4, cy+2, cx+4, cy-1, co)
			dollHeadHairLine(c, in, cx-3, cy, cx+2, cy-2, hl)
		}
		dollHeadHairLine(c, in, 67, 20, 74, 34, hp.light)
		dollHeadHairLine(c, in, 75, 43, 73, 60, hp.base)
		dollHeadHairLine(c, in, 51, 30, 53, 52, hp.dark)
		dollHeadHairDot(c, in, 32, 16, dollHeadRim)
		dollHeadHairDot(c, in, 36, 15, dollHeadRim)
		dollHeadHairDot(c, in, 24, 43, dollHeadRim)
		dollHeadHairDot(c, in, 74, 62, dollHeadCool)
		dollHeadHairDot(c, in, 29, 83, dollHeadCool)
	}
}
