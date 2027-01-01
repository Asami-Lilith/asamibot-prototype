package arcade

import (
	"image/color"
	"math"
)

func dollHeadHairLine(c *harborCanvas, in []bool, x0, y0, x1, y1 int, co color.RGBA) {
	m := dollHeadMask(c)
	dollHeadAddLine(m, c.w, c.h, x0, y0, x1, y1)
	dollHeadPaint(c, dollHeadIntersect(in, m), co)
}

func dollHeadHairDot(c *harborCanvas, in []bool, x, y int, co color.RGBA) {
	if x >= 0 && y >= 0 && x < c.w && y < c.h && in[y*c.w+x] {
		c.set(x, y, co)
	}
}

func dollHeadHairBand(c *harborCanvas, in []bool, x, y, w, h int, co color.RGBA) {
	m := dollHeadMask(c)
	dollHeadAddRect(m, c.w, c.h, x, y, w, h)
	dollHeadPaint(c, dollHeadIntersect(in, m), co)
}

func dollHeadMirrorPts(pts []int) []int {
	out := append([]int(nil), pts...)
	for i := 0; i < len(out); i += 2 {
		out[i] = 96 - out[i]
	}
	return out
}

func dollHeadHairSwoosh(c *harborCanvas, in []bool, x0, y0, cx, cy, x1, y1, r int, co color.RGBA) {
	m := dollHeadMask(c)
	px, py := x0, y0
	for i := 1; i <= 24; i++ {
		t := float64(i) / 24
		u := 1 - t
		x := int(math.Round(u*u*float64(x0) + 2*u*t*float64(cx) + t*t*float64(x1)))
		y := int(math.Round(u*u*float64(y0) + 2*u*t*float64(cy) + t*t*float64(y1)))
		if r <= 0 {
			dollHeadAddLine(m, c.w, c.h, px, py, x, y)
		} else {
			dollHeadAddDisc(m, c.w, c.h, x, y, r)
		}
		px, py = x, y
	}
	dollHeadPaint(c, dollHeadIntersect(in, m), co)
}

func dollHeadHairGloss(c *harborCanvas, in []bool, x, y int, hp dollHeadPal) {
	dollHeadHairSwoosh(c, in, x-6, y+2, x-5, y-2, x-2, y-2, 1, hp.light)
	dollHeadHairSwoosh(c, in, x-1, y-4, x+2, y-5, x+5, y-3, 0, hp.light)
	dollHeadHairSwoosh(c, in, x+5, y-1, x+7, y, x+6, y+2, 0, hp.light)
	dollHeadHairDot(c, in, x-3, y-3, dollHeadRim)
	dollHeadHairDot(c, in, x+2, y-4, dollHeadRim)
	dollHeadHairDot(c, in, x-5, y-1, dollHeadRim)
}

func dollHeadHairRibbon(c *harborCanvas, cx, cy int, dp dollHeadPal) {
	m := dollHeadMask(c)
	dollHeadAddPoly(m, c.w, c.h, cx-2, cy+1, cx-4, cy+8, cx-7, cy+10, cx-2, cy+9, cx+1, cy+2)
	dollHeadAddPoly(m, c.w, c.h, cx+2, cy+1, cx+4, cy+8, cx+7, cy+10, cx+2, cy+9, cx-1, cy+2)
	dollHeadAddEllipse(m, c.w, c.h, cx-5, cy-1, 5, 4)
	dollHeadAddEllipse(m, c.w, c.h, cx+5, cy-1, 5, 4)
	dollHeadAddDisc(m, c.w, c.h, cx, cy, 2)
	in := dollHeadShape(c, m, dp.base, dollHeadInk)
	dollHeadHairSwoosh(c, in, cx-8, cy, cx-6, cy-3, cx-3, cy-1, 0, dp.light)
	dollHeadHairSwoosh(c, in, cx+3, cy-1, cx+6, cy-3, cx+8, cy, 0, dp.light)
	dollHeadHairSwoosh(c, in, cx-1, cy+2, cx+1, cy+5, cx+3, cy+7, 0, dp.shadow)
	dollHeadHairBand(c, in, cx-1, cy-2, 2, 4, dp.shadow)
	c.set(cx, cy-1, dollHeadRim)
	c.set(cx-5, cy-2, dollHeadWhite)
	c.set(cx+4, cy-2, dollHeadWhite)
}

func dollHeadHairBandTie(c *harborCanvas, cx, cy int, dp dollHeadPal) {
	m := dollHeadMask(c)
	dollHeadAddRect(m, c.w, c.h, cx-6, cy-2, 13, 5)
	dollHeadAddDisc(m, c.w, c.h, cx-1, cy, 2)
	in := dollHeadShape(c, m, dp.base, dollHeadInk)
	dollHeadHairBand(c, in, cx-5, cy-1, 9, 1, dp.light)
	dollHeadHairBand(c, in, cx+2, cy, 3, 2, dp.shadow)
	dollHeadHairLine(c, in, cx-1, cy-1, cx+1, cy+1, dp.light)
	c.set(cx, cy, dollHeadRim)
}

func dollHeadHairBlossom(c *harborCanvas, cx, cy int, dp dollHeadPal) {
	m := dollHeadMask(c)
	for i := 0; i < 5; i++ {
		a := float64(i)*2*math.Pi/5 - math.Pi/2
		x := cx + int(math.Round(2.6*math.Cos(a)))
		y := cy + int(math.Round(2.6*math.Sin(a)))
		dollHeadAddDisc(m, c.w, c.h, x, y, 2)
	}
	in := dollHeadShape(c, m, dp.light, dollHeadInk)
	dollHeadHairDot(c, in, cx, cy, dp.base)
	dollHeadHairDot(c, in, cx-1, cy-1, dollHeadWhite)
	dollHeadHairDot(c, in, cx+2, cy-2, dollHeadRim)
}

func dollHeadBackHair(c *harborCanvas, d dollSpec, hp dollHeadPal) {
	style := dollHeadIndex(d.Hair, 8)
	dp := dollHeadDyes[dollHeadIndex(d.Dye, len(dollHeadDyes))]
	m := dollHeadMask(c)
	switch style {
	case 0:
		dollHeadAddEllipse(m, c.w, c.h, 48, 33, 25, 18)
		dollHeadAddEllipse(m, c.w, c.h, 27, 43, 8, 12)
		dollHeadAddEllipse(m, c.w, c.h, 69, 43, 8, 12)
		dollHeadAddEllipse(m, c.w, c.h, 32, 51, 7, 6)
		dollHeadAddEllipse(m, c.w, c.h, 64, 51, 7, 6)
		dollHeadAddEllipse(m, c.w, c.h, 48, 49, 17, 6)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairSwoosh(c, in, 34, 17, 23, 29, 26, 47, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 62, 17, 73, 29, 70, 47, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 33, 51, 48, 56, 63, 51, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 41, 50, 48, 54, 55, 50, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 29, 59, 27, 49, 31, 43, 0, hp.light)
		dollHeadHairSwoosh(c, in, 67, 59, 69, 49, 65, 43, 0, hp.light)
		dollHeadHairGloss(c, in, 37, 23, hp)
		dollHeadHairSwoosh(c, in, 58, 21, 62, 22, 65, 25, 1, hp.light)
		dollHeadHairLine(c, in, 61, 30, 68, 33, dp.base)
		dollHeadHairLine(c, in, 60, 32, 67, 35, dp.light)
		dollHeadHairDot(c, in, 59, 29, dollHeadWhite)
		dollHeadHairDot(c, in, 66, 35, dollHeadCool)
	case 1:
		dollHeadAddEllipse(m, c.w, c.h, 48, 35, 24, 19)
		left := []int{28, 20, 22, 29, 18, 42, 17, 55, 19, 67, 23, 76, 29, 79,
			33, 75, 31, 67, 35, 59, 33, 48, 36, 37, 35, 27}
		dollHeadAddPoly(m, c.w, c.h, left...)
		dollHeadAddPoly(m, c.w, c.h, dollHeadMirrorPts(left)...)
		dollHeadAddEllipse(m, c.w, c.h, 24, 72, 8, 8)
		dollHeadAddEllipse(m, c.w, c.h, 72, 72, 8, 8)
		dollHeadAddEllipse(m, c.w, c.h, 33, 79, 7, 5)
		dollHeadAddEllipse(m, c.w, c.h, 63, 79, 7, 5)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairSwoosh(c, in, 36, 17, 24, 28, 25, 48, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 60, 17, 72, 28, 71, 48, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 25, 58, 21, 67, 26, 75, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 71, 58, 75, 67, 70, 75, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 32, 76, 48, 82, 64, 76, 1, hp.dark)
		dollHeadHairSwoosh(c, in, 26, 33, 22, 48, 25, 64, 0, hp.light)
		dollHeadHairSwoosh(c, in, 70, 33, 74, 48, 71, 64, 0, hp.light)
		dollHeadHairSwoosh(c, in, 28, 67, 25, 72, 27, 77, 0, hp.light)
		dollHeadHairSwoosh(c, in, 68, 67, 71, 72, 69, 77, 0, hp.light)
		dollHeadHairSwoosh(c, in, 42, 72, 46, 77, 51, 76, 0, hp.shadow)
		dollHeadHairSwoosh(c, in, 54, 72, 50, 77, 45, 76, 0, hp.shadow)
		dollHeadHairGloss(c, in, 37, 23, hp)
		dollHeadHairSwoosh(c, in, 58, 21, 63, 21, 67, 25, 1, hp.light)
		dollHeadHairRibbon(c, 24, 29, dp)
		dollHeadHairRibbon(c, 72, 29, dp)
		dollHeadHairBlossom(c, 73, 48, dp)
		dollHeadHairDot(c, in, 80, 65, dollHeadCool)
	case 2:
		dollHeadAddEllipse(m, c.w, c.h, 48, 31, 23, 17)
		left := []int{31, 18, 24, 20, 16, 27, 11, 38, 11, 50, 15, 61, 21, 69,
			28, 73, 33, 69, 31, 61, 25, 53, 25, 42, 29, 32, 34, 26}
		dollHeadAddPoly(m, c.w, c.h, left...)
		dollHeadAddPoly(m, c.w, c.h, dollHeadMirrorPts(left)...)
		dollHeadAddEllipse(m, c.w, c.h, 22, 66, 8, 8)
		dollHeadAddEllipse(m, c.w, c.h, 74, 66, 8, 8)
		dollHeadAddEllipse(m, c.w, c.h, 16, 48, 6, 10)
		dollHeadAddEllipse(m, c.w, c.h, 80, 48, 6, 10)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairSwoosh(c, in, 37, 17, 25, 25, 27, 42, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 59, 17, 71, 25, 69, 42, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 29, 26, 17, 38, 19, 58, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 67, 26, 79, 38, 77, 58, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 17, 60, 20, 68, 27, 70, 1, hp.dark)
		dollHeadHairSwoosh(c, in, 79, 60, 76, 68, 69, 70, 1, hp.dark)
		dollHeadHairSwoosh(c, in, 25, 23, 16, 35, 15, 50, 0, hp.light)
		dollHeadHairSwoosh(c, in, 71, 23, 80, 35, 81, 50, 0, hp.light)
		dollHeadHairSwoosh(c, in, 16, 53, 18, 62, 24, 67, 0, hp.light)
		dollHeadHairSwoosh(c, in, 80, 53, 78, 62, 72, 67, 0, hp.light)
		dollHeadHairGloss(c, in, 37, 22, hp)
		dollHeadHairSwoosh(c, in, 57, 21, 62, 21, 65, 25, 1, hp.light)
		dollHeadHairRibbon(c, 26, 27, dp)
		dollHeadHairRibbon(c, 70, 27, dp)
		dollHeadHairBlossom(c, 18, 42, dp)
		dollHeadHairDot(c, in, 84, 48, dollHeadCool)
	case 3:
		dollHeadAddEllipse(m, c.w, c.h, 47, 31, 23, 17)
		dollHeadAddEllipse(m, c.w, c.h, 25, 41, 6, 11)
		dollHeadAddEllipse(m, c.w, c.h, 27, 52, 6, 8)
		dollHeadAddPoly(m, c.w, c.h, 64, 15, 72, 13, 83, 17, 89, 28, 90, 43,
			86, 57, 79, 69, 72, 77, 67, 72, 71, 63, 73, 52, 71, 39, 66, 30, 62, 23)
		dollHeadAddEllipse(m, c.w, c.h, 75, 70, 8, 10)
		dollHeadAddEllipse(m, c.w, c.h, 84, 42, 6, 12)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairSwoosh(c, in, 37, 17, 25, 26, 26, 42, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 58, 18, 73, 23, 82, 38, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 72, 34, 66, 51, 71, 68, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 85, 36, 88, 50, 79, 65, 1, hp.dark)
		dollHeadHairSwoosh(c, in, 22, 34, 20, 47, 27, 55, 0, hp.light)
		dollHeadHairSwoosh(c, in, 76, 22, 85, 31, 85, 47, 0, hp.light)
		dollHeadHairSwoosh(c, in, 82, 49, 79, 61, 72, 68, 0, hp.light)
		dollHeadHairGloss(c, in, 37, 22, hp)
		dollHeadHairSwoosh(c, in, 56, 20, 63, 21, 67, 26, 1, hp.light)
		dollHeadHairRibbon(c, 66, 20, dp)
		dollHeadHairBlossom(c, 84, 42, dp)
		dollHeadHairBlossom(c, 24, 48, dp)
		dollHeadHairDot(c, in, 87, 58, dollHeadCool)
		dollHeadHairDot(c, in, 74, 80, dollHeadCool)
	case 4:
		dollHeadAddEllipse(m, c.w, c.h, 48, 33, 24, 18)
		dollHeadAddEllipse(m, c.w, c.h, 27, 44, 8, 10)
		dollHeadAddEllipse(m, c.w, c.h, 69, 44, 8, 10)
		dollHeadAddEllipse(m, c.w, c.h, 34, 51, 7, 6)
		dollHeadAddEllipse(m, c.w, c.h, 62, 51, 7, 6)
		dollHeadAddPoly(m, c.w, c.h, 37, 51, 48, 56, 59, 51, 56, 57, 48, 58, 40, 57)
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairSwoosh(c, in, 36, 16, 23, 29, 26, 48, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 34, 28, 24, 36, 25, 46, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 60, 16, 73, 29, 70, 48, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 62, 28, 72, 36, 71, 46, 0, hp.dark)
		dollHeadHairSwoosh(c, in, 34, 51, 48, 57, 62, 51, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 28, 57, 26, 49, 31, 43, 0, hp.light)
		dollHeadHairSwoosh(c, in, 68, 57, 70, 49, 65, 43, 0, hp.light)
		dollHeadHairGloss(c, in, 37, 23, hp)
		dollHeadHairSwoosh(c, in, 58, 22, 63, 22, 67, 26, 1, hp.light)
		dollHeadHairLine(c, in, 60, 28, 66, 24, dp.light)
		dollHeadHairLine(c, in, 62, 31, 68, 27, dp.base)
		dollHeadHairDot(c, in, 59, 27, dollHeadWhite)
		dollHeadHairDot(c, in, 65, 31, dollHeadCool)
	case 5:
		dollHeadAddEllipse(m, c.w, c.h, 48, 32, 22, 17)
		for _, q := range [][4]int{
			{26, 35, 9, 9}, {22, 43, 8, 8}, {25, 51, 8, 8}, {21, 58, 7, 7},
			{25, 65, 7, 7}, {30, 70, 6, 6}, {26, 74, 5, 5},
			{70, 35, 9, 9}, {74, 43, 8, 8}, {71, 51, 8, 8}, {75, 58, 7, 7},
			{71, 65, 7, 7}, {66, 70, 6, 6}, {70, 74, 5, 5},
			{39, 63, 8, 8}, {48, 66, 9, 8}, {57, 63, 8, 8},
		} {
			dollHeadAddEllipse(m, c.w, c.h, q[0], q[1], q[2], q[3])
		}
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairSwoosh(c, in, 36, 17, 25, 23, 27, 40, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 60, 17, 71, 23, 69, 40, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 30, 42, 23, 46, 26, 53, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 66, 42, 73, 46, 70, 53, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 28, 59, 23, 63, 27, 68, 1, hp.dark)
		dollHeadHairSwoosh(c, in, 68, 59, 73, 63, 69, 68, 1, hp.dark)
		for _, q := range [][4]int{
			{19, 39, 23, 47}, {22, 47, 21, 54}, {19, 55, 23, 61},
			{77, 39, 73, 47}, {74, 47, 75, 54}, {77, 55, 73, 61},
			{41, 58, 48, 63}, {48, 62, 55, 58},
		} {
			dollHeadHairSwoosh(c, in, q[0], q[1], (q[0]+q[2])/2-1, (q[1]+q[3])/2-2, q[2], q[3], 0, hp.light)
		}
		for _, q := range [][2]int{{28, 55}, {23, 62}, {67, 55}, {73, 62}, {40, 66}, {49, 70}, {57, 66}} {
			dollHeadHairSwoosh(c, in, q[0]-4, q[1]+1, q[0], q[1]+2, q[0]+4, q[1]-1, 0, hp.shadow)
			dollHeadHairDot(c, in, q[0]-2, q[1], dollHeadRim)
			dollHeadHairDot(c, in, q[0]+2, q[1]+1, dollHeadCool)
		}
		dollHeadHairGloss(c, in, 37, 22, hp)
		dollHeadHairSwoosh(c, in, 56, 21, 62, 21, 66, 25, 1, hp.light)
		dollHeadHairRibbon(c, 23, 31, dp)
		dollHeadHairRibbon(c, 73, 31, dp)
		dollHeadHairBlossom(c, 70, 50, dp)
		dollHeadHairDot(c, in, 24, 79, dollHeadCool)
		dollHeadHairDot(c, in, 72, 79, dollHeadCool)
	case 6:
		dollHeadAddEllipse(m, c.w, c.h, 48, 31, 22, 16)
		dollHeadAddEllipse(m, c.w, c.h, 23, 20, 10, 9)
		dollHeadAddEllipse(m, c.w, c.h, 73, 20, 10, 9)
		for _, x := range []int{27, 69} {
			for _, q := range [][3]int{
				{0, 37, 5}, {-1, 44, 5}, {0, 51, 5}, {-1, 58, 5},
				{0, 65, 5}, {0, 71, 4},
			} {
				dx := q[0]
				if x > 48 {
					dx = -dx
				}
				dollHeadAddDisc(m, c.w, c.h, x+dx, q[1], q[2])
			}
		}
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairSwoosh(c, in, 36, 17, 25, 24, 26, 39, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 60, 17, 71, 24, 70, 39, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 22, 16, 16, 22, 22, 27, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 74, 16, 80, 22, 74, 27, 1, hp.shadow)
		for _, x := range []int{27, 69} {
			for i, cy := range []int{38, 45, 52, 59, 66} {
				co, hl := hp.shadow, hp.base
				if i%2 == 0 {
					co, hl = hp.dark, hp.light
				}
				dollHeadHairSwoosh(c, in, x-5, cy+2, x, cy-2, x+5, cy+2, 0, co)
				dollHeadHairSwoosh(c, in, x-4, cy+1, x-1, cy-2, x+2, cy-1, 0, hl)
			}
		}
		dollHeadHairSwoosh(c, in, 19, 25, 25, 29, 31, 25, 0, hp.light)
		dollHeadHairSwoosh(c, in, 65, 25, 71, 29, 77, 25, 0, hp.light)
		dollHeadHairGloss(c, in, 37, 21, hp)
		dollHeadHairRibbon(c, 23, 30, dp)
		dollHeadHairRibbon(c, 73, 30, dp)
		dollHeadHairBandTie(c, 27, 72, dp)
		dollHeadHairBandTie(c, 69, 72, dp)
		dollHeadHairDot(c, in, 17, 16, dollHeadRim)
		dollHeadHairDot(c, in, 80, 16, dollHeadRim)
		dollHeadHairDot(c, in, 66, 74, dollHeadCool)
	case 7:
		dollHeadAddEllipse(m, c.w, c.h, 48, 34, 24, 19)
		dollHeadAddPoly(m, c.w, c.h, 34, 15, 62, 15, 73, 22, 78, 34, 79, 48, 77, 60,
			78, 71, 74, 80, 67, 85, 61, 80, 55, 84, 48, 79, 41, 83, 35, 78,
			33, 68, 27, 63, 23, 53, 23, 42, 21, 33, 25, 23)
		for _, q := range [][4]int{
			{27, 75, 8, 8}, {38, 80, 8, 7}, {48, 78, 8, 8},
			{58, 81, 8, 7}, {69, 76, 8, 8},
		} {
			dollHeadAddEllipse(m, c.w, c.h, q[0], q[1], q[2], q[3])
		}
		in := dollHeadShape(c, m, hp.base, dollHeadInk)
		dollHeadHairSwoosh(c, in, 36, 16, 24, 27, 26, 46, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 60, 16, 72, 27, 70, 46, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 25, 52, 31, 63, 26, 75, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 71, 52, 65, 63, 70, 75, 1, hp.shadow)
		dollHeadHairSwoosh(c, in, 32, 78, 48, 86, 64, 78, 1, hp.dark)
		dollHeadHairSwoosh(c, in, 27, 34, 24, 49, 29, 62, 0, hp.light)
		dollHeadHairSwoosh(c, in, 69, 34, 72, 49, 67, 62, 0, hp.light)
		dollHeadHairSwoosh(c, in, 31, 68, 34, 77, 39, 80, 0, hp.light)
		dollHeadHairSwoosh(c, in, 65, 68, 62, 77, 57, 80, 0, hp.light)
		dollHeadHairSwoosh(c, in, 42, 76, 48, 82, 55, 77, 0, hp.shadow)
		dollHeadHairGloss(c, in, 37, 23, hp)
		dollHeadHairSwoosh(c, in, 57, 21, 62, 21, 67, 25, 1, hp.light)
		dollHeadHairRibbon(c, 24, 45, dp)
		dollHeadHairBlossom(c, 72, 40, dp)
		dollHeadHairDot(c, in, 80, 63, dollHeadCool)
		dollHeadHairDot(c, in, 30, 84, dollHeadCool)
	}
}
