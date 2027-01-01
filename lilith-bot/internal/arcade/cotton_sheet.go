package arcade

import "image/color"

const (
	cottonSpriteW = 48
	cottonSpriteH = 64
	cottonCardW   = cottonSpriteW * 8
	cottonCardH   = cottonSpriteH * 8
)

func cottonSprite(d dollSpec) *harborCanvas {
	d = dollNormalize(d)
	c := newHarborCanvas(cottonSpriteW, cottonSpriteH, color.RGBA{})
	cottonHead(c, d, true)
	cottonBody(c, d)
	cottonHead(c, d, false)
	return c
}

func cottonSprite2x(d dollSpec) *harborCanvas {
	src := cottonSprite(d)
	out := newHarborCanvas(cottonSpriteW*2, cottonSpriteH*2, color.RGBA{})
	for y := 0; y < src.h; y++ {
		for x := 0; x < src.w; x++ {
			co := src.px[y*src.w+x]
			if co.A == 0 {
				continue
			}
			index := y*2*out.w + x*2
			out.px[index] = co
			out.px[index+1] = co
			out.px[index+out.w] = co
			out.px[index+out.w+1] = co
		}
	}
	return out
}

func cottonSCardCanvas(d dollSpec) *harborCanvas {
	d = dollNormalize(d)
	c := newHarborCanvas(cottonSpriteW, cottonSpriteH, cottonSSceneBase(d.Scene))
	cottonSCorner(c, d.Scene)
	cottonSShadow(c)
	cottonSBlit(c, cottonSprite(d))
	return c
}

func cottonCard(d dollSpec) []byte {
	return harborEncodePNG(cottonSCardCanvas(d), 8)
}

func cottonSSceneBase(scene int) color.RGBA {
	base := [...]uint32{0xF7F2ED, 0xF0F2F7, 0xF7EEE8, 0xEEF4F6, 0xF1F5EE}
	return harborRGB(base[harborClamp(scene, 0, len(base)-1)])
}

func cottonSCorner(c *harborCanvas, scene int) {
	a, b := cottonSSceneAccents(scene)
	switch harborClamp(scene, 0, 4) {
	case 0:
		c.rect(5, 5, 3, 1, a)
		c.set(8, 5, b)
	case 1:
		c.rect(5, 5, 2, 1, a)
		c.set(8, 4, b)
		c.set(42, 7, b)
	case 2:
		c.rect(5, 5, 2, 2, a)
		c.rect(40, 6, 3, 1, b)
	case 3:
		c.rect(5, 5, 2, 1, a)
		c.set(7, 6, b)
		c.rect(42, 5, 1, 3, a)
	case 4:
		c.rect(5, 5, 2, 2, a)
		c.rect(10, 5, 2, 2, b)
		c.set(41, 8, a)
	}
}

func cottonSSceneAccents(scene int) (color.RGBA, color.RGBA) {
	a := [...]uint32{0xEFC7B5, 0xC8CEE4, 0xEFC5AD, 0xC1DAE3, 0xC5D7B5}
	b := [...]uint32{0xE7B19F, 0xAAB3D4, 0xD89C8D, 0xA8C7D4, 0xEDC4CD}
	i := harborClamp(scene, 0, len(a)-1)
	return harborRGB(a[i]), harborRGB(b[i])
}

func cottonSShadow(c *harborCanvas) {
	shadow := color.RGBA{R: 0x49, G: 0x36, B: 0x4D, A: 18}
	soft := color.RGBA{R: 0x49, G: 0x36, B: 0x4D, A: 8}
	c.rect(16, 58, 15, 1, shadow)
	c.rect(12, 59, 23, 1, shadow)
	c.rect(17, 60, 13, 1, soft)
}

func cottonSBlit(dst, src *harborCanvas) {
	if dst == nil || src == nil {
		return
	}
	w := harborMin(dst.w, src.w)
	h := harborMin(dst.h, src.h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			co := src.px[y*src.w+x]
			if co.A != 0 {
				dst.set(x, y, co)
			}
		}
	}
}
