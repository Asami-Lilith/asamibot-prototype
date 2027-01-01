package arcade

func cottonLShortBack(c *harborCanvas, p cottonLPal) {
	m := cottonLMask(c)
	if m == nil {
		return
	}
	cottonLRows(m, c.w, c.h,
		[3]int{10, 18, 29}, [3]int{11, 16, 31}, [3]int{12, 14, 33},
		[3]int{13, 13, 34}, [3]int{14, 12, 35}, [3]int{15, 11, 36},
		[3]int{16, 10, 37}, [3]int{17, 9, 38}, [3]int{18, 8, 39},
		[3]int{19, 7, 40}, [3]int{20, 7, 40}, [3]int{21, 7, 40},
		[3]int{22, 6, 41}, [3]int{23, 6, 41}, [3]int{24, 6, 41},
		[3]int{25, 5, 42}, [3]int{26, 5, 42}, [3]int{27, 6, 41},
		[3]int{28, 6, 41}, [3]int{29, 5, 42}, [3]int{30, 4, 43},
		[3]int{31, 5, 42}, [3]int{32, 6, 41}, [3]int{33, 7, 40},
	)
	inner := cottonLPaintMask(c, m, p.hair, p.line, nil)
	cottonLSlantBand(c, inner, p.shadow, 31, 15, 30, 28, 11)
	cottonLSlantBand(c, inner, p.deep, 38, 18, 36, 29, 5)
	cottonLSlantBand(c, inner, p.shadow, 5, 18, 7, 30, 3)
	cottonLRect(c, inner, 7, 30, 35, 3, p.shadow)
	cottonLBrokenShine(c, inner, p,
		[][2]int{{11, 17}, {15, 17}},
		[][2]int{{7, 21}, {7, 24}},
		[][2]int{{38, 17}, {36, 20}},
		[][2]int{{9, 28}, {10, 29}},
	)
}

func cottonLShortFront(c *harborCanvas, p cottonLPal) {
	sides := cottonLMask(c)
	cottonLRows(sides, c.w, c.h,
		[3]int{19, 8, 11}, [3]int{20, 7, 11}, [3]int{21, 7, 11},
		[3]int{22, 7, 11}, [3]int{23, 7, 10}, [3]int{24, 7, 10},
		[3]int{25, 7, 10}, [3]int{26, 6, 10}, [3]int{27, 6, 9},
		[3]int{28, 6, 9}, [3]int{29, 7, 9}, [3]int{30, 7, 8},
	)
	cottonLMirror(sides, c.w, c.h,
		[3]int{19, 8, 11}, [3]int{20, 7, 11}, [3]int{21, 7, 11},
		[3]int{22, 7, 11}, [3]int{23, 7, 10}, [3]int{24, 7, 10},
		[3]int{25, 7, 10}, [3]int{26, 6, 10}, [3]int{27, 6, 9},
		[3]int{28, 6, 9}, [3]int{29, 7, 9}, [3]int{30, 7, 8},
	)
	si := cottonLPaintAttached(c, sides, p.hair, p.line, p.guard, 20)
	cottonLRect(c, si, 9, 21, 2, 7, p.shadow)
	cottonLRect(c, si, 37, 21, 2, 7, p.shadow)
	cottonLSlantBand(c, si, p.deep, 8, 27, 9, 30, 2)
	cottonLSlantBand(c, si, p.deep, 38, 27, 38, 30, 2)
	cottonLBrokenShine(c, si, p,
		[][2]int{{7, 21}, {8, 22}}, [][2]int{{40, 21}, {39, 22}},
		[][2]int{{7, 27}, {8, 28}}, [][2]int{{40, 27}, {39, 28}},
	)

	feather := cottonLMask(c)
	cottonLRows(feather, c.w, c.h,
		[3]int{21, 6, 7}, [3]int{22, 5, 7}, [3]int{23, 4, 6},
		[3]int{24, 3, 5}, [3]int{25, 2, 4}, [3]int{26, 2, 3}, [3]int{27, 1, 2},
	)
	cottonLMirror(feather, c.w, c.h,
		[3]int{21, 6, 7}, [3]int{22, 5, 7}, [3]int{23, 4, 6},
		[3]int{24, 3, 5}, [3]int{25, 2, 4}, [3]int{26, 2, 3}, [3]int{27, 1, 2},
	)
	fi := cottonLPaintAttached(c, feather, p.hair, p.line, p.guard, 22)
	cottonLSlantBand(c, fi, p.shadow, 7, 22, 3, 26, 2)
	cottonLRect(c, fi, 2, 24, 3, 3, p.deep)
	cottonLRect(c, fi, 43, 24, 3, 3, p.deep)
	cottonLBrokenShine(c, fi, p, [][2]int{{5, 22}, {4, 23}}, [][2]int{{42, 22}, {43, 23}})

	lower := cottonLMask(c)
	cottonLRows(lower, c.w, c.h,
		[3]int{24, 8, 9}, [3]int{25, 6, 8}, [3]int{26, 5, 7}, [3]int{27, 4, 6},
		[3]int{28, 3, 5}, [3]int{29, 2, 4}, [3]int{30, 2, 3},
	)
	cottonLMirror(lower, c.w, c.h,
		[3]int{24, 8, 9}, [3]int{25, 6, 8}, [3]int{26, 5, 7}, [3]int{27, 4, 6},
		[3]int{28, 3, 5}, [3]int{29, 2, 4}, [3]int{30, 2, 3},
	)
	lo := cottonLPaintAttached(c, lower, p.hair, p.line, p.guard, 25)
	cottonLSlantBand(c, lo, p.shadow, 8, 25, 4, 29, 2)
	cottonLRect(c, lo, 2, 29, 4, 2, p.deep)
	cottonLRect(c, lo, 42, 29, 4, 2, p.deep)
	cottonLBrokenShine(c, lo, p, [][2]int{{6, 25}, {5, 26}}, [][2]int{{41, 25}, {42, 26}})

	bangs := cottonLMask(c)
	cottonLRows(bangs, c.w, c.h,
		[3]int{19, 8, 38}, [3]int{20, 9, 37},
		[3]int{21, 9, 14}, [3]int{21, 19, 27}, [3]int{21, 31, 37},
		[3]int{22, 9, 13}, [3]int{22, 20, 26}, [3]int{22, 32, 36},
		[3]int{23, 9, 12}, [3]int{23, 21, 25}, [3]int{23, 33, 36},
		[3]int{24, 10, 13}, [3]int{24, 22, 24}, [3]int{24, 34, 35},
		[3]int{25, 12, 13}, [3]int{25, 22, 23},
	)
	bi := cottonLPaintAttached(c, bangs, p.hair, p.line, p.guard, 20)
	cottonLSlantBand(c, bi, p.shadow, 34, 20, 31, 23, 4)
	cottonLSlantBand(c, bi, p.shadow, 15, 20, 18, 23, 3)
	cottonLRect(c, bi, 21, 24, 4, 2, p.deep)
	cottonLRect(c, bi, 33, 23, 4, 2, p.deep)
	cottonLBrokenShine(c, bi, p,
		[][2]int{{12, 20}, {15, 20}},
		[][2]int{{21, 21}, {23, 21}},
		[][2]int{{28, 20}, {30, 21}},
		[][2]int{{33, 20}, {34, 21}},
	)
}

func cottonLPrincessBack(c *harborCanvas, p cottonLPal) {
	m := cottonLMask(c)
	if m == nil {
		return
	}
	cottonLRows(m, c.w, c.h,
		[3]int{10, 18, 29}, [3]int{11, 15, 32}, [3]int{12, 12, 35},
		[3]int{13, 10, 37}, [3]int{14, 8, 39}, [3]int{15, 7, 40},
		[3]int{16, 6, 41}, [3]int{17, 5, 42}, [3]int{18, 5, 42},
		[3]int{19, 4, 43}, [3]int{20, 4, 43}, [3]int{21, 4, 43},
		[3]int{22, 3, 44}, [3]int{23, 3, 44}, [3]int{24, 3, 44},
		[3]int{25, 3, 44}, [3]int{26, 3, 44}, [3]int{27, 3, 44},
		[3]int{28, 3, 44}, [3]int{29, 3, 44}, [3]int{30, 3, 44},
		[3]int{31, 3, 44}, [3]int{32, 3, 44}, [3]int{33, 3, 44},
		[3]int{34, 3, 44}, [3]int{35, 3, 44}, [3]int{36, 3, 44},
		[3]int{37, 3, 44}, [3]int{38, 3, 44}, [3]int{39, 3, 44},
		[3]int{40, 3, 44}, [3]int{41, 3, 44}, [3]int{42, 3, 44},
		[3]int{43, 3, 44}, [3]int{44, 3, 44}, [3]int{45, 3, 44},
		[3]int{46, 3, 44}, [3]int{47, 4, 43}, [3]int{48, 4, 43},
		[3]int{49, 4, 43}, [3]int{50, 5, 42}, [3]int{51, 5, 42},
		[3]int{52, 6, 41}, [3]int{53, 7, 40}, [3]int{54, 9, 38},
	)
	inner := cottonLPaintMask(c, m, p.hair, p.line, nil)
	cottonLRect(c, inner, 31, 17, 13, 37, p.shadow)
	cottonLRect(c, inner, 38, 18, 7, 35, p.deep)
	cottonLRect(c, inner, 3, 22, 5, 28, p.shadow)
	cottonLRect(c, inner, 3, 44, 42, 8, p.shadow)
	cottonLRect(c, inner, 6, 49, 36, 5, p.deep)
	cottonLBrokenShine(c, inner, p,
		[][2]int{{8, 20}, {8, 27}}, [][2]int{{8, 33}, {8, 38}},
		[][2]int{{37, 21}, {37, 28}}, [][2]int{{38, 34}, {38, 39}},
		[][2]int{{11, 46}, {10, 51}}, [][2]int{{36, 45}, {37, 49}},
	)
}

func cottonLPrincessFront(c *harborCanvas, p cottonLPal) {
	panels := cottonLMask(c)
	cottonLRows(panels, c.w, c.h,
		[3]int{18, 7, 11}, [3]int{19, 6, 11}, [3]int{20, 6, 11},
		[3]int{21, 6, 11}, [3]int{22, 6, 11}, [3]int{23, 6, 11},
		[3]int{24, 6, 11}, [3]int{25, 6, 11}, [3]int{26, 6, 11},
		[3]int{27, 6, 11}, [3]int{28, 6, 11}, [3]int{29, 6, 11},
		[3]int{30, 6, 11}, [3]int{31, 6, 11}, [3]int{32, 6, 11},
		[3]int{33, 6, 11}, [3]int{34, 6, 12}, [3]int{35, 6, 13},
		[3]int{36, 7, 13}, [3]int{37, 8, 13}, [3]int{38, 9, 12},
	)
	cottonLMirror(panels, c.w, c.h,
		[3]int{18, 7, 11}, [3]int{19, 6, 11}, [3]int{20, 6, 11},
		[3]int{21, 6, 11}, [3]int{22, 6, 11}, [3]int{23, 6, 11},
		[3]int{24, 6, 11}, [3]int{25, 6, 11}, [3]int{26, 6, 11},
		[3]int{27, 6, 11}, [3]int{28, 6, 11}, [3]int{29, 6, 11},
		[3]int{30, 6, 11}, [3]int{31, 6, 11}, [3]int{32, 6, 11},
		[3]int{33, 6, 11}, [3]int{34, 6, 12}, [3]int{35, 6, 13},
		[3]int{36, 7, 13}, [3]int{37, 8, 13}, [3]int{38, 9, 12},
	)
	pi := cottonLPaintAttached(c, panels, p.hair, p.line, p.guard, 20)
	cottonLRect(c, pi, 9, 21, 3, 17, p.shadow)
	cottonLRect(c, pi, 9, 34, 4, 5, p.deep)
	cottonLRect(c, pi, 36, 21, 3, 17, p.shadow)
	cottonLRect(c, pi, 35, 34, 4, 5, p.deep)
	cottonLBrokenShine(c, pi, p,
		[][2]int{{7, 21}, {7, 29}}, [][2]int{{8, 32}, {10, 35}},
		[][2]int{{40, 21}, {40, 29}}, [][2]int{{39, 32}, {37, 35}},
	)

	bangs := cottonLMask(c)
	cottonLRows(bangs, c.w, c.h,
		[3]int{19, 8, 38}, [3]int{20, 9, 37}, [3]int{21, 10, 36},
		[3]int{22, 10, 20}, [3]int{22, 22, 27}, [3]int{22, 29, 36},
		[3]int{23, 10, 14}, [3]int{23, 16, 21}, [3]int{23, 26, 31},
		[3]int{23, 33, 36}, [3]int{24, 10, 13}, [3]int{24, 17, 20},
		[3]int{24, 27, 30}, [3]int{24, 34, 36},
	)
	bi := cottonLPaintAttached(c, bangs, p.hair, p.line, p.guard, 20)
	cottonLRect(c, bi, 27, 21, 10, 3, p.shadow)
	cottonLRect(c, bi, 15, 23, 7, 2, p.shadow)
	cottonLRect(c, bi, 17, 24, 4, 1, p.deep)
	cottonLRect(c, bi, 27, 24, 4, 1, p.deep)
	cottonLBrokenShine(c, bi, p,
		[][2]int{{12, 20}, {16, 20}}, [][2]int{{19, 21}, {20, 22}},
		[][2]int{{23, 20}, {25, 20}}, [][2]int{{31, 20}, {33, 21}},
	)
}

func cottonLBobBack(c *harborCanvas, p cottonLPal) {
	m := cottonLMask(c)
	if m == nil {
		return
	}
	cottonLRows(m, c.w, c.h,
		[3]int{10, 18, 29}, [3]int{11, 15, 32}, [3]int{12, 13, 34},
		[3]int{13, 11, 36}, [3]int{14, 9, 38}, [3]int{15, 8, 39},
		[3]int{16, 7, 40}, [3]int{17, 6, 41}, [3]int{18, 5, 42},
		[3]int{19, 5, 42}, [3]int{20, 4, 43}, [3]int{21, 4, 43},
		[3]int{22, 4, 43}, [3]int{23, 4, 43}, [3]int{24, 5, 42},
		[3]int{25, 5, 42}, [3]int{26, 6, 41}, [3]int{27, 6, 41},
		[3]int{28, 6, 41}, [3]int{29, 7, 40}, [3]int{30, 7, 40},
		[3]int{31, 7, 40}, [3]int{32, 8, 39}, [3]int{33, 8, 39},
		[3]int{34, 9, 38}, [3]int{35, 10, 37}, [3]int{36, 11, 36},
	)
	inner := cottonLPaintMask(c, m, p.hair, p.line, nil)
	cottonLSlantBand(c, inner, p.shadow, 32, 16, 31, 32, 11)
	cottonLSlantBand(c, inner, p.deep, 39, 20, 37, 33, 5)
	cottonLSlantBand(c, inner, p.shadow, 5, 18, 8, 33, 3)
	cottonLRect(c, inner, 9, 32, 30, 4, p.shadow)
	cottonLBrokenShine(c, inner, p,
		[][2]int{{12, 18}, {18, 18}}, [][2]int{{6, 22}, {7, 28}},
		[][2]int{{38, 18}, {36, 21}}, [][2]int{{40, 25}, {38, 30}},
	)
}

func cottonLBobFront(c *harborCanvas, p cottonLPal) {
	sides := cottonLMask(c)
	cottonLRows(sides, c.w, c.h,
		[3]int{19, 8, 11}, [3]int{20, 7, 11}, [3]int{21, 7, 11},
		[3]int{22, 6, 11}, [3]int{23, 6, 11}, [3]int{24, 6, 11},
		[3]int{25, 6, 11}, [3]int{26, 6, 11}, [3]int{27, 6, 11},
		[3]int{28, 6, 11}, [3]int{29, 6, 11}, [3]int{30, 6, 11},
		[3]int{31, 6, 12}, [3]int{32, 6, 12}, [3]int{33, 7, 13},
		[3]int{34, 8, 13}, [3]int{35, 9, 12}, [3]int{36, 10, 12},
		[3]int{37, 10, 11},
	)
	cottonLMirror(sides, c.w, c.h,
		[3]int{19, 8, 11}, [3]int{20, 7, 11}, [3]int{21, 7, 11},
		[3]int{22, 6, 11}, [3]int{23, 6, 11}, [3]int{24, 6, 11},
		[3]int{25, 6, 11}, [3]int{26, 6, 11}, [3]int{27, 6, 11},
		[3]int{28, 6, 11}, [3]int{29, 6, 11}, [3]int{30, 6, 11},
		[3]int{31, 6, 12}, [3]int{32, 6, 12}, [3]int{33, 7, 13},
		[3]int{34, 8, 13}, [3]int{35, 9, 12}, [3]int{36, 10, 12},
		[3]int{37, 10, 11},
	)
	si := cottonLPaintAttached(c, sides, p.hair, p.line, p.guard, 20)
	cottonLSlantBand(c, si, p.shadow, 8, 21, 8, 32, 3)
	cottonLSlantBand(c, si, p.deep, 8, 31, 11, 36, 3)
	cottonLSlantBand(c, si, p.shadow, 38, 21, 38, 32, 3)
	cottonLSlantBand(c, si, p.deep, 38, 31, 35, 36, 3)
	cottonLBrokenShine(c, si, p,
		[][2]int{{7, 21}, {7, 27}}, [][2]int{{7, 31}, {9, 34}},
		[][2]int{{40, 21}, {40, 27}}, [][2]int{{40, 31}, {38, 34}},
	)

	bangs := cottonLMask(c)
	cottonLRows(bangs, c.w, c.h,
		[3]int{19, 8, 28}, [3]int{19, 30, 37}, [3]int{20, 9, 36},
		[3]int{21, 9, 30}, [3]int{21, 32, 37},
		[3]int{22, 10, 29}, [3]int{22, 33, 36},
		[3]int{23, 11, 27}, [3]int{23, 34, 35},
		[3]int{24, 12, 25}, [3]int{24, 35, 35},
		[3]int{25, 12, 13}, [3]int{25, 24, 24},
	)
	bi := cottonLPaintAttached(c, bangs, p.hair, p.line, p.guard, 20)
	cottonLSlantBand(c, bi, p.shadow, 35, 20, 33, 23, 4)
	cottonLSlantBand(c, bi, p.shadow, 15, 21, 19, 23, 3)
	cottonLRect(c, bi, 23, 23, 4, 2, p.deep)
	cottonLPath(c, bi, p.deep, [2]int{29, 19}, [2]int{28, 20}, [2]int{29, 21}, [2]int{28, 22})
	cottonLBrokenShine(c, bi, p,
		[][2]int{{13, 20}, {18, 20}}, [][2]int{{21, 21}, {24, 21}},
		[][2]int{{27, 20}, {28, 19}}, [][2]int{{33, 20}, {35, 21}},
	)
}
