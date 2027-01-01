package arcade

func cottonLPaintLobe(c *harborCanvas, p cottonLPal, cx, cy, w, h int, flip bool, guard cottonLGuard) []bool {
	m := cottonLMask(c)
	if m == nil {
		return nil
	}
	half := w / 2
	rows := make([][3]int, 0, h)
	for dy := 0; dy < h; dy++ {
		span := half - 1
		shift := 0
		switch dy {
		case 0, h - 1:
			span = 1
		case 1, h - 2:
			span = half - 1
		default:
			span = half
			if !flip {
				shift = 1
			}
		}
		if span < 1 {
			span = 1
		}
		x0, x1 := cx-span+shift, cx+span-1+shift
		if flip {
			x0, x1 = cx-span, cx+span-1
		}
		if w%2 == 1 && dy == 1 {
			x0, x1 = cx-span, cx+span
		}
		rows = append(rows, [3]int{cy - h/2 + dy, x0, x1})
	}
	cottonLRows(m, c.w, c.h, rows...)
	inner := cottonLPaintMask(c, m, p.hair, p.line, guard)
	cottonLRect(c, inner, cx-1, cy, 3, harborMax(1, h/2), p.shadow)
	cottonLRect(c, inner, cx+1, cy+1, 2, harborMax(1, h/2-1), p.deep)
	cottonLPut(c, inner, cx-1, cy-1, p.hi)
	if w >= 7 {
		cottonLPut(c, inner, cx, cy-1, p.hi)
	}
	return inner
}

func cottonLBraidBack(c *harborCanvas, p cottonLPal) {
	m := cottonLMask(c)
	if m == nil {
		return
	}
	cottonLAddHead(m, c.w, c.h)
	cottonLRows(m, c.w, c.h,
		[3]int{36, 9, 38}, [3]int{37, 9, 38}, [3]int{38, 8, 39},
		[3]int{39, 8, 39}, [3]int{40, 9, 38}, [3]int{41, 9, 38},
		[3]int{42, 10, 37}, [3]int{43, 11, 36}, [3]int{44, 12, 35},
	)
	inner := cottonLPaintMask(c, m, p.hair, p.line, nil)
	cottonLRect(c, inner, 30, 16, 10, 28, p.shadow)
	cottonLRect(c, inner, 8, 35, 6, 10, p.shadow)
	cottonLRect(c, inner, 11, 41, 26, 4, p.deep)
	cottonLBrokenShine(c, inner, p,
		[][2]int{{13, 17}, {19, 17}}, [][2]int{{8, 32}, {8, 37}},
		[][2]int{{39, 20}, {36, 23}},
	)
}

func cottonLBraidFront(c *harborCanvas, p cottonLPal) {
	sides := cottonLMask(c)
	cottonLRows(sides, c.w, c.h,
		[3]int{18, 7, 11}, [3]int{19, 6, 11}, [3]int{20, 6, 10},
		[3]int{21, 7, 10}, [3]int{22, 7, 10}, [3]int{23, 8, 10},
	)
	cottonLMirror(sides, c.w, c.h,
		[3]int{18, 7, 11}, [3]int{19, 6, 11}, [3]int{20, 6, 10},
		[3]int{21, 7, 10}, [3]int{22, 7, 10}, [3]int{23, 8, 10},
	)
	si := cottonLPaintAttached(c, sides, p.hair, p.line, p.guard, 20)
	cottonLRect(c, si, 8, 19, 2, 4, p.shadow)
	cottonLRect(c, si, 38, 19, 2, 4, p.shadow)

	bangs := cottonLMask(c)
	cottonLRows(bangs, c.w, c.h,
		[3]int{19, 8, 38}, [3]int{20, 9, 37},
		[3]int{21, 9, 16}, [3]int{21, 19, 28}, [3]int{21, 31, 37},
		[3]int{22, 9, 14}, [3]int{22, 20, 27}, [3]int{22, 32, 36},
		[3]int{23, 10, 13}, [3]int{23, 21, 26}, [3]int{23, 33, 35},
		[3]int{24, 11, 13}, [3]int{24, 22, 25}, [3]int{24, 34, 35},
		[3]int{25, 12, 13}, [3]int{25, 22, 23},
	)
	bi := cottonLPaintAttached(c, bangs, p.hair, p.line, p.guard, 20)
	cottonLRect(c, bi, 31, 20, 7, 4, p.shadow)
	cottonLRect(c, bi, 19, 22, 4, 3, p.shadow)
	cottonLRect(c, bi, 21, 24, 4, 2, p.deep)
	cottonLRect(c, bi, 33, 23, 3, 2, p.deep)
	cottonLBrokenShine(c, bi, p,
		[][2]int{{11, 20}, {15, 20}}, [][2]int{{20, 21}, {23, 21}},
		[][2]int{{25, 20}, {28, 20}}, [][2]int{{33, 20}, {35, 21}},
	)

	crownX := [...]int{10, 14, 18, 22, 26, 30, 34, 38}
	crownY := [...]int{18, 17, 16, 15, 15, 16, 17, 18}
	for i, cx := range crownX {
		cottonLPaintLobe(c, p, cx, crownY[i], 5, 4, i%2 == 0, p.guard)
	}

	twinX := [...]int{9, 7, 9, 7, 9, 7, 9, 8}
	twinY := [...]int{22, 26, 30, 34, 38, 42, 46, 49}
	for i, cx := range twinX {
		flip := i%2 == 0
		cottonLPaintLobe(c, p, cx, twinY[i], 6, 5, flip, p.guard)
		cottonLPaintLobe(c, p, 47-cx, twinY[i], 6, 5, !flip, p.guard)
	}

	tie := cottonLMask(c)
	cottonLRows(tie, c.w, c.h,
		[3]int{51, 5, 9}, [3]int{52, 5, 9}, [3]int{53, 6, 8},
	)
	cottonLMirror(tie, c.w, c.h,
		[3]int{51, 5, 9}, [3]int{52, 5, 9}, [3]int{53, 6, 8},
	)
	ti := cottonLPaintMask(c, tie, p.ribbon, p.line, p.guard)
	cottonLRect(c, ti, 6, 52, 3, 1, p.ribbonSh)
	cottonLRect(c, ti, 39, 52, 3, 1, p.ribbonSh)
	cottonLBrokenShine(c, ti, p,
		[][2]int{{7, 51}, {8, 51}}, [][2]int{{39, 51}, {40, 51}},
	)

	tassel := cottonLMask(c)
	cottonLRows(tassel, c.w, c.h,
		[3]int{53, 6, 9}, [3]int{54, 6, 10}, [3]int{55, 7, 10},
		[3]int{56, 7, 9}, [3]int{57, 8, 9}, [3]int{58, 8, 9},
	)
	cottonLMirror(tassel, c.w, c.h,
		[3]int{53, 6, 9}, [3]int{54, 6, 10}, [3]int{55, 7, 10},
		[3]int{56, 7, 9}, [3]int{57, 8, 9}, [3]int{58, 8, 9},
	)
	ta := cottonLPaintMask(c, tassel, p.hair, p.line, p.guard)
	cottonLRect(c, ta, 8, 54, 2, 4, p.shadow)
	cottonLRect(c, ta, 38, 54, 2, 4, p.shadow)
	cottonLBrokenShine(c, ta, p, [][2]int{{7, 54}, {7, 55}}, [][2]int{{40, 54}, {40, 55}})
}

func cottonLSideBraidBack(c *harborCanvas, p cottonLPal) {
	m := cottonLMask(c)
	if m == nil {
		return
	}
	cottonLAddHead(m, c.w, c.h)
	cottonLRows(m, c.w, c.h,
		[3]int{16, 6, 41}, [3]int{17, 4, 43}, [3]int{18, 4, 44},
		[3]int{19, 3, 44}, [3]int{20, 3, 45}, [3]int{21, 3, 45},
		[3]int{22, 4, 45}, [3]int{23, 4, 46}, [3]int{24, 5, 46},
		[3]int{25, 5, 46}, [3]int{26, 4, 46}, [3]int{27, 4, 45},
		[3]int{28, 3, 45}, [3]int{29, 3, 45}, [3]int{30, 4, 45},
		[3]int{31, 4, 46}, [3]int{32, 5, 46}, [3]int{33, 5, 45},
		[3]int{34, 4, 45}, [3]int{35, 5, 44}, [3]int{36, 5, 44},
		[3]int{37, 4, 44}, [3]int{38, 4, 45}, [3]int{39, 5, 45},
		[3]int{40, 5, 44}, [3]int{41, 6, 44}, [3]int{42, 6, 43},
		[3]int{43, 5, 43}, [3]int{44, 5, 42}, [3]int{45, 6, 42},
		[3]int{46, 7, 41}, [3]int{47, 8, 40}, [3]int{48, 9, 39},
		[3]int{49, 11, 37}, [3]int{50, 13, 35},
	)
	inner := cottonLPaintMask(c, m, p.hair, p.line, nil)
	cottonLRect(c, inner, 32, 17, 14, 30, p.shadow)
	cottonLRect(c, inner, 40, 22, 6, 22, p.deep)
	cottonLRect(c, inner, 4, 45, 39, 5, p.shadow)
	cottonLRect(c, inner, 11, 48, 27, 3, p.deep)
	cottonLBrokenShine(c, inner, p,
		[][2]int{{11, 18}, {18, 18}}, [][2]int{{38, 19}, {36, 23}},
		[][2]int{{42, 29}, {43, 34}}, [][2]int{{40, 39}, {42, 43}},
		[][2]int{{16, 46}, {15, 49}},
	)
}

func cottonLSideBraidFront(c *harborCanvas, p cottonLPal) {
	sides := cottonLMask(c)
	cottonLRows(sides, c.w, c.h,
		[3]int{20, 6, 10}, [3]int{21, 6, 10}, [3]int{22, 6, 10},
		[3]int{23, 6, 10}, [3]int{24, 6, 10}, [3]int{25, 6, 10},
		[3]int{26, 6, 10}, [3]int{27, 7, 10}, [3]int{28, 7, 10},
		[3]int{20, 35, 39}, [3]int{21, 35, 39}, [3]int{22, 35, 39},
		[3]int{23, 35, 39}, [3]int{24, 35, 39}, [3]int{25, 35, 39},
		[3]int{26, 35, 39}, [3]int{27, 36, 39}, [3]int{28, 36, 39},
		[3]int{29, 36, 39}, [3]int{30, 37, 39}, [3]int{31, 37, 39},
		[3]int{32, 37, 38},
	)
	si := cottonLPaintAttached(c, sides, p.hair, p.line, p.guard, 20)
	cottonLRect(c, si, 8, 21, 2, 7, p.shadow)
	cottonLRect(c, si, 7, 24, 3, 3, p.deep)
	cottonLRect(c, si, 37, 21, 2, 8, p.shadow)
	cottonLRect(c, si, 37, 29, 2, 3, p.deep)
	cottonLBrokenShine(c, si, p, [][2]int{{7, 21}, {7, 23}}, [][2]int{{38, 21}, {38, 25}})

	bangs := cottonLMask(c)
	cottonLRows(bangs, c.w, c.h,
		[3]int{19, 8, 38}, [3]int{20, 9, 37},
		[3]int{21, 9, 31}, [3]int{21, 33, 37},
		[3]int{22, 9, 28}, [3]int{22, 34, 36},
		[3]int{23, 9, 25}, [3]int{23, 35, 36},
		[3]int{24, 9, 12}, [3]int{24, 14, 22}, [3]int{24, 35, 35},
		[3]int{25, 9, 12}, [3]int{25, 20, 21},
	)
	bi := cottonLPaintAttached(c, bangs, p.hair, p.line, p.guard, 20)
	cottonLRect(c, bi, 25, 20, 9, 4, p.shadow)
	cottonLRect(c, bi, 9, 22, 8, 2, p.shadow)
	cottonLRect(c, bi, 16, 23, 7, 2, p.deep)
	cottonLRect(c, bi, 34, 22, 3, 3, p.deep)
	cottonLPath(c, bi, p.deep, [2]int{30, 18}, [2]int{28, 20}, [2]int{29, 21})
	cottonLBrokenShine(c, bi, p,
		[][2]int{{11, 20}, {16, 20}}, [][2]int{{19, 21}, {23, 20}},
		[][2]int{{26, 20}, {29, 19}}, [][2]int{{35, 20}, {36, 21}},
	)

	braidX := [...]int{9, 7, 8, 7, 9, 10, 11, 12}
	braidY := [...]int{21, 25, 29, 33, 37, 41, 45, 48}
	for i, cx := range braidX {
		cottonLPaintLobe(c, p, cx, braidY[i], 7, 5, i%2 == 0, p.guard)
	}

	tie := cottonLMask(c)
	cottonLRows(tie, c.w, c.h,
		[3]int{51, 9, 15}, [3]int{52, 9, 15}, [3]int{53, 11, 14},
	)
	ti := cottonLPaintMask(c, tie, p.ribbon, p.line, p.guard)
	cottonLRect(c, ti, 10, 52, 5, 1, p.ribbonSh)
	cottonLBrokenShine(c, ti, p, [][2]int{{11, 51}, {13, 51}})

	tassel := cottonLMask(c)
	cottonLRows(tassel, c.w, c.h,
		[3]int{53, 10, 15}, [3]int{54, 10, 16}, [3]int{55, 11, 16},
		[3]int{56, 12, 15}, [3]int{57, 12, 14},
	)
	ta := cottonLPaintMask(c, tassel, p.hair, p.line, p.guard)
	cottonLRect(c, ta, 13, 54, 3, 3, p.shadow)
	cottonLBrokenShine(c, ta, p, [][2]int{{11, 54}, {12, 55}})
}
