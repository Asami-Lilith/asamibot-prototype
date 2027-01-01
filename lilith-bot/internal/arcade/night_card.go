package arcade

import "strconv"

const (
	nightCardW     = 300
	nightCardH     = 190
	nightCardScale = 3
)

// nightCard renders the deterministic pixel crew photo for a departed or
// finished Fog Harbor night-shift table.
func nightCard(st nightState) []byte {
	return nightCardWithDoll(st, true)
}

func nightCardWithDoll(st nightState, useDoll bool) []byte {
	t := harborTheme("夜蓝")
	c := newHarborCanvas(nightCardW, nightCardH, t.ink)
	const horizon = 102
	weather := int(nightCardRand(st.Seed, 11) % 4)

	skyTop := harborRGB(0x071326)
	skyBottom := harborMix(t.sea2, t.night, 0.28)
	seaTop := harborMix(t.sea, t.night, 0.3)
	seaBottom := harborShade(t.night, 0.94)

	moonX, _ := nightCardSky(c, st.Seed, weather, horizon, skyTop, skyBottom, t)
	for y := horizon; y < 159; y++ {
		f := float64(y-horizon) / 56.0
		band := int(f * 9)
		fb := float64(band) / 8.0
		row := harborMix(seaTop, seaBottom, fb)
		c.rect(7, y, 286, 1, row)
		if band > 0 && band < 9 && y%2 == band%2 {
			prev := harborMix(seaTop, seaBottom, float64(band-1)/8.0)
			c.dithered(7, y, 286, 1, prev, 0)
		}
	}
	nightCardMoonWake(c, moonX, horizon, t)
	for _, wave := range []struct {
		y, phase, amp int
		co            colorRGBA
	}{
		{104, 0, 1, colorAlpha(t.sea2, 220)},
		{111, 2, 1, colorAlpha(t.foam, 115)},
		{119, 1, 1, colorAlpha(t.sea2, 190)},
		{127, 3, 2, colorAlpha(t.foam, 90)},
	} {
		c.waveRow(wave.y, wave.phase, wave.amp, wave.co)
	}
	nightCardHarbor(c, horizon, t)

	members := st.Members
	if len(members) > nightMaxPlayers {
		members = members[:nightMaxPlayers]
	}
	slots := nightCardSlots(len(members))
	for i, member := range members {
		baseY := 146
		if i%2 == 1 {
			baseY--
		}
		nightCardCrew(c, slots[i], baseY, i, member.Role, member.Doll, st.Seed, useDoll, t)
	}
	nightCardRail(c, t, members, slots)
	nightCardHUD(c, st, weather, len(members), t)

	c.frame(2, 2, 296, 186, 2, t.deep)
	c.frame(5, 5, 290, 180, 1, colorAlpha(t.foam, 95))
	for _, pt := range [][2]int{{8, 8}, {290, 8}, {8, 181}, {290, 181}} {
		c.rect(pt[0], pt[1], 2, 2, t.accent)
		c.set(pt[0], pt[1], t.foam)
	}
	return harborEncodePNG(c, nightCardScale)
}

func nightCardRand(seed, salt uint64) uint64 {
	x := seed + salt*0x9e3779b97f4a7c15
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func nightCardSkyColor(y, horizon int, top, bottom colorRGBA) colorRGBA {
	f := float64(y-7) / float64(horizon-8)
	band := int(f * 14)
	if band < 0 {
		band = 0
	}
	if band > 13 {
		band = 13
	}
	return harborMix(top, bottom, float64(band)/13.0)
}

func nightCardSky(c *harborCanvas, seed uint64, weather, horizon int, top, bottom colorRGBA, t harborColors) (int, int) {
	for y := 7; y < horizon; y++ {
		band := int(float64(y-7) / float64(horizon-8) * 14)
		if band > 13 {
			band = 13
		}
		row := nightCardSkyColor(y, horizon, top, bottom)
		c.rect(7, y, 286, 1, row)
		if band > 0 && y%2 == band%2 {
			prev := harborMix(top, bottom, float64(band-1)/13.0)
			c.dithered(7, y, 286, 1, prev, 0)
		}
	}

	starCount := 34
	switch weather {
	case 1:
		starCount = 18
	case 2:
		starCount = 11
	case 3:
		starCount = 21
	}
	moonX := 214 + int(nightCardRand(seed, 31)%50)
	moonY := 23 + int(nightCardRand(seed, 32)%13)
	for i := 0; i < starCount; i++ {
		r := nightCardRand(seed, uint64(100+i*17))
		x := 10 + int(r%184)
		y := 10 + int((r>>13)%72)
		dx, dy := x-moonX, y-moonY
		if dx*dx+dy*dy < 19*19 {
			continue
		}
		co := colorAlpha(t.foam, uint8(125+(r>>29)%105))
		c.set(x, y, co)
		if i%7 == 0 {
			c.set(x-1, y, colorAlpha(co, 95))
			c.set(x+1, y, colorAlpha(co, 95))
			c.set(x, y-1, colorAlpha(co, 95))
			c.set(x, y+1, colorAlpha(co, 95))
		}
	}
	if weather == 0 {
		sx := 34 + int(nightCardRand(seed, 72)%74)
		sy := 18 + int(nightCardRand(seed, 73)%28)
		c.line(sx, sy, sx+14, sy-5, colorAlpha(t.foam, 175))
		c.line(sx+11, sy-4, sx+17, sy-6, colorAlpha(t.glow, 120))
	}

	c.ring(moonX, moonY, 19, 1, colorAlpha(t.glow, 34))
	c.ring(moonX, moonY, 15, 1, colorAlpha(t.glow, 72))
	c.disc(moonX, moonY, 12, colorAlpha(t.glow, 26))
	moon := harborMix(t.foam, t.glow, 0.56)
	c.disc(moonX, moonY, 10, moon)
	if nightCardRand(seed, 33)%3 == 0 && weather != 2 {
		for dy := -10; dy <= 10; dy++ {
			for dx := -10; dx <= 10; dx++ {
				if dx*dx+dy*dy <= 100 && (dx+6)*(dx+6)+dy*dy > 100 {
					c.set(moonX+dx, moonY+dy, nightCardSkyColor(moonY+dy, horizon, top, bottom))
				}
			}
		}
	} else {
		crater := harborMix(moon, t.muted, 0.32)
		c.disc(moonX-3, moonY-3, 2, crater)
		c.disc(moonX+4, moonY+1, 2, crater)
		c.set(moonX-5, moonY+4, crater)
		c.set(moonX+2, moonY-6, crater)
	}
	lightSide := harborMix(moon, t.foam, 0.55)
	for i := 0; i < 7; i++ {
		c.set(moonX-8+i, moonY-7, colorAlpha(lightSide, 140))
	}

	clouds := 1
	cloudAlpha := uint8(58)
	switch weather {
	case 1:
		clouds, cloudAlpha = 2, 78
	case 2:
		clouds, cloudAlpha = 4, 155
	case 3:
		clouds, cloudAlpha = 4, 108
	}
	for i := 0; i < clouds; i++ {
		h := nightCardRand(seed, uint64(300+i*19))
		x := 12 + int(h%208)
		y := 25 + int((h>>17)%38)
		w := 30 + int((h>>31)%30)
		co := colorAlpha(t.muted, cloudAlpha)
		c.rect(x, y+3, w, 3, co)
		c.rect(x+6, y, w-12, 4, co)
		c.rect(x+2, y+2, w-4, 2, harborMix(t.foam, t.muted, 0.45))
		c.dithered(x+1, y+5, w-2, 1, colorAlpha(t.night, 105), 0)
	}
	if weather == 1 {
		for i := 0; i < 4; i++ {
			y := 58 + i*11
			c.dithered(8, y, 284, 3, colorAlpha(t.foam, uint8(24+i*4)), 0)
			c.waveRow(y+2, i+1, 1, colorAlpha(t.foam, uint8(42+i*5)))
		}
	}
	if weather == 2 {
		for i := 0; i < 52; i++ {
			h := nightCardRand(seed, uint64(600+i*23))
			x := 14 + int(h%270)
			y := 28 + int((h>>16)%68)
			length := 4 + int((h>>32)%5)
			c.line(x, y, x-3, y+length, colorAlpha(t.foam, 58))
		}
		c.dithered(7, horizon-5, 286, 4, colorAlpha(t.foam, 34), 1)
	}
	return moonX, moonY
}

func nightCardMoonWake(c *harborCanvas, moonX, horizon int, t harborColors) {
	for i := 0; i < 7; i++ {
		y := horizon + 2 + i*3
		w := 16 - i*2
		if w < 2 {
			w = 2
		}
		c.rect(moonX-w/2, y, w, 1, colorAlpha(t.glow, uint8(135-i*14)))
		c.rect(moonX-w/4-1, y+1, w/2+2, 1, colorAlpha(t.foam, uint8(82-i*8)))
	}
}

func nightCardHarbor(c *harborCanvas, horizon int, t harborColors) {
	land := harborShade(t.deep, 0.63)
	c.disc(30, horizon, 27, land)
	c.rect(7, horizon-4, 76, 4, land)
	for i := 0; i < 6; i++ {
		x := 10 + i*11
		h := 4 + (i*3)%7
		c.rect(x, horizon-4-h, 8, h, harborShade(t.deep, 0.72))
		c.rect(x+1, horizon-5-h, 6, 1, harborShade(t.accent2, 0.48))
		if i%2 == 0 {
			c.set(x+3, horizon-2-h/2, colorAlpha(t.glow, 180))
		}
	}
	lx, ly := 62, horizon-25
	c.rect(lx, ly, 9, 25, harborShade(t.foam, 0.42))
	c.rect(lx, ly+5, 9, 5, harborShade(t.accent2, 0.72))
	c.rect(lx, ly+15, 9, 5, harborShade(t.accent2, 0.72))
	c.rect(lx-3, ly-5, 15, 5, harborShade(t.ink, 0.9))
	c.rect(lx+2, ly-3, 5, 4, t.glow)
	c.ring(lx+4, ly-2, 7, 1, colorAlpha(t.glow, 70))
	c.rect(247, horizon-3, 34, 3, land)
	c.rect(263, horizon-7, 7, 4, land)
	c.rect(264, horizon-8, 5, 1, harborShade(t.accent, 0.55))
}

func nightCardSlots(n int) []int {
	switch n {
	case 1:
		return []int{150}
	case 2:
		return []int{118, 182}
	case 3:
		return []int{86, 150, 214}
	case 4:
		return []int{58, 120, 180, 242}
	case 5:
		return []int{44, 100, 156, 212, 260}
	case 6:
		return []int{35, 80, 125, 170, 215, 260}
	default:
		return nil
	}
}

func nightCardRoleKind(role string) int {
	switch role {
	case "灯师":
		return 1
	case "潜客":
		return 3
	case "信使":
		return 2
	default:
		return 0
	}
}

func nightCardRoleTint(role string, t harborColors) colorRGBA {
	switch role {
	case "灯师":
		return t.accent
	case "潜客":
		return t.good
	case "信使":
		return t.accent2
	default:
		return t.muted
	}
}

func nightCardCrew(c *harborCanvas, x, baseY, index int, role, dollCode string, seed uint64, useDoll bool, t harborColors) {
	kind := nightCardRoleKind(role)
	tint := nightCardRoleTint(role, t)
	if kind == 1 {
		c.disc(x+18, baseY-32, 8, colorAlpha(t.glow, 24))
		c.disc(x+18, baseY-32, 5, colorAlpha(t.glow, 46))
	}
	dollDrawn := useDoll && harborDollBlit(c, dollCode, x-21, baseY-56, 42, 56)
	if !dollDrawn {
		harborPortrait(c, x, baseY, kind, t)
	}

	// Each crew member gets a matching scarf and a deterministic shoulder trim.
	scarf := harborMix(tint, t.deep, 0.22)
	c.rect(x-8, baseY-35, 16, 2, scarf)
	c.rect(x-8, baseY-36, 5, 1, tint)
	if nightCardRand(seed, uint64(700+index*13))&1 == 0 {
		c.rect(x-13, baseY-26, 3, 7, tint)
		c.rect(x-12, baseY-24, 1, 3, t.foam)
	} else {
		c.rect(x+10, baseY-26, 3, 7, tint)
		c.rect(x+11, baseY-24, 1, 3, t.foam)
	}

	switch role {
	case "灯师":
		c.rect(x+17, baseY-35, 4, 4, colorAlpha(t.glow, 175))
		c.rect(x+18, baseY-34, 2, 2, t.foam)
		c.rect(x+23, baseY-34, 6, 1, colorAlpha(t.glow, 130))
		c.rect(x+25, baseY-36, 2, 5, colorAlpha(t.glow, 55))
	case "潜客":
		c.ring(x+24, baseY-51, 3, 1, colorAlpha(t.foam, 170))
		c.ring(x+28, baseY-57, 2, 1, colorAlpha(t.foam, 115))
		c.ring(x-5, baseY-28, 3, 1, t.good)
		c.rect(x-5, baseY-28, 2, 2, t.foam)
	case "信使":
		c.rect(x+13, baseY-22, 8, 5, t.paper)
		c.line(x+13, baseY-22, x+17, baseY-19, t.accent2)
		c.line(x+20, baseY-22, x+17, baseY-19, t.accent2)
		c.rect(x-2, baseY-51, 4, 2, t.accent)
	default:
		c.ring(x, baseY-30, 3, 1, t.muted)
	}
}

func nightCardRail(c *harborCanvas, t harborColors, members []nightMember, slots []int) {
	// Bulwarks, planking and brass fasteners.
	for _, x := range []int{7, 287} {
		c.rect(x, 125, 6, 36, harborShade(t.ink, 0.86))
		c.rect(x, 125, 2, 36, harborShade(t.warm, 0.52))
		c.rect(x-1, 123, 8, 3, harborShade(t.warm, 0.7))
	}
	c.rect(7, 139, 286, 20, harborShade(t.deep, 0.76))
	for x := 12; x < 293; x += 28 {
		c.dashed(x, 139, x, 158, 3, 2, colorAlpha(t.ink, 115))
		c.rect(x+4, 145, 16, 1, colorAlpha(t.warm, 42))
	}
	c.rect(7, 131, 286, 7, harborShade(t.warm, 0.56))
	c.rect(7, 131, 286, 1, t.accent)
	c.rect(7, 137, 286, 2, harborShade(t.ink, 0.92))
	c.dashed(9, 129, 291, 129, 5, 3, colorAlpha(t.foam, 105))
	for x := 14; x < 292; x += 27 {
		c.rect(x, 133, 2, 2, colorAlpha(t.accent, 210))
		c.set(x, 133, t.foam)
	}
	c.rect(7, 158, 286, 3, harborShade(t.ink, 0.82))
	c.rect(7, 159, 286, 1, colorAlpha(t.accent, 95))

	// Seat placards sit on the rail in front of each role portrait.
	for i := range members {
		nightCardSeat(c, slots[i], i, members[i].Role, t)
	}
}

func nightCardSeat(c *harborCanvas, cx, index int, role string, t harborColors) {
	const w, h = 22, 12
	x, y := cx-w/2, 135
	tint := nightCardRoleTint(role, t)
	c.rect(x-1, y+1, w+2, h+1, colorAlpha(t.ink, 180))
	c.rect(x, y, w, h, harborShade(t.deep, 0.78))
	c.frame(x, y, w, h, 1, tint)
	c.rect(x+2, y+3, 3, 5, tint)
	c.rect(x+3, y+4, 1, 3, t.paper)
	c.text(x+8, y+3, "S"+strconv.Itoa(index+1), 1, t.paper)
}

func nightCardHUD(c *harborCanvas, st nightState, weather, crew int, t harborColors) {
	c.cutPanel(11, 9, 94, 23, 4, colorAlpha(t.ink, 205), colorAlpha(t.accent, 160))
	c.text(17, 12, "NIGHT CREW", 2, t.ink)
	c.text(16, 11, "NIGHT CREW", 2, t.foam)

	weatherLabel := [...]string{"CLEAR", "MIST", "RAIN", "CLOUD"}[weather]
	w := harborTextWidth(weatherLabel, 1)
	c.rect(281-w, 11, w+8, 13, colorAlpha(t.ink, 180))
	c.frame(281-w, 11, w+8, 13, 1, colorAlpha(t.foam, 85))
	c.text(284-w, 15, weatherLabel, 1, t.foam)

	completed := harborClamp(st.Act, 0, nightActs)
	if st.Phase == nightPhaseDone {
		completed = nightActs
	}
	score := harborClamp(st.Score, 0, nightMaxScore)

	c.rect(7, 160, 286, 22, t.ink)
	c.rect(7, 160, 286, 1, colorAlpha(t.accent, 125))
	c.rect(7, 181, 286, 1, t.deep)
	c.text(14, 169, "CREW "+strconv.Itoa(crew)+"/6", 1, t.foam)
	c.rect(54, 165, 1, 11, t.deep)
	c.text(62, 169, "ACT "+strconv.Itoa(completed)+"/4", 1, t.foam)
	for i := 0; i < nightActs; i++ {
		x := 94 + i*10
		fill := harborShade(t.deep, 0.72)
		if i < completed {
			fill = t.accent
		}
		c.rect(x, 169, 8, 6, fill)
		c.frame(x, 169, 8, 6, 1, colorAlpha(t.foam, 70))
		if i < completed {
			c.rect(x+1, 170, 6, 1, colorAlpha(t.foam, 145))
		}
	}
	c.rect(146, 165, 1, 11, t.deep)
	c.text(157, 169, "SCORE "+strconv.Itoa(score)+"/8", 1, t.foam)
	for i := 0; i < nightMaxScore; i++ {
		x := 200 + i*9
		fill := harborShade(t.deep, 0.72)
		if i < score {
			fill = t.good
		}
		c.rect(x, 168, 7, 7, fill)
		c.frame(x, 168, 7, 7, 1, colorAlpha(t.foam, 65))
		if i < score {
			c.rect(x+1, 169, 5, 1, colorAlpha(t.foam, 145))
		}
	}
}
