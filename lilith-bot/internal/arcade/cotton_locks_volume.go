package arcade

func cottonLTwinBack(c *harborCanvas, p cottonLPal) {
	m := cottonLMask(c)
	if m == nil {
		return
	}
	cottonLAddHead(m, c.w, c.h)
	tail := [][3]int{
		{14, 6, 9}, {15, 5, 9}, {16, 4, 9}, {17, 3, 10},
		{18, 2, 10}, {19, 1, 10}, {20, 1, 11}, {21, 2, 11},
		{22, 2, 11}, {23, 1, 10}, {24, 1, 10}, {25, 1, 9},
		{26, 2, 9}, {27, 2, 10}, {28, 2, 11}, {29, 1, 11},
		{30, 1, 10}, {31, 1, 10}, {32, 2, 9}, {33, 3, 9},
		{34, 2, 10}, {35, 1, 10}, {36, 1, 10}, {37, 2, 10},
		{38, 2, 11}, {39, 2, 10}, {40, 2, 9}, {41, 3, 9},
		{42, 4, 10}, {43, 3, 10}, {44, 2, 9}, {45, 2, 8},
		{46, 3, 8}, {47, 4, 8}, {48, 5, 7},
	}
	cottonLRows(m, c.w, c.h, tail...)
	cottonLMirror(m, c.w, c.h, tail...)
	inner := cottonLPaintMask(c, m, p.hair, p.line, nil)
	cottonLRect(c, inner, 39, 17, 8, 29, p.shadow)
	cottonLRect(c, inner, 43, 19, 5, 27, p.deep)
	cottonLRect(c, inner, 2, 20, 5, 25, p.shadow)
	cottonLRect(c, inner, 2, 26, 9, 3, p.deep)
	cottonLRect(c, inner, 37, 37, 9, 3, p.deep)
	cottonLRect(c, inner, 1, 45, 8, 4, p.deep)
	cottonLRect(c, inner, 39, 45, 8, 4, p.deep)
	cottonLBrokenShine(c, inner, p,
		[][2]int{{5, 18}, {3, 22}}, [][2]int{{4, 30}, {3, 34}},
		[][2]int{{5, 39}, {4, 42}},
		[][2]int{{42, 18}, {44, 22}}, [][2]int{{43, 30}, {44, 34}},
		[][2]int{{42, 39}, {43, 42}},
	)
}

func cottonLTwinFront(c *harborCanvas, p cottonLPal) {
	sides := cottonLMask(c)
	cottonLRows(sides, c.w, c.h,
		[3]int{19, 7, 11}, [3]int{20, 6, 11}, [3]int{21, 6, 11},
		[3]int{22, 6, 11}, [3]int{23, 6, 10}, [3]int{24, 6, 10},
		[3]int{25, 6, 10}, [3]int{26, 7, 10}, [3]int{27, 7, 10},
		[3]int{28, 8, 10}, [3]int{29, 8, 9},
	)
	cottonLMirror(sides, c.w, c.h,
		[3]int{19, 7, 11}, [3]int{20, 6, 11}, [3]int{21, 6, 11},
		[3]int{22, 6, 11}, [3]int{23, 6, 10}, [3]int{24, 6, 10},
		[3]int{25, 6, 10}, [3]int{26, 7, 10}, [3]int{27, 7, 10},
		[3]int{28, 8, 10}, [3]int{29, 8, 9},
	)
	si := cottonLPaintAttached(c, sides, p.hair, p.line, p.guard, 20)
	cottonLRect(c, si, 8, 21, 3, 7, p.shadow)
	cottonLRect(c, si, 9, 26, 2, 4, p.deep)
	cottonLRect(c, si, 37, 21, 3, 7, p.shadow)
	cottonLRect(c, si, 37, 26, 2, 4, p.deep)
	cottonLBrokenShine(c, si, p,
		[][2]int{{7, 21}, {6, 24}}, [][2]int{{40, 21}, {41, 24}},
	)

	bangs := cottonLMask(c)
	cottonLRows(bangs, c.w, c.h,
		[3]int{19, 8, 38}, [3]int{20, 9, 37},
		[3]int{21, 9, 16}, [3]int{21, 19, 27}, [3]int{21, 31, 37},
		[3]int{22, 9, 14}, [3]int{22, 20, 26}, [3]int{22, 32, 36},
		[3]int{23, 10, 13}, [3]int{23, 21, 25}, [3]int{23, 33, 35},
		[3]int{24, 11, 13}, [3]int{24, 23, 24}, [3]int{24, 34, 35},
		[3]int{25, 23, 24},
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

	loopL := cottonLMask(c)
	cottonLRows(loopL, c.w, c.h,
		[3]int{15, 3, 5}, [3]int{16, 2, 5}, [3]int{17, 2, 5}, [3]int{18, 3, 5},
	)
	cottonLRows(loopL, c.w, c.h,
		[3]int{15, 8, 10}, [3]int{16, 8, 10}, [3]int{17, 8, 10}, [3]int{18, 8, 9},
	)
	cottonLMirror(loopL, c.w, c.h,
		[3]int{15, 3, 5}, [3]int{16, 2, 5}, [3]int{17, 2, 5}, [3]int{18, 3, 5},
	)
	cottonLMirror(loopL, c.w, c.h,
		[3]int{15, 8, 10}, [3]int{16, 8, 10}, [3]int{17, 8, 10}, [3]int{18, 8, 9},
	)
	li := cottonLPaintMask(c, loopL, p.ribbon, p.line, p.guard)
	cottonLRect(c, li, 2, 17, 4, 2, p.ribbonSh)
	cottonLRect(c, li, 42, 17, 4, 2, p.ribbonSh)
	cottonLBrokenShine(c, li, p,
		[][2]int{{3, 15}, {4, 15}}, [][2]int{{8, 16}, {9, 16}},
		[][2]int{{43, 15}, {44, 15}}, [][2]int{{38, 16}, {39, 16}},
	)
	knot := cottonLMask(c)
	cottonLRows(knot, c.w, c.h,
		[3]int{16, 5, 8}, [3]int{17, 5, 8}, [3]int{18, 6, 7},
	)
	cottonLMirror(knot, c.w, c.h,
		[3]int{16, 5, 8}, [3]int{17, 5, 8}, [3]int{18, 6, 7},
	)
	ki := cottonLPaintMask(c, knot, p.ribbon, p.line, p.guard)
	cottonLRect(c, ki, 5, 17, 4, 1, p.ribbonSh)
	cottonLBrokenShine(c, ki, p,
		[][2]int{{6, 16}, {7, 16}}, [][2]int{{40, 16}, {41, 16}},
	)
	tails := cottonLMask(c)
	cottonLRows(tails, c.w, c.h,
		[3]int{19, 5, 6}, [3]int{20, 4, 6}, [3]int{21, 4, 5},
	)
	cottonLMirror(tails, c.w, c.h,
		[3]int{19, 5, 6}, [3]int{20, 4, 6}, [3]int{21, 4, 5},
	)
	ti := cottonLPaintMask(c, tails, p.ribbon, p.line, p.guard)
	cottonLRect(c, ti, 4, 20, 3, 1, p.ribbonSh)
	cottonLRect(c, ti, 41, 20, 3, 1, p.ribbonSh)
}

func cottonLTailBack(c *harborCanvas, p cottonLPal) {
	m := cottonLMask(c)
	if m == nil {
		return
	}
	cottonLAddHead(m, c.w, c.h)
	cottonLRows(m, c.w, c.h,
		[3]int{10, 37, 40}, [3]int{11, 38, 41}, [3]int{12, 39, 43},
		[3]int{13, 40, 45}, [3]int{14, 40, 46}, [3]int{15, 39, 47},
		[3]int{16, 38, 47}, [3]int{17, 38, 46}, [3]int{18, 39, 46},
		[3]int{19, 39, 46}, [3]int{20, 40, 46}, [3]int{21, 40, 46},
		[3]int{22, 40, 47}, [3]int{23, 40, 47}, [3]int{24, 39, 47},
		[3]int{25, 39, 46}, [3]int{26, 39, 46}, [3]int{27, 40, 46},
		[3]int{28, 40, 47}, [3]int{29, 40, 47}, [3]int{30, 39, 46},
		[3]int{31, 39, 46}, [3]int{32, 40, 46}, [3]int{33, 40, 47},
		[3]int{34, 40, 46}, [3]int{35, 39, 46}, [3]int{36, 39, 45},
		[3]int{37, 40, 45}, [3]int{38, 40, 45}, [3]int{39, 39, 44},
		[3]int{40, 39, 44}, [3]int{41, 38, 44}, [3]int{42, 38, 43},
		[3]int{43, 37, 42}, [3]int{44, 37, 41}, [3]int{45, 38, 40},
		[3]int{46, 39, 40},
		[3]int{35, 8, 11}, [3]int{36, 8, 11}, [3]int{37, 9, 11},
		[3]int{38, 10, 11},
	)
	inner := cottonLPaintMask(c, m, p.hair, p.line, nil)
	cottonLRect(c, inner, 43, 13, 5, 31, p.shadow)
	cottonLRect(c, inner, 45, 17, 3, 22, p.deep)
	cottonLRect(c, inner, 37, 41, 7, 6, p.shadow)
	cottonLRect(c, inner, 38, 44, 4, 3, p.deep)
	cottonLBrokenShine(c, inner, p,
		[][2]int{{41, 12}, {44, 14}}, [][2]int{{42, 21}, {45, 23}},
		[][2]int{{41, 31}, {44, 33}}, [][2]int{{39, 40}, {41, 42}},
		[][2]int{{9, 35}, {10, 37}},
	)
}

func cottonLTailFront(c *harborCanvas, p cottonLPal) {
	panels := cottonLMask(c)
	cottonLRows(panels, c.w, c.h,
		[3]int{18, 7, 11}, [3]int{19, 6, 11}, [3]int{20, 6, 11},
		[3]int{21, 6, 11}, [3]int{22, 6, 11}, [3]int{23, 6, 11},
		[3]int{24, 6, 11}, [3]int{25, 6, 11}, [3]int{26, 6, 11},
		[3]int{27, 6, 11}, [3]int{28, 6, 11}, [3]int{29, 6, 11},
		[3]int{30, 6, 11}, [3]int{31, 6, 11}, [3]int{32, 6, 10},
		[3]int{33, 6, 10}, [3]int{34, 5, 10}, [3]int{35, 5, 10},
		[3]int{36, 5, 9}, [3]int{37, 6, 9}, [3]int{38, 7, 9},
		[3]int{39, 8, 9}, [3]int{40, 8, 9},
		[3]int{20, 35, 39}, [3]int{21, 35, 39}, [3]int{22, 35, 39},
		[3]int{23, 36, 39}, [3]int{24, 36, 39}, [3]int{25, 36, 39},
		[3]int{26, 36, 39}, [3]int{27, 37, 39}, [3]int{28, 37, 38},
	)
	pi := cottonLPaintAttached(c, panels, p.hair, p.line, p.guard, 20)
	cottonLRect(c, pi, 8, 20, 3, 17, p.shadow)
	cottonLRect(c, pi, 6, 34, 5, 6, p.deep)
	cottonLRect(c, pi, 37, 21, 2, 7, p.shadow)
	cottonLRect(c, pi, 37, 26, 2, 3, p.deep)
	cottonLBrokenShine(c, pi, p,
		[][2]int{{7, 20}, {7, 27}}, [][2]int{{6, 31}, {8, 35}},
		[][2]int{{38, 21}, {38, 24}},
	)

	bangs := cottonLMask(c)
	cottonLRows(bangs, c.w, c.h,
		[3]int{19, 8, 38}, [3]int{20, 9, 37},
		[3]int{21, 8, 32}, [3]int{21, 34, 37},
		[3]int{22, 9, 29}, [3]int{22, 34, 36},
		[3]int{23, 9, 26}, [3]int{23, 35, 36},
		[3]int{24, 9, 14}, [3]int{24, 16, 23}, [3]int{24, 35, 35},
		[3]int{25, 9, 12}, [3]int{25, 20, 21},
	)
	bi := cottonLPaintAttached(c, bangs, p.hair, p.line, p.guard, 20)
	cottonLRect(c, bi, 25, 20, 9, 4, p.shadow)
	cottonLRect(c, bi, 9, 23, 7, 2, p.shadow)
	cottonLRect(c, bi, 17, 23, 6, 2, p.deep)
	cottonLRect(c, bi, 34, 22, 3, 3, p.deep)
	cottonLPath(c, bi, p.deep, [2]int{30, 18}, [2]int{28, 20}, [2]int{29, 21})
	cottonLBrokenShine(c, bi, p,
		[][2]int{{11, 20}, {16, 20}}, [][2]int{{20, 21}, {24, 20}},
		[][2]int{{27, 20}, {29, 19}}, [][2]int{{35, 20}, {36, 21}},
	)

	tie := cottonLMask(c)
	cottonLRows(tie, c.w, c.h,
		[3]int{15, 36, 39}, [3]int{16, 35, 40}, [3]int{17, 36, 40}, [3]int{18, 37, 39},
	)
	ti := cottonLPaintMask(c, tie, p.ribbon, p.line, p.guard)
	cottonLRect(c, ti, 37, 16, 3, 2, p.ribbonSh)
	cottonLBrokenShine(c, ti, p, [][2]int{{36, 16}, {37, 16}}, [][2]int{{38, 15}, {39, 15}})
}

func cottonLWaveBack(c *harborCanvas, p cottonLPal) {
	m := cottonLMask(c)
	if m == nil {
		return
	}
	cottonLAddHead(m, c.w, c.h)
	wave := [][3]int{
		{14, 6, 9}, {15, 4, 9}, {16, 2, 9}, {17, 1, 9},
		{18, 1, 9}, {19, 2, 9}, {20, 3, 8}, {21, 4, 8},
		{22, 5, 8}, {23, 6, 8}, {24, 6, 8}, {25, 5, 10},
		{26, 4, 10}, {27, 3, 10}, {28, 2, 10}, {29, 2, 11},
		{30, 3, 11}, {31, 4, 11}, {32, 5, 10}, {33, 6, 10},
		{34, 7, 10}, {35, 6, 11}, {36, 5, 11}, {37, 4, 11},
		{38, 3, 11}, {39, 2, 11}, {40, 2, 10}, {41, 3, 10},
		{42, 4, 10}, {43, 5, 10}, {44, 6, 10}, {45, 6, 11},
		{46, 5, 11}, {47, 4, 11}, {48, 3, 10}, {49, 3, 10},
		{50, 4, 9}, {51, 5, 9}, {52, 6, 9}, {53, 7, 9}, {54, 8, 9},
	}
	cottonLRows(m, c.w, c.h, wave...)
	cottonLMirror(m, c.w, c.h, wave...)
	inner := cottonLPaintMask(c, m, p.hair, p.line, nil)
	cottonLRect(c, inner, 39, 17, 8, 35, p.shadow)
	cottonLRect(c, inner, 43, 20, 4, 30, p.deep)
	cottonLRect(c, inner, 2, 18, 5, 32, p.shadow)
	cottonLRect(c, inner, 2, 23, 9, 3, p.deep)
	cottonLRect(c, inner, 37, 32, 9, 3, p.deep)
	cottonLRect(c, inner, 2, 42, 9, 3, p.deep)
	cottonLRect(c, inner, 38, 41, 8, 3, p.deep)
	cottonLRect(c, inner, 4, 50, 41, 4, p.shadow)
	cottonLBrokenShine(c, inner, p,
		[][2]int{{5, 17}, {3, 20}}, [][2]int{{5, 28}, {4, 31}},
		[][2]int{{4, 38}, {4, 41}}, [][2]int{{7, 47}, {6, 50}},
		[][2]int{{41, 17}, {43, 20}}, [][2]int{{42, 28}, {43, 31}},
		[][2]int{{43, 38}, {43, 41}}, [][2]int{{40, 47}, {41, 50}},
	)
}

func cottonLWaveFront(c *harborCanvas, p cottonLPal) {
	sides := cottonLMask(c)
	side := [][3]int{
		{20, 7, 11}, {21, 6, 11}, {22, 6, 11}, {23, 5, 10},
		{24, 5, 10}, {25, 4, 10}, {26, 4, 10}, {27, 5, 10},
		{28, 6, 11}, {29, 6, 11}, {30, 5, 11}, {31, 4, 10},
		{32, 4, 10}, {33, 5, 10}, {34, 6, 10}, {35, 6, 11},
		{36, 5, 11}, {37, 4, 10}, {38, 4, 10}, {39, 5, 10},
		{40, 6, 10}, {41, 6, 10}, {42, 7, 10}, {43, 7, 9},
		{44, 8, 9},
	}
	cottonLRows(sides, c.w, c.h, side...)
	cottonLMirror(sides, c.w, c.h, side...)
	si := cottonLPaintAttached(c, sides, p.hair, p.line, p.guard, 20)
	cottonLRect(c, si, 8, 21, 3, 8, p.shadow)
	cottonLRect(c, si, 5, 25, 4, 3, p.deep)
	cottonLRect(c, si, 5, 31, 4, 3, p.shadow)
	cottonLRect(c, si, 6, 37, 4, 4, p.deep)
	cottonLRect(c, si, 37, 21, 3, 8, p.shadow)
	cottonLRect(c, si, 39, 25, 4, 3, p.deep)
	cottonLRect(c, si, 39, 31, 4, 3, p.shadow)
	cottonLRect(c, si, 38, 37, 4, 4, p.deep)
	cottonLBrokenShine(c, si, p,
		[][2]int{{7, 21}, {6, 23}}, [][2]int{{5, 29}, {6, 30}},
		[][2]int{{4, 36}, {5, 38}}, [][2]int{{7, 41}, {7, 43}},
		[][2]int{{40, 21}, {41, 23}}, [][2]int{{42, 29}, {41, 30}},
		[][2]int{{43, 36}, {42, 38}}, [][2]int{{40, 41}, {40, 43}},
	)

	bangs := cottonLMask(c)
	cottonLRows(bangs, c.w, c.h,
		[3]int{19, 8, 38}, [3]int{20, 9, 37},
		[3]int{21, 9, 16}, [3]int{21, 19, 28}, [3]int{21, 31, 37},
		[3]int{22, 9, 14}, [3]int{22, 20, 27}, [3]int{22, 32, 36},
		[3]int{23, 10, 13}, [3]int{23, 21, 26}, [3]int{23, 33, 35},
		[3]int{24, 11, 13}, [3]int{24, 21, 25}, [3]int{24, 34, 35},
		[3]int{25, 11, 12}, [3]int{25, 21, 22}, [3]int{25, 24, 25},
	)
	bi := cottonLPaintAttached(c, bangs, p.hair, p.line, p.guard, 20)
	cottonLRect(c, bi, 31, 20, 7, 4, p.shadow)
	cottonLRect(c, bi, 18, 21, 5, 3, p.shadow)
	cottonLRect(c, bi, 21, 23, 6, 3, p.deep)
	cottonLRect(c, bi, 33, 23, 3, 2, p.deep)
	cottonLBrokenShine(c, bi, p,
		[][2]int{{11, 20}, {15, 20}}, [][2]int{{20, 21}, {23, 21}},
		[][2]int{{25, 20}, {28, 20}}, [][2]int{{33, 20}, {35, 21}},
	)
}
