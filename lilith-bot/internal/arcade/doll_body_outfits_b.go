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
	// Wide nagagi skirt with overlapping front, cloud embroidery and stepped hem.
	sk := dollBodyMask(c.w, c.h)
	dollBodyLineM(sk, c.w, c.h, 37, 80, 33, 107, 12)
	dollBodyLineM(sk, c.w, c.h, 58, 80, 62, 107, 12)
	dollBodyRectM(sk, c.w, c.h, 31, 103, 34, 5)
	rp := dollBodyPal{bp.shadow, bp.base, bp.deep, dollHeadInk, bp.trim, bp.light}
	dollBodyShape(c, sk, rp, true, true)
	c.line(48, 83, 43, 106, bp.deep)
	c.line(49, 83, 52, 106, bp.light)
	c.line(41, 86, 37, 103, bp.shadow)
	c.line(56, 86, 59, 103, bp.shadow)
	// Layered seigaiha waves trace the lower panel.
	for x := 34; x <= 61; x += 5 {
		c.line(x, 105, x+2, 103, bp.trim)
		c.line(x+2, 103, x+4, 105, bp.trim)
		c.set(x+2, 105, bp.accent)
	}
	c.line(32, 103, 63, 103, bp.trim)
	c.set(34, 101, bp.accent)
	c.set(60, 99, bp.accent)
	// Crossed kimono collars expose a white under-collar at the throat.
	c.line(40, 56, 50, 69, dollHeadWhite)
	c.line(56, 56, 46, 70, dollHeadWhite)
	c.line(41, 57, 48, 67, bp.trim)
	c.line(55, 57, 48, 68, bp.trim)
	c.line(46, 70, 48, 76, bp.deep)
	c.line(47, 70, 50, 76, bp.light)
	// Broad obi with woven hex pattern, cord, square knot and tassels.
	c.rect(37, 74, 22, 8, bp.base)
	c.rect(38, 74, 20, 2, bp.light)
	c.rect(38, 80, 20, 2, bp.shadow)
	for x := 40; x < 57; x += 5 {
		c.set(x, 77, bp.trim)
		c.set(x+1, 76, bp.accent)
		c.set(x+1, 78, bp.accent)
	}
	c.rect(37, 78, 22, 1, bp.trim)
	c.rect(47, 76, 4, 4, bp.accent)
	c.rect(48, 77, 2, 2, bp.trim)
	c.line(49, 80, 52, 88, bp.accent)
	c.line(50, 80, 54, 87, bp.trim)
	c.set(52, 89, bp.trim)
	c.set(54, 88, bp.accent)
	// Haori panels give a second, long outer silhouette and shoulder wing.
	for _, x0 := range []int{34, 56} {
		hm := dollBodyMask(c.w, c.h)
		dollBodyLineM(hm, c.w, c.h, x0+2, 59, x0, 73, 7)
		dollBodyLineM(hm, c.w, c.h, x0, 73, x0+2, 95, 8)
		hp := dollBodyPal{bp.deep, bp.shadow, dollHeadInk, dollHeadInk, bp.trim, bp.accent}
		dollBodyShape(c, hm, hp, x0 < 45, x0 > 45)
		c.line(x0+1, 66, x0+1, 82, bp.trim)
		c.line(x0+3, 82, x0+4, 94, bp.shadow)
		c.set(x0+2, 94, bp.accent)
	}
	// Five-petal tsubaki crest at each breast and trailing sleeve motif.
	for _, p := range [][2]int{{41, 67}, {55, 68}} {
		c.set(p[0], p[1]-1, bp.trim)
		c.set(p[0]-1, p[1], bp.trim)
		c.set(p[0]+1, p[1], bp.trim)
		c.set(p[0], p[1]+1, bp.trim)
		c.set(p[0], p[1], bp.accent)
	}
}

func dollBodyMechanic(c *harborCanvas, bp dollBodyPal) {
	metal := dollHeadColor(0xA99C91)
	brass := bp.trim
	// High padded work collar with zip pull and shoulder reinforcement.
	c.rect(40, 56, 16, 3, bp.shadow)
	c.rect(40, 56, 16, 1, bp.light)
	c.line(48, 58, 48, 75, bp.deep)
	c.set(48, 61, brass)
	c.set(48, 62, bp.accent)
	// Asymmetric quilting on the left shoulder makes the trade silhouette unique.
	qm := dollBodyMask(c.w, c.h)
	dollBodyEllipseM(qm, c.w, c.h, 37, 62, 7, 7)
	dollBodyShape(c, qm, dollBodyPal{bp.shadow, bp.light, bp.deep, dollHeadInk, brass, bp.accent}, true, false)
	c.line(32, 61, 37, 58, brass)
	c.line(37, 65, 41, 63, bp.light)
	c.set(34, 63, brass)
	c.set(39, 58, dollHeadColor(0xF0E8DA))
	// Denim bib with twin hammer loops and brass fasteners.
	c.rect(42, 63, 13, 12, bp.shadow)
	c.rect(43, 65, 11, 9, bp.base)
	c.line(44, 64, 44, 69, bp.light)
	c.line(53, 64, 53, 69, bp.light)
	c.rect(44, 64, 2, 2, brass)
	c.rect(51, 64, 2, 2, brass)
	c.set(44, 64, bp.accent)
	c.set(51, 64, bp.accent)
	c.rect(45, 68, 7, 5, bp.shadow)
	c.set(46, 69, brass)
	c.set(50, 69, brass)
	c.line(46, 72, 50, 72, bp.light)
	// Tool belt, segmented pouches and two tools peeking from the left pouch.
	c.rect(36, 76, 25, 3, bp.deep)
	c.rect(36, 77, 25, 1, bp.trim)
	c.rect(46, 76, 5, 5, brass)
	c.rect(47, 77, 3, 3, bp.shadow)
	c.rect(38, 79, 8, 9, bp.shadow)
	c.rect(39, 80, 6, 7, bp.base)
	c.line(39, 83, 44, 83, bp.light)
	c.set(41, 84, brass)
	c.rect(51, 79, 8, 9, bp.shadow)
	c.rect(52, 80, 6, 7, bp.base)
	c.rect(53, 82, 4, 4, bp.deep)
	c.set(54, 83, bp.light)
	c.line(42, 79, 39, 72, metal)
	c.line(41, 79, 43, 73, brass)
	c.rect(42, 72, 3, 2, metal)
	// Riveted knee patches, stitched seams and wrench-mark boot straps.
	for _, cx := range []int{38, 58} {
		c.rect(cx-4, 97, 9, 7, bp.shadow)
		c.rect(cx-3, 98, 7, 5, bp.light)
		c.rect(cx-2, 99, 5, 4, bp.base)
		c.set(cx-2, 99, brass)
		c.set(cx+2, 102, brass)
		c.line(cx-3, 104, cx+3, 104, bp.trim)
	}
	// Hazard chevron tab on the right chest and hanging oil-stained apron flap.
	for i := 0; i < 3; i++ {
		c.set(53+i, 71+i%2, brass)
		c.set(54+i, 72+i%2, bp.deep)
	}
	ap := dollBodyMask(c.w, c.h)
	dollBodyRectM(ap, c.w, c.h, 45, 84, 7, 9)
	dollBodyShape(c, ap, dollBodyPal{bp.shadow, bp.base, bp.deep, dollHeadInk, brass, bp.accent}, true, true)
	c.line(46, 88, 50, 88, bp.light)
	c.set(48, 91, brass)
}

func dollBodyGown(c *harborCanvas, bp dollBodyPal) {
	// Tiered bell skirt with a sweeping train on the left and scalloped lace hem.
	under := dollBodyMask(c.w, c.h)
	dollBodyLineM(under, c.w, c.h, 36, 80, 28, 110, 15)
	dollBodyLineM(under, c.w, c.h, 60, 80, 68, 110, 15)
	dollBodyRectM(under, c.w, c.h, 27, 105, 43, 8)
	dollBodyLineM(under, c.w, c.h, 29, 108, 20, 113, 5)
	dollBodyShape(c, under, dollBodyPal{bp.shadow, bp.base, bp.deep, dollHeadInk, bp.trim, bp.accent}, true, true)
	for x := 29; x <= 67; x += 4 {
		c.set(x, 112, bp.trim)
		c.set(x+1, 113, bp.accent)
		c.set(x+2, 112, bp.light)
	}
	// Fitted satin overskirt drapes into a rose-window point and embroidered folds.
	over := dollBodyMask(c.w, c.h)
	dollBodyLineM(over, c.w, c.h, 38, 79, 35, 94, 14)
	dollBodyLineM(over, c.w, c.h, 57, 79, 60, 94, 14)
	dollBodyLineM(over, c.w, c.h, 35, 93, 31, 104, 12)
	dollBodyLineM(over, c.w, c.h, 60, 93, 64, 104, 12)
	dollBodyRectM(over, c.w, c.h, 31, 100, 34, 6)
	dollBodyShape(c, over, dollBodyPal{bp.base, bp.light, bp.shadow, dollHeadInk, bp.trim, bp.accent}, true, true)
	for _, x := range []int{36, 43, 51, 58} {
		c.line(x, 84, x-2, 104, bp.shadow)
		c.line(x+1, 85, x-1, 101, bp.light)
	}
	c.line(42, 81, 36, 103, bp.trim)
	c.line(53, 81, 60, 103, bp.trim)
	// Scalloped lace repeats along the overskirt border with tiny pearl drops.
	for x := 33; x <= 63; x += 5 {
		c.line(x, 104, x+2, 106, bp.light)
		c.line(x+2, 106, x+4, 104, bp.light)
		c.set(x+2, 105, bp.accent)
		c.set(x+2, 107, bp.trim)
	}
	// Off-shoulder ruffles, pearl necklace, sweetheart neckline and corset boning.
	for side, cx := range []int{38, 58} {
		for i := 0; i < 4; i++ {
			c.disc(cx+side*i*2-3, 59+i%2, 2, bp.light)
			c.set(cx+side*i*2-3, 61, bp.shadow)
		}
	}
	for x := 43; x <= 53; x += 2 {
		c.set(x, 57+(x-43)/4, bp.trim)
		c.set(x, 58+(x-43)/4, dollHeadWhite)
	}
	c.line(43, 63, 47, 61, bp.light)
	c.line(53, 63, 49, 61, bp.light)
	c.rect(43, 63, 11, 9, bp.base)
	c.rect(44, 64, 9, 2, bp.light)
	c.line(47, 64, 47, 72, bp.trim)
	c.line(49, 64, 49, 72, bp.trim)
	c.line(43, 66, 49, 70, bp.accent)
	c.line(43, 68, 49, 72, bp.trim)
	c.line(53, 66, 49, 70, bp.accent)
	c.line(53, 68, 49, 72, bp.trim)
	c.rect(42, 73, 13, 3, bp.shadow)
	c.rect(42, 73, 13, 1, bp.trim)
	// Rose corsage, trailing ribbons and leaf fans at the waist.
	c.disc(42, 79, 2, bp.accent)
	c.set(41, 78, bp.light)
	c.set(43, 80, bp.deep)
	c.line(40, 80, 36, 86, bp.trim)
	c.line(43, 81, 46, 88, bp.accent)
	c.set(40, 80, bp.light)
	c.set(42, 80, bp.light)
	c.set(39, 81, bp.trim)
	c.set(44, 82, bp.trim)
	// Embroidered rose sprigs and hanging crystal drops break up the satin panels.
	for _, p := range [][2]int{{35, 93}, {38, 99}, {60, 93}, {56, 99}, {45, 95}} {
		c.set(p[0], p[1]-2, bp.trim)
		c.set(p[0]-1, p[1], bp.accent)
		c.set(p[0], p[1], bp.light)
		c.set(p[0]+1, p[1], bp.accent)
		c.set(p[0], p[1]+2, bp.trim)
	}
	c.line(25, 109, 27, 113, bp.trim)
	c.set(24, 110, bp.accent)
	c.set(26, 114, bp.light)
}

func dollBodyRanger(c *harborCanvas, bp dollBodyPal) {
	leather := dollBodyPal{
		bp.accent, dollHeadColor(0xC79258), bp.deep, dollHeadInk, bp.trim, bp.light,
	}
	// Split swallow-tail tunic hangs over both thighs with forest-leaf hem stitches.
	tails := dollBodyMask(c.w, c.h)
	dollBodyRectM(tails, c.w, c.h, 38, 80, 10, 12)
	dollBodyRectM(tails, c.w, c.h, 48, 80, 10, 12)
	dollBodyLineM(tails, c.w, c.h, 39, 90, 38, 98, 7)
	dollBodyLineM(tails, c.w, c.h, 57, 90, 58, 98, 7)
	dollBodyShape(c, tails, dollBodyPal{bp.shadow, bp.base, bp.deep, dollHeadInk, bp.trim, bp.accent}, true, true)
	c.line(47, 81, 47, 97, bp.deep)
	c.line(49, 81, 49, 97, bp.deep)
	for _, p := range [][2]int{{39, 94}, {57, 94}, {40, 89}, {56, 89}} {
		c.set(p[0], p[1], bp.trim)
		c.set(p[0]+1, p[1]-1, bp.light)
		c.set(p[0]-1, p[1]+1, bp.light)
	}
	// Diagonal leather bandolier, brass emblem and a pair of curved throwing knives.
	c.line(57, 59, 40, 76, leather.base)
	c.line(58, 60, 42, 76, leather.light)
	c.line(56, 59, 39, 75, bp.deep)
	c.rect(47, 66, 4, 4, bp.trim)
	c.rect(48, 67, 2, 2, bp.deep)
	c.set(48, 66, bp.accent)
	c.line(52, 63, 55, 66, bp.trim)
	c.line(44, 70, 40, 74, bp.trim)
	c.set(45, 69, dollHeadWhite)
	c.set(43, 71, dollHeadWhite)
	// Frogged leather belt, buckle, map case and bolt quiver at the right hip.
	c.rect(36, 76, 25, 4, bp.deep)
	c.rect(37, 77, 23, 2, leather.base)
	c.rect(46, 76, 5, 5, bp.trim)
	c.rect(47, 77, 3, 3, bp.deep)
	c.set(48, 78, bp.accent)
	c.rect(38, 79, 7, 8, leather.shadow)
	c.rect(39, 80, 5, 6, leather.base)
	c.line(40, 82, 43, 82, leather.light)
	c.set(41, 83, bp.trim)
	qh := dollBodyMask(c.w, c.h)
	dollBodyLineM(qh, c.w, c.h, 59, 78, 64, 92, 6)
	dollBodyShape(c, qh, leather, true, true)
	c.line(57, 79, 54, 78, bp.trim)
	c.line(59, 79, 55, 80, bp.trim)
	c.line(61, 82, 57, 82, bp.trim)
	c.set(62, 85, bp.accent)
	// Asymmetric leaf mantle sweeps over the left shoulder and trails to a liripipe.
	man := dollBodyMask(c.w, c.h)
	dollBodyLineM(man, c.w, c.h, 36, 58, 45, 63, 10)
	dollBodyLineM(man, c.w, c.h, 36, 61, 31, 82, 10)
	dollBodyLineM(man, c.w, c.h, 31, 82, 38, 87, 4)
	dollBodyShape(c, man, dollBodyPal{bp.shadow, bp.base, bp.deep, dollHeadInk, bp.trim, bp.accent}, true, true)
	c.line(34, 60, 41, 63, bp.trim)
	c.line(38, 65, 35, 76, bp.light)
	c.line(33, 78, 36, 85, bp.accent)
	// Leaf clasp fastens the mantle at the collarbone.
	c.disc(43, 62, 2, bp.trim)
	c.set(42, 61, bp.light)
	c.set(44, 63, bp.deep)
	c.line(45, 62, 48, 61, bp.light)
	c.line(45, 63, 48, 65, bp.accent)
	// Bracers and leg wraps use cross-stitch leather cord over every limb gap.
	for _, x := range []int{32, 63} {
		c.rect(x-2, 70, 5, 5, leather.shadow)
		c.line(x-2, 71, x+2, 73, bp.trim)
		c.line(x-2, 73, x+2, 71, leather.light)
	}
	for _, x := range []int{37, 59} {
		for y := 103; y <= 110; y += 3 {
			c.line(x-3, y, x+3, y+2, leather.base)
			c.line(x-3, y+1, x+3, y-1, bp.trim)
		}
	}
}
