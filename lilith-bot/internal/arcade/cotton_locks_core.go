package arcade

import "image/color"

func cottonLAddHead(m []bool, w, h int) {
	cottonLRows(m, w, h,
		[3]int{10, 17, 29}, [3]int{11, 15, 31},
		[3]int{12, 13, 33}, [3]int{13, 11, 35},
		[3]int{14, 10, 36}, [3]int{15, 9, 37},
		[3]int{16, 8, 38}, [3]int{17, 7, 39},
		[3]int{18, 7, 39}, [3]int{19, 7, 39},
		[3]int{20, 7, 39}, [3]int{21, 7, 39},
		[3]int{22, 7, 39}, [3]int{23, 7, 39},
		[3]int{24, 7, 39}, [3]int{25, 7, 39},
		[3]int{26, 7, 39}, [3]int{27, 7, 39},
		[3]int{28, 7, 39}, [3]int{29, 7, 39},
		[3]int{30, 7, 39}, [3]int{31, 7, 39},
		[3]int{32, 7, 39}, [3]int{33, 7, 39},
		[3]int{34, 7, 39}, [3]int{35, 8, 38},
	)
}

func cottonLSlantBand(c *harborCanvas, m []bool, co color.RGBA, x0, y0, x1, y1, thick int) {
	for i := 0; i < thick; i++ {
		cottonLPath(c, m, co, [2]int{x0 + i, y0}, [2]int{x1 + i, y1})
	}
}

func cottonLDrawCrown(c *harborCanvas, p cottonLPal, style int) {
	m := cottonLMask(c)
	if m == nil {
		return
	}
	cottonLRows(m, c.w, c.h,
		[3]int{10, 17, 29}, [3]int{11, 14, 32},
		[3]int{12, 12, 34}, [3]int{13, 10, 36},
		[3]int{14, 9, 37}, [3]int{15, 8, 38},
		[3]int{16, 7, 39}, [3]int{17, 7, 39},
		[3]int{18, 7, 39}, [3]int{19, 7, 39},
	)
	inner := cottonLPaintMask(c, m, p.hair, p.line, p.guard)
	for x := 8; x <= 38; x++ {
		if p.guard(x, 19) {
			inner[19*c.w+x] = true
			c.set(x, 19, p.hair)
		}
	}
	cottonLSlantBand(c, inner, p.shadow, 31, 14, 28, 19, 5)
	cottonLSlantBand(c, inner, p.deep, 37, 15, 34, 19, 4)
	cottonLSlantBand(c, inner, p.shadow, 8, 16, 10, 19, 3)
	cottonLRect(c, inner, 28, 17, 11, 2, p.shadow)
	cottonLSlantBand(c, inner, p.shadow, 26, 15, 24, 19, 2)
	cottonLBrokenShine(c, inner, p,
		[][2]int{{20, 11}, {18, 11}}, [][2]int{{21, 12}, {18, 13}},
		[][2]int{{16, 13}, {14, 14}}, [][2]int{{15, 15}, {13, 16}},
		[][2]int{{27, 10}, {30, 11}}, [][2]int{{26, 12}, {28, 13}},
		[][2]int{{11, 17}, {10, 18}},
	)
	if style == 3 || style == 7 {
		cottonLPath(c, inner, p.deep, [2]int{28, 14}, [2]int{26, 15}, [2]int{25, 17})
	} else if style == 2 || style == 6 {
		cottonLPath(c, inner, p.deep, [2]int{23, 15}, [2]int{22, 17}, [2]int{22, 19})
		cottonLPath(c, inner, p.hi, [2]int{24, 15}, [2]int{24, 17})
	} else if style == 4 {
		cottonLPath(c, inner, p.deep, [2]int{30, 14}, [2]int{29, 16}, [2]int{30, 18})
	}
}

func cottonLDrawAhoge(c *harborCanvas, p cottonLPal) {
	m := cottonLMask(c)
	if m == nil {
		return
	}
	cottonLRows(m, c.w, c.h,
		[3]int{7, 26, 27},
		[3]int{8, 24, 27},
		[3]int{9, 23, 26},
		[3]int{10, 23, 25},
	)
	inner := cottonLPaintMask(c, m, p.hair, p.line, p.guard)
	cottonLPut(c, inner, 25, 8, p.hi)
	cottonLPut(c, inner, 24, 9, p.shadow)
}

func cottonLShadeSweep(c *harborCanvas, inner []bool, p cottonLPal, pts ...[2]int) {
	cottonLPath(c, inner, p.shadow, pts...)
}

func cottonLBrokenShine(c *harborCanvas, inner []bool, p cottonLPal, segments ...[][2]int) {
	for _, seg := range segments {
		cottonLPath(c, inner, p.hi, seg...)
	}
}
