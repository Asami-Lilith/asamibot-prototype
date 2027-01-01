package arcade

import "image/color"

type cottonHeadTone struct {
	hair, hairShadow, line color.RGBA
	skin, skinShadow       color.RGBA
	ear, earShadow         color.RGBA
}

func cottonHeadRGB(hex uint32) color.RGBA {
	return color.RGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}

func cottonHeadColors(d dollSpec) cottonHeadTone {
	p := cottonHeadTone{
		hair:       cottonHeadRGB(0xDF719A),
		hairShadow: cottonHeadRGB(0xAF547B),
		line:       cottonHeadRGB(0x49364D),
		skin:       cottonHeadRGB(0xFFE6D2),
		skinShadow: cottonHeadRGB(0xF3C7B8),
		ear:        cottonHeadRGB(0xFFF4E7),
		earShadow:  cottonHeadRGB(0xDCC5CC),
	}
	switch d.Skin {
	case 1:
		p.skin, p.skinShadow = cottonHeadRGB(0xFFD5BF), cottonHeadRGB(0xECB3A3)
	case 2:
		p.skin, p.skinShadow = cottonHeadRGB(0xE8B48F), cottonHeadRGB(0xCC9274)
	case 3:
		p.skin, p.skinShadow = cottonHeadRGB(0xBF8365), cottonHeadRGB(0x9B6352)
	case 4:
		p.skin, p.skinShadow = cottonHeadRGB(0x855548), cottonHeadRGB(0x673D38)
	}
	hair := [10][2]color.RGBA{
		{cottonHeadRGB(0x3A4D70), cottonHeadRGB(0x28354F)},
		{cottonHeadRGB(0xDFE1E8), cottonHeadRGB(0xB7BBC9)},
		{cottonHeadRGB(0x9B6A52), cottonHeadRGB(0x744A3B)},
		{cottonHeadRGB(0xDF719A), cottonHeadRGB(0xAF547B)},
		{cottonHeadRGB(0xC96D54), cottonHeadRGB(0x98503F)},
		{cottonHeadRGB(0xB79AD8), cottonHeadRGB(0x8A6FAF)},
		{cottonHeadRGB(0x65B5A0), cottonHeadRGB(0x448676)},
		{cottonHeadRGB(0xE6B857), cottonHeadRGB(0xB9853E)},
		{cottonHeadRGB(0x8DC8DF), cottonHeadRGB(0x619BB8)},
		{cottonHeadRGB(0x8C6A9C), cottonHeadRGB(0x664A74)},
	}
	p.hair, p.hairShadow = hair[d.Color][0], hair[d.Color][1]
	if d.Race == 0 && d.Color == 3 {
		p.hair = cottonHeadRGB(0xE7C5C8)
		p.hairShadow = cottonHeadRGB(0xBDA3C8)
		p.line = cottonHeadRGB(0x9A6271)
		p.earShadow = cottonHeadRGB(0xD9BFD0)
	}
	return p
}

func cottonHeadMask(w, h int) []bool {
	if w <= 0 || h <= 0 {
		return nil
	}
	return make([]bool, w*h)
}

func cottonHeadMaskRows(m []bool, w, h int, rows ...[3]int) {
	if len(m) != w*h {
		return
	}
	for _, row := range rows {
		y, x0, x1 := row[0], row[1], row[2]
		if y < 0 || y >= h {
			continue
		}
		if x0 < 0 {
			x0 = 0
		}
		if x1 >= w {
			x1 = w - 1
		}
		for x := x0; x <= x1; x++ {
			m[y*w+x] = true
		}
	}
}

func cottonHeadMirrorRows(m []bool, w, h int, rows ...[3]int) {
	mirrored := make([][3]int, 0, len(rows))
	for _, row := range rows {
		mirrored = append(mirrored, [3]int{row[0], 46 - row[2], 46 - row[1]})
	}
	cottonHeadMaskRows(m, w, h, mirrored...)
}

func cottonHeadPaintShape(c *harborCanvas, m []bool, fill, line color.RGBA) []bool {
	inner := make([]bool, len(m))
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			i := y*c.w + x
			if !m[i] {
				continue
			}
			edge := x == 0 || y == 0 || x == c.w-1 || y == c.h-1 ||
				!m[i-1] || !m[i+1] || !m[i-c.w] || !m[i+c.w]
			if edge {
				c.set(x, y, line)
			} else {
				inner[i] = true
				c.set(x, y, fill)
			}
		}
	}
	return inner
}

func cottonHeadPaintMask(c *harborCanvas, m []bool, co color.RGBA) {
	if len(m) != c.w*c.h {
		return
	}
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			if m[y*c.w+x] {
				c.set(x, y, co)
			}
		}
	}
}

func cottonHeadPaintArea(c *harborCanvas, m []bool, x, y, w, h int, co color.RGBA) {
	if len(m) != c.w*c.h {
		return
	}
	for yy := y; yy < y+h; yy++ {
		if yy < 0 || yy >= c.h {
			continue
		}
		for xx := x; xx < x+w; xx++ {
			if xx >= 0 && xx < c.w && m[yy*c.w+xx] {
				c.set(xx, yy, co)
			}
		}
	}
}

func cottonHeadCatEars(c *harborCanvas, p cottonHeadTone) {
	rows := [][3]int{
		{2, 12, 14}, {3, 11, 15}, {4, 10, 16}, {5, 10, 15},
		{6, 9, 16}, {7, 9, 17}, {8, 8, 18}, {9, 8, 19},
		{10, 7, 20}, {11, 7, 20}, {12, 7, 20}, {13, 8, 20}, {14, 9, 20},
	}
	m := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(m, c.w, c.h, rows...)
	cottonHeadMirrorRows(m, c.w, c.h, rows...)
	cottonHeadPaintShape(c, m, p.hair, p.line)

	innerRows := [][3]int{
		{4, 12, 13}, {5, 11, 13}, {6, 11, 14}, {7, 11, 15},
		{8, 11, 15}, {9, 11, 14}, {10, 12, 14}, {11, 13, 13},
	}
	innerMask := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(innerMask, c.w, c.h, innerRows...)
	cottonHeadMirrorRows(innerMask, c.w, c.h, innerRows...)
	cottonHeadPaintMask(c, innerMask, cottonHeadRGB(0xFFEAF0))
	shadowRows := [][3]int{{8, 15, 15}, {9, 14, 14}, {10, 14, 14}}
	shadow := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(shadow, c.w, c.h, shadowRows...)
	cottonHeadMirrorRows(shadow, c.w, c.h, shadowRows...)
	cottonHeadPaintMask(c, shadow, cottonHeadRGB(0xF2C6D4))
}

func cottonHeadRabbitEars(c *harborCanvas, p cottonHeadTone) {
	rows := [][3]int{
		{1, 12, 14}, {2, 11, 15}, {3, 10, 16}, {4, 9, 17},
		{5, 9, 17}, {6, 8, 18}, {7, 8, 18}, {8, 8, 18},
		{9, 8, 18}, {10, 8, 19}, {11, 8, 19}, {12, 9, 19},
		{13, 10, 18}, {14, 11, 17},
	}
	m := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(m, c.w, c.h, rows...)
	cottonHeadMirrorRows(m, c.w, c.h, rows...)
	cottonHeadPaintShape(c, m, p.hair, p.line)
	insideRows := [][3]int{
		{3, 12, 14}, {4, 11, 15}, {5, 11, 15}, {6, 10, 16},
		{7, 10, 16}, {8, 10, 16}, {9, 10, 16}, {10, 11, 16},
	}
	inside := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(inside, c.w, c.h, insideRows...)
	cottonHeadMirrorRows(inside, c.w, c.h, insideRows...)
	cottonHeadPaintMask(c, inside, p.ear)
	shade := cottonHeadMask(c.w, c.h)
	shadeRows := [][3]int{{7, 15, 16}, {8, 15, 16}, {9, 15, 16}}
	cottonHeadMaskRows(shade, c.w, c.h, shadeRows...)
	cottonHeadMirrorRows(shade, c.w, c.h, shadeRows...)
	cottonHeadPaintMask(c, shade, p.earShadow)
}

func cottonHeadElfEars(c *harborCanvas, p cottonHeadTone) {
	rows := [][3]int{
		{19, 5, 8}, {20, 4, 10}, {21, 4, 12}, {22, 5, 12}, {23, 6, 12},
		{24, 7, 12}, {25, 8, 12}, {26, 9, 12}, {27, 10, 12},
	}
	m := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(m, c.w, c.h, rows...)
	cottonHeadMirrorRows(m, c.w, c.h, rows...)
	cottonHeadPaintShape(c, m, p.skin, p.line)
	innerRows := [][3]int{{21, 7, 10}, {22, 8, 11}, {23, 8, 11}, {24, 9, 11}, {25, 9, 11}}
	inner := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(inner, c.w, c.h, innerRows...)
	cottonHeadMirrorRows(inner, c.w, c.h, innerRows...)
	cottonHeadPaintMask(c, inner, p.skinShadow)
}

func cottonHeadFinEars(c *harborCanvas, p cottonHeadTone) {
	rows := [][3]int{
		{17, 10, 10}, {18, 8, 11}, {19, 6, 12}, {20, 4, 12},
		{21, 3, 12}, {22, 5, 12}, {23, 4, 12}, {24, 6, 12},
		{25, 8, 12}, {26, 10, 12},
	}
	m := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(m, c.w, c.h, rows...)
	cottonHeadMirrorRows(m, c.w, c.h, rows...)
	inner := cottonHeadPaintShape(c, m, cottonHeadRGB(0x79D6C8), p.line)
	shadeRows := [][3]int{
		{19, 8, 10}, {20, 6, 10}, {21, 5, 10}, {22, 7, 10},
		{23, 6, 10}, {24, 8, 10},
	}
	shade := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(shade, c.w, c.h, shadeRows...)
	cottonHeadMirrorRows(shade, c.w, c.h, shadeRows...)
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			if shade[y*c.w+x] && inner[y*c.w+x] {
				c.set(x, y, cottonHeadRGB(0x4D9FA6))
			}
		}
	}
	c.set(5, 20, cottonHeadRGB(0xD5F5EC))
	c.set(41, 20, cottonHeadRGB(0xD5F5EC))
}

func cottonHeadDragonHorns(c *harborCanvas, p cottonHeadTone) {
	rows := [][3]int{
		{4, 11, 12}, {5, 10, 13}, {6, 9, 14}, {7, 8, 15},
		{8, 8, 16}, {9, 9, 17}, {10, 10, 18}, {11, 11, 19},
		{12, 12, 20}, {13, 13, 21}, {14, 15, 22},
	}
	m := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(m, c.w, c.h, rows...)
	cottonHeadMirrorRows(m, c.w, c.h, rows...)
	inner := cottonHeadPaintShape(c, m, cottonHeadRGB(0xE9D6CA), p.line)
	shadeRows := [][3]int{{8, 12, 15}, {9, 13, 16}, {10, 14, 17}}
	shade := cottonHeadMask(c.w, c.h)
	cottonHeadMaskRows(shade, c.w, c.h, shadeRows...)
	cottonHeadMirrorRows(shade, c.w, c.h, shadeRows...)
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			if shade[y*c.w+x] && inner[y*c.w+x] {
				c.set(x, y, cottonHeadRGB(0xBE9FB0))
			}
		}
	}
}

func cottonHeadEars(c *harborCanvas, d dollSpec, p cottonHeadTone) {
	switch d.Race {
	case 1:
		cottonHeadCatEars(c, p)
	case 2:
		cottonHeadRabbitEars(c, p)
	case 3:
		cottonHeadElfEars(c, p)
	case 4:
		cottonHeadFinEars(c, p)
	case 5:
		cottonHeadDragonHorns(c, p)
	}
}

func cottonHeadEyes(c *harborCanvas, d dollSpec) {
	eyes := [8][4]color.RGBA{
		{cottonHeadRGB(0x233B6B), cottonHeadRGB(0x2F6EA5), cottonHeadRGB(0x59C2BC), cottonHeadRGB(0xA8ECCB)},
		{cottonHeadRGB(0x7A4A24), cottonHeadRGB(0xC47A32), cottonHeadRGB(0xEBB85E), cottonHeadRGB(0xFFE0A0)},
		{cottonHeadRGB(0x23664B), cottonHeadRGB(0x3F9C69), cottonHeadRGB(0x75CF96), cottonHeadRGB(0xB5ECCA)},
		{cottonHeadRGB(0x4C3A7A), cottonHeadRGB(0x8160B5), cottonHeadRGB(0xB196DA), cottonHeadRGB(0xDDC6F2)},
		{cottonHeadRGB(0x78304F), cottonHeadRGB(0xB74975), cottonHeadRGB(0xDF8AA7), cottonHeadRGB(0xF6BDD2)},
		{cottonHeadRGB(0x4D5264), cottonHeadRGB(0x7E889D), cottonHeadRGB(0xB3BDCB), cottonHeadRGB(0xE3EAF1)},
		{cottonHeadRGB(0x86611E), cottonHeadRGB(0xCF9B34), cottonHeadRGB(0xE9C35D), cottonHeadRGB(0xFFF0AE)},
		{cottonHeadRGB(0x44281F), cottonHeadRGB(0x7D4D35), cottonHeadRGB(0xB57D5C), cottonHeadRGB(0xE0B69B)},
	}
	left := eyes[0]
	if d.Eye < 8 {
		left = eyes[d.Eye]
	}
	right := left
	if d.Eye == 8 {
		right = eyes[6]
	}
	lash := cottonHeadRGB(0x4A302D)
	spark := cottonHeadRGB(0xFFF9F2)
	for side := 0; side < 2; side++ {
		irisX, lashX := 16, 15
		tones := left
		if side == 1 {
			irisX, lashX, tones = 27, 27, right
		}
		if d.Face == 2 && side == 1 {
			c.rect(lashX, 25, 5, 2, lash)
			c.rect(28, 27, 3, 1, lash)
			c.set(29, 28, lash)
			continue
		}
		lashH, irisY := 2, 27
		if d.Face == 4 {
			lashH, irisY = 3, 28
		}
		c.rect(lashX, 25, 5, lashH, lash)
		for row := 0; row < 4; row++ {
			c.rect(irisX, irisY+row, 4, 1, tones[row])
		}
		sparkX := irisX
		if side == 1 {
			sparkX = irisX + 3
		}
		c.set(sparkX, irisY, spark)
	}
	blush := cottonHeadRGB(0xF39CA7)
	blushX, blushY := cottonHeadBlushOrigin(cottonHeadShape(d))
	switch d.Gender {
	case 0:
		c.rect(blushX, blushY, 2, 2, blush)
		c.rect(46-(blushX+1), blushY, 2, 2, blush)
	case 1:
		c.rect(blushX, blushY+1, 2, 1, blush)
		c.rect(46-(blushX+1), blushY+1, 2, 1, blush)
	case 2:
		c.rect(blushX, blushY, 1, 2, blush)
		c.rect(46-blushX, blushY, 1, 2, blush)
	}
	mouth := cottonHeadRGB(0xE88A9E)
	mouthY := cottonHeadMouthY(cottonHeadShape(d))
	switch d.Face {
	case 1:
		c.set(22, mouthY-1, mouth)
		c.set(23, mouthY, mouth)
		c.set(24, mouthY-1, mouth)
	case 3:
		c.rect(22, mouthY, 2, 1, mouth)
	default:
		c.set(23, mouthY, mouth)
	}
}

func cottonHeadShape(d dollSpec) int {
	if d.Shape <= 0 {
		return 0
	}
	if d.Shape >= 4 {
		return 4
	}
	return d.Shape
}

func cottonHeadBlushOrigin(shape int) (int, int) {
	switch shape {
	case 1:
		return 17, 32
	case 2:
		return 13, 29
	case 3:
		return 13, 30
	case 4:
		return 15, 29
	default:
		return 17, 32
	}
}

func cottonHeadMouthY(shape int) int {
	switch shape {
	case 1:
		return 34
	case 2, 3, 4:
		return 32
	default:
		return 33
	}
}

func cottonHeadFaceHalf(shape, y int) int {
	if y < 20 {
		return 0
	}
	switch shape {
	case 1:
		switch {
		case y <= 24:
			return 10
		case y <= 30:
			return 11
		case y == 31:
			return 10
		case y == 32:
			return 9
		case y == 33:
			return 8
		case y == 34:
			return 7
		case y == 35:
			return 6
		case y == 36:
			return 4
		}
	case 2:
		switch {
		case y <= 24:
			return 11
		case y <= 29:
			return 12
		case y == 30:
			return 11
		case y == 31:
			return 10
		case y == 32:
			return 7
		case y == 33:
			return 5
		case y == 34:
			return 3
		case y == 35:
			return 1
		}
	case 3:
		switch {
		case y <= 25:
			return 11
		case y <= 31:
			return 12
		case y == 32:
			return 11
		case y == 33:
			return 9
		case y == 34:
			return 6
		case y == 35:
			return 3
		}
	case 4:
		switch {
		case y <= 24:
			return 10
		case y <= 30:
			return 9
		case y == 31:
			return 7
		case y == 32:
			return 5
		case y == 33:
			return 4
		case y == 34:
			return 2
		case y == 35:
			return 1
		}
	default:
		switch {
		case y <= 26:
			return 11
		case y <= 30:
			return 10
		case y == 31:
			return 9
		case y == 32:
			return 8
		case y == 33:
			return 7
		case y == 34:
			return 5
		case y == 35:
			return 3
		}
	}
	return 0
}

func cottonHeadFace(c *harborCanvas, d dollSpec, p cottonHeadTone) {
	shape := cottonHeadShape(d)
	m := cottonHeadMask(c.w, c.h)
	rows := make([][3]int, 0, 17)
	for y := 20; y <= 36; y++ {
		half := cottonHeadFaceHalf(shape, y)
		if half > 0 {
			rows = append(rows, [3]int{y, 23 - half, 23 + half})
		}
	}
	cottonHeadMaskRows(m, c.w, c.h, rows...)
	inner := cottonHeadPaintShape(c, m, p.skin, p.line)
	for y := 23; y <= 36; y++ {
		half := cottonHeadFaceHalf(shape, y)
		if half == 0 {
			continue
		}
		x := 23 + half - 1
		if inner[y*c.w+x] {
			c.set(x, y, p.skinShadow)
		}
	}
	cottonHeadEyes(c, d)
}

func cottonHeadAccessory(c *harborCanvas, d dollSpec, p cottonHeadTone) {
	cream := cottonHeadRGB(0xFFF6E9)
	gold := cottonHeadRGB(0xFFD477)
	rose := cottonHeadRGB(0xF48FA9)
	glass := cottonHeadRGB(0x62516C)
	switch d.Jewel {
	case 1:
		c.set(34, 14, gold)
		c.set(33, 15, gold)
		c.set(34, 15, cream)
		c.set(35, 15, gold)
		c.set(34, 16, gold)
	case 2:
		m := cottonHeadMask(c.w, c.h)
		cottonHeadMaskRows(m, c.w, c.h,
			[3]int{7, 20, 20},
			[3]int{7, 23, 23},
			[3]int{7, 26, 26},
			[3]int{8, 20, 26},
			[3]int{9, 19, 27},
		)
		cottonHeadPaintShape(c, m, cream, p.line)
		c.set(20, 7, rose)
		c.set(23, 7, rose)
		c.set(26, 7, rose)
		c.set(23, 8, rose)
	case 3:
		c.rect(14, 24, 7, 1, glass)
		c.rect(26, 24, 7, 1, glass)
		c.rect(14, 25, 1, 7, glass)
		c.rect(20, 25, 1, 7, glass)
		c.rect(26, 25, 1, 7, glass)
		c.rect(32, 25, 1, 7, glass)
		c.rect(15, 32, 5, 1, glass)
		c.rect(27, 32, 5, 1, glass)
		c.rect(21, 27, 5, 1, glass)
	case 4:
		c.set(35, 16, rose)
		c.set(34, 17, rose)
		c.set(35, 17, gold)
		c.set(36, 17, rose)
		c.set(35, 18, rose)
	case 5:
		c.line(40, 10, 36, 17, p.line)
		c.line(39, 10, 35, 17, cream)
		c.line(38, 11, 35, 16, cream)
		c.set(36, 15, cottonHeadRGB(0x9ADDE0))
	case 6:
		c.set(9, 29, gold)
		c.set(9, 30, gold)
		c.set(9, 31, cottonHeadRGB(0x86DDE0))
		c.set(37, 29, gold)
		c.set(37, 30, gold)
		c.set(37, 31, cottonHeadRGB(0x86DDE0))
	case 7:
		m := cottonHeadMask(c.w, c.h)
		cottonHeadMaskRows(m, c.w, c.h,
			[3]int{6, 24, 28},
			[3]int{7, 22, 30},
			[3]int{8, 22, 30},
			[3]int{9, 21, 31},
		)
		inner := cottonHeadPaintShape(c, m, cream, p.line)
		cottonHeadPaintArea(c, inner, 23, 8, 7, 1, rose)
	}
}

func cottonHead(c *harborCanvas, d dollSpec, back bool) {
	if c == nil || c.w <= 0 || c.h <= 0 {
		return
	}
	d = dollNormalize(d)
	if back {
		cottonLocks(c, d, true)
		return
	}
	p := cottonHeadColors(d)
	cottonHeadEars(c, d, p)
	cottonHeadFace(c, d, p)
	cottonLocks(c, d, false)
	cottonHeadAccessory(c, d, p)
}
