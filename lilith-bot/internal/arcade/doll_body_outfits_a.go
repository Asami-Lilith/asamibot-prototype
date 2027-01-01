package arcade

func dollBodyOutfitA(c *harborCanvas, d dollSpec, bp dollBodyPal) bool {
	switch d.Outfit {
	case 0:
		dollBodyNautical(c, bp)
	case 1:
		dollBodyAcademy(c, bp)
	case 2:
		dollBodyMage(c, bp)
	case 3:
		dollBodyKnight(c, bp)
	default:
		return false
	}
	return true
}

func dollBodyNautical(c *harborCanvas, bp dollBodyPal) {
	cream := dollHeadWhite
	// Broad sailor collar lies across the shoulders with two hand-stitched stripes.
	col := dollBodyMask(c.w, c.h)
	dollBodyLineM(col, c.w, c.h, 37, 57, 47, 65, 5)
	dollBodyLineM(col, c.w, c.h, 59, 57, 49, 65, 5)
	dollBodyRectM(col, c.w, c.h, 39, 64, 18, 2)
	dollBodyShape(c, col, dollBodyPal{bp.shadow, bp.light, bp.deep, dollHeadInk, cream, bp.trim}, true, true)
	c.line(40, 58, 47, 64, cream)
	c.line(56, 58, 49, 64, cream)
	c.line(40, 60, 46, 65, bp.trim)
	c.line(56, 60, 50, 65, bp.trim)
	// Red kerchief knot overlaps the neckline but remains below the chin line.
	c.rect(46, 64, 5, 3, bp.accent)
	c.rect(47, 67, 3, 6, bp.accent)
	c.set(48, 67, bp.trim)
	c.line(46, 66, 49, 73, bp.deep)
	c.set(44, 65, bp.accent)
	c.set(52, 65, bp.accent)
	// Double-breasted coat, brass buttons, pocket flap and braided hem.
	c.line(43, 68, 43, 76, bp.trim)
	c.line(53, 68, 53, 76, bp.shadow)
	for _, y := range []int{68, 72, 76} {
		c.set(45, y, bp.accent)
		c.set(46, y+1, bp.trim)
		c.set(51, y, bp.accent)
		c.set(50, y+1, bp.trim)
	}
	c.rect(39, 72, 5, 1, bp.deep)
	c.rect(53, 70, 5, 1, bp.deep)
	c.set(42, 73, bp.trim)
	c.set(55, 71, bp.trim)
	c.rect(37, 79, 22, 1, bp.trim)
	c.rect(38, 80, 20, 1, bp.shadow)
	// Compass star patch on the left breast.
	c.set(40, 64, bp.accent)
	c.set(39, 65, bp.trim)
	c.set(40, 65, cream)
	c.set(41, 65, bp.trim)
	c.set(40, 66, bp.accent)
}

func dollBodyAcademy(c *harborCanvas, bp dollBodyPal) {
	// Blazer lapels, white shirt wedge and house ribbon.
	c.line(43, 59, 47, 68, bp.light)
	c.line(53, 59, 49, 68, bp.light)
	c.line(44, 61, 48, 68, bp.trim)
	c.line(52, 61, 48, 68, bp.trim)
	c.rect(46, 62, 5, 3, dollHeadWhite)
	c.set(48, 66, bp.accent)
	c.set(47, 67, bp.accent)
	c.set(49, 67, bp.accent)
	c.set(48, 68, bp.trim)
	c.line(48, 69, 48, 76, bp.deep)
	for _, y := range []int{70, 74} {
		c.set(47, y, bp.accent)
		c.set(46, y+1, bp.deep)
	}
	// Crest shield and pocket piping.
	c.rect(38, 63, 4, 5, bp.trim)
	c.rect(39, 64, 2, 3, bp.accent)
	c.set(39, 66, bp.light)
	c.rect(53, 69, 4, 1, bp.trim)
	c.set(56, 70, bp.accent)
	// Structured pleated skirt flares below the blazer.
	sk := dollBodyMask(c.w, c.h)
	dollBodyLineM(sk, c.w, c.h, 36, 80, 33, 94, 9)
	dollBodyLineM(sk, c.w, c.h, 59, 80, 63, 94, 9)
	dollBodyRectM(sk, c.w, c.h, 33, 90, 30, 5)
	dollBodyShape(c, sk, dollBodyPal{bp.shadow, bp.base, bp.deep, dollHeadInk, bp.trim, bp.accent}, true, true)
	for x := 36; x <= 61; x += 5 {
		c.line(x, 83, x-1, 94, bp.deep)
		c.line(x+1, 84, x, 93, bp.light)
	}
	c.rect(34, 93, 28, 2, bp.trim)
	for x := 34; x < 62; x += 4 {
		c.set(x, 94, bp.accent)
	}
	// Plaid necktie tail gives the uniform a distinctive moving accent.
	c.line(49, 67, 52, 76, bp.accent)
	c.line(50, 68, 53, 75, bp.trim)
	c.set(51, 77, bp.deep)
}

func dollBodyMage(c *harborCanvas, bp dollBodyPal) {
	// Long split robe flares from a narrow waist into a starry crescent hem.
	robe := dollBodyMask(c.w, c.h)
	dollBodyLineM(robe, c.w, c.h, 36, 62, 37, 78, 9)
	dollBodyLineM(robe, c.w, c.h, 59, 62, 58, 78, 9)
	dollBodyLineM(robe, c.w, c.h, 37, 78, 29, 108, 17)
	dollBodyLineM(robe, c.w, c.h, 58, 78, 66, 108, 17)
	dollBodyRectM(robe, c.w, c.h, 30, 102, 36, 8)
	rp := dollBodyPal{bp.base, bp.light, bp.shadow, dollHeadInk, bp.trim, bp.accent}
	dollBodyShape(c, robe, rp, true, true)
	// Open front reveals the dyed under-robe and gives the hem a swallowtail.
	c.line(47, 79, 42, 108, bp.deep)
	c.line(49, 79, 54, 108, bp.deep)
	c.line(48, 80, 49, 109, bp.trim)
	c.line(44, 84, 40, 107, bp.shadow)
	c.line(53, 84, 57, 107, bp.shadow)
	for _, y := range []int{86, 93, 101} {
		c.set(43, y, bp.accent)
		c.set(44, y, bp.trim)
		c.set(53, y+1, bp.accent)
		c.set(54, y+1, bp.trim)
	}
	// Constellation embroidery: four-point stars with single-pixel glints.
	for _, p := range [][2]int{{34, 87}, {39, 96}, {60, 90}, {58, 102}, {31, 102}} {
		x, y := p[0], p[1]
		c.set(x, y-2, bp.accent)
		c.set(x, y-1, bp.trim)
		c.rect(x-1, y, 3, 1, bp.trim)
		c.set(x, y+1, bp.trim)
		c.set(x, y+2, bp.accent)
	}
	// Crescent moon stopper on each front edge and a gold braid along the hem.
	for _, x := range []int{33, 36, 39, 57, 60, 63} {
		c.set(x, 108, bp.trim)
		c.set(x+1, 107, bp.accent)
	}
	c.line(31, 105, 34, 107, bp.trim)
	c.line(63, 105, 60, 107, bp.trim)
	// Short caped mantle with a sun brooch adds a second shoulder contour.
	man := dollBodyMask(c.w, c.h)
	dollBodyLineM(man, c.w, c.h, 35, 60, 45, 68, 6)
	dollBodyLineM(man, c.w, c.h, 60, 60, 50, 68, 6)
	dollBodyRectM(man, c.w, c.h, 39, 65, 18, 4)
	dollBodyShape(c, man, dollBodyPal{bp.shadow, bp.light, bp.deep, dollHeadInk, bp.trim, bp.accent}, true, true)
	c.disc(48, 66, 2, bp.trim)
	c.set(47, 65, bp.accent)
	c.set(48, 66, bp.light)
	c.set(49, 67, bp.deep)
	// Rope belt with tasseled ends.
	c.rect(38, 77, 21, 2, bp.trim)
	c.rect(39, 78, 19, 1, bp.deep)
	c.set(42, 78, bp.accent)
	c.set(54, 78, bp.accent)
	c.line(55, 79, 58, 86, bp.trim)
	c.set(58, 87, bp.accent)
}

func dollBodyKnight(c *harborCanvas, bp dollBodyPal) {
	steel := dollBodyPal{
		dollHeadColor(0x7C829A), dollHeadColor(0xDDE0E6), dollHeadColor(0x484866),
		dollHeadInk, bp.trim, bp.accent,
	}
	// Layered faulds flare over the hips and create the armored bell shape.
	plate := dollBodyMask(c.w, c.h)
	dollBodyLineM(plate, c.w, c.h, 36, 63, 38, 78, 8)
	dollBodyLineM(plate, c.w, c.h, 60, 63, 58, 78, 8)
	dollBodyRectM(plate, c.w, c.h, 36, 74, 25, 8)
	dollBodyShape(c, plate, steel, true, true)
	c.line(38, 65, 41, 65, bp.light)
	c.line(45, 62, 51, 62, bp.light)
	c.line(43, 72, 53, 72, bp.trim)
	c.line(40, 77, 56, 77, bp.deep)
	c.line(40, 78, 56, 78, bp.trim)
	for x := 39; x <= 57; x += 4 {
		c.set(x, 79, bp.accent)
		c.set(x+1, 80, steel.light)
	}
	// Gorget, mirrored chest scrollwork and heraldic diamond.
	c.rect(42, 55, 12, 3, steel.light)
	c.rect(40, 57, 16, 2, steel.base)
	c.set(42, 56, steel.shadow)
	c.set(53, 56, steel.shadow)
	c.line(39, 64, 46, 68, bp.trim)
	c.line(57, 64, 50, 68, bp.trim)
	c.rect(47, 69, 3, 4, bp.trim)
	c.set(48, 70, bp.accent)
	c.set(48, 71, bp.light)
	c.line(40, 71, 44, 73, steel.light)
	c.line(56, 71, 52, 73, steel.light)
	// Rounded pauldrons overlap the sleeve caps with embossed edges and rivets.
	for side, cx := range []int{35, 61} {
		pm := dollBodyMask(c.w, c.h)
		dollBodyEllipseM(pm, c.w, c.h, cx, 60, 6, 5)
		pal := dollBodyPal{steel.base, steel.light, steel.shadow, dollHeadInk, bp.trim, bp.accent}
		dollBodyShape(c, pm, pal, side == 0, side == 1)
		c.line(cx-3, 59, cx, 56, bp.trim)
		c.line(cx-2, 62, cx+2, 62, steel.shadow)
		c.set(cx-2, 58, steel.light)
		c.set(cx+2, 60, bp.accent)
	}
	// Hanging tabard with gold border, sword motif and split swallowtail.
	tab := dollBodyMask(c.w, c.h)
	dollBodyRectM(tab, c.w, c.h, 44, 74, 8, 14)
	dollBodyRectM(tab, c.w, c.h, 42, 88, 5, 7)
	dollBodyRectM(tab, c.w, c.h, 49, 88, 5, 7)
	dollBodyShape(c, tab, dollBodyPal{bp.accent, bp.light, bp.base, dollHeadInk, bp.trim, bp.accent}, true, true)
	c.line(46, 78, 46, 89, bp.trim)
	c.line(50, 78, 50, 89, bp.trim)
	c.set(48, 80, bp.deep)
	c.set(48, 81, bp.deep)
	c.set(48, 82, bp.trim)
	c.set(48, 83, bp.accent)
	c.set(47, 84, bp.trim)
	c.set(49, 84, bp.trim)
	c.rect(45, 93, 3, 1, bp.trim)
	c.rect(49, 93, 3, 1, bp.trim)
	// Greaves and poleyns give both knees a visible metal cap and strap.
	for side, cx := range []int{39, 57} {
		km := dollBodyMask(c.w, c.h)
		dollBodyEllipseM(km, c.w, c.h, cx, 100, 5, 4)
		dollBodyShape(c, km, steel, side == 0, side == 1)
		c.line(cx-2, 100, cx+2, 100, bp.trim)
		c.set(cx, 101, bp.accent)
		c.rect(cx-3, 105, 7, 1, steel.shadow)
		c.set(cx-2, 105, bp.light)
	}
}
