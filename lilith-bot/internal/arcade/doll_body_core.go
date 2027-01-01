package arcade

func dollBodyRace(c *harborCanvas, d dollSpec, bp dollBodyPal, skin dollHeadPal, build int) {
	switch d.Race {
	case 1: // Cat spirit: ribboned tail arcs behind the left hip.
		m := dollBodyMask(c.w, c.h)
		dollBodyLineM(m, c.w, c.h, 38, 83, 29, 89, 5)
		dollBodyLineM(m, c.w, c.h, 29, 89, 23, 86, 5)
		dollBodyLineM(m, c.w, c.h, 23, 86, 21, 79, 4)
		dollBodyLineM(m, c.w, c.h, 21, 79, 24, 74, 3)
		tp := dollBodyPal{
			dollHeadColor(0xD6A078), dollHeadColor(0xF2C9A3), dollHeadColor(0x9B6A58),
			dollHeadInk, bp.trim, bp.accent,
		}
		if d.Color == 1 || d.Color == 9 {
			tp = dollBodyPal{dollHeadColor(0xC8BED9), dollHeadColor(0xF3ECF7), dollHeadColor(0x80759B), dollHeadInk, bp.trim, bp.accent}
		}
		dollBodyShape(c, m, tp, true, false)
		c.rect(20, 82, 4, 2, bp.trim)
		c.set(23, 81, bp.accent)
		c.set(25, 74, tp.base)
		c.set(25, 75, tp.shadow)
	case 2: // Moon rabbit: round powder-puff tail.
		m := dollBodyMask(c.w, c.h)
		dollBodyEllipseM(m, c.w, c.h, 31, 83, 5, 5)
		tp := dollBodyPal{dollHeadWhite, dollHeadColor(0xFFF8EE), dollHeadColor(0xD8D0E1), dollHeadInk, bp.trim, bp.accent}
		dollBodyShape(c, m, tp, true, false)
		c.set(30, 81, dollHeadRim)
		c.set(29, 83, dollHeadWhite)
		c.set(32, 86, tp.shadow)
	case 4: // Sea folk: split fin train and scale accents.
		m := dollBodyMask(c.w, c.h)
		dollBodyLineM(m, c.w, c.h, 38, 86, 28, 91, 4)
		dollBodyLineM(m, c.w, c.h, 28, 91, 23, 97, 3)
		dollBodyLineM(m, c.w, c.h, 28, 91, 25, 88, 3)
		dollBodyLineM(m, c.w, c.h, 24, 95, 20, 93, 2)
		p := dollBodyPal{bp.shadow, bp.light, bp.deep, dollHeadInk, bp.trim, bp.light}
		dollBodyShape(c, m, p, true, false)
		c.line(29, 90, 24, 94, bp.trim)
		c.line(30, 91, 26, 95, bp.light)
	case 5: // Dragon kin: thick spined tail with gilded ridge.
		m := dollBodyMask(c.w, c.h)
		dollBodyLineM(m, c.w, c.h, 38, 84, 27, 95, 8)
		dollBodyLineM(m, c.w, c.h, 27, 95, 17, 93, 8)
		dollBodyLineM(m, c.w, c.h, 17, 93, 13, 84, 6)
		dollBodyLineM(m, c.w, c.h, 13, 84, 17, 78, 3)
		p := dollBodyPal{bp.base, bp.light, bp.shadow, dollHeadInk, bp.trim, bp.accent}
		dollBodyShape(c, m, p, true, true)
		for i := 0; i < 6; i++ {
			x := 35 - i*4
			y := 89 + i*2
			c.set(x, y, bp.trim)
			c.set(x-1, y-1, bp.accent)
			c.set(x+1, y+2, bp.deep)
		}
		c.line(14, 86, 17, 81, bp.trim)
	}
	_ = skin
	_ = build
}

func dollBodyLegs(c *harborCanvas, d dollSpec, bp dollBodyPal, skin dollHeadPal, build int) {
	// Three builds change the stance width while the boot soles stay on y=120.
	spread := []int{0, -1, 1}[dollHeadIndex(build, 3)]
	thick := []int{8, 6, 10}[dollHeadIndex(build, 3)]
	lm, rm := dollBodyMask(c.w, c.h), dollBodyMask(c.w, c.h)
	lc, rc := 41-spread, 55+spread
	dollBodyLineM(lm, c.w, c.h, lc, 84, lc-2, 100, thick)
	dollBodyLineM(lm, c.w, c.h, lc-2, 100, lc-3, 117, thick-1)
	dollBodyLineM(rm, c.w, c.h, rc, 84, rc+2, 100, thick)
	dollBodyLineM(rm, c.w, c.h, rc+2, 100, rc+3, 117, thick-1)
	cloth := dollBodyPal{bp.shadow, bp.light, bp.deep, dollHeadInk, bp.trim, bp.accent}
	if d.Outfit == 3 {
		cloth = dollBodyPal{bp.light, dollHeadColor(0xF8E9D6), bp.base, dollHeadInk, bp.trim, bp.accent}
	}
	dollBodyShape(c, lm, cloth, true, true)
	dollBodyShape(c, rm, cloth, true, true)
	// Boots have a raised toe, heel shadow, sole ink and a bright metal buckle.
	for side, cx := range []int{lc - 3, rc + 3} {
		bm := dollBodyMask(c.w, c.h)
		dollBodyRectM(bm, c.w, c.h, cx-3-side, 111, 7+side, 8)
		dollBodyEllipseM(bm, c.w, c.h, cx+side, 117, 6+side, 3)
		if d.Outfit == 4 {
			dollBodyRectM(bm, c.w, c.h, cx-4, 114, 9, 6)
		}
		ep := dollBodyPal{bp.deep, bp.base, dollHeadColor(0x17162A), dollHeadInk, bp.trim, bp.accent}
		dollBodyShape(c, bm, ep, true, true)
		c.rect(cx-2, 117, 5, 1, bp.trim)
		c.set(cx-1, 117, bp.accent)
		c.set(cx+3, 113, bp.base)
		c.set(cx-3, 114, bp.base)
		c.rect(cx-2, 115, 5, 1, bp.shadow)
	}
	// A skin gap above the boots keeps hose, greave and ankle silhouettes readable.
	if d.Outfit == 3 {
		dollBodyRectM(lm, c.w, c.h, lc-2, 104, 3, 3)
		dollBodyRectM(rm, c.w, c.h, rc+2, 104, 3, 3)
	}
	_ = skin
}

func dollBodyTorsoMask(c *harborCanvas, build int) []bool {
	build = dollHeadIndex(build, 3)
	topHalf := []int{11, 9, 13}[build]
	waistHalf := []int{9, 7, 10}[build]
	hipHalf := []int{11, 9, 12}[build]
	m := dollBodyMask(c.w, c.h)
	for y := 55; y <= 86; y++ {
		half := topHalf
		if y <= 64 {
			half = topHalf - (topHalf-waistHalf)*(y-55)/9
		} else if y <= 77 {
			half = waistHalf
		} else {
			half = waistHalf + (hipHalf-waistHalf)*(y-77)/9
		}
		dollBodyRectM(m, c.w, c.h, 48-half, y, half*2, 1)
	}
	return m
}

func dollBodyTorso(c *harborCanvas, d dollSpec, bp dollBodyPal, skin dollHeadPal, build int) {
	m := dollBodyTorsoMask(c, build)
	p := dollBodyPal{bp.base, bp.light, bp.shadow, dollHeadInk, bp.trim, bp.accent}
	dollBodyShape(c, m, p, true, true)
	// Neck is deliberately last so the head's front edge sits cleanly on y49..50.
	nm := dollBodyMask(c.w, c.h)
	dollBodyRectM(nm, c.w, c.h, 43, 49, 10, 8)
	dollBodyShape(c, nm, dollBodySkinPal(skin), true, true)
	c.rect(43, 54, 10, 1, dollHeadInk)
	c.rect(44, 55, 8, 2, skin.base)
	// Waist seam and directional fold anchor the JRPG silhouette.
	c.line(39, 77, 57, 77, bp.deep)
	c.line(39, 78, 55, 78, bp.shadow)
	c.set(41, 61, bp.light)
	c.set(42, 64, bp.light)
	c.set(54, 67, bp.shadow)
	_ = build
}

func dollBodySleeves(c *harborCanvas, d dollSpec, bp dollBodyPal, skin dollHeadPal, build int) {
	off := []int{0, -2, 1}[dollHeadIndex(build, 3)]
	paths := [][2][4]int{
		{{36 - off, 58, 31 - off, 76}, {36 - off, 77, 31 - off, 88}},
		{{59 + off, 58, 65 + off, 76}, {65 + off, 77, 63 + off, 88}},
	}
	switch d.Pose {
	case 1: // wave with the right hand clear of the face
		paths[1] = [2][4]int{{59 + off, 59, 66 + off, 65}, {66 + off, 65, 72 + off, 51}}
	case 2: // hands on hips
		paths = [][2][4]int{
			{{36 - off, 59, 27 - off, 71}, {27 - off, 71, 36 - off, 82}},
			{{59 + off, 59, 68 + off, 71}, {68 + off, 71, 60 + off, 82}},
		}
	case 3: // present object
		paths[1] = [2][4]int{{59 + off, 59, 65 + off, 68}, {65 + off, 68, 73 + off, 61}}
	case 4: // formal bow, wrists meet below the waist
		paths = [][2][4]int{
			{{36 - off, 59, 29 - off, 72}, {29 - off, 72, 46, 76}},
			{{59 + off, 59, 67 + off, 71}, {67 + off, 71, 54, 78}},
		}
	}
	for i, path := range paths {
		m := dollBodyMask(c.w, c.h)
		dollBodyLineM(m, c.w, c.h, path[0][0], path[0][1], path[0][2], path[0][3], 8)
		dollBodyLineM(m, c.w, c.h, path[1][0], path[1][1], path[1][2], path[1][3], 7)
		p := dollBodyPal{bp.base, bp.light, bp.shadow, dollHeadInk, bp.trim, bp.accent}
		if d.Outfit == 3 {
			p = dollBodyPal{bp.light, dollHeadColor(0xFFF0DC), bp.base, dollHeadInk, bp.trim, bp.accent}
		} else if d.Outfit == 4 || d.Outfit == 6 {
			p.base, p.light = bp.shadow, bp.base
		} else if d.Outfit == 2 {
			p.base = bp.shadow
		}
		dollBodyShape(c, m, p, i == 0, i == 1)
		// Cuffs preserve sleeve volume and make hand anchor pixels obvious.
		x1, y1 := path[1][2], path[1][3]
		c.rect(x1-3, y1-1, 6, 3, bp.trim)
		c.rect(x1-2, y1, 4, 1, bp.accent)
		c.set(x1-3, y1+2, dollHeadInk)
		c.set(x1+2, y1+2, dollHeadInk)
	}
	_ = skin
}

func dollBodyHands(c *harborCanvas, d dollSpec, bp dollBodyPal, skin dollHeadPal, build int) {
	off := []int{0, -2, 1}[dollHeadIndex(build, 3)]
	hands := [2][2]int{{31 - off, 89}, {63 + off, 89}}
	switch d.Pose {
	case 1:
		hands[1] = [2]int{73 + off, 49}
	case 2:
		hands = [2][2]int{{37 - off, 83}, {59 + off, 83}}
	case 3:
		hands[1] = [2]int{74 + off, 59}
	case 4:
		hands = [2][2]int{{47, 77}, {53, 79}}
	}
	for i, h := range hands {
		rx, ry := 3, 3
		if d.Pose == 3 && i == 1 {
			rx = 3
		}
		m := dollBodyMask(c.w, c.h)
		dollBodyEllipseM(m, c.w, c.h, h[0], h[1], rx, ry)
		dollBodyLineM(m, c.w, c.h, h[0], h[1]-2, h[0]+1, h[1]-4, 2)
		dollBodyShape(c, m, dollBodySkinPal(skin), i == 0, i == 1)
		c.set(h[0]-1, h[1]-1, skin.light)
		c.set(h[0]+1, h[1]+1, skin.shadow)
		if d.Pose == 1 && i == 1 {
			// Open waving palm and four short fingers.
			c.set(h[0]-2, h[1]-4, dollHeadInk)
			c.set(h[0], h[1]-5, dollHeadInk)
			c.set(h[0]+2, h[1]-4, dollHeadInk)
			c.set(h[0]+2, h[1]-2, skin.light)
		}
	}
}

func dollBodyProp(c *harborCanvas, d dollSpec, bp dollBodyPal, skin dollHeadPal, build int) {
	if d.Prop == 0 {
		return
	}
	hx, hy := dollBodyRightHand(d.Pose, build)
	dollBodyProps(c, d, bp, skin, hx, hy)
}

func dollBodyOutfit(c *harborCanvas, d dollSpec, bp dollBodyPal, skin dollHeadPal, build int) {
	if dollBodyOutfitA(c, d, bp) || dollBodyOutfitB(c, d, bp) {
		return
	}
	_ = skin
	_ = build
}
