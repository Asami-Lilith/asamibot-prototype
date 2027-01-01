package arcade

import (
	"image/color"
	"math"
)

const (
	dollSheetW     = 96
	dollSheetH     = 128
	dollSheetScale = 4
	dollSheetHor   = 82
)

// dollSprite layers back hair, body with prop, then front head on 96x128.
func dollSprite(d dollSpec) *harborCanvas {
	d = dollNormalize(d)
	c := newHarborCanvas(dollSheetW, dollSheetH, color.RGBA{})
	dollHead(c, d, true)
	dollBody(c, d)
	dollHead(c, d, false)
	return c
}

// dollCard renders a 384x512 collectible standee card from a 96x128 scene.
func dollCard(d dollSpec) []byte {
	d = dollNormalize(d)
	p := dollSheetPaletteFor(d.Scene)
	c := newHarborCanvas(dollSheetW, dollSheetH, harborRGB(0x1b1830))
	dollSheetScene(c, d, p)
	sp := dollSprite(d)
	for i, co := range sp.px {
		if co.A != 0 {
			c.set(i%dollSheetW, i/dollSheetW, co)
		}
	}
	dollSheetForeground(c, d, p)
	dollSheetFooter(c, d, p)
	return harborEncodePNG(c, dollSheetScale)
}

func dollSheetScene(c *harborCanvas, d dollSpec, p dollSheetPal) {
	dollSheetSky(c, p, dollSheetHor)
	ox, oy, or := dollSheetOrbPos(d)
	dollSheetOrb(c, p, d, ox, oy, or)
	dollSheetStars(c, d, p, ox, oy, or)
	dollSheetClouds(c, d, p, ox)
	dollSheetLand(c, p)
	dollSheetTown(c, d, p)
	dollSheetLighthouse(c, 89, p)
	dollSheetSea(c, d, p, ox)
	dollSheetBoats(c, d, p)
	dollSheetAura(c, p)
	dollSheetDais(c, p)
	dollSheetShadow(c)
	dollSheetQuay(c, d, p)
}

func dollSheetOrbPos(d dollSpec) (int, int, int) {
	switch dollNormalize(d).Scene {
	case 0:
		return 20, 19, 6
	case 1:
		return 76, 20, 9
	case 2:
		return 72, 70, 7
	case 3:
		return 77, 19, 7
	default:
		return 17, 17, 5
	}
}

func dollSheetAlpha(co color.RGBA, a uint8) color.RGBA {
	co.A = a
	return co
}

func dollSheetMix3(a, b, c color.RGBA, t float64) color.RGBA {
	if t < 0.5 {
		return harborMix(a, b, t*2)
	}
	return harborMix(b, c, (t-0.5)*2)
}

func dollSheetBayer(x, y int) float64 {
	m := [4][4]int{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}
	return (float64(m[y&3][x&3]) + 0.5) / 16.0
}

func dollSheetHash(a, b, c, d int) uint32 {
	v := uint32(2166136261)
	for _, n := range [4]int{a, b, c, d} {
		v ^= uint32(n + 1)
		v *= 16777619
	}
	v ^= v >> 13
	v *= 1274126177
	v ^= v >> 16
	return v
}

func dollSheetStep(v *uint32) int {
	x := *v
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*v = x
	return int(x & 0x7fffffff)
}

type dollSheetPal struct {
	skyTop, skyMid, skyLow, horizon uint32
	orb, orbCore, orbShade, glow    uint32
	cloud, cloudShade               uint32
	seaTop, seaDeep, shimmer        uint32
	land, landFar, lamp             uint32
	sail, sailShade, hull           uint32
	petal, petal2, mote             uint32
	moon, moonShade                 uint32
	footer, footerLine              uint32
	stars                           int
}

func dollSheetPaletteFor(scene int) dollSheetPal {
	switch harborClamp(scene, 0, 4) {
	case 0: // 黎明
		return dollSheetPal{
			skyTop: 0x4a5a96, skyMid: 0x9a78b0, skyLow: 0xf0a6a0, horizon: 0xffd9b0,
			orb: 0xf6e8f0, orbCore: 0xffffff, orbShade: 0xcdb8d8, glow: 0xffb68a,
			cloud: 0xe8b6c0, cloudShade: 0xa377a8,
			seaTop: 0x6f6aa0, seaDeep: 0x2c2b58, shimmer: 0xffcfa0,
			land: 0x3a3560, landFar: 0x5a4f80, lamp: 0xffd27a,
			sail: 0xfff0d8, sailShade: 0xc9a7b8, hull: 0x362c4f,
			petal: 0xffc6d6, petal2: 0xffe9c8, mote: 0xfff2b0,
			moon: 0xf6e8f0, moonShade: 0xd2c2e0,
			footer: 0x1b1830, footerLine: 0xd8a8b8, stars: 22,
		}
	case 1: // 星夜
		return dollSheetPal{
			skyTop: 0x0d1436, skyMid: 0x1b2554, skyLow: 0x35407a, horizon: 0x5a64a0,
			orb: 0xf2f5ff, orbCore: 0xffffff, orbShade: 0xb8c4e8, glow: 0x7f8fe0,
			cloud: 0x39447c, cloudShade: 0x232b5c,
			seaTop: 0x26356e, seaDeep: 0x0c1230, shimmer: 0xa9c1ff,
			land: 0x131a3a, landFar: 0x1f2852, lamp: 0xffc66e,
			sail: 0xdfe7ff, sailShade: 0x7c88c4, hull: 0x1c2248,
			petal: 0xc9d6ff, petal2: 0xffe7b0, mote: 0xfff0a8,
			moon: 0xf2f5ff, moonShade: 0xb8c4e8,
			footer: 0x12142b, footerLine: 0x8fa0d8, stars: 46,
		}
	case 2: // 夕照
		return dollSheetPal{
			skyTop: 0x3e2d64, skyMid: 0x8a457d, skyLow: 0xd8677c, horizon: 0xffb36b,
			orb: 0xffcf63, orbCore: 0xfff0b0, orbShade: 0xf09a5a, glow: 0xff8a63,
			cloud: 0xf09aa0, cloudShade: 0x9d5786,
			seaTop: 0xa05a7c, seaDeep: 0x3a2854, shimmer: 0xffd27a,
			land: 0x37264e, landFar: 0x5c3466, lamp: 0xffe08a,
			sail: 0xfff2d6, sailShade: 0xd89090, hull: 0x34233f,
			petal: 0xffb3c2, petal2: 0xffe2a8, mote: 0xfff0a0,
			moon: 0xffe8d8, moonShade: 0xe8b090,
			footer: 0x211229, footerLine: 0xe8a080, stars: 14,
		}
	case 3: // 雪港
		return dollSheetPal{
			skyTop: 0x3d5278, skyMid: 0x7894b4, skyLow: 0xb9d0df, horizon: 0xe9f2f6,
			orb: 0xf5faff, orbCore: 0xffffff, orbShade: 0xb9cce0, glow: 0xb9d2ec,
			cloud: 0xd7e4ef, cloudShade: 0x95aec6,
			seaTop: 0x6d8daa, seaDeep: 0x334c6c, shimmer: 0xd9ecf7,
			land: 0x40556f, landFar: 0x627a94, lamp: 0xffe0a0,
			sail: 0xf4f7fb, sailShade: 0xb1c4d6, hull: 0x2f4058,
			petal: 0xffffff, petal2: 0xffd3df, mote: 0xffffff,
			moon: 0xf5faff, moonShade: 0xc2d4e8,
			footer: 0x182032, footerLine: 0xa8c2dc, stars: 10,
		}
	default: // 花庭
		return dollSheetPal{
			skyTop: 0x4f8fbd, skyMid: 0x8bc6d2, skyLow: 0xcde8dd, horizon: 0xffead6,
			orb: 0xfff6e8, orbCore: 0xffffff, orbShade: 0xe0d4d8, glow: 0xffd3b0,
			cloud: 0xfff4e8, cloudShade: 0xd8b8c8,
			seaTop: 0x58a0a8, seaDeep: 0x286078, shimmer: 0xfff0c8,
			land: 0x3c5a68, landFar: 0x5e8288, lamp: 0xffe6a0,
			sail: 0xfff6e8, sailShade: 0xd8bfc8, hull: 0x2f4254,
			petal: 0xffb7ce, petal2: 0xfff0f4, mote: 0xfff4b0,
			moon: 0xfff6e8, moonShade: 0xe8d4d0,
			footer: 0x182830, footerLine: 0xd8c8a8, stars: 8,
		}
	}
}

func (p dollSheetPal) c(v uint32) color.RGBA { return harborRGB(v) }

func (p dollSheetPal) skyAt(t float64) color.RGBA {
	switch {
	case t < 0.48:
		return harborMix(p.c(p.skyTop), p.c(p.skyMid), t/0.48)
	case t < 0.82:
		return harborMix(p.c(p.skyMid), p.c(p.skyLow), (t-0.48)/0.34)
	default:
		return harborMix(p.c(p.skyLow), p.c(p.horizon), (t-0.82)/0.18)
	}
}

func dollSheetSky(c *harborCanvas, p dollSheetPal, hor int) {
	const steps = 9.0
	for y := 0; y < hor; y++ {
		t := float64(y) / float64(hor-1)
		f := math.Floor(t * steps)
		frac := t*steps - f
		for x := 0; x < dollSheetW; x++ {
			b := f
			if frac > dollSheetBayer(x, y) {
				b++
			}
			c.set(x, y, p.skyAt(b/steps))
		}
	}
}

func dollSheetOrb(c *harborCanvas, p dollSheetPal, d dollSpec, cx, cy, r int) {
	c.disc(cx, cy, r+7, dollSheetAlpha(p.c(p.glow), 20))
	c.disc(cx, cy, r+4, dollSheetAlpha(p.c(p.glow), 34))
	c.disc(cx, cy, r+2, dollSheetAlpha(p.c(p.glow), 52))
	crescent := d.Scene == 0 || d.Scene == 4
	for yy := -r; yy <= r; yy++ {
		for xx := -r; xx <= r; xx++ {
			if xx*xx+yy*yy > r*r {
				continue
			}
			co := p.c(p.orb)
			dx, dy := xx-2, yy-2
			if dx*dx+dy*dy <= (r-1)*(r-1) {
				co = p.c(p.orbShade)
			}
			if crescent {
				kx, ky := xx-3, yy+2
				if kx*kx+ky*ky <= (r-1)*(r-1) {
					continue
				}
				co = harborMix(p.c(p.orb), p.c(p.orbCore), 0.55)
			}
			c.set(cx+xx, cy+yy, co)
		}
	}
	if !crescent && r >= 7 {
		for i, off := range [][2]int{{-3, -2}, {-1, 2}, {2, -3}, {3, 3}} {
			if i%2 == d.Outfit%2 {
				c.set(cx+off[0], cy+off[1], dollSheetAlpha(p.c(p.orbShade), 150))
			}
		}
	}
	c.set(cx-r/3, cy-r/3, p.c(p.orbCore))
}

func dollSheetStars(c *harborCanvas, d dollSpec, p dollSheetPal, ox, oy, or int) {
	h := dollSheetHash(d.Hair, d.Outfit, d.Scene, 11)
	for i := 0; i < p.stars; i++ {
		x := dollSheetStep(&h) % dollSheetW
		y := dollSheetStep(&h) % 66
		dx, dy := x-ox, y-oy
		if dx*dx+dy*dy < (or+6)*(or+6) || y >= dollSheetHor-4 {
			continue
		}
		bright := 120 + dollSheetStep(&h)%120
		co := harborMix(p.c(p.skyLow), p.c(p.mote), float64(bright)/240.0)
		c.set(x, y, co)
		if i%11 == 0 {
			c.set(x-1, y, dollSheetAlpha(p.c(p.mote), 110))
			c.set(x+1, y, dollSheetAlpha(p.c(p.mote), 110))
			c.set(x, y-1, dollSheetAlpha(p.c(p.mote), 110))
			c.set(x, y+1, dollSheetAlpha(p.c(p.mote), 110))
		}
	}
}

func dollSheetCloud(c *harborCanvas, x, y, w int, light, shade color.RGBA, hor int) {
	pre := func(xx, yy int, co color.RGBA) {
		if yy >= 0 && yy < hor-2 {
			c.set(xx, yy, co)
		}
	}
	for xx := x + 2; xx < x+w-2; xx++ {
		pre(xx, y+3, shade)
		pre(xx, y+4, shade)
	}
	draw := func(cx, cy, r int, co color.RGBA) {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if dx*dx+dy*dy <= r*r {
					pre(cx+dx, cy+dy, co)
				}
			}
		}
	}
	draw(x+w/4, y+2, 3, light)
	draw(x+w/2, y+1, 4, light)
	draw(x+3*w/4, y+2, 3, light)
	for xx := x + w/4 - 1; xx <= x+3*w/4; xx++ {
		pre(xx, y+2, light)
		pre(xx, y+3, light)
	}
	for xx := x + w/4; xx <= x+3*w/4+1; xx++ {
		pre(xx, y+5, shade)
	}
	pre(x+w/2-1, y-2, harborMix(light, shade, 0.12))
}

func dollSheetClouds(c *harborCanvas, d dollSpec, p dollSheetPal, ox int) {
	h := dollSheetHash(d.Color, d.Dye, d.Scene, 17)
	off := int(h % 5)
	light, shade := p.c(p.cloud), p.c(p.cloudShade)
	if ox < 48 {
		dollSheetCloud(c, 66+off, 13+off%3, 25, light, shade, dollSheetHor)
		dollSheetCloud(c, 3+off, 33+off%4, 24, light, shade, dollSheetHor)
	} else {
		dollSheetCloud(c, 3+off, 12+off%3, 24, light, shade, dollSheetHor)
		dollSheetCloud(c, 69-off, 34+off%4, 25, light, shade, dollSheetHor)
	}
	dollSheetCloud(c, -7+off, 48, 21, light, shade, dollSheetHor)
	dollSheetCloud(c, 81-off, 55, 21, light, shade, dollSheetHor)
}

func dollSheetLand(c *harborCanvas, p dollSheetPal) {
	far := p.c(p.landFar)
	edge := harborMix(far, p.c(p.horizon), 0.32)
	for x := 0; x < 36; x++ {
		top := dollSheetHor - 2
		if x < 26 {
			top = dollSheetHor - 3 - (26-x)/2
		}
		for y := top; y < dollSheetHor; y++ {
			co := far
			if y == top {
				co = edge
				if (x+y)&1 == 0 {
					co = far
				}
			}
			c.set(x, y, co)
		}
	}
	for x := 68; x < dollSheetW; x++ {
		top := dollSheetHor - 2 - (x-68)/3
		if top < dollSheetHor-11 {
			top = dollSheetHor - 11
		}
		for y := top; y < dollSheetHor; y++ {
			co := far
			if y == top && (x+y)&1 == 0 {
				co = edge
			}
			c.set(x, y, co)
		}
	}
}

func dollSheetTown(c *harborCanvas, d dollSpec, p dollSheetPal) {
	h := dollSheetHash(d.Hair, d.Dye, d.Scene, 31)
	land, far, lamp := p.c(p.land), p.c(p.landFar), p.c(p.lamp)
	dark := harborMix(land, p.c(p.hull), 0.5)
	x := 1 + int(h%3)
	for i := 0; i < 4 && x < 22; i++ {
		bw := 4 + int((h>>uint(i*4))&3)
		bh := 6 + int((h>>uint(10+i*3))&7)
		top := dollSheetHor - bh
		c.rect(x, top, bw, bh, land)
		c.rect(x-1, top, bw+2, 1, far)
		if i&1 == 1 {
			c.rect(x+bw/2-1, top-2, 2, 1, p.c(p.hull))
			c.set(x+bw/2, top-3, p.c(p.hull))
		} else {
			c.set(x+bw/2, top-1, far)
		}
		if int(h>>uint(i*5+2))&1 == 0 {
			c.set(x+1, top+2, lamp)
			c.set(x+bw-2, top+3, harborMix(lamp, far, 0.45))
		} else {
			c.set(x+bw/2, top+2, lamp)
			c.set(x+1, top+bh-2, harborMix(lamp, far, 0.55))
		}
		c.rect(x+bw/2-1, dollSheetHor-2, 2, 2, dark)
		x += bw + 1
	}
	x = 94 - int((h>>16)%2)
	for i := 0; i < 4 && x > 72; i++ {
		bw := 4 + int((h>>uint(20+i*4))&3)
		bh := 6 + int((h>>uint(22+i*3))&7)
		top := dollSheetHor - bh
		left := x - bw + 1
		if left < 0 {
			break
		}
		c.rect(left, top, bw, bh, land)
		c.rect(left-1, top, bw+2, 1, far)
		if i&1 == 0 {
			c.rect(left+bw/2-1, top-2, 2, 1, p.c(p.hull))
			c.set(left+bw/2, top-3, p.c(p.hull))
		}
		c.set(left+bw/2, top+2, lamp)
		c.set(left+bw-2, top+bh-3, harborMix(lamp, far, 0.5))
		c.rect(left+bw/2-1, dollSheetHor-2, 2, 2, dark)
		x -= bw + 1
	}
}

func dollSheetLighthouse(c *harborCanvas, cx int, p dollSheetPal) {
	baseY := dollSheetHor - 1
	topY := baseY - 25
	for y := topY + 5; y <= baseY; y++ {
		half := 2
		if y > topY+15 {
			half = 3
		}
		co := p.c(p.sail)
		if ((y-topY)/4)&1 == 0 {
			co = p.c(p.sailShade)
		}
		c.rect(cx-half, y, half*2+1, 1, co)
	}
	c.rect(cx-3, topY+4, 7, 1, p.c(p.hull))
	c.rect(cx-2, topY+5, 5, 1, p.c(p.land))
	c.rect(cx-2, topY+2, 5, 2, p.c(p.lamp))
	c.set(cx-1, topY+2, p.c(p.orbCore))
	c.rect(cx-2, topY+1, 5, 1, p.c(p.hull))
	c.rect(cx-1, topY, 3, 1, p.c(p.hull))
	c.set(cx, topY-1, p.c(p.hull))
	c.disc(cx, topY+2, 4, dollSheetAlpha(p.c(p.glow), 42))
	c.disc(cx, topY+2, 2, dollSheetAlpha(p.c(p.lamp), 95))
	c.rect(cx-2, topY+2, 5, 2, p.c(p.lamp))
	c.set(cx-1, topY+2, p.c(p.orbCore))
}

func dollSheetSea(c *harborCanvas, d dollSpec, p dollSheetPal, ox int) {
	const steps = 6.0
	span := float64(121 - dollSheetHor)
	for y := dollSheetHor; y < 121; y++ {
		t := float64(y-dollSheetHor) / span
		f := math.Floor(t * steps)
		frac := t*steps - f
		for x := 0; x < dollSheetW; x++ {
			b := f
			if frac > dollSheetBayer(x, y) {
				b++
			}
			c.set(x, y, harborMix(p.c(p.seaTop), p.c(p.seaDeep), b/steps))
		}
	}
	line := harborMix(p.c(p.seaTop), p.c(p.horizon), 0.55)
	for x := 0; x < dollSheetW; x++ {
		if x%5 != 3 {
			c.set(x, dollSheetHor, line)
		}
	}
	h := dollSheetHash(d.Race, d.Pose, d.Scene, 41)
	for i := 0; i < 34; i++ {
		x := dollSheetStep(&h) % (dollSheetW - 8)
		y := dollSheetHor + 2 + dollSheetStep(&h)%(118-dollSheetHor)
		w := 2 + dollSheetStep(&h)%6
		co := harborMix(p.c(p.seaTop), p.c(p.shimmer), 0.28+float64(i%3)*0.1)
		c.rect(x, y, w, 1, dollSheetAlpha(co, uint8(80+i%4*24)))
	}
	dollSheetReflection(c, ox, p)
}

func dollSheetReflection(c *harborCanvas, x int, p dollSheetPal) {
	for y := dollSheetHor + 1; y < 119; y++ {
		d := y - dollSheetHor
		width := 1 + d/9
		if d < 4 || (y+d)%3 == 0 {
			continue
		}
		off := (y%3 - 1) * (d/14 + 1)
		a := uint8(155 - d)
		if a < 55 {
			a = 55
		}
		co := dollSheetAlpha(p.c(p.shimmer), a)
		for k := 0; k <= width; k++ {
			if (k+y)%2 == 0 || k == 0 {
				c.set(x+off+k-width/2, y, co)
			}
		}
	}
}

func dollSheetBoat(c *harborCanvas, cx, waterY, size int, flip bool, p dollSheetPal, accent color.RGBA) {
	hw := 4 + size*2
	hull, sail, shade := p.c(p.hull), p.c(p.sail), p.c(p.sailShade)
	c.rect(cx-hw+1, waterY+2, 2*hw-2, 1, dollSheetAlpha(hull, 120))
	c.rect(cx-hw+2, waterY+3, 2*hw-4, 1, dollSheetAlpha(hull, 75))
	c.rect(cx-hw+1, waterY, 2*hw-2, 1, hull)
	c.rect(cx-hw, waterY+1, 2*hw, 1, hull)
	c.set(cx-hw+1, waterY, harborMix(sail, hull, 0.35))
	mastTop := waterY - 6 - size*7
	c.rect(cx, mastTop, 1, waterY-mastTop, hull)
	mainH := waterY - mastTop - 1
	mainW := 2 + size*2
	for i := 0; i < mainH; i++ {
		y := mastTop + 1 + i
		w := 1 + i*mainW/mainH
		x0 := cx + 1
		if flip {
			x0 = cx - w
		}
		c.rect(x0, y, w, 1, sail)
		if w > 2 {
			ex := x0 + w - 1
			if flip {
				ex = x0
			}
			c.set(ex, y, shade)
			if i&3 == 2 {
				c.set(ex-(1-2*int(b2i(flip))), y, harborMix(sail, shade, 0.55))
			}
		}
	}
	jibH := mainH - 3
	jibW := 1 + size
	for i := 0; i < jibH; i++ {
		y := mastTop + 3 + i
		w := 1 + i*jibW/jibH
		x0 := cx - w
		if flip {
			x0 = cx + 1
		}
		c.rect(x0, y, w, 1, sail)
		if w > 1 {
			ex := x0
			if flip {
				ex = x0 + w - 1
			}
			c.set(ex, y, shade)
		}
	}
	fx := cx
	if flip {
		fx = cx - 2
	}
	c.rect(fx, mastTop, 3, 2, accent)
	c.set(fx+1, mastTop+1, harborMix(accent, harborRGB(0x24213a), 0.35))
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func dollSheetBoats(c *harborCanvas, d dollSpec, p dollSheetPal) {
	acc := dollSheetOutfitMain(dollNormalize(d))
	dollSheetBoat(c, 16, 95, 2, false, p, acc)
	dollSheetBoat(c, 80, 96, 1, true, p, acc)
}

// dollSheetAura lifts the silhouette off the harbor with a soft halo and
// a darker bench behind the torso so light outfits keep contrast.
func dollSheetAura(c *harborCanvas, p dollSheetPal) {
	for y := 4; y < 82; y++ {
		for x := 10; x < 86; x++ {
			ex := float64(x-48) / 29.0
			ey := float64(y-40) / 38.0
			rr := ex*ex + ey*ey
			if rr < 1 {
				a := uint8(48 * (1 - rr))
				if a != 0 {
					c.set(x, y, dollSheetAlpha(p.c(p.glow), a))
				}
			}
		}
	}
	for y := 54; y < 121; y++ {
		for x := 20; x < 76; x++ {
			dx := float64(x-48) / 27.0
			dy := float64(y-88) / 36.0
			rr := dx*dx + dy*dy
			if rr < 1 {
				a := uint8(50 * (1 - rr))
				if a != 0 {
					c.set(x, y, dollSheetAlpha(p.c(p.hull), a))
				}
			}
		}
	}
}

// dollSheetDais lays a pale reflective platform under the feet so dark
// boots keep a readable edge in night scenes.
func dollSheetDais(c *harborCanvas, p dollSheetPal) {
	const cx, cy, rx, ry = 48, 117, 25, 4
	base := harborMix(p.c(p.seaTop), p.c(p.moon), 0.55)
	inner := harborMix(base, p.c(p.shimmer), 0.45)
	rim := harborMix(base, p.c(p.orbCore), 0.50)
	for y := -ry; y <= ry; y++ {
		for x := -rx; x <= rx; x++ {
			rr := float64(x*x)/(rx*rx) + float64(y*y)/(ry*ry)
			if rr > 1 {
				continue
			}
			co, a := base, uint8(155)
			if rr < 0.58 {
				co, a = inner, 176
			}
			if rr > 0.78 {
				co, a = rim, 200
			}
			c.set(cx+x, cy+y, dollSheetAlpha(co, a))
		}
	}
	glint := harborMix(rim, p.c(p.orbCore), 0.55)
	for i, gx := range []int{-17, -10, -2, 6, 13, 18} {
		w := 2 + i%2
		c.rect(cx+gx, 119-i%3, w, 1, dollSheetAlpha(glint, 205))
	}
}

func dollSheetShadow(c *harborCanvas) {
	dark := harborRGB(0x1b1630)
	for y := -3; y <= 3; y++ {
		for x := -16; x <= 16; x++ {
			rr := float64(x*x)/256.0 + float64(y*y)/9.0
			if rr <= 1 {
				a := uint8(98*(1-rr) + 18)
				c.set(48+x, 119+y, dollSheetAlpha(dark, a))
			}
		}
	}
}

func dollSheetQuay(c *harborCanvas, d dollSpec, p dollSheetPal) {
	stone := harborMix(p.c(p.land), p.c(p.hull), 0.35)
	top := harborMix(p.c(p.landFar), p.c(p.sail), 0.42)
	for _, side := range []int{0, 1} {
		x0, w := 0, 15
		if side == 1 {
			x0 = dollSheetW - 15
		}
		c.rect(x0, 115, w, 6, stone)
		c.rect(x0, 114, w-2, 1, top)
		if side == 0 {
			c.set(x0+w-1, 115, top)
			c.set(x0+w-2, 114, top)
		} else {
			c.set(x0, 115, top)
			c.set(x0+1, 114, top)
		}
		for i := 0; i < 3; i++ {
			xx := x0 + 2 + i*4
			if side == 1 {
				xx = x0 + w - 4 - i*4
			}
			c.rect(xx, 116, 2, 4, harborMix(stone, p.c(p.hull), 0.4))
			c.set(xx, 116, harborMix(stone, p.c(p.sail), 0.35))
			if i == d.Scene%3 {
				c.set(xx, 118, harborMix(p.c(p.lamp), stone, 0.55))
			}
		}
	}
}

func dollSheetSafeSpot(x, y int) bool {
	if y < 0 || y >= 120 || x < 0 || x >= dollSheetW {
		return false
	}
	if y <= 8 {
		return true
	}
	if x <= 19 || x >= 76 {
		return true
	}
	return y >= 104 && (x <= 25 || x >= 70)
}

func dollSheetForeground(c *harborCanvas, d dollSpec, p dollSheetPal) {
	h := dollSheetHash(d.Hair, d.Color, d.Scene, 67)
	if d.Scene == 4 {
		dollSheetBranch(c, p, &h)
	}
	petalA, petalB := p.c(p.petal), p.c(p.petal2)
	placed := 0
	for tries := 0; tries < 300 && placed < 20; tries++ {
		x := dollSheetStep(&h) % dollSheetW
		y := dollSheetStep(&h) % 118
		if !dollSheetSafeSpot(x, y) {
			continue
		}
		if x+2 >= dollSheetW || y+2 >= 120 {
			continue
		}
		placed++
		c.set(x, y+2, dollSheetAlpha(p.c(p.hull), 55))
		switch placed % 3 {
		case 0:
			c.set(x, y, petalA)
			c.set(x+1, y, petalB)
			c.set(x+1, y+1, petalA)
		case 1:
			c.set(x, y, petalB)
			c.set(x+1, y, petalA)
		default:
			c.set(x, y, petalA)
			c.set(x, y+1, petalB)
			c.set(x+1, y+1, petalA)
		}
	}
	motes := 12
	for i := 0; i < motes; i++ {
		x := dollSheetStep(&h) % dollSheetW
		y := dollSheetStep(&h) % 118
		if !dollSheetSafeSpot(x, y) {
			continue
		}
		c.set(x, y, p.c(p.mote))
		c.set(x, y, harborMix(p.c(p.mote), p.c(0xffffff), 0.5))
		if i%4 == 0 {
			for _, o := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				if dollSheetSafeSpot(x+o[0], y+o[1]) {
					c.set(x+o[0], y+o[1], dollSheetAlpha(p.c(p.mote), 105))
				}
			}
		}
	}
}

func dollSheetBranch(c *harborCanvas, p dollSheetPal, h *uint32) {
	stem := harborMix(p.c(p.hull), p.c(p.land), 0.35)
	for i := 0; i < 16; i++ {
		x := dollSheetW - 1 - i
		y := 2 + i/3 + dollSheetStep(h)%2
		c.set(x, y, stem)
		if i%3 == 0 {
			c.set(x, y+1, stem)
			px, py := x-1, y+2
			c.set(px, py, p.c(p.petal))
			c.set(px+1, py, p.c(p.petal2))
			c.set(px, py+1, p.c(p.petal2))
			c.set(px+1, py+1, p.c(p.petal))
			if i%6 == 0 {
				c.set(px, py+1, harborMix(p.c(p.petal), p.c(p.land), 0.22))
			}
		}
	}
}

var (
	dollSheetSkinHex  = [5]uint32{0xffe2d0, 0xffc5a7, 0xd99a70, 0xae7055, 0x734638}
	dollSheetHairHex  = [10]uint32{0x2b3a67, 0xd9d7e8, 0x7a4e36, 0xf4a6b8, 0xc45a3c, 0xa58bd8, 0x3f8f86, 0xf0c35a, 0x9fd4f0, 0x5b3e78}
	dollSheetEyeHex   = [9]uint32{0x3d8fd1, 0xd99a32, 0x42a86a, 0x8f5fd0, 0xd14a6a, 0x9aa3b5, 0xf2c14e, 0x5a3a2a, 0x3d8fd1}
	dollSheetDyeHex   = [8]uint32{0x243b6b, 0xb83246, 0x1f8a7a, 0x5f3f8a, 0xe8e4d8, 0xb5763f, 0x2a2838, 0xc85a7a}
	dollSheetJewelHex = [8]uint32{0xd8d4e4, 0xffd76a, 0xffe9dc, 0x7fd6d8, 0xff8fb3, 0x6fc7b8, 0xf2b65a, 0xd95a66}
)

func dollSheetOutfitMain(d dollSpec) color.RGBA {
	d = dollNormalize(d)
	base := harborRGB(dollSheetDyeHex[d.Dye])
	mix := func(hex uint32, t float64) color.RGBA { return harborMix(base, harborRGB(hex), t) }
	switch d.Outfit {
	case 0:
		return mix(0xf4f1e8, 0.22)
	case 1:
		return mix(0x24213a, 0.14)
	case 2:
		return mix(0x8f7bd8, 0.28)
	case 3:
		return mix(0xc8d2e0, 0.35)
	case 4:
		return mix(0xffd9c0, 0.16)
	case 5:
		return mix(0xb58a52, 0.24)
	case 6:
		return mix(0xffd9e4, 0.30)
	default:
		return mix(0x5a7a5a, 0.20)
	}
}

func dollSheetSwatches(d dollSpec) [8]color.RGBA {
	d = dollNormalize(d)
	hair := harborRGB(dollSheetHairHex[d.Color])
	eye := harborRGB(dollSheetEyeHex[d.Eye])
	skin := harborRGB(dollSheetSkinHex[d.Skin])
	out := dollSheetOutfitMain(d)
	ink := harborRGB(0x24213a)
	white := harborRGB(0xfff6ee)
	return [8]color.RGBA{
		hair,
		harborMix(hair, white, 0.42),
		eye,
		skin,
		out,
		harborMix(out, ink, 0.36),
		harborRGB(dollSheetDyeHex[d.Dye]),
		harborRGB(dollSheetJewelHex[d.Jewel]),
	}
}

func dollSheetFooter(c *harborCanvas, d dollSpec, p dollSheetPal) {
	c.rect(0, 121, dollSheetW, 7, dollSheetAlpha(p.c(p.footer), 228))
	c.rect(0, 121, dollSheetW, 1, dollSheetAlpha(p.c(p.footerLine), 205))
	c.set(1, 121, p.c(p.orbCore))
	c.set(94, 121, p.c(p.orbCore))
	code := dollEncode(d)
	codeW := harborTextWidth(code, 1)
	chipW, start := 3, 63
	if codeW > 59 {
		chipW = 2
		start = 94 - (8*chipW + 7)
		if start < 2+codeW+1 {
			start = harborMin(93, 2+codeW+1)
		}
	}
	if codeW <= 64 {
		c.text(2, 122, code, 1, harborRGB(0xfff4e6))
	} else {
		dollSheetTinyText(c, 2, 122, code, harborRGB(0xfff4e6))
	}
	sw := dollSheetSwatches(d)
	ink := harborRGB(0x24213a)
	for i, co := range sw {
		x := start + i*(chipW+1)
		top := harborMix(co, harborRGB(0xfff6ee), 0.36)
		bot := harborMix(co, ink, 0.30)
		if chipW >= 3 {
			c.rect(x, 123, chipW, 1, top)
			c.rect(x, 124, chipW, 1, co)
			c.rect(x, 125, chipW, 1, bot)
			if i == 2 && d.Eye == 8 {
				c.set(x, 123, harborRGB(dollSheetEyeHex[0]))
				c.set(x, 124, harborRGB(dollSheetEyeHex[0]))
				c.set(x, 125, harborMix(harborRGB(dollSheetEyeHex[0]), ink, 0.3))
				c.set(x+1, 123, harborRGB(dollSheetEyeHex[6]))
				c.set(x+1, 124, harborRGB(dollSheetEyeHex[6]))
				c.set(x+1, 125, harborMix(harborRGB(dollSheetEyeHex[6]), ink, 0.3))
				c.set(x+2, 124, harborRGB(dollSheetEyeHex[6]))
				c.set(x+2, 123, harborRGB(dollSheetEyeHex[6]))
				c.set(x+2, 125, harborMix(harborRGB(dollSheetEyeHex[6]), ink, 0.3))
			}
		} else {
			c.rect(x, 123, chipW, 1, top)
			c.rect(x, 124, chipW, 2, co)
		}
	}
}

func dollSheetTinyText(c *harborCanvas, x, y int, s string, co color.RGBA) {
	cx := x
	for _, raw := range []rune(s) {
		raw = dollSheetGlyphRune(raw)
		bits, ok := harborGlyphs[raw]
		if !ok {
			bits = harborGlyphs['?']
		}
		for row := 0; row < harborGlyphRows; row++ {
			for col := 0; col < 3; col++ {
				if bits[row*3+col] == '1' {
					c.set(cx+col, y+row, co)
				}
			}
		}
		cx += 3
	}
}

func dollSheetGlyphRune(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r - 'a' + 'A'
	}
	return r
}
