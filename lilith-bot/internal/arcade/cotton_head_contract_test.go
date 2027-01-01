package arcade

import (
	"bytes"
	"crypto/sha256"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func cottonHeadTestCanvas() *harborCanvas {
	return newHarborCanvas(cottonSpriteW, cottonSpriteH, color.RGBA{})
}

func cottonHeadTestPixels(c *harborCanvas) [sha256.Size]byte {
	data := make([]byte, 0, len(c.px)*4)
	for _, co := range c.px {
		data = append(data, co.R, co.G, co.B, co.A)
	}
	return sha256.Sum256(data)
}

func cottonHeadTestFace(d dollSpec) *harborCanvas {
	d = dollNormalize(d)
	c := cottonHeadTestCanvas()
	p := cottonHeadColors(d)
	cottonHeadEars(c, d, p)
	cottonHeadFace(c, d, p)
	cottonHeadAccessory(c, d, p)
	return c
}

func TestCottonHeadGeometryAndEyes(t *testing.T) {
	d := dollSpec{Gender: 0, Race: 1, Hair: 0, Color: 3, Eye: 0, Face: 0, Jewel: 0, Shape: 0}
	p := cottonHeadColors(d)
	c := cottonHeadTestFace(d)

	line := p.line
	if c.px[26*48+12] != line || c.px[26*48+34] != line {
		t.Fatal("full-width cheeks must end at y26")
	}
	if c.px[27*48+12].A != 0 || c.px[27*48+13] != line {
		t.Fatal("bun face must start rounding at y27 with half-width 10")
	}
	for row, half := range []int{10, 9, 8, 7, 5, 3} {
		y := 30 + row
		left, right := 23-half, 23+half
		if c.px[y*48+left] != line || c.px[y*48+right] != line {
			t.Fatalf("bun row y%d half-width = %d, want symmetric outline", y, half)
		}
		if c.px[y*48+left-1].A != 0 || c.px[y*48+right+1].A != 0 {
			t.Fatalf("bun row y%d extends past half-width %d", y, half)
		}
	}
	for x := 20; x <= 26; x++ {
		if c.px[35*48+x] != line {
			t.Fatalf("round 7px chin missing at x=%d", x)
		}
	}
	if c.px[35*48+19].A != 0 || c.px[35*48+27].A != 0 {
		t.Fatal("bun chin wider than half-width 3")
	}

	lash := cottonHeadRGB(0x4A302D)
	for _, x := range []int{15, 16, 17, 18, 19, 27, 28, 29, 30, 31} {
		if c.px[25*48+x] != lash || c.px[26*48+x] != lash {
			t.Fatalf("upper lash missing at x=%d", x)
		}
	}
	iris := []color.RGBA{
		cottonHeadRGB(0x233B6B),
		cottonHeadRGB(0x2F6EA5),
		cottonHeadRGB(0x59C2BC),
		cottonHeadRGB(0xA8ECCB),
	}
	for row := 0; row < 4; row++ {
		if c.px[(27+row)*48+17] != iris[row] || c.px[(27+row)*48+29] != iris[row] {
			t.Fatalf("iris gradient row %d does not pass eye centers", row)
		}
	}
	spark := cottonHeadRGB(0xFFF9F2)
	if c.px[27*48+16] != spark || c.px[27*48+30] != spark {
		t.Fatal("white highlights must sit on each iris outer edge")
	}
	blush := cottonHeadRGB(0xF39CA7)
	for _, x0 := range []int{17, 28} {
		for y := 32; y <= 33; y++ {
			for x := x0; x < x0+2; x++ {
				if c.px[y*48+x] != blush {
					t.Fatalf("2x2 blush missing at (%d,%d)", x, y)
				}
			}
		}
	}
	if c.px[33*48+23] != cottonHeadRGB(0xE88A9E) {
		t.Fatal("calm mouth must remain one pale-pink pixel")
	}

	hetero := d
	hetero.Eye = 8
	hc := cottonHeadTestFace(hetero)
	if hc.px[27*48+17] != iris[0] || hc.px[27*48+29] != cottonHeadRGB(0x86611E) {
		t.Fatal("heterochromia must keep blue left eye and gold right eye")
	}
}

func TestCottonHeadFiveFaceShapes(t *testing.T) {
	base := dollSpec{Gender: 0, Race: 1, Hair: 0, Color: 3, Eye: 0, Face: 0, Shape: 0}
	profiles := make(map[string]int, 5)
	for shape := 0; shape < 5; shape++ {
		d := base
		d.Shape = shape
		c := cottonHeadTestFace(d)
		profile := make([]byte, 0, 17*2)
		for y := 20; y <= 36; y++ {
			first, last := -1, -1
			for x := 0; x < 48; x++ {
				if c.px[y*48+x].A != 0 {
					if first < 0 {
						first = x
					}
					last = x
				}
			}
			if first < 0 {
				profile = append(profile, 0, 0)
			} else {
				profile = append(profile, byte(first), byte(last))
			}
		}
		key := string(profile)
		if old, ok := profiles[key]; ok {
			t.Fatalf("face shapes %d and %d have identical contours", old, shape)
		}
		profiles[key] = shape

		sp := cottonSprite(d)
		for y := 34; y <= 40; y++ {
			if sp.px[y*48+23].A == 0 {
				t.Fatalf("face shape %d exposes transparent neck gap at y=%d", shape, y)
			}
		}
	}

	bun := base
	doll := base
	doll.Shape = 3
	bc, dc := cottonHeadTestFace(bun), cottonHeadTestFace(doll)
	mouth := cottonHeadRGB(0xE88A9E)
	if bc.px[33*48+23] != mouth || dc.px[32*48+23] != mouth || dc.px[33*48+23] == mouth {
		t.Fatal("doll face must raise the single mouth pixel by one row")
	}
}

func TestCottonHeadFieldVariantsDistinct(t *testing.T) {
	base := dollSpec{Gender: 0, Race: 1, Skin: 0, Hair: 0, Color: 3, Eye: 0, Face: 0, Jewel: 0}
	cases := []struct {
		name   string
		count  int
		assign func(*dollSpec, int)
	}{
		{"gender", 3, func(d *dollSpec, v int) { d.Gender = v }},
		{"race", 6, func(d *dollSpec, v int) { d.Race = v }},
		{"skin", 5, func(d *dollSpec, v int) { d.Skin = v }},
		{"color", 10, func(d *dollSpec, v int) { d.Color = v }},
		{"eye", 9, func(d *dollSpec, v int) { d.Eye = v }},
		{"face", 5, func(d *dollSpec, v int) { d.Face = v }},
		{"jewel", 8, func(d *dollSpec, v int) { d.Jewel = v }},
	}
	for _, tc := range cases {
		seen := make(map[[sha256.Size]byte]int, tc.count)
		for v := 0; v < tc.count; v++ {
			d := base
			tc.assign(&d, v)
			fp := cottonHeadTestPixels(cottonHeadTestFace(d))
			if old, ok := seen[fp]; ok {
				t.Fatalf("%s variants %d and %d render identically", tc.name, old, v)
			}
			seen[fp] = v
		}
	}
}

func TestCottonHeadFacesArtifact(t *testing.T) {
	if os.Getenv("DOLL_FACES") != "1" {
		t.Skip("set DOLL_FACES=1 to render /tmp/faces.png")
	}
	grid := newHarborCanvas(cottonSpriteW*5, cottonSpriteH, color.RGBA{})
	for shape := 0; shape < 5; shape++ {
		spec := dollSpec{
			Gender: 0, Race: 1, Skin: 0, Hair: 0, Color: 3, Eye: 0, Face: 0,
			Outfit: 1, Dye: 7, Shape: shape,
		}
		tile := cottonSCardCanvas(spec)
		ox := shape * cottonSpriteW
		for y := 0; y < cottonSpriteH; y++ {
			copy(grid.px[(y*grid.w+ox):(y*grid.w+ox+cottonSpriteW)],
				tile.px[y*cottonSpriteW:(y+1)*cottonSpriteW])
		}
	}
	data := harborEncodePNG(grid, 4)
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode /tmp/faces.png: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 960 || b.Dy() != 256 {
		t.Fatalf("faces.png = %dx%d, want 960x256 (five 192x256 cells)", b.Dx(), b.Dy())
	}
	if err := os.WriteFile("/tmp/faces.png", data, 0o644); err != nil {
		t.Fatalf("write /tmp/faces.png: %v", err)
	}
}

func TestCottonHeadTwoPresetPalettes(t *testing.T) {
	cat := dollSpec{Race: 1, Color: 3}
	human := dollSpec{Race: 0, Color: 3}
	cp, hp := cottonHeadColors(cat), cottonHeadColors(human)
	if cp.hair != cottonHeadRGB(0xDF719A) || cp.hairShadow != cottonHeadRGB(0xAF547B) || cp.line != cottonHeadRGB(0x49364D) {
		t.Fatalf("猫糖 lively palette = %+v", cp)
	}
	if hp.hair != cottonHeadRGB(0xE7C5C8) || hp.hairShadow != cottonHeadRGB(0xBDA3C8) || hp.line != cottonHeadRGB(0x9A6271) {
		t.Fatalf("奶樱 soft palette = %+v", hp)
	}
}
