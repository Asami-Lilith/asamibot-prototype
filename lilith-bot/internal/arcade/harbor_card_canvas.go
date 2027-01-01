package arcade

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
)

type harborCanvas struct {
	w, h int
	px   []color.RGBA
}

func newHarborCanvas(w, h int, bg color.RGBA) *harborCanvas {
	c := &harborCanvas{w: w, h: h, px: make([]color.RGBA, w*h)}
	for i := range c.px {
		c.px[i] = bg
	}
	return c
}

func (c *harborCanvas) set(x, y int, co color.RGBA) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	i := y*c.w + x
	if co.A == 0 || co.A == 255 {
		c.px[i] = co
		return
	}
	a := int(co.A)
	d := c.px[i]
	inv := 255 - a
	c.px[i] = color.RGBA{
		R: uint8((int(co.R)*a + int(d.R)*inv) / 255),
		G: uint8((int(co.G)*a + int(d.G)*inv) / 255),
		B: uint8((int(co.B)*a + int(d.B)*inv) / 255),
		A: 255,
	}
}

func (c *harborCanvas) rect(x, y, w, h int, co color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	x0, y0 := harborMax(0, x), harborMax(0, y)
	x1, y1 := harborMin(c.w, x+w), harborMin(c.h, y+h)
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			c.set(xx, yy, co)
		}
	}
}

func (c *harborCanvas) frame(x, y, w, h, t int, co color.RGBA) {
	c.rect(x, y, w, t, co)
	c.rect(x, y+h-t, w, t, co)
	c.rect(x, y, t, h, co)
	c.rect(x+w-t, y, t, h, co)
}

func (c *harborCanvas) cutPanel(x, y, w, h, cut int, fill, line color.RGBA) {
	for yy := 0; yy < h; yy++ {
		inset := 0
		if yy < cut {
			inset = cut - yy
		} else if yy >= h-cut {
			inset = yy - (h - cut - 1)
		}
		c.rect(x+inset, y+yy, w-2*inset, 1, fill)
		if yy == 0 || yy == h-1 {
			c.rect(x+inset, y+yy, w-2*inset, 1, line)
		} else {
			c.set(x+inset, y+yy, line)
			c.set(x+w-1-inset, y+yy, line)
		}
	}
}

func (c *harborCanvas) line(x0, y0, x1, y1 int, co color.RGBA) {
	dx, dy := harborAbs(x1-x0), harborAbs(y1-y0)
	sx, sy := -1, -1
	if x0 < x1 {
		sx = 1
	}
	if y0 < y1 {
		sy = 1
	}
	err := dx - dy
	for {
		c.set(x0, y0, co)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func (c *harborCanvas) dashed(x0, y0, x1, y1, on, off int, co color.RGBA) {
	dx, dy := harborAbs(x1-x0), harborAbs(y1-y0)
	sx, sy := -1, -1
	if x0 < x1 {
		sx = 1
	}
	if y0 < y1 {
		sy = 1
	}
	err := dx - dy
	step := 0
	for {
		if step%(on+off) < on {
			c.set(x0, y0, co)
		}
		step++
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func (c *harborCanvas) disc(cx, cy, r int, co color.RGBA) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x+y*y <= r*r {
				c.set(cx+x, cy+y, co)
			}
		}
	}
}

func (c *harborCanvas) ring(cx, cy, r, t int, co color.RGBA) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			d := x*x + y*y
			if d <= r*r && d >= (r-t)*(r-t) {
				c.set(cx+x, cy+y, co)
			}
		}
	}
}

func (c *harborCanvas) sprite(x, y, scale int, rows []string, co color.RGBA) {
	for ry, row := range rows {
		for rx, ch := range row {
			if ch != ' ' && ch != '.' {
				c.rect(x+rx*scale, y+ry*scale, scale, scale, co)
			}
		}
	}
}

func harborMax(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func harborMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func harborAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func harborClamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func harborRGB(v uint32) color.RGBA {
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}

func harborMix(a, b color.RGBA, t float64) color.RGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	f := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x)*(1-t) + float64(y)*t))
	}
	return color.RGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

func harborShade(co color.RGBA, f float64) color.RGBA {
	r := harborClamp(int(math.Round(float64(co.R)*f)), 0, 255)
	g := harborClamp(int(math.Round(float64(co.G)*f)), 0, 255)
	b := harborClamp(int(math.Round(float64(co.B)*f)), 0, 255)
	return color.RGBA{uint8(r), uint8(g), uint8(b), 255}
}

const harborGlyphRows = 5

var harborGlyphs = map[rune]string{
	' ': "000000000000000", '0': "111101101101111", '1': "010110010010111",
	'2': "111001111100111", '3': "111001111001111", '4': "101101111001001",
	'5': "111100111001111", '6': "111100111101111", '7': "111001010010010",
	'8': "111101111101111", '9': "111101111001111",
	'A': "010101111101101", 'B': "110101110101110", 'C': "011100100100011",
	'D': "110101101101110", 'E': "111100110100111", 'F': "111100110100100",
	'G': "011100101101011", 'H': "101101111101101", 'I': "111010010010111",
	'J': "001001001101010", 'K': "101101110101101", 'L': "100100100100111",
	'M': "101111111101101", 'N': "110101101101101", 'O': "010101101101010",
	'P': "110101110100100", 'Q': "010101101111011", 'R': "110101110101101",
	'S': "011100010001110", 'T': "111010010010010", 'U': "101101101101111",
	'V': "101101101101010", 'W': "101101111111101", 'X': "101101010101101",
	'Y': "101101010010010", 'Z': "111001010100111",
	'-': "000000111000000", '_': "000000000000111", '.': "000000000000010",
	':': "000010000010000", '/': "001001010100100", '+': "000010111010000",
	'!': "010010010000010", '?': "110001010000010", '%': "101001010100101",
	'#': "101111101111101", '>': "100010001010100", '<': "001010100010001",
}

func harborTextWidth(s string, scale int) int {
	n := len([]rune(strings.ToUpper(s))) * 4 * scale
	if n > 0 {
		n -= scale
	}
	return n
}

func (c *harborCanvas) text(x, y int, s string, scale int, co color.RGBA) int {
	cx := x
	for _, raw := range strings.ToUpper(s) {
		bits, ok := harborGlyphs[raw]
		if !ok {
			bits = harborGlyphs['?']
		}
		for row := 0; row < harborGlyphRows; row++ {
			for col := 0; col < 3; col++ {
				if bits[row*3+col] == '1' {
					c.rect(cx+col*scale, y+row*scale, scale, scale, co)
				}
			}
		}
		cx += 4 * scale
	}
	return cx
}

func (c *harborCanvas) textCenter(cx, y int, s string, scale int, co color.RGBA) {
	w := harborTextWidth(s, scale)
	c.text(cx-w/2, y, s, scale, co)
}

func (c *harborCanvas) dithered(x, y, w, h int, co color.RGBA, parity int) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			if (xx+yy)%2 == parity {
				c.set(xx, yy, co)
			}
		}
	}
}

func (c *harborCanvas) waveRow(y, phase, amp int, co color.RGBA) {
	for x := 0; x < c.w; x++ {
		yy := y
		if amp > 0 {
			switch (x/7 + phase) % 4 {
			case 0, 2:
				yy = y
			case 1:
				yy = y - amp
			case 3:
				yy = y + amp
			}
		}
		c.set(x, yy, co)
	}
}

func harborEncodePNG(logical *harborCanvas, scale int) []byte {
	if scale < 1 {
		scale = 1
	}
	img := image.NewRGBA(image.Rect(0, 0, logical.w*scale, logical.h*scale))
	for y := 0; y < logical.h; y++ {
		for x := 0; x < logical.w; x++ {
			co := logical.px[y*logical.w+x]
			for sy := 0; sy < scale; sy++ {
				for sx := 0; sx < scale; sx++ {
					img.SetRGBA(x*scale+sx, y*scale+sy, co)
				}
			}
		}
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&out, img); err != nil {
		return nil
	}
	return out.Bytes()
}
