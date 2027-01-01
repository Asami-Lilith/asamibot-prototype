package arcade

func dollBodyOutfitB(c *harborCanvas, d dollSpec, bp dollBodyPal) bool {
	switch d.Outfit {
	case 4:
		dollBodyJapanese(c, bp)
	case 5:
		dollBodyMechanic(c, bp)
	case 6:
		dollBodyGown(c, bp)
	case 7:
		dollBodyRanger(c, bp)
	default:
		return false
	}
	return true
}

func dollBodyJapanese(c *harborCanvas, bp dollBodyPal) {
	// Mint petticoat and puffed furisode silhouette with a soft cream hem.
	under := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(under, c.w, c.h, 48, 99, 18, 11)
	dollBodyRectM(under, c.w, c.h, 31, 104, 34, 7)
	dollBodyShape(c, under, dollBodyPal{dollBodyMint, dollBodyMintHi, dollBodyMintShade, dollBodyInk, bp.trim, bp.accent}, true, true)
	dollBodyLaceHem(c, 30, 66, 110, dollBodyCream, dollBodyCreamHi)
	c.rect(31, 111, 35, 1, dollBodyInk)
	skirt := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(skirt, c.w, c.h, 48, 94, 16, 13)
	dollBodyRectM(skirt, c.w, c.h, 33, 102, 30, 3)
	dollBodyShape(c, skirt, dollBodyPal{bp.base, bp.light, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	c.line(48, 82, 43, 105, bp.shadow)
	c.line(49, 82, 53, 105, bp.light)
	c.line(41, 86, 37, 102, bp.shadow)
	c.line(56, 86, 59, 102, bp.shadow)
	// Layered seigaiha wave trim across the rounded hem.
	for x := 34; x <= 60; x += 5 {
		c.line(x, 106, x+2, 103, bp.trim)
		c.line(x+2, 103, x+4, 106, bp.trim)
		c.set(x+2, 106, dollBodyGoldHi)
	}
	// Crossed cream kimono collars with a mint under-collar.
	c.line(39, 56, 49, 69, dollBodyCream)
	c.line(57, 56, 46, 70, dollBodyCreamHi)
	c.line(40, 57, 48, 67, bp.shadow)
	c.line(56, 57, 48, 68, bp.shadow)
	c.line(46, 69, 50, 77, dollBodyMintHi)
	// Puffed haori panels frame the kimono and leave the short arms readable.
	for _, x0 := range []int{34, 57} {
		hm := dollBodyMask(c.w, c.h)
		dollBodyEllipseM(hm, c.w, c.h, x0+1, 62, 5, 5)
		dollBodyLineM(hm, c.w, c.h, x0+1, 63, x0, 81, 7)
		dollBodyShape(c, hm, dollBodyPal{dollBodyMint, dollBodyMintHi, dollBodyMintShade, dollBodyInk, bp.trim, bp.accent}, x0 < 45, x0 > 45)
		c.line(x0+1, 66, x0, 80, bp.trim)
		c.set(x0+3, 81, bp.accent)
	}
	// Broad obi, cord, hanging tassel and an oversized mint bow.
	c.rect(37, 73, 22, 8, bp.base)
	c.rect(38, 74, 20, 2, bp.light)
	c.rect(38, 79, 20, 2, bp.shadow)
	c.rect(37, 77, 22, 1, bp.trim)
	for x := 40; x < 57; x += 5 {
		c.set(x, 76, bp.trim)
		c.set(x+1, 75, dollBodyGoldHi)
		c.set(x+1, 78, dollBodyCreamHi)
	}
	dollBodyBow(c, 48, 78, 18, 8, dollBodyMint, dollBodyMintHi, dollBodyMintShade, true)
	c.line(52, 83, 56, 93, bp.trim)
	c.set(56, 94, dollBodyGoldHi)
	// Sakura crests and a tiny star kinchaku at the hip.
	for _, p := range [][2]int{{41, 69}, {55, 68}} {
		c.set(p[0], p[1]-1, bp.trim)
		c.set(p[0]-1, p[1], bp.trim)
		c.set(p[0]+1, p[1], bp.trim)
		c.set(p[0], p[1]+1, bp.trim)
		c.set(p[0], p[1], dollBodyCreamHi)
	}
	dollBodyStarBag(c, 61, 86, 38, 61, bp.base, bp.light, bp.shadow)
}

func dollBodyMechanic(c *harborCanvas, bp dollBodyPal) {
	// Fluffy mint romper apron with cream scalloped bloomer ruffles.
	apron := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(apron, c.w, c.h, 48, 84, 14, 11)
	dollBodyShape(c, apron, dollBodyPal{bp.base, bp.light, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	c.line(48, 81, 48, 94, bp.shadow)
	c.line(41, 84, 38, 91, bp.light)
	c.line(55, 84, 58, 91, bp.light)
	dollBodyLaceHem(c, 35, 61, 92, dollBodyCream, dollBodyCreamHi)
	c.rect(36, 94, 25, 1, dollBodyInk)
	for x := 38; x <= 58; x += 5 {
		c.set(x, 93, bp.trim)
		c.set(x+2, 91, dollBodyCreamHi)
	}
	// High padded collar, bib pocket, brass fasteners and shoulder straps.
	c.rect(41, 56, 15, 4, bp.shadow)
	c.rect(41, 56, 15, 1, bp.light)
	bib := dollBodyMask(c.w, c.h)
	dollBodyRectM(bib, c.w, c.h, 42, 62, 13, 15)
	dollBodyShape(c, bib, dollBodyPal{bp.light, dollBodyCreamHi, bp.base, dollBodyInk, bp.trim, bp.accent}, true, true)
	c.line(40, 59, 43, 64, bp.shadow)
	c.line(56, 59, 53, 64, bp.shadow)
	c.set(42, 62, bp.trim)
	c.set(53, 62, bp.trim)
	c.line(48, 62, 48, 75, bp.shadow)
	c.rect(44, 67, 9, 5, bp.base)
	c.rect(45, 68, 7, 1, dollBodyCreamHi)
	c.set(46, 70, bp.trim)
	c.set(50, 70, bp.trim)
	c.line(46, 72, 50, 72, dollBodyCreamHi)
	// Tool belt, rounded side pouch and tiny wrench.
	c.rect(36, 76, 25, 3, bp.deep)
	c.rect(37, 77, 23, 1, bp.trim)
	c.rect(46, 76, 5, 5, bp.trim)
	c.rect(47, 77, 3, 3, bp.deep)
	c.set(48, 78, dollBodyCreamHi)
	pouch := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(pouch, c.w, c.h, 41, 82, 5, 5)
	dollBodyShape(c, pouch, dollBodyPal{dollBodyCream, dollBodyCreamHi, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	c.line(38, 82, 44, 82, bp.trim)
	c.set(41, 84, bp.trim)
	c.line(40, 80, 38, 71, dollBodyCreamHi)
	c.line(43, 80, 44, 72, bp.trim)
	c.rect(43, 71, 3, 2, dollBodyCreamHi)
	// Soft rose-gold chest bow with trailing ribbons and a star tool satchel.
	dollBodyBow(c, 48, 61, 11, 5, dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep, true)
	c.set(53, 66, bp.trim)
	c.set(54, 67, bp.deep)
	c.set(55, 68, bp.trim)
	dollBodyStarBag(c, 60, 85, 38, 60, dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep)
}

func dollBodyGown(c *harborCanvas, bp dollBodyPal) {
	// Cream-and-sakura petticoat bell with layered lace, then a grape overskirt.
	under := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(under, c.w, c.h, 48, 96, 22, 14)
	dollBodyRectM(under, c.w, c.h, 27, 104, 42, 7)
	dollBodyShape(c, under, dollBodyPal{dollBodyCream, dollBodyCreamHi, dollBodyCreamShade, dollBodyInk, bp.trim, bp.accent}, true, true)
	dollBodyLaceHem(c, 27, 69, 110, dollBodySakuraHi, dollBodyCreamHi)
	for x := 29; x <= 67; x += 4 {
		c.set(x, 111, dollBodySakura)
	}
	c.rect(28, 112, 40, 1, dollBodyInk)
	// Side ribbon train and balloon overskirt panels.
	tr := dollBodyMask(c.w, c.h)
	dollBodyLineM(tr, c.w, c.h, 32, 106, 23, 113, 4)
	dollBodyShape(c, tr, dollBodyPal{dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep, dollBodyInk, bp.trim, bp.accent}, true, true)
	over := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(over, c.w, c.h, 47, 91, 17, 11)
	dollBodyShape(c, over, dollBodyPal{bp.base, bp.light, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	for _, x := range []int{35, 41, 55, 61} {
		c.line(x, 84, x-2, 99, bp.shadow)
		c.line(x+1, 85, x-1, 98, bp.light)
	}
	dollBodyLaceHem(c, 32, 64, 100, dollBodyCream, dollBodyCreamHi)
	// Center lace ruffle falls from the bow and reveals the cream petticoat.
	panel := dollBodyMask(c.w, c.h)
	dollBodyRectM(panel, c.w, c.h, 43, 81, 11, 21)
	dollBodyLineM(panel, c.w, c.h, 43, 101, 39, 105, 5)
	dollBodyLineM(panel, c.w, c.h, 54, 101, 58, 105, 5)
	dollBodyShape(c, panel, dollBodyPal{dollBodyCream, dollBodyCreamHi, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	c.line(44, 84, 44, 101, bp.base)
	c.line(53, 84, 53, 101, bp.base)
	c.line(48, 84, 48, 104, bp.trim)
	for _, y := range []int{87, 92, 97} {
		c.line(44, y, 48, y+2, bp.shadow)
		c.line(53, y, 48, y+2, bp.shadow)
		c.set(48, y+2, bp.trim)
	}
	// Off-shoulder puff ruffles, pearl necklace and sweetheart bodice.
	for side, cx := range []int{36, 60} {
		rm := dollBodyMask(c.w, c.h)
		dollBodyEllipseM(rm, c.w, c.h, cx, 60, 5, 4)
		dollBodyShape(c, rm, dollBodyPal{dollBodyCream, dollBodyCreamHi, bp.shadow, dollBodyInk, bp.trim, bp.accent}, side == 0, side == 1)
		c.set(cx+side, 60, dollBodySakura)
		c.set(cx-side*2, 62, bp.trim)
	}
	for x := 43; x <= 53; x += 2 {
		c.set(x, 57, dollBodyCreamHi)
		c.set(x, 58, bp.trim)
	}
	c.line(42, 63, 47, 60, bp.light)
	c.line(54, 63, 49, 60, bp.light)
	c.line(48, 61, 48, 72, bp.trim)
	c.rect(42, 73, 13, 3, bp.shadow)
	c.rect(42, 73, 13, 1, bp.trim)
	// Waist bow, rose corsage, crystal drops and a tiny star handbag.
	dollBodyBow(c, 48, 78, 19, 8, dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep, true)
	c.set(40, 80, dollBodySakura)
	c.set(39, 81, dollBodyCreamHi)
	c.set(41, 82, dollBodySakuraDeep)
	for _, p := range [][2]int{{35, 91}, {38, 97}, {59, 92}, {57, 98}} {
		c.set(p[0], p[1]-2, bp.trim)
		c.set(p[0]-1, p[1], dollBodySakuraHi)
		c.set(p[0], p[1], dollBodyCreamHi)
		c.set(p[0]+1, p[1], dollBodySakuraHi)
		c.set(p[0], p[1]+2, bp.trim)
	}
	dollBodyStarBag(c, 62, 87, 38, 61, dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep)
}

func dollBodyRanger(c *harborCanvas, bp dollBodyPal) {
	leather := dollBodyPal{
		dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep, dollBodyInk, bp.trim, dollBodyGoldHi,
	}
	// Rounded explorer tunic with split leaf hem over cream bloomers.
	tunic := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(tunic, c.w, c.h, 48, 85, 15, 11)
	dollBodyShape(c, tunic, dollBodyPal{bp.base, bp.light, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	c.line(48, 80, 48, 95, bp.deep)
	c.line(40, 84, 37, 92, bp.light)
	c.line(56, 84, 59, 92, bp.light)
	dollBodyLaceHem(c, 34, 62, 92, dollBodyCream, dollBodyCreamHi)
	for _, p := range [][2]int{{40, 86}, {56, 86}, {38, 90}, {58, 90}} {
		c.set(p[0], p[1]-2, bp.trim)
		c.set(p[0]-1, p[1], dollBodyGoldHi)
		c.set(p[0]+1, p[1], bp.trim)
		c.set(p[0], p[1], dollBodyCreamHi)
	}
	// Cream leaf mantle sweeps over the left shoulder and trails to a soft tip.
	man := dollBodyMask(c.w, c.h)
	dollBodyLineM(man, c.w, c.h, 35, 58, 45, 64, 9)
	dollBodyLineM(man, c.w, c.h, 35, 61, 30, 82, 8)
	dollBodyLineM(man, c.w, c.h, 30, 82, 36, 85, 4)
	dollBodyShape(c, man, dollBodyPal{dollBodyCream, dollBodyCreamHi, bp.shadow, dollBodyInk, bp.trim, bp.accent}, true, true)
	c.line(34, 60, 42, 63, bp.trim)
	c.line(37, 66, 34, 78, bp.base)
	c.line(31, 80, 35, 84, dollBodySakura)
	c.disc(43, 62, 2, bp.trim)
	c.set(42, 61, dollBodyCreamHi)
	c.set(44, 63, bp.shadow)
	// Rose-sakura frog belt, leaf buckle and a satchel at the hip.
	c.rect(36, 76, 25, 3, leather.base)
	c.rect(37, 76, 23, 1, leather.shadow)
	c.rect(46, 75, 5, 5, bp.trim)
	c.rect(47, 76, 3, 3, dollBodyCreamHi)
	c.set(48, 77, dollBodyGoldHi)
	c.rect(37, 79, 8, 7, leather.shadow)
	c.rect(38, 80, 6, 5, leather.base)
	c.line(39, 83, 43, 83, dollBodyCreamHi)
	c.set(41, 81, bp.trim)
	// Puffed cuffs become soft bracers, and a big bow anchors the collar.
	for _, x := range []int{31, 64} {
		c.rect(x-2, 72, 5, 4, leather.shadow)
		c.line(x-2, 73, x+2, 74, bp.trim)
		c.line(x-2, 75, x+2, 73, leather.base)
		c.set(x, 73, dollBodyCreamHi)
	}
	dollBodyBow(c, 48, 62, 12, 6, dollBodySakura, dollBodySakuraHi, dollBodySakuraDeep, true)
	dollBodyStarBag(c, 60, 85, 39, 60, dollBodyCream, dollBodyCreamHi, bp.shadow)
}
