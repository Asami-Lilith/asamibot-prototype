package arcade

import (
	"fmt"
	"strings"
)

type harborPoint struct{ x, y int }

func harborRenderRouteMap(p harborPlayer, s harborState) []byte {
	t := harborTheme(p.Theme)
	c := newHarborCanvas(450, 320, t.ink)
	minimal := strings.Contains(p.Theme, "极简")
	detailed := strings.Contains(p.Theme, "详细")
	_, _, glowHex, night := harborPhase(p.Step)

	// Outer chart cover and header strip.
	c.frame(6, 6, 438, 308, 2, t.deep)
	c.frame(10, 10, 430, 300, 1, colorAlpha(t.foam, 90))
	c.rect(12, 12, 426, 23, t.ink)
	c.text(18, 17, "MIST HARBOR", 2, t.paper)
	c.text(134, 18, "ROUTE CHART", 1, t.accent)
	c.text(310, 18, fmt.Sprintf("SHEET 01 / %04X", uint16(p.Seed)), 1, t.muted)
	c.rect(12, 35, 426, 2, t.accent)

	// Chart sea field: a broad chart surface distinct from the passport scene.
	mapTop := harborMix(t.sea, t.night, 0.42)
	mapBot := harborMix(t.sea2, t.night, 0.28)
	if minimal {
		mapTop = harborMix(t.paper, t.sea2, 0.34)
		mapBot = harborMix(t.paper, t.sea, 0.12)
	} else if !night {
		mapTop = harborMix(t.sea, t.paper, 0.18)
		mapBot = harborMix(t.sea2, t.foam, 0.12)
	}
	for y := 38; y < 266; y++ {
		f := float64(y-38) / 228.0
		band := int(f * 11)
		row := harborMix(mapTop, mapBot, float64(band)/10.0)
		c.rect(12, y, 426, 1, row)
		if band > 0 && band < 11 && y%2 == band%2 && !minimal {
			prev := harborMix(mapTop, mapBot, float64(band-1)/10.0)
			c.dithered(12, y, 426, 1, prev, band%2)
		}
	}

	// Latitude / longitude chart grid and border ticks.
	grid := colorAlpha(t.foam, 54)
	if minimal {
		grid = colorAlpha(t.deep, 36)
	}
	for x := 34; x < 436; x += 46 {
		c.rect(x, 39, 1, 226, grid)
		c.rect(x, 37, 1, 2, t.accent)
		c.rect(x, 265, 1, 2, t.accent)
	}
	for y := 57; y < 264; y += 34 {
		c.rect(13, y, 424, 1, grid)
		c.rect(11, y, 2, 1, t.accent)
		c.rect(437, y, 2, 1, t.accent)
	}
	if !minimal {
		for y := 50; y < 264; y += 18 {
			for x := 22; x < 438; x += 30 {
				if (x+y+harborSeedByte(p.Seed, uint16(x+y)))%3 == 0 {
					c.set(x, y, colorAlpha(t.foam, 62))
				}
			}
		}
		c.waveRow(118, 1, 1, colorAlpha(t.foam, 62))
		c.waveRow(202, 3, 1, colorAlpha(t.foam, 55))
	}

	// Coastal land masses and named island contours.
	land := harborMix(t.warm, t.paper2, 0.56)
	coast := harborShade(t.deep, 0.95)
	if minimal {
		land = harborMix(t.paper2, t.paper, 0.55)
		coast = t.muted
	}
	c.disc(46, 245, 64, coast)
	c.rect(12, 245, 86, 28, coast)
	c.disc(42, 241, 59, land)
	c.rect(12, 241, 78, 28, land)
	c.disc(419, 126, 44, coast)
	c.rect(407, 126, 36, 144, coast)
	c.disc(423, 122, 40, land)
	c.rect(413, 122, 30, 148, land)
	islands := []struct {
		x, y, r, h int
	}{
		{138, 118, 19, 9}, {198, 209, 13, 6}, {301, 126, 16, 7}, {346, 204, 14, 6},
	}
	for i, isl := range islands {
		jx := (harborSeedByte(p.Seed, uint16(i+3))%9 - 4)
		jy := (harborSeedByte(p.Seed, uint16(i+11))%7 - 3)
		ix, iy := isl.x+jx, isl.y+jy
		if !minimal {
			c.disc(ix+1, iy+2, isl.r, coast)
			c.disc(ix, iy, isl.r-2, land)
			c.rect(ix-isl.r+3, iy, 2*isl.r-6, isl.h, land)
			for k := 0; k < 5; k++ {
				c.set(ix-isl.r+4+k*6, iy+isl.h-2, colorAlpha(t.deep, 100))
			}
		} else {
			c.disc(ix, iy, isl.r-5, harborMix(t.paper2, t.accent2, 0.2))
		}
	}

	// Tiny coastal settlements and shore lamps.
	if !minimal {
		for i := 0; i < 9; i++ {
			hx := 18 + i*8
			hh := 5 + harborSeedByte(p.Seed, uint16(i+30))%7
			c.rect(hx, 248-hh, 6, hh, harborShade(t.warm, 0.75))
			c.rect(hx+1, 247-hh, 4, 2, t.accent2)
		}
	}
	for i := 0; i < 6; i++ {
		lx, ly := 24+i*15, 224-(i%2)*4
		lit := i < s.Light
		lc := t.muted
		if lit {
			lc = t.glow
			c.disc(lx, ly-5, 3, colorAlpha(t.glow, 45))
		}
		c.rect(lx, ly-4, 1, 8, t.deep)
		c.rect(lx-1, ly-5, 4, 3, lc)
	}

	// Lighthouse on the eastern cliff, with beam directed across the route.
	lx, ly := 417, 78
	c.rect(lx-1, ly, 10, 62, harborShade(t.ink, 0.9))
	c.rect(lx+1, ly, 6, 21, t.foam)
	c.rect(lx, ly+21, 8, 18, t.accent2)
	c.rect(lx+2, ly+39, 4, 17, t.foam)
	c.rect(lx-4, ly-4, 16, 5, t.ink)
	c.frame(lx-3, ly-14, 14, 10, 1, t.ink)
	if s.Light > 0 {
		c.rect(lx, ly-12, 8, 6, t.glow)
		c.ring(lx+4, ly-9, 8, 1, colorAlpha(t.glow, 130))
		harborBeam(c, lx-3, ly-9, 132, 15, t.glow)
	} else {
		c.rect(lx, ly-12, 8, 6, t.accent2)
	}
	c.rect(lx-3, ly-18, 14, 4, t.accent)

	// Relay masts with optional signal arcs.
	if !minimal || detailed {
		for i := 0; i < 2; i++ {
			rx, ry := 166+i*162, 152-i*13
			c.rect(rx-3, ry-20, 7, 2, t.ink)
			c.rect(rx-1, ry-18, 3, 24, t.ink)
			c.line(rx-5, ry-12, rx, ry-2, t.ink)
			c.line(rx+5, ry-12, rx, ry-2, t.ink)
			if s.Relay > i {
				c.rect(rx-1, ry-21, 3, 3, t.accent2)
				c.ring(rx, ry-22, 6, 1, colorAlpha(t.accent2, 155))
				c.ring(rx, ry-22, 10, 1, colorAlpha(t.accent2, 100))
			}
		}
	}

	// Seven dynamic route nodes in a two-sweep crossing.
	stops := []harborPoint{{55, 218}, {108, 171}, {164, 116}, {222, 166}, {277, 108}, {330, 156}, {380, 82}}
	routeBase := colorAlpha(t.paper, 190)
	routeDone := t.accent
	if minimal {
		routeBase = colorAlpha(t.deep, 145)
		routeDone = t.accent
	}
	for i := 0; i < 6; i++ {
		a, b := stops[i], stops[i+1]
		if i < p.Step {
			c.line(a.x, a.y, b.x, b.y, routeDone)
			c.line(a.x, a.y+1, b.x, b.y+1, routeDone)
			c.line(a.x, a.y-1, b.x, b.y-1, colorAlpha(routeDone, 150))
		} else {
			c.dashed(a.x, a.y, b.x, b.y, 4, 3, routeBase)
			c.dashed(a.x, a.y+1, b.x, b.y+1, 4, 3, colorAlpha(routeBase, 80))
		}
	}
	for i := 0; i < 5; i++ {
		a, b := stops[i], stops[i+1]
		mx, my := (a.x+b.x)/2, (a.y+b.y)/2
		dx, dy := harborDirection(b.x-a.x, b.y-a.y)
		ac := colorAlpha(t.accent, 150)
		if i >= p.Step {
			ac = routeBase
		}
		c.line(mx-dx*3-dy*2, my-dy*3-dx*2, mx, my, ac)
		c.line(mx-dx*3+dy*2, my-dy*3+dx*2, mx, my, ac)
	}

	names := []string{"PORT", "LOCK", "TIDE", "FOG", "REEF", "RELAY", "HOME"}
	for i, pt := range stops {
		if i < p.Step {
			c.disc(pt.x, pt.y, 9, t.ink)
			c.disc(pt.x, pt.y, 8, t.accent)
			c.ring(pt.x, pt.y, 10, 1, colorAlpha(t.paper, 180))
			c.line(pt.x-4, pt.y, pt.x-1, pt.y+3, t.ink)
			c.line(pt.x-1, pt.y+3, pt.x+5, pt.y-4, t.ink)
		} else if i == p.Step {
			c.disc(pt.x, pt.y, 12, colorAlpha(t.glow, 42))
			c.disc(pt.x, pt.y, 10, t.ink)
			c.ring(pt.x, pt.y, 10, 2, t.accent2)
			c.disc(pt.x, pt.y, 5, t.glow)
			c.rect(pt.x-2, pt.y-1, 4, 3, t.ink)
		} else {
			c.disc(pt.x, pt.y, 9, t.paper)
			c.ring(pt.x, pt.y, 9, 1, t.deep)
			c.disc(pt.x, pt.y, 3, t.paper2)
		}
		numColor := t.paper
		if i >= p.Step {
			numColor = t.deep
		}
		c.textCenter(pt.x, pt.y-2, fmt.Sprintf("%d", i), 1, numColor)
		labelY := pt.y + 13
		if i == 1 || i == 4 {
			labelY = pt.y - 19
		}
		label := fmt.Sprintf("%s %02d", names[i], i)
		if detailed {
			label = fmt.Sprintf("NODE %02d / %s", i, names[i])
		}
		c.textCenter(pt.x, labelY, label, 1, t.paper)
	}

	// Current voyage ship token beside the active node.
	cur := stops[p.Step]
	harborMapShip(c, cur.x+24, cur.y-17, t)

	// Compass rose in the lower-right open water.
	crX, crY := 405, 222
	c.disc(crX, crY, 24, colorAlpha(t.ink, 62))
	c.ring(crX, crY, 23, 1, colorAlpha(t.paper, 170))
	c.ring(crX, crY, 17, 1, colorAlpha(t.paper, 105))
	c.line(crX-27, crY, crX+27, crY, colorAlpha(t.paper, 150))
	c.line(crX, crY-27, crX, crY+27, colorAlpha(t.paper, 150))
	c.line(crX-15, crY-15, crX+15, crY+15, colorAlpha(t.paper, 95))
	c.line(crX+15, crY-15, crX-15, crY+15, colorAlpha(t.paper, 95))
	for i := 0; i < 4; i++ {
		dx, dy := []int{0, 1, 0, -1}[i], []int{-1, 0, 1, 0}[i]
		c.line(crX, crY, crX+dx*21, crY+dy*21, t.accent)
		c.line(crX+dx*21, crY+dy*21, crX+dx*14-dy*3, crY+dy*14+dx*3, t.accent)
		c.line(crX+dx*21, crY+dy*21, crX+dx*14+dy*3, crY+dy*14-dx*3, t.accent)
	}
	c.disc(crX, crY, 4, t.paper)
	c.textCenter(crX, crY-34, "N", 1, t.accent)

	// Chart annotation tag and brief/full voyage telemetry.
	if detailed {
		c.rect(18, 44, 116, 13, colorAlpha(t.ink, 175))
		c.text(22, 48, "36N 122E / LOW TIDE", 1, t.paper)
	} else if !minimal {
		c.rect(18, 44, 72, 13, colorAlpha(t.ink, 175))
		c.text(22, 48, "36N / 122E", 1, t.paper)
	}
	if detailed && len(p.Log) > 0 {
		c.rect(20, 249, 242, 13, colorAlpha(t.ink, 190))
		c.text(24, 253, "LOG: "+harborTruncate(p.Log[len(p.Log)-1], 43), 1, t.paper)
	} else if p.Brief {
		c.rect(20, 249, 132, 13, colorAlpha(t.ink, 190))
		c.text(24, 253, "BRIEF / LIVE ROUTE", 1, t.paper)
	}

	// Bottom passport-style ticket strip: role crest, oil, cargo, lamps, relay.
	c.rect(12, 270, 426, 38, t.ink)
	c.rect(12, 270, 426, 1, t.accent)
	c.cutPanel(16, 274, 418, 30, 4, t.paper2, t.paper)
	c.cutPanel(18, 276, 414, 26, 3, t.paper, t.deep)
	c.rect(18, 276, 46, 26, t.deep)
	_, jobKind := harborJob(p.Job)
	harborMapCrest(c, 41, 302, jobKind, t)
	role, _ := harborJob(p.Job)
	c.text(68, 279, role, 1, t.deep)
	c.text(68, 289, t.Name, 1, t.muted)
	c.rect(135, 280, 1, 18, t.paper2)

	// OIL
	harborDropIcon(c, 141, 279, t.accent2)
	c.text(154, 280, "OIL", 1, t.deep)
	c.text(182, 279, fmt.Sprintf("%02d", p.Oil), 2, func() colorRGBA {
		if p.Oil <= 2 {
			return t.accent2
		}
		return t.deep
	}())
	for i := 0; i < 8; i++ {
		gx := 145 + i*7
		gc := t.paper2
		if i < p.Oil {
			gc = t.good
			if p.Oil <= 2 {
				gc = t.accent2
			}
		}
		c.rect(gx, 292, 5, 4, gc)
	}
	c.rect(214, 280, 1, 18, t.paper2)

	// CARGO
	harborCrateIcon(c, 221, 279, t.accent)
	c.text(234, 280, "CARGO", 1, t.deep)
	c.text(246, 291, fmt.Sprintf("%02d", p.Cargo), 1, t.warm)
	c.rect(277, 280, 1, 18, t.paper2)

	// LAMPS
	harborLampIcon(c, 284, 278, s.Light > 0, t.deep, t.accent)
	c.text(295, 280, "LAMPS", 1, t.deep)
	c.text(304, 291, fmt.Sprintf("%02d / 06", harborClamp(s.Light, 0, 99)), 1, t.accent2)
	c.rect(343, 280, 1, 18, t.paper2)

	// RELAY
	c.ring(352, 282, 5, 1, t.deep)
	c.disc(352, 282, 2, func() colorRGBA {
		if s.Relay > 0 {
			return t.accent2
		}
		return t.muted
	}())
	c.text(362, 280, "RELAY", 1, t.deep)
	c.text(366, 291, fmt.Sprintf("%02d", harborClamp(s.Relay, 0, 99)), 1, t.deep)
	c.rect(392, 280, 1, 18, t.paper2)
	c.text(399, 280, "RUN", 1, t.muted)
	c.text(399, 291, fmt.Sprintf("%02d", p.Runs), 1, t.deep)

	// Corner registration marks.
	for _, pt := range []harborPoint{{13, 13}, {436, 13}, {13, 306}, {436, 306}} {
		c.rect(pt.x-1, pt.y, 3, 1, t.accent)
		c.rect(pt.x, pt.y-1, 1, 3, t.accent)
	}
	_ = glowHex
	return harborEncodePNG(c, 2)
}

func harborDirection(dx, dy int) (int, int) {
	if harborAbs(dx) >= harborAbs(dy) {
		if dx >= 0 {
			return 1, 0
		}
		return -1, 0
	}
	if dy >= 0 {
		return 0, 1
	}
	return 0, -1
}

func harborMapShip(c *harborCanvas, x, y int, t harborColors) {
	c.disc(x, y+7, 8, colorAlpha(t.ink, 80))
	c.rect(x-9, y+2, 19, 4, t.ink)
	c.rect(x-6, y+6, 13, 2, t.ink)
	c.rect(x-2, y-12, 2, 14, t.ink)
	c.rect(x, y-9, 8, 8, t.paper)
	c.rect(x, y-2, 8, 2, t.accent2)
	c.rect(x-6, y-5, 5, 5, t.accent2)
	c.rect(x-2, y-14, 5, 2, t.accent)
}

func harborMapCrest(c *harborCanvas, cx, baseY, kind int, t harborColors) {
	skin := harborRGB(0xdfaa82)
	hair := harborRGB(0x342b2c)
	coat := t.sea2
	c.rect(cx-10, baseY-17, 20, 16, coat)
	c.rect(cx-7, baseY-27, 14, 10, skin)
	c.rect(cx-7, baseY-29, 14, 4, hair)
	c.rect(cx-5, baseY-23, 2, 2, t.ink)
	c.rect(cx+3, baseY-23, 2, 2, t.ink)
	switch kind {
	case 1:
		c.rect(cx-9, baseY-33, 18, 4, t.accent)
		c.rect(cx-6, baseY-36, 12, 3, t.accent2)
		c.rect(cx+10, baseY-20, 6, 8, t.glow)
	case 2:
		c.rect(cx-8, baseY-33, 16, 4, t.accent2)
		c.rect(cx-9, baseY-19, 6, 9, t.accent)
	case 3:
		c.disc(cx, baseY-23, 8, t.accent)
		c.disc(cx, baseY-23, 5, t.sea)
	default:
		c.rect(cx-9, baseY-34, 18, 3, t.ink)
		c.rect(cx-6, baseY-37, 12, 3, t.ink)
		c.rect(cx-2, baseY-15, 4, 7, t.accent)
	}
}
