package arcade

func dollBodyRightHand(pose, build int) (int, int) {
	off := []int{0, -2, 1}[dollHeadIndex(build, 3)]
	switch pose {
	case 1:
		return 73 + off, 49
	case 2:
		return 59 + off, 83
	case 3:
		return 74 + off, 59
	case 4:
		return 53, 79
	default:
		return 63 + off, 89
	}
}

func dollBodyProps(c *harborCanvas, d dollSpec, bp dollBodyPal, skin dollHeadPal, hx, hy int) {
	switch d.Prop {
	case 1:
		dollBodyLantern(c, bp, hx, hy)
	case 2:
		dollBodyBouquet(c, d, bp, hx, hy)
	case 3:
		dollBodyStaff(c, bp, skin, hx, hy)
	case 4:
		dollBodySword(c, bp, hx, hy)
	case 5:
		dollBodyEnvelope(c, bp, hx, hy)
	}
}

func dollBodyLantern(c *harborCanvas, bp dollBodyPal, hx, hy int) {
	cx := hx + 3
	if cx < 66 {
		cx = hx + 7
	}
	cx = min(84, max(22, cx))
	top := hy + 6
	if top > 107 {
		top = 103
	}
	ink := dollBodyInk
	warm, glow, bright := dollHeadColor(0xF2B84B), dollHeadColor(0xFFE7A3), dollHeadColor(0xFFF8DE)
	// Hand loop and linked rings.
	c.line(hx, hy, hx+1, hy+3, ink)
	c.line(hx+1, hy+3, cx-3, top-2, ink)
	c.line(hx-1, hy+2, cx-4, top-2, bp.trim)
	c.disc(cx-3, top-2, 2, bp.trim)
	c.set(cx-3, top-2, bp.accent)
	c.rect(cx-7, top-1, 15, 3, ink)
	c.rect(cx-6, top, 13, 1, bp.trim)
	c.set(cx, top-3, bp.accent)
	// Glass chamber with three-tone flame and cross lattice.
	c.rect(cx-6, top+2, 13, 14, ink)
	c.rect(cx-5, top+3, 11, 12, warm)
	c.rect(cx-4, top+4, 9, 10, glow)
	c.rect(cx-2, top+6, 5, 7, bright)
	c.rect(cx, top+5, 2, 9, bright)
	c.set(cx, top+4, glow)
	c.set(cx-1, top+8, warm)
	c.set(cx+1, top+9, warm)
	for y := top + 5; y < top+15; y += 4 {
		c.rect(cx-5, y, 11, 1, bp.trim)
	}
	c.line(cx-4, top+4, cx+4, top+14, bp.trim)
	c.line(cx+4, top+4, cx-4, top+14, bp.trim)
	c.rect(cx-6, top+16, 13, 3, ink)
	c.rect(cx-5, top+17, 11, 1, bp.trim)
	c.set(cx-4, top+18, bp.accent)
	c.set(cx+4, top+18, bp.accent)
	// Tiny hanging tassel and drifting warm glints.
	c.line(cx, top+19, cx, top+23, bp.accent)
	c.set(cx-1, top+22, bp.trim)
	c.set(cx+1, top+23, bp.trim)
	c.set(cx-9, top+5, glow)
	c.set(cx+8, top+10, warm)
	c.set(cx+7, top-5, glow)
	c.set(cx-8, top+18, warm)
	c.set(cx-9, top+4, bright)
}

func dollBodyBouquet(c *harborCanvas, d dollSpec, bp dollBodyPal, hx, hy int) {
	ink := dollBodyInk
	rose := dollHeadColor(0xDD6782)
	pink := dollHeadColor(0xF5A4B4)
	cream := dollHeadWhite
	leaf := dollHeadColor(0x4E9A78)
	leafHi := dollHeadColor(0x86CAA0)
	stem := dollHeadColor(0x4A744F)
	cx := hx
	if cx > 72 {
		cx = min(83, hx+8)
	} else if cx > 66 {
		cx = min(83, hx+12)
	}
	// Stems emerge from the grip and fan into a compact fan-shaped nosegay.
	for _, dx := range []int{-8, -5, -2, 2, 5, 8} {
		c.line(hx, hy+4, cx+dx, hy-5, ink)
	}
	for _, dx := range []int{-8, -5, -2, 2, 5, 8} {
		c.line(hx, hy+3, cx+dx, hy-5, stem)
	}
	// Leaves sit as paired pointed silhouettes around the blossoms.
	for _, p := range [][2]int{{-10, -2}, {10, -1}, {-6, 1}, {7, 2}, {-1, -8}} {
		x, y := cx+p[0], hy+p[1]
		c.rect(x-2, y, 5, 3, ink)
		c.line(x-2, y+1, x+2, y+1, leaf)
		c.set(x-1, y, leafHi)
		c.set(x+1, y+2, leaf)
	}
	// Five blossoms use dye-coordinated petals with ink separators and bright hearts.
	flowers := [][2]int{{-7, -4}, {0, -7}, {7, -4}, {-3, 0}, {4, 1}}
	for i, p := range flowers {
		x, y := cx+p[0], hy+p[1]
		pet, hi := rose, pink
		if i == 1 {
			pet, hi = cream, bp.light
		} else if i == 3 {
			pet, hi = bp.accent, bp.trim
		} else if i == 4 {
			pet, hi = bp.light, cream
		}
		c.disc(x, y, 3, ink)
		c.set(x, y-2, pet)
		c.set(x-2, y, pet)
		c.set(x+2, y, pet)
		c.set(x, y+2, pet)
		c.set(x-1, y-1, hi)
		c.set(x+1, y-1, hi)
		c.set(x-1, y+1, pet)
		c.set(x+1, y+1, pet)
		c.set(x, y, dollHeadColor(0xFFE39A))
		c.set(x, y-1, dollHeadColor(0xFFF2BC))
	}
	// Wrapped paper cone crosses between the hand and stems, tied with a bow.
	wrap := dollBodyMask(c.w, c.h)
	dollBodyLineM(wrap, c.w, c.h, hx, hy+3, hx-6, hy+13, 7)
	dollBodyLineM(wrap, c.w, c.h, hx, hy+3, hx+6, hy+13, 7)
	dollBodyShape(c, wrap, dollBodyPal{cream, dollHeadWhite, bp.light, ink, bp.trim, bp.accent}, true, true)
	c.line(hx, hy+4, hx, hy+12, bp.shadow)
	c.line(hx-5, hy+11, hx-1, hy+9, bp.trim)
	c.line(hx+5, hy+11, hx+1, hy+9, bp.trim)
	c.disc(hx, hy+8, 2, bp.trim)
	c.set(hx, hy+8, bp.accent)
	c.set(hx-1, hy+7, bp.trim)
	c.set(hx+1, hy+9, bp.trim)
	c.line(hx-1, hy+10, hx-4, hy+16, bp.accent)
	c.line(hx+1, hy+10, hx+4, hy+16, bp.trim)
	// Restore two fingertip pixels so the grip reads over the wrapping.
	c.set(hx-1, hy+1, bp.light)
	c.set(hx+1, hy+2, bp.shadow)
	_ = d
}

func dollBodyStaff(c *harborCanvas, bp dollBodyPal, skin dollHeadPal, hx, hy int) {
	ink := dollBodyInk
	baseX := max(14, min(78, hx-5))
	topX := min(88, max(74, hx+11))
	topY := 43
	if hy < 60 {
		topY = 35
	}
	wood := dollHeadColor(0x8E6246)
	woodHi := dollHeadColor(0xD7A56F)
	gold, paleGold := bp.trim, bp.accent
	crystal, crystalHi := dollHeadColor(0x5CC6CC), dollHeadColor(0xCBFAF1)
	// Ink silhouette first, then warm wood, spiral grain and a single pink rim.
	sm := dollBodyMask(c.w, c.h)
	dollBodyLineM(sm, c.w, c.h, baseX, 121, hx, hy, 5)
	dollBodyLineM(sm, c.w, c.h, hx, hy, topX, topY, 5)
	dollBodyShape(c, sm, dollBodyPal{wood, woodHi, bp.deep, ink, gold, paleGold}, true, true)
	for i := 0; i < 5; i++ {
		x := baseX + (hx-baseX)*i/4
		c.set(x, 116-i*5, paleGold)
		c.set(x+1, 112-i*5, woodHi)
	}
	c.rect(baseX-2, 119, 5, 2, ink)
	c.rect(baseX-1, 119, 3, 1, gold)
	// Crescent cradle and radiant star crystal.
	c.disc(topX, topY-4, 7, ink)
	c.disc(topX, topY-4, 5, gold)
	c.disc(topX+1, topY-5, 4, ink)
	c.disc(topX+1, topY-5, 3, gold)
	c.set(topX-3, topY-6, paleGold)
	c.set(topX-4, topY-3, paleGold)
	for _, d := range [][2]int{{0, -10}, {0, -8}, {-2, -6}, {0, -6}, {2, -6}, {0, -4}, {0, -2}} {
		c.set(topX+d[0], topY-d[1], crystal)
	}
	c.set(topX, topY-6, crystalHi)
	c.set(topX-1, topY-5, crystalHi)
	c.set(topX+1, topY-3, crystal)
	c.set(topX, topY-4, dollHeadWhite)
	c.set(topX-7, topY-9, crystalHi)
	c.set(topX+7, topY+2, crystal)
	c.set(topX+8, topY-11, paleGold)
	c.line(topX-3, topY+5, topX+3, topY+5, bp.trim)
	c.set(topX, topY+6, gold)
	// Fingers remain visibly curled around the shaft at the hand anchor.
	c.rect(hx-2, hy-2, 4, 4, ink)
	c.rect(hx-1, hy-1, 3, 2, skin.base)
	c.set(hx-1, hy-2, skin.light)
	c.set(hx+1, hy+1, skin.shadow)
}

func dollBodySword(c *harborCanvas, bp dollBodyPal, hx, hy int) {
	ink := dollBodyInk
	endX := min(85, hx+19)
	endY := max(57, hy-27)
	if hy < 65 {
		endY = max(34, hy-13)
	}
	steel, edge, shade := dollHeadColor(0x99A4BC), dollHeadColor(0xF3F0E4), dollHeadColor(0x59617E)
	cx, cy := hx-4, hy+6
	// Pommel and wrapped grip sit below the crossguard.
	grip, gm := dollBodyMask(c.w, c.h), dollBodyMask(c.w, c.h)
	dollBodyLineM(grip, c.w, c.h, hx, hy, cx, cy, 4)
	dollBodyShape(c, grip, dollBodyPal{bp.deep, bp.shadow, dollHeadColor(0x17162A), ink, bp.trim, bp.accent}, true, true)
	for i := 0; i < 4; i++ {
		x := hx - i
		c.set(x, hy+i+1, bp.trim)
		c.set(x-1, hy+i+1, bp.shadow)
	}
	dollBodyEllipseM(gm, c.w, c.h, cx, cy+1, 3, 3)
	dollBodyShape(c, gm, dollBodyPal{bp.trim, bp.accent, bp.base, ink, bp.accent, dollHeadWhite}, true, true)
	// Broad blade with bright bevel, dark fuller and clipped point.
	bm := dollBodyMask(c.w, c.h)
	dollBodyLineM(bm, c.w, c.h, hx, hy, endX-2, endY+2, 6)
	dollBodyLineM(bm, c.w, c.h, endX-2, endY+2, endX, endY, 4)
	dollBodyShape(c, bm, dollBodyPal{steel, edge, shade, ink, bp.trim, bp.accent}, true, true)
	c.line(hx+1, hy-1, endX-1, endY+2, shade)
	c.line(hx+2, hy-2, endX-1, endY+1, edge)
	c.line(hx+4, hy-5, endX-2, endY+1, shade)
	c.set(hx+2, hy-1, dollHeadWhite)
	c.set(endX-2, endY+3, bp.trim)
	// Crossguard wings and center jewel.
	gm2 := dollBodyMask(c.w, c.h)
	dollBodyLineM(gm2, c.w, c.h, hx-6, hy+2, hx+6, hy-2, 4)
	dollBodyShape(c, gm2, dollBodyPal{bp.trim, bp.accent, bp.base, ink, bp.accent, dollHeadWhite}, true, true)
	c.set(hx, hy, bp.trim)
	c.set(hx+1, hy-1, bp.accent)
	c.set(hx, hy-1, dollHeadWhite)
	// Tiny glints keep the blade readable against the dye palette.
	c.set(endX-4, endY-2, dollHeadWhite)
	c.set(endX-5, endY-3, edge)
	c.set(endX+2, endY-1, edge)
	c.set(endX+3, endY-2, dollHeadWhite)
}

func dollBodyEnvelope(c *harborCanvas, bp dollBodyPal, hx, hy int) {
	ink := dollBodyInk
	ex := max(17, min(82, hx-2))
	ey := max(56, min(104, hy-6))
	paper, paperHi, paperShade := dollHeadColor(0xF7EBDD), dollHeadColor(0xFFF9EC), dollHeadColor(0xC8B7B9)
	c.rect(ex-1, ey-1, 15, 12, ink)
	c.rect(ex, ey, 13, 10, paper)
	c.rect(ex+1, ey+1, 11, 1, paperHi)
	c.rect(ex+1, ey+8, 11, 1, paperShade)
	// Open flap, triangular crease, letter peeking above and decorative stamp.
	c.line(ex, ey, ex+6, ey+5, paperShade)
	c.line(ex+12, ey, ex+6, ey+5, paperShade)
	c.line(ex+1, ey+1, ex+6, ey+5, bp.trim)
	c.line(ex+11, ey+1, ex+7, ey+5, bp.trim)
	c.rect(ex+3, ey-2, 7, 4, ink)
	c.rect(ex+4, ey-1, 5, 2, paperHi)
	c.set(ex+5, ey-1, bp.trim)
	c.set(ex+7, ey, bp.light)
	c.line(ex+2, ey+7, ex+6, ey+9, paperShade)
	c.line(ex+7, ey+7, ex+11, ey+7, paperShade)
	c.rect(ex+9, ey+2, 3, 3, bp.base)
	c.set(ex+10, ey+2, bp.light)
	c.set(ex+10, ey+3, bp.accent)
	c.set(ex+10, ey+4, bp.deep)
	// Rose wax seal with embossed star.
	seal, sealHi := dollHeadColor(0xB43D55), dollHeadColor(0xF07888)
	c.disc(ex+6, ey+5, 3, ink)
	c.disc(ex+6, ey+5, 2, seal)
	c.set(ex+5, ey+4, sealHi)
	c.set(ex+6, ey+5, bp.accent)
	c.set(ex+7, ey+6, bp.deep)
	// Grip highlights sit on top of the envelope edge.
	c.set(hx-1, hy-1, paperHi)
	c.set(hx, hy-1, paperHi)
	c.set(hx, hy+1, paperShade)
}
