package arcade

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"strings"
)

type harborPalette struct {
	Name                           string
	Ink, Deep, Sea, Sea2, Foam     uint32
	Paper, Paper2, Accent, Accent2 uint32
	Muted, Night, Glow, Warm, Good uint32
}

type harborColors struct {
	Name                                            string
	ink, deep, sea, sea2, foam, paper, paper2       colorRGBA
	accent, accent2, muted, night, glow, warm, good colorRGBA
}

type colorRGBA = color.RGBA

// harborCard renders the harbor passport or route chart. It is deterministic
// for a given player, shared state, and time of voyage.
func harborCard(p harborPlayer, s harborState, worldMap bool) []byte {
	return harborCardWithDoll(p, s, worldMap, "")
}

func harborCardWithDoll(p harborPlayer, s harborState, worldMap bool, dollCode string) []byte {
	p.Step = harborClamp(p.Step, 0, 6)
	p.Oil = harborClamp(p.Oil, 0, 12)
	p.Cargo = harborClamp(p.Cargo, 0, 99)
	p.Rank = harborClamp(p.Rank, 0, 99)
	p.Runs = harborClamp(p.Runs, 0, 999)
	if worldMap {
		return harborRenderRouteMap(p, s)
	}
	return harborRenderPassportDoll(p, s, dollCode)
}

func harborTheme(theme string) harborColors {
	var pal harborPalette
	switch {
	case strings.Contains(theme, "琥珀"):
		pal = harborPalette{
			Name: "AMBER",
			Ink:  0x422817, Deep: 0x633c22, Sea: 0x356c6c, Sea2: 0x579386,
			Foam: 0xf7dfaa, Paper: 0xf5e5bf, Paper2: 0xd9b77c, Accent: 0xd98d2f,
			Accent2: 0xb95338, Muted: 0x9f7855, Night: 0x2d1a12, Glow: 0xffdc8f,
			Warm: 0x915026, Good: 0x80af76,
		}
	case strings.Contains(theme, "极简"):
		pal = harborPalette{
			Name: "MINIMAL",
			Ink:  0x22262b, Deep: 0x3c4349, Sea: 0x789493, Sea2: 0xb4c7c2,
			Foam: 0xf6f3ea, Paper: 0xf3f0e6, Paper2: 0xdedacd, Accent: 0xd44e3b,
			Accent2: 0x3d6964, Muted: 0x8b8a83, Night: 0x1e2529, Glow: 0xf2c66d,
			Warm: 0xb57859, Good: 0x668d79,
		}
	case strings.Contains(theme, "详细"):
		pal = harborPalette{
			Name: "DETAILED",
			Ink:  0x191527, Deep: 0x302743, Sea: 0x28545d, Sea2: 0x46857a,
			Foam: 0xf4e7cb, Paper: 0xf6ecd4, Paper2: 0xd7bea0, Accent: 0xe5754a,
			Accent2: 0x4bb5a2, Muted: 0xa08d8b, Night: 0x171326, Glow: 0xffd875,
			Warm: 0xb45f48, Good: 0x67c4a2,
		}
	default:
		pal = harborPalette{
			Name: "NIGHT BLUE",
			Ink:  0x0d1d35, Deep: 0x172f50, Sea: 0x20506f, Sea2: 0x367992,
			Foam: 0xd7ebe3, Paper: 0xefe5cd, Paper2: 0xd4c7ad, Accent: 0xf1b94f,
			Accent2: 0xe86b59, Muted: 0x8b9ca7, Night: 0x081426, Glow: 0xffe49b,
			Warm: 0xce8d54, Good: 0x70c8a2,
		}
	}
	return colorSet(pal)
}

func colorSet(p harborPalette) harborColors {
	return harborColors{
		Name: p.Name,
		ink:  harborRGB(p.Ink), deep: harborRGB(p.Deep), sea: harborRGB(p.Sea),
		sea2: harborRGB(p.Sea2), foam: harborRGB(p.Foam), paper: harborRGB(p.Paper),
		paper2: harborRGB(p.Paper2), accent: harborRGB(p.Accent),
		accent2: harborRGB(p.Accent2), muted: harborRGB(p.Muted),
		night: harborRGB(p.Night), glow: harborRGB(p.Glow),
		warm: harborRGB(p.Warm), good: harborRGB(p.Good),
	}
}

func harborPhase(step int) (skyTop, skyBottom, glow uint32, night bool) {
	switch step {
	case 0:
		return 0x6c7088, 0xf0b57a, 0xffe4a0, false
	case 1:
		return 0x7da7b7, 0xf4dfbd, 0xffedb3, false
	case 2:
		return 0x4b9eaf, 0xdce8d5, 0xfff0b8, false
	case 3:
		return 0x547a9a, 0xf0b982, 0xffd88c, false
	case 4:
		return 0x3e597f, 0xd6866c, 0xffca78, true
	case 5:
		return 0x233b66, 0x695b77, 0xffdd8e, true
	default:
		return 0x0b1c3b, 0x203b61, 0xffe39a, true
	}
}

func harborSeedByte(seed uint64, n uint16) int {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], seed)
	return int(b[n%8])
}

func harborJob(job string) (name string, kind int) {
	switch {
	case strings.Contains(job, "灯"):
		return "LAMPLIGHTER", 1
	case strings.Contains(job, "信"):
		return "COURIER", 2
	case strings.Contains(job, "潜"):
		return "DIVER", 3
	case strings.Contains(job, "入港"):
		return "HARBOR GUEST", 0
	default:
		return "MIST RUNNER", 0
	}
}

func harborBeam(c *harborCanvas, x, y, length, spread int, co colorRGBA) {
	for i := 0; i < length; i++ {
		h := spread * i / length
		for yy := -h; yy <= h; yy++ {
			if (i+yy)&1 == 0 {
				c.set(x-i, y+yy, colorAlpha(co, 90))
			}
		}
	}
}

func colorAlpha(co colorRGBA, a uint8) colorRGBA {
	return colorRGBA{R: co.R, G: co.G, B: co.B, A: a}
}

func harborDropIcon(c *harborCanvas, x, y int, co colorRGBA) {
	c.sprite(x, y, 1, []string{
		"..X..",
		".XXX.",
		"XXXXX",
		"XXXXX",
		".XXX.",
	}, co)
}

func harborCrateIcon(c *harborCanvas, x, y int, co colorRGBA) {
	c.frame(x, y, 9, 9, 1, co)
	c.line(x+1, y+1, x+7, y+7, co)
	c.line(x+7, y+1, x+1, y+7, co)
}

func harborLampIcon(c *harborCanvas, x, y int, lit bool, co, hot colorRGBA) {
	c.frame(x, y, 7, 8, 1, co)
	c.rect(x+2, y+6, 3, 3, co)
	c.rect(x+2, y+2, 3, 3, func() colorRGBA {
		if lit {
			return hot
		}
		return co
	}())
}

func harborCoinIcon(c *harborCanvas, x, y int, co colorRGBA) {
	c.disc(x+5, y+5, 5, co)
	c.rect(x+4, y+2, 2, 6, colorAlpha(colorRGBA{R: 255, G: 255, B: 255, A: 255}, 90))
}

func harborRenderPassportDoll(p harborPlayer, s harborState, dollCode string) []byte {
	t := harborTheme(p.Theme)
	c := newHarborCanvas(320, 450, t.ink)

	// Passport cover, metal corner marks, and stitched seam.
	c.frame(5, 5, 310, 440, 2, t.deep)
	c.frame(9, 9, 302, 432, 1, colorAlpha(t.foam, 110))
	for i := 14; i < 306; i += 8 {
		c.set(i, 7, t.accent)
		c.set(i+2, 441, t.accent)
	}

	// Sky with stepped pixel gradient and ordered dithering.
	topHex, botHex, glowHex, _ := harborPhase(p.Step)
	skyTop := harborMix(harborRGB(topHex), t.night, 0.18)
	skyBot := harborMix(harborRGB(botHex), t.accent2, 0.08)
	for y := 14; y < 230; y++ {
		f := float64(y-14) / 216.0
		band := int(f * 12)
		fb := float64(band) / 11.0
		row := harborMix(skyTop, skyBot, fb)
		c.rect(14, y, 292, 1, row)
		if band > 0 && band < 12 && y%2 == band%2 {
			prev := harborMix(skyTop, skyBot, float64(band-1)/11.0)
			c.dithered(14, y, 292, 1, prev, 0)
		}
	}

	// Traveling sun and moon.
	sunX := 34 + p.Step*39
	sunY := 92 - ((p.Step+1)%3)*12
	if p.Step >= 4 {
		sunX = 258
		sunY = 52
		c.disc(sunX, sunY, 13, t.foam)
		c.disc(sunX-4, sunY-3, 4, skyTop)
		c.disc(sunX+5, sunY+4, 3, skyTop)
		c.ring(sunX, sunY, 17, 1, colorAlpha(harborRGB(glowHex), 100))
	} else {
		c.ring(sunX, sunY, 16, 1, colorAlpha(harborRGB(glowHex), 120))
		c.disc(sunX, sunY, 11, harborRGB(glowHex))
		c.disc(sunX, sunY, 7, t.glow)
	}
	// Pixel clouds.
	cloud := colorAlpha(t.foam, 170)
	for i := 0; i < 3; i++ {
		x := 26 + i*82 + harborSeedByte(p.Seed, uint16(i+2))%18
		y := 48 + i*11
		c.rect(x, y+3, 28, 4, cloud)
		c.rect(x+6, y, 16, 4, cloud)
		c.rect(x+2, y+3, 22, 2, cloud)
	}

	// Distant islands, harbor roofs, and lighthouse.
	c.disc(48, 203, 34, harborShade(t.deep, 0.72))
	c.rect(0, 203, 116, 28, harborShade(t.deep, 0.72))
	for i := 0; i < 8; i++ {
		rx := 22 + i*10
		rh := 5 + harborSeedByte(p.Seed, uint16(i))%8
		c.rect(rx, 198-rh, 7, rh, t.deep)
		c.rect(rx+1, 196-rh, 5, 2, t.accent2)
	}
	c.disc(184, 208, 21, harborShade(t.sea, 0.72))
	c.rect(159, 208, 51, 20, harborShade(t.sea, 0.72))

	lhX, lhY := 272, 86
	c.rect(lhX, lhY, 16, 110, harborShade(t.ink, 0.82))
	c.rect(lhX+2, lhY, 12, 24, t.foam)
	c.rect(lhX+1, lhY+24, 14, 22, t.accent2)
	c.rect(lhX+3, lhY+46, 10, 22, t.foam)
	c.rect(lhX+2, lhY+68, 12, 22, t.accent2)
	c.rect(lhX+4, lhY+90, 8, 20, harborShade(t.foam, 0.85))
	c.rect(lhX-4, lhY-7, 24, 7, t.ink)
	c.frame(lhX-3, lhY-19, 22, 12, 2, t.ink)
	lantern := t.muted
	if s.Light > 0 {
		lantern = t.glow
		c.ring(lhX+8, lhY-13, 8, 1, colorAlpha(t.glow, 120))
		harborBeam(c, lhX-4, lhY-13, 148, 16, t.glow)
	} else {
		c.set(lhX+8, lhY-13, t.accent2)
	}
	c.rect(lhX+3, lhY-17, 10, 8, lantern)
	c.rect(lhX+7, lhY-17, 2, 8, t.ink)
	c.rect(lhX-4, lhY-23, 24, 4, t.accent)
	c.rect(lhX+6, lhY-30, 4, 7, t.ink)
	c.rect(lhX+1, lhY-34, 14, 4, t.accent2)
	c.rect(lhX-12, 185, 48, 20, harborShade(t.ink, 0.78))
	c.dithered(lhX-12, 185, 48, 7, t.sea2, 0)

	// Layered sea with breakup foam and a small ship advanced by step.
	for y := 192; y < 232; y++ {
		f := float64(y-192) / 40.0
		c.rect(14, y, 292, 1, harborMix(t.sea, t.night, 0.18+f*0.48))
	}
	waves := []struct {
		y, ph, amp int
		co         colorRGBA
	}{
		{198, 0, 1, colorAlpha(t.sea2, 220)}, {207, 2, 1, colorAlpha(t.foam, 170)},
		{216, 1, 1, colorAlpha(t.sea2, 200)}, {225, 3, 2, colorAlpha(t.foam, 105)},
	}
	for _, wv := range waves {
		c.waveRow(wv.y, wv.ph, wv.amp, wv.co)
	}
	for i := 0; i < 9; i++ {
		x := 18 + i*32 + harborSeedByte(p.Seed, uint16(i+8))%12
		c.rect(x, 205+(i%3)*8, 8+(i%4)*2, 1, colorAlpha(t.foam, 120))
	}
	shipX := 58 + p.Step*24
	shipY := 190 + (p.Step%2)*2
	if p.Step == 6 {
		shipX = 236
		shipY = 176
	}
	c.rect(shipX-2, shipY+12, 30, 5, t.ink)
	c.rect(shipX+2, shipY+16, 22, 3, t.ink)
	c.rect(shipX+4, shipY+19, 16, 2, t.accent2)
	c.rect(shipX+10, shipY-8, 2, 21, t.ink)
	c.rect(shipX+12, shipY-5, 11, 12, t.foam)
	c.rect(shipX+12, shipY+2, 11, 2, t.accent)
	c.rect(shipX+16, shipY-7, 6, 3, t.accent)
	c.rect(shipX+7, shipY+11, 12, 2, t.accent)

	// Passport paper with crisp cut corners, inset rules, and subtle grain.
	c.cutPanel(17, 226, 286, 207, 7, t.ink, t.ink)
	c.cutPanel(15, 223, 290, 208, 7, t.paper2, t.deep)
	c.cutPanel(18, 226, 284, 202, 6, t.paper, t.deep)
	for i := 0; i < 28; i++ {
		x := 24 + harborSeedByte(p.Seed, uint16(i+20))%(272)
		y := 232 + harborSeedByte(p.Seed, uint16(i+40))%(188)
		if x > 26 && x < 294 {
			c.set(x, y, colorAlpha(t.paper2, 110))
		}
	}

	// Top passport header.
	c.text(28, 234, "HARBOR PASSPORT", 1, t.deep)
	c.text(218, 234, fmt.Sprintf("NO.%04X", uint16(p.Seed)), 1, t.muted)
	c.rect(28, 244, 264, 1, t.deep)
	c.dithered(28, 246, 264, 1, t.accent, 0)

	// Portrait window with themed role pixel art.
	c.rect(27, 255, 80, 100, t.deep)
	c.frame(29, 257, 76, 96, 1, t.accent)
	c.rect(31, 259, 72, 92, harborShade(t.sea, 0.72))
	for y := 263; y < 349; y += 12 {
		c.rect(31, y, 72, 1, colorAlpha(t.foam, 45))
	}
	for x := 43; x < 101; x += 14 {
		c.rect(x, 259, 1, 92, colorAlpha(t.foam, 36))
	}
	roleName, jobKind := harborJob(p.Job)
	if !harborDollBlit(c, dollCode, 37, 260, 60, 80) {
		harborPortrait(c, 67, 325, jobKind, t)
	}
	c.rect(33, 342, 68, 7, t.deep)
	c.textCenter(67, 343, roleName, 1, t.paper)

	// Identity and resource rows.
	infoX := 116
	c.text(infoX, 256, "ROLE", 1, t.muted)
	c.text(infoX+34, 256, roleName, 1, t.deep)
	c.text(infoX, 268, "THEME", 1, t.muted)
	c.text(infoX+34, 268, t.Name, 1, t.deep)
	c.rect(infoX, 279, 176, 1, t.paper2)

	harborDropIcon(c, infoX, 286, t.accent2)
	c.text(infoX+13, 286, "OIL", 1, t.deep)
	c.text(infoX+42, 286, fmt.Sprintf("%02d", p.Oil), 2, t.accent2)
	for i := 0; i < 10; i++ {
		gx := infoX + 72 + i*10
		seg := t.paper2
		if i < p.Oil {
			if p.Oil <= 2 && i < 2 {
				seg = t.accent2
			} else {
				seg = t.good
			}
		}
		c.rect(gx, 288, 7, 8, seg)
		if i < p.Oil {
			c.rect(gx+1, 289, 2, 2, colorAlpha(t.foam, 150))
		}
	}

	harborCrateIcon(c, infoX, 307, t.accent)
	c.text(infoX+13, 307, "CARGO", 1, t.deep)
	c.text(infoX+48, 307, fmt.Sprintf("%02d", p.Cargo), 1, t.warm)
	harborCoinIcon(c, infoX+82, 305, t.accent)
	c.text(infoX+94, 307, "BANK", 1, t.deep)
	c.text(infoX+124, 307, fmt.Sprintf("%03d", p.Bank), 1, t.warm)
	c.text(infoX, 321, "RANK", 1, t.muted)
	c.text(infoX+34, 321, fmt.Sprintf("LV %02d", p.Rank), 1, t.deep)
	c.text(infoX+82, 321, "RUNS", 1, t.muted)
	c.text(infoX+114, 321, fmt.Sprintf("%02d", p.Runs), 1, t.deep)
	if !p.Brief {
		c.text(infoX, 333, "SEA LOG", 1, t.muted)
		c.text(infoX+36, 333, fmt.Sprintf("%02d NOTES", len(p.Log)), 1, t.deep)
	} else {
		c.text(infoX, 333, "BRIEF RECORD", 1, t.muted)
	}

	// Seven-step voyage strip.
	c.rect(28, 363, 264, 1, t.paper2)
	startX, endX, nodeY := 40, 280, 383
	c.line(startX, nodeY, endX, nodeY, t.paper2)
	if p.Step > 0 {
		xNow := startX + (endX-startX)*p.Step/6
		c.line(startX, nodeY, xNow, nodeY, t.accent)
		c.line(startX, nodeY+1, xNow, nodeY+1, t.accent)
	}
	for i := 0; i < 7; i++ {
		nx := startX + (endX-startX)*i/6
		if i < p.Step {
			c.disc(nx, nodeY, 4, t.accent)
			c.rect(nx-1, nodeY-1, 2, 2, t.paper)
		} else if i == p.Step {
			c.disc(nx, nodeY, 6, t.ink)
			c.ring(nx, nodeY, 5, 2, t.accent2)
			c.disc(nx, nodeY, 3, t.glow)
			c.rect(nx-2, nodeY-4, 4, 2, t.accent2)
		} else {
			c.disc(nx, nodeY, 4, t.paper)
			c.ring(nx, nodeY, 4, 1, t.muted)
		}
		c.textCenter(nx, 393, fmt.Sprintf("%d", i), 1, t.deep)
	}
	c.text(28, 407, "START", 1, t.muted)
	c.text(264, 407, "HOME", 1, t.muted)

	// Functional footer: lamps, relay, and detailed log excerpt.
	c.rect(28, 417, 264, 1, t.paper2)
	harborLampIcon(c, 28, 419, s.Light > 0, t.deep, t.accent)
	c.text(39, 420, fmt.Sprintf("LAMPS %02d", harborClamp(s.Light, 0, 99)), 1, t.deep)
	c.rect(100, 424, 1, 7, t.paper2)
	c.ring(111, 424, 4, 1, t.deep)
	c.disc(111, 424, 1, func() colorRGBA {
		if s.Relay > 0 {
			return t.accent2
		}
		return t.muted
	}())
	c.text(119, 420, fmt.Sprintf("RELAY %02d", harborClamp(s.Relay, 0, 99)), 1, t.deep)
	if strings.Contains(p.Theme, "详细") && len(p.Log) > 0 {
		c.text(174, 420, harborTruncate(p.Log[len(p.Log)-1], 22), 1, t.muted)
	} else {
		c.text(178, 420, fmt.Sprintf("VOYAGE %d/6", p.Step), 1, t.muted)
	}
	for i := 0; i < 14; i++ {
		h := 3 + (i%4)*2
		c.rect(282+i*2, 431-h, 1, h, t.ink)
	}
	return harborEncodePNG(c, 2)
}

func harborPortrait(c *harborCanvas, cx, baseY, kind int, t harborColors) {
	skin := harborRGB(0xdfaa82)
	shade := harborRGB(0xb97f64)
	hair := harborRGB(0x342b2c)
	coat := t.sea
	trim := t.deep
	c.rect(cx-15, baseY-36, 30, 35, coat)
	c.rect(cx-18, baseY-26, 7, 24, coat)
	c.rect(cx+11, baseY-26, 7, 24, coat)
	c.rect(cx-15, baseY-36, 5, 35, trim)
	c.rect(cx+10, baseY-36, 5, 35, trim)
	c.rect(cx-9, baseY-49, 18, 14, skin)
	c.rect(cx+5, baseY-46, 4, 10, shade)
	c.rect(cx-9, baseY-52, 18, 6, hair)
	c.rect(cx-8, baseY-40, 2, 2, t.ink)
	c.rect(cx+4, baseY-40, 2, 2, t.ink)
	c.rect(cx-2, baseY-35, 6, 1, shade)
	c.rect(cx-3, baseY-50, 6, 2, skin)
	switch kind {
	case 1: // lamplighter
		c.rect(cx-12, baseY-57, 24, 5, t.accent)
		c.rect(cx-8, baseY-62, 16, 5, t.accent2)
		c.rect(cx-15, baseY-55, 30, 2, trim)
		c.rect(cx-7, baseY-35, 14, 3, t.accent)
		c.rect(cx+17, baseY-29, 2, 19, trim)
		c.frame(cx+14, baseY-37, 9, 10, 1, trim)
		c.rect(cx+16, baseY-34, 5, 4, t.glow)
	case 2: // courier
		c.rect(cx-10, baseY-57, 20, 5, t.accent2)
		c.rect(cx-15, baseY-54, 30, 2, trim)
		c.rect(cx-11, baseY-35, 24, 4, t.accent)
		c.line(cx-15, baseY-36, cx+17, baseY-28, paperOr(t.accent2))
		c.rect(cx+12, baseY-27, 10, 13, t.warm)
		c.rect(cx+14, baseY-23, 6, 2, t.accent)
		c.line(cx+12, baseY-27, cx+17, baseY-31, trim)
	case 3: // diver
		c.disc(cx, baseY-43, 12, t.accent)
		c.disc(cx, baseY-43, 8, t.sea2)
		c.ring(cx, baseY-43, 12, 3, t.deep)
		c.disc(cx-4, baseY-44, 2, t.foam)
		c.disc(cx+4, baseY-44, 2, t.foam)
		c.rect(cx+10, baseY-40, 6, 4, t.accent2)
		c.line(cx+15, baseY-38, cx+19, baseY-21, t.ink)
		c.rect(cx-14, baseY-24, 8, 3, t.accent2)
	default: // harbor guest
		c.rect(cx-12, baseY-56, 24, 4, trim)
		c.rect(cx-8, baseY-60, 16, 4, trim)
		c.rect(cx-15, baseY-54, 30, 2, t.accent)
		c.disc(cx, baseY-31, 3, t.accent)
		c.rect(cx-1, baseY-36, 2, 10, t.accent)
	}
}

func paperOr(co colorRGBA) colorRGBA { return co }

func harborTruncate(s string, n int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= n {
		return string(runes)
	}
	if n < 2 {
		return string(runes[:n])
	}
	return string(runes[:n-2]) + ".."
}
