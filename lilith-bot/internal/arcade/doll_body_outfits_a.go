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
	// Puffed cream sailor skirt with mint pleats and a scalloped lace hem.
	sk := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(sk, c.w, c.h, 38, 86, 8, 8)
	dollBodyEllipseM(sk, c.w, c.h, 58, 86, 8, 8)
	dollBodyRectM(sk, c.w, c.h, 33, 91, 30, 3)
	dollBodyShape(c, sk, dollBodyPal{dollBodyCream, dollBodyCreamHi, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	for x := 38; x <= 61; x += 5 {
		c.line(x, 81, x-2, 92, bp.shadow)
		c.line(x+1, 82, x, 90, dollBodyCreamHi)
	}
	dollBodyLaceHem(c, 33, 62, 94, bp.base, dollBodyCreamHi)
	c.rect(34, 95, 28, 1, dollBodyInk)
	// Soft bib bodice gives the double-breasted coat a plump chibi shape.
	bib := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(bib, c.w, c.h, 48, 69, 9, 9)
	dollBodyShape(c, bib, dollBodyPal{bp.light, dollBodyCreamHi, bp.base, dollBodyInk, bp.trim, bp.accent}, true, true)
	c.line(43, 64, 43, 76, bp.shadow)
	c.line(53, 64, 53, 76, bp.trim)
	for _, y := range []int{68, 72, 76} {
		c.set(45, y, bp.trim)
		c.set(46, y+1, dollBodyCreamHi)
		c.set(51, y, bp.trim)
		c.set(50, y+1, dollBodyCreamHi)
	}
	// Broad sailor collar, hand-stitched cream stripes and a sakura kerchief bow.
	col := dollBodyMask(c.w, c.h)
	dollBodyLineM(col, c.w, c.h, 36, 58, 47, 66, 6)
	dollBodyLineM(col, c.w, c.h, 60, 58, 49, 66, 6)
	dollBodyRectM(col, c.w, c.h, 38, 64, 21, 3)
	dollBodyShape(c, col, dollBodyPal{bp.base, bp.light, bp.shadow, dollBodyInk, dollBodyCream, bp.accent}, true, true)
	c.line(39, 59, 46, 64, dollBodyCreamHi)
	c.line(57, 59, 50, 64, dollBodyCreamHi)
	c.line(40, 62, 46, 66, bp.trim)
	c.line(56, 62, 50, 66, bp.trim)
	c.set(40, 66, bp.trim)
	c.set(56, 66, bp.trim)
	dollBodyBow(c, 48, 64, 13, 6, dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep, true)
	// Compass star patch and crossbody star satchel.
	c.set(40, 69, bp.trim)
	c.set(39, 70, dollBodyCreamHi)
	c.set(40, 70, bp.accent)
	c.set(41, 70, dollBodyCreamHi)
	c.set(40, 71, bp.trim)
	dollBodyStarBag(c, 60, 84, 38, 61, bp.base, bp.light, bp.shadow)
}

func dollBodyAcademy(c *harborCanvas, bp dollBodyPal) {
	// Rounded pleated school skirt with a full cream lace petticoat.
	sk := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(sk, c.w, c.h, 37, 86, 8, 8)
	dollBodyEllipseM(sk, c.w, c.h, 59, 86, 8, 8)
	dollBodyRectM(sk, c.w, c.h, 32, 92, 32, 3)
	dollBodyShape(c, sk, dollBodyPal{bp.base, bp.light, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	for x := 37; x <= 60; x += 4 {
		c.line(x, 81, x-2, 92, bp.shadow)
		c.line(x+1, 83, x, 91, bp.light)
	}
	dollBodyLaceHem(c, 32, 63, 94, dollBodyCream, dollBodyCreamHi)
	c.rect(33, 95, 30, 1, dollBodyInk)
	// Cream shirt wedge, rounded lapels and gold piping.
	c.rect(46, 59, 5, 7, dollBodyCream)
	c.line(43, 58, 47, 67, dollBodyCreamHi)
	c.line(53, 58, 49, 67, dollBodyCreamHi)
	c.line(42, 59, 46, 69, bp.shadow)
	c.line(54, 59, 50, 69, bp.shadow)
	c.line(44, 62, 47, 69, bp.trim)
	c.line(52, 62, 49, 69, bp.trim)
	c.rect(42, 71, 13, 5, bp.base)
	c.set(43, 71, bp.light)
	c.set(53, 73, bp.shadow)
	c.line(48, 69, 48, 77, bp.shadow)
	for _, y := range []int{72, 76} {
		c.set(47, y, bp.trim)
		c.set(46, y+1, dollBodyInk)
	}
	// Mint house ribbon with tails, plus shield crest and a star satchel.
	c.rect(38, 63, 4, 5, dollBodyInk)
	c.rect(39, 64, 2, 3, bp.trim)
	c.set(40, 65, dollBodyCreamHi)
	dollBodyBow(c, 48, 65, 13, 6, dollBodyMint, dollBodyMintHi, dollBodyMintShade, true)
	dollBodyStarBag(c, 60, 84, 38, 61, dollBodyMint, dollBodyMintHi, dollBodyMintShade)
}

func dollBodyMage(c *harborCanvas, bp dollBodyPal) {
	// Layered magical-girl bell dress with a cream petticoat and balloon hem.
	under := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(under, c.w, c.h, 48, 96, 19, 13)
	dollBodyRectM(under, c.w, c.h, 31, 105, 35, 4)
	dollBodyShape(c, under, dollBodyPal{dollBodyCream, dollBodyCreamHi, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	dollBodyLaceHem(c, 31, 65, 109, bp.light, dollBodyCreamHi)
	c.rect(32, 110, 33, 1, dollBodyInk)
	over := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(over, c.w, c.h, 48, 91, 15, 10)
	dollBodyShape(c, over, dollBodyPal{bp.base, bp.light, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	for x := 37; x <= 59; x += 5 {
		c.line(x, 84, x-2, 100, bp.shadow)
		c.line(x+1, 85, x, 99, bp.light)
	}
	dollBodyLaceHem(c, 35, 61, 100, dollBodyCream, dollBodyCreamHi)
	// Short scalloped mantle, sun brooch and a mint collar ribbon.
	man := dollBodyMask(c.w, c.h)
	dollBodyLineM(man, c.w, c.h, 35, 60, 46, 68, 6)
	dollBodyLineM(man, c.w, c.h, 60, 60, 50, 68, 6)
	dollBodyRectM(man, c.w, c.h, 39, 65, 18, 3)
	dollBodyShape(c, man, dollBodyPal{dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep, dollBodyInk, bp.trim, bp.accent}, true, true)
	c.line(37, 61, 45, 67, dollBodyCreamHi)
	c.line(59, 61, 51, 67, dollBodyCreamHi)
	c.set(41, 65, bp.trim)
	c.set(50, 67, bp.trim)
	dollBodyBow(c, 48, 64, 12, 5, dollBodyMint, dollBodyMintHi, dollBodyMintShade, true)
	// Ribbon sash, oversized waist bow and trailing ends.
	c.rect(38, 78, 21, 2, bp.trim)
	c.rect(39, 79, 19, 1, dollBodyGoldHi)
	dollBodyBow(c, 48, 80, 18, 8, dollBodyMint, dollBodyMintHi, dollBodyMintShade, true)
	c.set(49, 79, dollBodyCreamHi)
	// Embroidered constellation stars across the apron and outer skirt.
	for _, p := range [][2]int{{34, 88}, {39, 96}, {59, 89}, {57, 97}, {31, 102}, {64, 103}} {
		x, y := p[0], p[1]
		c.set(x, y-2, bp.trim)
		c.set(x-1, y, dollBodyGoldHi)
		c.set(x, y, dollBodyCreamHi)
		c.set(x+1, y, bp.trim)
		c.set(x, y+2, bp.accent)
	}
	dollBodyStarBag(c, 62, 86, 38, 61, dollBodyMint, dollBodyMintHi, dollBodyMintShade)
}

func dollBodyKnight(c *harborCanvas, bp dollBodyPal) {
	steel := dollBodyPal{
		dollHeadColor(0xC9CFE2), dollHeadColor(0xFFF6F3), dollHeadColor(0x8C8FA8),
		dollBodyInk, bp.trim, bp.accent,
	}
	// Balloon armor skirt with mint panels, cream lace and gold studs.
	sk := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(sk, c.w, c.h, 37, 86, 8, 8)
	dollBodyEllipseM(sk, c.w, c.h, 59, 86, 8, 8)
	dollBodyRectM(sk, c.w, c.h, 32, 92, 32, 3)
	dollBodyShape(c, sk, dollBodyPal{bp.base, bp.light, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	for x := 37; x <= 60; x += 5 {
		c.line(x, 81, x-2, 92, bp.shadow)
		c.line(x+1, 82, x, 91, bp.light)
	}
	dollBodyLaceHem(c, 32, 63, 94, dollBodyCream, dollBodyCreamHi)
	for x := 34; x <= 61; x += 4 {
		c.set(x, 93, bp.trim)
	}
	// Rounded breastplate and gorget over the pastel tunic.
	chest := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(chest, c.w, c.h, 48, 66, 10, 10)
	dollBodyRectM(chest, c.w, c.h, 41, 58, 15, 11)
	dollBodyShape(c, chest, steel, true, true)
	c.rect(43, 56, 11, 2, dollBodyCream)
	c.line(43, 56, 53, 56, bp.trim)
	c.line(41, 65, 46, 70, bp.trim)
	c.line(55, 65, 50, 70, bp.trim)
	c.set(41, 60, steel.light)
	c.set(54, 61, steel.shadow)
	// Puffed pauldrons with gold edging and tiny candy bows.
	for side, cx := range []int{34, 62} {
		pm := dollBodyMask(c.w, c.h)
		dollBodyEllipseM(pm, c.w, c.h, cx, 61, 6, 5)
		dollBodyShape(c, pm, dollBodyPal{bp.base, bp.light, bp.shadow, dollBodyInk, bp.trim, bp.accent}, side == 0, side == 1)
		c.line(cx-3, 60, cx, 57, bp.trim)
		c.set(cx+side*2, 61, bp.trim)
		c.set(cx-2, 62, bp.light)
		c.set(cx+2, 64, bp.shadow)
	}
	// Split swallowtail tabard with a gold star, then the chibi princely bow.
	tab := dollBodyMask(c.w, c.h)
	dollBodyRectM(tab, c.w, c.h, 44, 73, 9, 15)
	dollBodyRectM(tab, c.w, c.h, 42, 87, 6, 6)
	dollBodyRectM(tab, c.w, c.h, 49, 87, 6, 6)
	dollBodyShape(c, tab, dollBodyPal{dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep, dollBodyInk, bp.trim, bp.accent}, true, true)
	c.line(44, 78, 44, 90, bp.trim)
	c.line(52, 78, 52, 90, bp.trim)
	c.set(48, 80, bp.trim)
	c.set(47, 81, dollBodyCreamHi)
	c.set(48, 81, dollBodyGoldHi)
	c.set(49, 81, dollBodyCreamHi)
	c.set(48, 82, bp.trim)
	c.set(48, 84, bp.trim)
	c.set(48, 85, dollBodyCreamHi)
	c.set(48, 87, bp.trim)
	c.rect(43, 92, 4, 1, bp.trim)
	c.rect(50, 92, 4, 1, bp.trim)
	// Gold belt and large collar bow keep the silhouette soft and readable.
	c.rect(38, 75, 21, 2, bp.trim)
	c.rect(39, 76, 19, 1, dollBodyGoldHi)
	c.set(42, 76, bp.accent)
	c.set(54, 76, bp.accent)
	dollBodyBow(c, 48, 62, 12, 6, dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep, true)
}
