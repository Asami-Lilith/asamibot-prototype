package arcade

import "image/color"

type cottonBColor struct{ Main, Shadow, Hi color.RGBA }

var (
	cottonBInk        = harborRGB(0x49364D)
	cottonBInkSoft    = harborRGB(0x352C3B)
	cottonBWhite      = harborRGB(0xFFF9F4)
	cottonBWhiteSh    = harborRGB(0xDDD0D2)
	cottonBScarfCol   = harborRGB(0xEF719E)
	cottonBScarfSh    = harborRGB(0xBE4E79)
	cottonBScarfHi    = harborRGB(0xFFA7C2)
	cottonBSkirt      = harborRGB(0x3B3343)
	cottonBSkirtSh    = harborRGB(0x292530)
	cottonBSkirtHi    = harborRGB(0x62506A)
	cottonBGold       = harborRGB(0xE9B94E)
	cottonBGoldSh     = harborRGB(0xB9823C)
	cottonBSilver     = harborRGB(0xD9E0E8)
	cottonBSilverSh   = harborRGB(0x9099AA)
	cottonBTeal       = harborRGB(0x4FA8A0)
	cottonBTealSh     = harborRGB(0x33777A)
	cottonBGrass      = harborRGB(0x5F9B64)
	cottonBGrassSh    = harborRGB(0x3D704E)
	cottonBWood       = harborRGB(0x8B5A48)
	cottonBWoodSh     = harborRGB(0x5E3B37)
	cottonBPaper      = harborRGB(0xFFF0D6)
	cottonBLanternCol = harborRGB(0xFFD36A)
	cottonBCoral      = harborRGB(0xEC7868)
)

var cottonBHair = [10]cottonBColor{
	{harborRGB(0x3A4D70), harborRGB(0x28354F), harborRGB(0x5F7FB0)},
	{harborRGB(0xDFE1E8), harborRGB(0xB7BBC9), harborRGB(0xFFFFFF)},
	{harborRGB(0x9B6A52), harborRGB(0x744A3B), harborRGB(0xB77E65)},
	{harborRGB(0xDF719A), harborRGB(0xAF547B), harborRGB(0xF7B1C8)},
	{harborRGB(0xC96D54), harborRGB(0x98503F), harborRGB(0xE1805B)},
	{harborRGB(0xB79AD8), harborRGB(0x8A6FAF), harborRGB(0xCCB6F2)},
	{harborRGB(0x65B5A0), harborRGB(0x448676), harborRGB(0x7BD0B5)},
	{harborRGB(0xE6B857), harborRGB(0xB9853E), harborRGB(0xFFDC7E)},
	{harborRGB(0x8DC8DF), harborRGB(0x619BB8), harborRGB(0xC1EAFF)},
	{harborRGB(0x8C6A9C), harborRGB(0x664A74), harborRGB(0x9F72A6)},
}

var cottonBSkin = [5]cottonBColor{
	{harborRGB(0xFFE6D2), harborRGB(0xF3C7B8), harborRGB(0xFFF3E8)},
	{harborRGB(0xFFD5BF), harborRGB(0xECB3A3), harborRGB(0xFFE9DD)},
	{harborRGB(0xE8B48F), harborRGB(0xCC9274), harborRGB(0xFAD1AF)},
	{harborRGB(0xBF8365), harborRGB(0x9B6352), harborRGB(0xDCAA88)},
	{harborRGB(0x855548), harborRGB(0x673D38), harborRGB(0xAC7866)},
}

var cottonBDye = [8]cottonBColor{
	{harborRGB(0x34466B), harborRGB(0x202B47), harborRGB(0x7893B7)},
	{harborRGB(0xB83E4B), harborRGB(0x7C2736), harborRGB(0xEA8588)},
	{harborRGB(0x23877A), harborRGB(0x145A57), harborRGB(0x70CBB5)},
	{harborRGB(0x6B5385), harborRGB(0x443555), harborRGB(0xAD94CB)},
	{harborRGB(0xE7E7EC), harborRGB(0xB7B7C5), harborRGB(0xFFFFFF)},
	{harborRGB(0xA66A3D), harborRGB(0x71452D), harborRGB(0xDCA670)},
	{harborRGB(0x2D2B36), harborRGB(0x191820), harborRGB(0x625D74)},
	{harborRGB(0xC95779), harborRGB(0x8D3557), harborRGB(0xF7A1B7)},
}

type cottonBBuild struct {
	TorsoL, TorsoR int
	BootL, BootR   int
	BootW          int
	HandL, HandR   int
	SleeveR        int
	FistR          int
}

func cottonBBuildSpec(build int) cottonBBuild {
	switch harborClamp(build, 0, 2) {
	case 1:
		return cottonBBuild{TorsoL: 18, TorsoR: 29, BootL: 19, BootR: 25,
			BootW: 5, HandL: 16, HandR: 31, SleeveR: 2, FistR: 3}
	case 2:
		return cottonBBuild{TorsoL: 15, TorsoR: 32, BootL: 15, BootR: 25,
			BootW: 8, HandL: 13, HandR: 34, SleeveR: 3, FistR: 4}
	default:
		return cottonBBuild{TorsoL: 17, TorsoR: 30, BootL: 17, BootR: 25,
			BootW: 6, HandL: 15, HandR: 32, SleeveR: 2, FistR: 3}
	}
}

type cottonBPoint struct{ X, Y int }

func cottonBStroke(c *harborCanvas, pts []cottonBPoint, r int, co color.RGBA) {
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if harborAbs(dx)+harborAbs(dy) > r {
				continue
			}
			for i := 1; i < len(pts); i++ {
				c.line(pts[i-1].X+dx, pts[i-1].Y+dy, pts[i].X+dx, pts[i].Y+dy, co)
			}
		}
	}
	for _, p := range pts {
		c.disc(p.X, p.Y, r, co)
	}
}

func cottonBRound(c *harborCanvas, cx, cy, r, limit int, co color.RGBA) {
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy <= limit {
				c.set(cx+dx, cy+dy, co)
			}
		}
	}
}

func cottonBFist(c *harborCanvas, cx, cy, r int, skin cottonBColor) {
	cottonBRound(c, cx, cy, r, r*r+r-1, cottonBInk)
	ri := r - 1
	cottonBRound(c, cx, cy, ri, ri*ri+ri, skin.Main)
	c.set(cx-r+2, cy-r+2, skin.Hi)
	c.set(cx-r+3, cy-r+2, skin.Hi)
	c.set(cx+r-2, cy+r-1, skin.Shadow)
	c.set(cx+r-1, cy+r-2, skin.Shadow)
	c.set(cx, cy+r-1, skin.Shadow)
}

func cottonBTail(c *harborCanvas, b cottonBBuild, colorIndex, build int) {
	if colorIndex < 0 {
		return
	}
	pal := cottonBHair[harborClamp(colorIndex, 0, len(cottonBHair)-1)]
	start := b.TorsoR - 1
	if build == 2 {
		start = b.TorsoR
	}
	span := 36 - start
	p1, p2, p3 := start+span/4, start+span/2, start+span*3/4
	pts := []cottonBPoint{
		{start, 45}, {p1, 45}, {p2, 46}, {p3, 46}, {36, 47},
		{37, 49}, {38, 51}, {37, 53}, {36, 54},
		{34, 55}, {32, 55}, {31, 54}, {31, 52},
		{32, 51}, {34, 51}, {35, 52},
	}
	cottonBStroke(c, pts, 1, cottonBInk)
	cottonBStroke(c, pts, 0, pal.Main)
	cottonBStroke(c, []cottonBPoint{{37, 52}, {36, 53}, {35, 54}},
		0, pal.Shadow)
	c.set(37, 49, pal.Hi)
	c.set(36, 48, pal.Hi)
}

func cottonBUnderbody(c *harborCanvas, b cottonBBuild, skin cottonBColor) {
	w := b.TorsoR - b.TorsoL + 1
	c.rect(20, 34, 8, 5, cottonBInk)
	c.rect(21, 35, 6, 4, skin.Main)
	c.set(22, 36, skin.Hi)
	c.rect(b.TorsoL, 35, w, 16, cottonBInk)
	c.rect(b.TorsoL+1, 36, w-2, 14, cottonBInkSoft)
}

func cottonBStockings(c *harborCanvas, b cottonBBuild) {
	legW := b.BootW - 2
	for _, x := range []int{b.BootL + 1, b.BootR + 1} {
		cottonBBox(c, x, 46, legW, 7, cottonBSkirtSh)
		if legW > 2 {
			c.rect(x+1, 48, legW-2, 1, cottonBInkSoft)
		}
	}
}

func cottonBody(c *harborCanvas, d dollSpec) {
	if c == nil {
		return
	}
	b := cottonBBuildSpec(d.Build)
	dye := cottonBDye[harborClamp(d.Dye, 0, len(cottonBDye)-1)]
	skin := cottonBSkin[harborClamp(d.Skin, 0, len(cottonBSkin)-1)]
	pose := harborClamp(d.Pose, 0, 4)
	outfit := harborClamp(d.Outfit, 0, 7)
	gender := harborClamp(d.Gender, 0, 2)
	if harborClamp(d.Race, 0, 5) == 1 {
		cottonBTail(c, b, d.Color, d.Build)
	}
	cottonBUnderbody(c, b, skin)
	cottonBStockings(c, b)
	cottonBBoots(c, b, pose, outfit, dye)
	cottonBOutfit(c, b, outfit, dye, gender)
	cottonBPose(c, b, pose, outfit, dye, skin)
	cottonBProp(c, b, pose, d.Prop)
	cottonBJewel(c, b, gender, d.Jewel, dye)
}

func cottonBBox(c *harborCanvas, x, y, w, h int, fill color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	c.rect(x, y, w, h, cottonBInk)
	if w > 2 && h > 2 {
		c.rect(x+1, y+1, w-2, h-2, fill)
	}
}

func cottonBSideRow(c *harborCanvas, x, y, w int, fill color.RGBA) {
	c.rect(x, y, w, 1, cottonBInk)
	if w > 2 {
		c.rect(x+1, y, w-2, 1, fill)
	}
}

func cottonBFlared(c *harborCanvas, l, r, top, rows, flare int, fill, shade color.RGBA) {
	for i := 0; i < rows; i++ {
		ex := flare * i / harborMax(1, rows-1)
		x, ww := l-ex, r-l+1+ex*2
		if i == rows-1 {
			c.rect(x, top+i, ww, 1, cottonBInk)
		} else {
			cottonBSideRow(c, x, top+i, ww, fill)
			if i > 1 {
				c.set(x+2, top+i, shade)
				c.set(x+ww-3, top+i, shade)
			}
		}
	}
}

func cottonBBoots(c *harborCanvas, b cottonBBuild, pose, outfit int, dye cottonBColor) {
	liftL, liftR := 0, 0
	if pose == 1 {
		liftL = -1
	} else if pose == 4 {
		liftR = -1
	}
	cottonBBoot(c, b.BootL, 52+liftL, b.BootW, outfit, dye, false)
	cottonBBoot(c, b.BootR, 52+liftR, b.BootW, outfit, dye, true)
}

func cottonBBoot(c *harborCanvas, x, y, w, outfit int, dye cottonBColor, right bool) {
	c.rect(x, y, w, 6, cottonBInk)
	c.rect(x+1, y+1, w-2, 1, dye.Main)
	body, toe := cottonBCoral, cottonBGold
	switch outfit {
	case 1:
		body = cottonBCoral
		if right {
			body = cottonBTeal
		}
	case 2:
		body, toe = dye.Shadow, cottonBGold
	case 3:
		body, toe = cottonBSilver, dye.Main
	case 4:
		body, toe = dye.Main, cottonBGold
	case 5:
		body, toe = cottonBInkSoft, cottonBTeal
	case 6:
		body, toe = cottonBWhite, dye.Main
	case 7:
		body, toe = cottonBWood, cottonBGrass
	default:
		body, toe = dye.Shadow, cottonBGold
	}
	c.rect(x+1, y+2, w-2, 2, body)
	c.rect(x+1, y+4, w-2, 1, toe)
	c.set(x+2, y+2, dye.Hi)
	c.set(x+w-2, y+3, cottonBWhite)
	c.rect(x+1, y+5, w-2, 1, cottonBInkSoft)
	if right {
		c.set(x+1, y+4, cottonBWhite)
	} else {
		c.set(x+w-2, y+4, dye.Hi)
	}
}

func cottonBOutfit(c *harborCanvas, b cottonBBuild, outfit int, dye cottonBColor, gender int) {
	switch harborClamp(outfit, 0, 7) {
	case 1:
		cottonBAcademy(c, b, dye, gender)
	case 2:
		cottonBMage(c, b, dye, gender)
	case 3:
		cottonBKnight(c, b, dye, gender)
	case 4:
		cottonBKimono(c, b, dye, gender)
	case 5:
		cottonBMech(c, b, dye, gender)
	case 6:
		cottonBDress(c, b, dye, gender)
	case 7:
		cottonBRanger(c, b, dye, gender)
	default:
		cottonBSailor(c, b, dye, gender)
	}
}

func cottonBSailor(c *harborCanvas, b cottonBBuild, dye cottonBColor, gender int) {
	w := b.TorsoR - b.TorsoL + 1
	c.rect(b.TorsoL-2, 35, w+4, 4, cottonBInk)
	c.rect(b.TorsoL-1, 36, w+2, 2, dye.Main)
	c.rect(b.TorsoL+1, 36, 3, 1, dye.Hi)
	cottonBBox(c, b.TorsoL, 38, w, 8, cottonBWhite)
	c.rect(b.TorsoL+1, 39, 3, 6, dye.Shadow)
	c.rect(b.TorsoR-3, 39, 3, 6, dye.Main)
	c.rect(b.TorsoL+4, 39, 2, 6, cottonBWhiteSh)
	c.rect(b.TorsoR-5, 39, 2, 6, cottonBWhiteSh)
	c.set(b.TorsoL+2, 40, cottonBGold)
	c.set(b.TorsoL+2, 42, cottonBGold)
	c.set(b.TorsoL+2, 44, cottonBGold)
	c.rect(b.TorsoL, 45, w, 2, cottonBInk)
	rows, flare := 5, 2
	if gender == 1 {
		flare = 0
	} else if gender == 2 {
		flare = 1
	}
	cottonBFlared(c, b.TorsoL, b.TorsoR, 45, rows, flare, dye.Main, dye.Shadow)
	if gender == 2 {
		c.rect(b.TorsoL+2, 48, w-6, 2, dye.Shadow)
	}
	c.rect(b.TorsoL+1, 48, w-2, 1, cottonBWhite)
	cottonBScarf(c, b, gender)
}

func cottonBAcademy(c *harborCanvas, b cottonBBuild, dye cottonBColor, gender int) {
	w := b.TorsoR - b.TorsoL + 1
	cottonBBox(c, b.TorsoL, 35, w, 10, cottonBWhite)
	c.rect(b.TorsoL+2, 38, w-4, 7, cottonBWhite)
	c.rect(b.TorsoL+1, 41, 2, 4, cottonBWhiteSh)
	c.rect(b.TorsoR-2, 41, 2, 4, cottonBWhiteSh)
	c.rect(b.TorsoL, 44, w, 2, cottonBInk)
	c.rect(b.TorsoL+1, 44, w-2, 3, cottonBSkirt)
	flare := 2
	if gender == 1 {
		flare = 1
	}
	if gender == 2 {
		for r := 0; r < 6; r++ {
			el, er := r/3, (r+1)/3
			x, ww := b.TorsoL-el, w+el+er
			if r == 5 {
				c.rect(x, 51, ww-3, 1, cottonBInk)
			} else {
				cottonBSideRow(c, x, 46+r, ww, cottonBSkirt)
			}
		}
		hemL, hemW := b.TorsoL, w+1
		c.rect(hemL, 49, hemW, 1, dye.Main)
	} else {
		cottonBFlared(c, b.TorsoL, b.TorsoR, 46, 6, flare, cottonBSkirt, cottonBSkirtSh)
		ex := flare * 3 / 5
		c.rect(b.TorsoL-ex+1, 49, w+2*ex-2, 1, dye.Main)
		c.set(b.TorsoL-ex+3, 49, dye.Hi)
	}
	c.rect(b.TorsoL+3, 44, w-6, 4, cottonBInk)
	c.rect(b.TorsoL+4, 44, w-8, 3, cottonBWhite)
	c.rect(b.TorsoL+4, 47, w-8, 1, cottonBWhiteSh)
	c.set(23, 38, dye.Main)
	c.set(24, 38, dye.Main)
	cottonBScarf(c, b, gender)
}

func cottonBScarf(c *harborCanvas, b cottonBBuild, gender int) {
	c.rect(21, 36, 6, 2, cottonBInk)
	c.rect(22, 36, 4, 2, cottonBScarfCol)
	c.set(23, 36, cottonBScarfHi)
	c.rect(23, 38, 2, 3, cottonBInk)
	c.rect(23, 38, 1, 3, cottonBScarfSh)
	if gender == 0 {
		c.rect(19, 40, 3, 2, cottonBInk)
		c.rect(27, 40, 3, 2, cottonBInk)
		c.rect(20, 40, 2, 1, cottonBScarfCol)
		c.rect(27, 40, 2, 1, cottonBScarfSh)
	} else if gender == 1 {
		c.rect(24, 40, 2, 4, cottonBInk)
		c.rect(24, 40, 1, 3, cottonBScarfSh)
	} else {
		c.line(22, 40, 20, 43, cottonBInk)
		c.line(25, 40, 27, 42, cottonBInk)
		c.set(21, 41, cottonBScarfCol)
		c.set(26, 41, cottonBScarfHi)
	}
}

func cottonBMage(c *harborCanvas, b cottonBBuild, dye cottonBColor, gender int) {
	w := b.TorsoR - b.TorsoL + 1
	c.rect(b.TorsoL-2, 35, w+4, 4, cottonBInk)
	c.rect(b.TorsoL-1, 36, w+2, 2, dye.Shadow)
	cottonBSideRow(c, b.TorsoL-2, 38, w+4, dye.Main)
	cottonBBox(c, b.TorsoL, 39, w, 7, dye.Main)
	c.rect(b.TorsoL+1, 40, 2, 5, dye.Shadow)
	c.rect(b.TorsoR-2, 40, 2, 5, dye.Hi)
	rows, flare := 10, 4
	if gender == 1 {
		rows, flare = 8, 2
	}
	if gender == 2 {
		rows = 9
		for i := 0; i < rows; i++ {
			ex := 4 * i / (rows - 1)
			x, ww := b.TorsoL-ex-1, w+ex*2+1
			if i == rows-1 {
				c.rect(x, 44+i, ww, 1, cottonBInk)
			} else {
				cottonBSideRow(c, x, 44+i, ww, dye.Main)
			}
		}
	} else {
		cottonBFlared(c, b.TorsoL, b.TorsoR, 44, rows, flare, dye.Main, dye.Shadow)
	}
	cutTop, cutBot := 47, 44+rows-1
	for y := cutTop; y <= cutBot; y++ {
		hw := (y - cutTop) * (b.TorsoR - b.TorsoL) / 14
		c.rect(23-hw, y, hw*2+2, 1, cottonBInk)
		c.rect(24-hw, y, harborMax(0, hw*2-1), 1, cottonBSkirtSh)
	}
	c.line(b.TorsoL+4, 36, 23, 42, cottonBSilver)
	c.line(b.TorsoR-4, 36, 24, 42, cottonBSilver)
	c.line(b.TorsoL+3, 36, 23, 43, cottonBInk)
	c.rect(27, 39, 3, 3, cottonBInk)
	c.set(28, 40, cottonBGold)
	c.set(27, 41, cottonBGold)
	c.set(29, 39, cottonBWhite)
	c.rect(b.TorsoL-1, 43, w+2, 2, cottonBInk)
	c.rect(b.TorsoL, 43, w, 1, dye.Hi)
}

func cottonBKnight(c *harborCanvas, b cottonBBuild, dye cottonBColor, gender int) {
	w := b.TorsoR - b.TorsoL + 1
	pl, pw := b.TorsoL-2, 7
	pr := b.TorsoR - 4
	if gender == 2 {
		pl, pw, pr = b.TorsoL-3, 9, b.TorsoR-3
	} else if gender == 1 {
		pl, pw, pr = b.TorsoL-2, 8, b.TorsoR-5
	}
	cottonBBox(c, pl, 35, pw, 5, dye.Main)
	c.rect(pl+2, 36, pw-4, 1, cottonBWhite)
	if gender == 0 {
		cottonBBox(c, b.TorsoR-pw+2, 35, pw, 5, dye.Main)
		c.rect(b.TorsoR-pw+4, 36, pw-4, 1, cottonBWhite)
	} else {
		cottonBBox(c, pr, 35, cottonBPauldronWidth(b), 5, dye.Main)
		c.rect(pr+1, 36, 4, 1, cottonBWhite)
	}
	cottonBBox(c, b.TorsoL, 37, w, 9, dye.Shadow)
	cottonBBox(c, b.TorsoL+2, 38, w-4, 7, dye.Main)
	c.rect(b.TorsoL+3, 39, 2, 5, dye.Hi)
	c.rect(23, 39, 2, 6, cottonBInk)
	c.rect(23, 40, 1, 4, cottonBWhite)
	c.rect(b.TorsoL, 44, w, 2, cottonBInk)
	c.rect(b.TorsoL+1, 44, w-2, 1, cottonBGold)
	centerL, centerW := b.TorsoL+4, w-8
	cottonBBox(c, centerL, 45, centerW, 5, dye.Shadow)
	c.rect(centerL+1, 46, centerW-2, 1, cottonBSilverSh)
	tassetY, tassetH := 45, 5
	if gender == 0 {
		tassetH = 6
	} else if gender == 2 {
		tassetH = 7
	}
	cottonBBox(c, b.TorsoL-2, tassetY, 6, tassetH, dye.Shadow)
	c.rect(b.TorsoL-1, tassetY+1, 1, tassetH-2, cottonBSilver)
	if gender != 2 {
		cottonBBox(c, b.TorsoR-3, tassetY, 6, 5, dye.Shadow)
		c.rect(b.TorsoR-1, tassetY+1, 1, 3, cottonBSilver)
	} else {
		cottonBBox(c, b.TorsoR-1, 45, 3, 5, dye.Main)
	}
}

func cottonBPauldronWidth(b cottonBBuild) int {
	if b.FistR > 3 {
		return 7
	}
	if b.TorsoR-b.TorsoL < 13 {
		return 6
	}
	return 6
}

func cottonBKimono(c *harborCanvas, b cottonBBuild, dye cottonBColor, gender int) {
	w := b.TorsoR - b.TorsoL + 1
	cottonBBox(c, b.TorsoL, 35, w, 10, dye.Main)
	cottonBStroke(c, []cottonBPoint{{b.TorsoL + 1, 35}, {28, 42}, {24, 44}},
		1, cottonBInk)
	cottonBStroke(c, []cottonBPoint{{b.TorsoL + 1, 35}, {28, 42}, {24, 44}},
		0, cottonBWhite)
	cottonBStroke(c, []cottonBPoint{{b.TorsoR - 1, 35}, {19, 43}},
		1, cottonBInk)
	cottonBStroke(c, []cottonBPoint{{b.TorsoR - 1, 35}, {19, 43}},
		0, cottonBWhiteSh)
	cottonBBox(c, b.TorsoL, 43, w, 4, dye.Shadow)
	c.rect(b.TorsoL+1, 44, w-2, 1, cottonBWhite)
	c.rect(b.TorsoL+1, 45, w-2, 1, cottonBCoral)
	c.rect(22, 43, 4, 3, cottonBInk)
	c.set(23, 44, cottonBGold)
	c.set(24, 44, cottonBGoldSh)
	drapeH := 7
	if gender == 1 {
		drapeH = 4
	}
	cottonBBox(c, b.TorsoL-3, 40, 3, drapeH, dye.Main)
	cottonBBox(c, b.TorsoR+1, 40, 3, drapeH-1, dye.Shadow)
	if gender == 0 {
		cottonBFlared(c, b.TorsoL, b.TorsoR, 46, 7, 3, dye.Main, dye.Shadow)
	} else if gender == 1 {
		cottonBBox(c, b.TorsoL, 46, w, 4, dye.Shadow)
		c.rect(23, 47, 2, 4, cottonBInk)
	} else {
		for i := 0; i < 6; i++ {
			x := b.TorsoL - i/2 - 1
			cottonBSideRow(c, x, 46+i, w+i+1, dye.Main)
		}
		c.rect(b.TorsoL-1, 51, w+4, 1, cottonBInk)
	}
	c.set(29, 39, cottonBScarfCol)
	c.set(30, 39, cottonBScarfHi)
}

func cottonBMech(c *harborCanvas, b cottonBBuild, dye cottonBColor, gender int) {
	w := b.TorsoR - b.TorsoL + 1
	cottonBBox(c, b.TorsoL, 35, w, 14, dye.Main)
	c.rect(b.TorsoL+1, 36, w-2, 1, dye.Hi)
	cottonBBox(c, b.TorsoL+3, 38, w-6, 8, dye.Shadow)
	c.rect(b.TorsoL+3, 36, 2, 3, cottonBGold)
	c.rect(b.TorsoR-4, 36, 2, 3, cottonBGoldSh)
	c.rect(23, 38, 2, 8, cottonBSilverSh)
	c.set(23, 39, cottonBSilver)
	cottonBBox(c, b.TorsoL+4, 41, 3, 3, dye.Main)
	c.set(b.TorsoL+5, 42, cottonBTeal)
	cottonBBox(c, b.TorsoR-6, 41, 3, 3, dye.Main)
	c.set(b.TorsoR-5, 42, cottonBCoral)
	c.rect(b.TorsoL, 46, w, 2, cottonBInk)
	c.rect(b.TorsoL+1, 46, w-2, 1, cottonBGoldSh)
	c.rect(23, 46, 2, 2, cottonBGold)
	if gender == 0 {
		cottonBBox(c, b.TorsoL, 48, 4, 4, dye.Shadow)
		cottonBBox(c, b.TorsoR-3, 48, 4, 4, dye.Shadow)
		cottonBBox(c, b.TorsoL-2, 44, 4, 5, cottonBWood)
	} else if gender == 1 {
		cottonBBox(c, b.TorsoL, 48, 5, 4, dye.Shadow)
		cottonBBox(c, b.TorsoR-4, 48, 5, 4, dye.Shadow)
		cottonBBox(c, b.TorsoL, 47, 4, 5, dye.Shadow)
	} else {
		cottonBBox(c, b.TorsoL-2, 42, 4, 5, cottonBWood)
		cottonBBox(c, b.TorsoR-2, 45, 5, 6, dye.Shadow)
		c.rect(b.TorsoL+3, 49, 4, 3, dye.Main)
	}
	c.set(b.TorsoL+2, 45, cottonBWhite)
	c.set(b.TorsoR-3, 45, cottonBTeal)
}

func cottonBDress(c *harborCanvas, b cottonBBuild, dye cottonBColor, gender int) {
	w := b.TorsoR - b.TorsoL + 1
	rf, rw := b.TorsoL-3, w+6
	if gender == 1 {
		rf, rw = b.TorsoL-1, w+2
	} else if gender == 2 {
		rf, rw = b.TorsoL-2, w+3
	}
	cottonBBox(c, rf, 35, rw, 4, cottonBWhite)
	c.rect(rf+2, 36, rw-4, 1, dye.Hi)
	cottonBBox(c, b.TorsoL+1, 36, w-2, 8, dye.Main)
	c.rect(23, 37, 2, 6, cottonBWhite)
	c.set(23, 38, cottonBWhiteSh)
	c.set(24, 40, dye.Hi)
	c.rect(b.TorsoL+1, 43, w-2, 2, dye.Hi)
	c.rect(22, 43, 4, 3, cottonBInk)
	c.set(23, 44, cottonBGold)
	c.set(24, 44, cottonBGoldSh)
	if gender == 0 {
		cottonBFlared(c, b.TorsoL, b.TorsoR, 45, 8, 5, dye.Main, dye.Shadow)
		c.rect(b.TorsoL-3, 50, w+6, 1, cottonBWhite)
		c.rect(b.TorsoL-2, 51, w+4, 1, cottonBWhiteSh)
	} else if gender == 1 {
		cottonBFlared(c, b.TorsoL+1, b.TorsoR-1, 45, 8, 2, dye.Shadow, dye.Main)
		c.rect(b.TorsoL+3, 47, 2, 4, dye.Hi)
		c.rect(b.TorsoR-4, 47, 2, 4, dye.Hi)
	} else {
		for i := 0; i < 8; i++ {
			exl, exr := i/2, (i+1)/2
			x, ww := b.TorsoL-exl, b.TorsoR+exr-b.TorsoL+1
			if i == 7 {
				cottonBSideRow(c, x, 45+i, ww, dye.Main)
				c.rect(x+1, 45+i, ww/2+1, 1, cottonBWhite)
			} else {
				cottonBSideRow(c, x, 45+i, ww, dye.Main)
			}
		}
		c.rect(b.TorsoR+1, 51, 5, 1, cottonBInk)
	}
	c.set(b.TorsoL-2, 36, dye.Main)
	c.set(b.TorsoR+2, 37, dye.Hi)
}

func cottonBRanger(c *harborCanvas, b cottonBBuild, dye cottonBColor, gender int) {
	w := b.TorsoR - b.TorsoL + 1
	if gender == 0 {
		cottonBBox(c, b.TorsoR-2, 35, 6, 15, dye.Shadow)
		for i := 0; i < 3; i++ {
			c.rect(b.TorsoR+2-i*2, 50+i, 2, 1, cottonBInk)
		}
	} else if gender == 1 {
		c.rect(b.TorsoL-2, 35, w+4, 5, cottonBInk)
		c.rect(b.TorsoL-1, 36, w+2, 3, dye.Shadow)
		cottonBSideRow(c, b.TorsoL-1, 38, w+2, dye.Main)
	} else {
		cottonBBox(c, b.TorsoL-4, 36, 5, 17, dye.Shadow)
		c.rect(b.TorsoL-2, 38, 1, 12, dye.Hi)
		c.rect(b.TorsoL-3, 52, 3, 1, cottonBInk)
	}
	cottonBBox(c, b.TorsoL, 35, w, 11, dye.Main)
	cottonBStroke(c, []cottonBPoint{{b.TorsoL + 2, 36}, {b.TorsoR - 2, 44}},
		1, cottonBInk)
	cottonBStroke(c, []cottonBPoint{{b.TorsoL + 2, 36}, {b.TorsoR - 2, 44}},
		0, cottonBWood)
	c.rect(b.TorsoL, 44, w, 2, cottonBInk)
	c.rect(b.TorsoL+1, 44, w-2, 1, cottonBWood)
	c.rect(22, 44, 4, 2, cottonBGold)
	c.set(23, 44, cottonBWhite)
	cottonBBox(c, b.TorsoL, 46, w/2-1, 6, dye.Shadow)
	cottonBBox(c, b.TorsoL+w/2+1, 46, w-w/2-2, 4, dye.Main)
	c.rect(b.TorsoL+2, 49, 2, 1, cottonBGrass)
	cottonBBox(c, b.TorsoL-2, 45, 5, 5, cottonBWood)
	c.set(b.TorsoL-1, 46, cottonBGold)
	c.set(b.TorsoR-2, 40, cottonBGrass)
}

func cottonBArm(c *harborCanvas, pts []cottonBPoint, r, fistR int, sleeve, cuff color.RGBA, skin cottonBColor, hx, hy int) {
	if r > 0 {
		cottonBStroke(c, pts, r, cottonBInk)
		cottonBStroke(c, pts, r-1, sleeve)
		last, prev := pts[len(pts)-1], pts[len(pts)-2]
		c.line(prev.X, prev.Y, last.X, last.Y, cuff)
	}
	cottonBFist(c, hx, hy, fistR, skin)
}

func cottonBSleeve(outfit int, dye cottonBColor) (color.RGBA, color.RGBA) {
	switch outfit {
	case 2, 4, 5, 7:
		return dye.Main, dye.Hi
	case 3:
		return cottonBSilverSh, cottonBSilver
	case 6:
		return cottonBWhite, dye.Main
	default:
		return cottonBWhite, dye.Main
	}
}

func cottonBPose(c *harborCanvas, b cottonBBuild, pose, outfit int, dye cottonBColor, skin cottonBColor) {
	sr, fr := b.SleeveR+1, b.FistR
	if (outfit == 2 || outfit == 4) && sr < 4 {
		sr++
	}
	sleeve, cuff := cottonBSleeve(outfit, dye)
	shL, shR := b.TorsoL+1, b.TorsoR-1
	hl, hr := b.HandL, b.HandR
	switch pose {
	case 1:
		cottonBArm(c, []cottonBPoint{{shL, 36}, {b.TorsoL - 1, 41}, {b.TorsoL, 43}},
			sr, fr, sleeve, cuff, skin, hl, 43)
		cottonBArm(c, []cottonBPoint{{shR, 36}, {b.TorsoR + 2, 35}, {39, 34}, {40, 32}},
			sr, fr, sleeve, cuff, skin, 41, 31)
	case 2:
		hlx, hrx := hl+1, hr-1
		cottonBArm(c, []cottonBPoint{{shL, 36}, {b.TorsoL - 3, 41}, {hlx, 44}},
			sr, fr, sleeve, cuff, skin, hlx, 44)
		cottonBArm(c, []cottonBPoint{{shR, 36}, {b.TorsoR + 2, 41}, {hrx, 44}},
			sr, fr, sleeve, cuff, skin, hrx, 44)
	case 3:
		cottonBArm(c, []cottonBPoint{{shL, 36}, {b.TorsoL - 1, 39}, {b.TorsoL, 41}},
			sr, fr, sleeve, cuff, skin, hl, 41)
		cottonBArm(c, []cottonBPoint{{shR, 36}, {b.TorsoR + 2, 37}, {38, 36}},
			sr, fr, sleeve, cuff, skin, 41, 34)
	case 4:
		cottonBArm(c, []cottonBPoint{{shL, 36}, {b.TorsoL - 3, 42}, {hl + 2, 45}},
			sr, fr, sleeve, cuff, skin, hl+1, 46)
		cottonBArm(c, []cottonBPoint{{shR, 36}, {b.TorsoR - 2, 40}, {31, 41}},
			sr, fr, sleeve, cuff, skin, 29, 42)
	default:
		cottonBArm(c, []cottonBPoint{{shL, 36}, {b.TorsoL - 1, 39}, {b.TorsoL, 41}},
			sr, fr, sleeve, cuff, skin, hl, 41)
		cottonBArm(c, []cottonBPoint{{shR, 36}, {b.TorsoR + 1, 39}, {b.TorsoR, 41}},
			sr, fr, sleeve, cuff, skin, hr, 41)
	}
}

func cottonBHand(b cottonBBuild, pose int) (int, int) {
	switch pose {
	case 1:
		return 41, 31
	case 3:
		return 41, 34
	case 2:
		return b.HandR - 1, 44
	case 4:
		return 29, 42
	default:
		return b.HandR, 41
	}
}

func cottonBProp(c *harborCanvas, b cottonBBuild, pose, prop int) {
	hx, hy := cottonBHand(b, pose)
	switch harborClamp(prop, 0, 5) {
	case 1:
		cottonBLantern(c, hx, hy)
	case 2:
		cottonBBouquet(c, hx, hy)
	case 3:
		cottonBStaff(c, hx)
	case 4:
		cottonBSword(c, hx, hy)
	case 5:
		cottonBLetter(c, hx, hy)
	}
}

func cottonBLantern(c *harborCanvas, hx, hy int) {
	x := harborClamp(hx+2, 30, 40)
	y := harborClamp(hy+3, 38, 47)
	c.line(hx, hy, x+2, y, cottonBInkSoft)
	c.rect(x+1, y-1, 4, 1, cottonBGoldSh)
	cottonBBox(c, x, y, 6, 8, cottonBLanternCol)
	c.rect(x+1, y+1, 4, 1, cottonBCoral)
	c.rect(x+2, y+2, 2, 3, cottonBWhite)
	c.set(x+2, y+2, cottonBGold)
	c.rect(x+1, y+6, 4, 1, cottonBCoral)
}

func cottonBBouquet(c *harborCanvas, hx, hy int) {
	bx := harborClamp(hx+2, 34, 42)
	by := harborClamp(hy-1, 36, 44)
	c.line(bx-1, by+2, hx, hy, cottonBInk)
	c.line(bx+1, by+2, hx+1, hy, cottonBInk)
	c.set(bx-1, by+3, cottonBGrass)
	c.set(bx+1, by+3, cottonBGrassSh)
	c.disc(bx, by, 4, cottonBInk)
	c.disc(bx-2, by-1, 2, cottonBScarfCol)
	c.disc(bx+2, by, 2, cottonBGold)
	c.disc(bx, by+2, 2, cottonBTeal)
	c.disc(bx, by-2, 2, cottonBWhite)
	c.set(bx, by, cottonBGold)
	c.set(bx-2, by-1, cottonBScarfHi)
	cottonBBox(c, bx-2, by+3, 5, 3, cottonBWhite)
	c.rect(bx-1, by+4, 3, 1, cottonBWhiteSh)
	c.set(hx, hy-1, cottonBScarfCol)
}

func cottonBStaff(c *harborCanvas, hx int) {
	x := harborClamp(hx+2, 35, 43)
	c.rect(x-1, 20, 3, 36, cottonBInk)
	c.rect(x, 21, 1, 34, cottonBWood)
	for y := 25; y < 46; y += 8 {
		c.set(x, y, cottonBGold)
	}
	c.disc(x, 18, 4, cottonBInk)
	c.disc(x, 18, 3, cottonBTeal)
	c.disc(x, 18, 2, cottonBScarfCol)
	c.set(x, 18, cottonBWhite)
	c.set(x-1, 17, cottonBScarfHi)
	c.set(x+1, 19, cottonBGold)
	c.rect(x-2, 23, 5, 1, cottonBInk)
	c.rect(x-1, 23, 3, 1, cottonBScarfCol)
	if hx == 41 {
		c.set(x, 21, cottonBGold)
	}
}

func cottonBSword(c *harborCanvas, hx, hy int) {
	tx, ty := harborMin(43, hx+4), harborMax(22, hy-10)
	blade := []cottonBPoint{{hx + 1, hy - 2}, {tx, ty}}
	cottonBStroke(c, blade, 1, cottonBInk)
	cottonBStroke(c, blade, 0, cottonBWhite)
	c.line(hx+1, hy-2, tx, ty, cottonBTeal)
	c.line(hx-1, hy-2, hx+3, hy+1, cottonBInk)
	c.line(hx, hy-2, hx+2, hy, cottonBGold)
	c.line(hx, hy, hx-2, hy+3, cottonBInk)
	c.set(hx-1, hy+2, cottonBCoral)
	c.set(hx-1, hy+1, cottonBGoldSh)
}

func cottonBLetter(c *harborCanvas, hx, hy int) {
	x := harborClamp(hx+2, 31, 40)
	y := harborClamp(hy-4, 30, 43)
	cottonBBox(c, x, y, 7, 5, cottonBPaper)
	c.line(x+1, y+1, x+3, y+3, cottonBWhiteSh)
	c.line(x+6, y+1, x+4, y+3, cottonBWhiteSh)
	c.rect(x+4, y+2, 2, 2, cottonBCoral)
	c.set(x+4, y+3, cottonBScarfSh)
}

func cottonBJewel(c *harborCanvas, b cottonBBuild, gender, jewel int, dye cottonBColor) {
	j := harborClamp(jewel, 0, 7)
	xr := b.TorsoR - 3
	xl := b.TorsoL + 2
	if gender == 1 {
		xl, xr = b.TorsoL+3, b.TorsoR-4
	} else if gender == 2 {
		xl++
	}
	switch j {
	case 1:
		c.rect(xr-1, 39, 3, 1, cottonBGold)
		c.rect(xr, 38, 1, 3, cottonBGold)
		c.set(xr, 39, cottonBWhite)
	case 2:
		cottonBBox(c, xr-1, 40, 4, 4, cottonBWhite)
		c.set(xr, 41, cottonBGold)
		c.set(xr+1, 42, cottonBScarfCol)
	case 3:
		c.rect(xl-1, 46, 3, 2, cottonBInk)
		c.rect(xl+2, 46, 3, 2, cottonBInk)
		c.set(xl, 46, cottonBTeal)
		c.set(xl+3, 46, cottonBTeal)
		c.set(xl+1, 47, cottonBGold)
	case 4:
		c.disc(xl, 40, 2, cottonBInk)
		c.disc(xl, 40, 1, cottonBScarfCol)
		c.set(xl, 40, cottonBGold)
		c.set(xl+1, 41, cottonBGrass)
	case 5:
		c.line(xr, 42, xr+3, 37, cottonBInk)
		c.line(xr+1, 42, xr+3, 38, cottonBWhite)
		c.set(xr+2, 40, cottonBTeal)
		c.set(xr+2, 38, dye.Main)
	case 6:
		cottonBBox(c, xr-1, 39, 3, 5, dye.Shadow)
		c.set(xr, 40, cottonBWhite)
		c.set(xr, 41, cottonBTeal)
		c.set(xr, 42, cottonBScarfCol)
	case 7:
		c.rect(xr-2, 43, 6, 2, cottonBInk)
		c.rect(xr-1, 42, 4, 2, dye.Main)
		c.rect(xr-1, 45, 4, 1, cottonBInk)
		c.set(xr+1, 43, cottonBGold)
	}
}
