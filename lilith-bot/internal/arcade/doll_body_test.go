package arcade

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestDollBodyMasksAndVariants(t *testing.T) {
	seenOutfits := map[string]bool{}
	seenPoses := map[string]bool{}
	seenProps := map[string]bool{}
	seenRaces := map[string]bool{}
	for outfit := 0; outfit < 8; outfit++ {
		d := dollSpec{Outfit: outfit, Dye: outfit}
		c := newHarborCanvas(96, 128, color.RGBA{})
		dollBody(c, d)
		seenOutfits[bodyDigest(c)] = true
		opaque, maxY := 0, 0
		for y := 0; y < 128; y++ {
			for x := 0; x < 96; x++ {
				if c.px[y*96+x].A != 0 {
					opaque++
					maxY = max(maxY, y)
				}
				if x >= 30 && x <= 66 && y >= 18 && y <= 48 && c.px[y*96+x].A != 0 {
					t.Fatalf("outfit %d covers face zone at (%d,%d)", outfit, x, y)
				}
			}
		}
		if opaque < 900 || maxY != 120 {
			t.Fatalf("outfit %d has weak/bad body coverage: opaque=%d maxY=%d", outfit, opaque, maxY)
		}
	}
	if len(seenOutfits) != 8 {
		t.Fatalf("outfits are not visually distinct: %d/8", len(seenOutfits))
	}
	for pose := 0; pose < 5; pose++ {
		c := newHarborCanvas(96, 128, color.RGBA{})
		dollBody(c, dollSpec{Pose: pose, Prop: 1})
		seenPoses[bodyDigest(c)] = true
	}
	if len(seenPoses) != 5 {
		t.Fatalf("poses are not visually distinct: %d/5", len(seenPoses))
	}
	for prop := 0; prop < 6; prop++ {
		c := newHarborCanvas(96, 128, color.RGBA{})
		dollBody(c, dollSpec{Prop: prop, Pose: 1})
		seenProps[bodyDigest(c)] = true
	}
	if len(seenProps) != 6 {
		t.Fatalf("props are not visually distinct: %d/6", len(seenProps))
	}
	for race := 0; race < 6; race++ {
		c := newHarborCanvas(96, 128, color.RGBA{})
		dollBody(c, dollSpec{Race: race, Build: 2})
		seenRaces[bodyDigest(c)] = true
	}
	if len(seenRaces) != 5 { // Human and elf share a clean body silhouette.
		t.Fatalf("race silhouettes: got %d, want 5 distinct", len(seenRaces))
	}
	widths := make([]int, 3)
	for build := 0; build < 3; build++ {
		c := newHarborCanvas(96, 128, color.RGBA{})
		m := dollBodyTorsoMask(c, build)
		for x := 0; x < 96; x++ {
			if m[77*96+x] {
				widths[build]++
			}
		}
	}
	if !(widths[1] < widths[0] && widths[0] < widths[2]) {
		t.Fatalf("build waist widths should grow slender/standard/robust: %v", widths)
	}
	for pose := 0; pose < 5; pose++ {
		for prop := 0; prop < 6; prop++ {
			for outfit := 0; outfit < 8; outfit++ {
				for build := 0; build < 3; build++ {
					c := newHarborCanvas(96, 128, color.RGBA{})
					dollBody(c, dollSpec{Outfit: outfit, Pose: pose, Prop: prop, Race: outfit % 6, Build: build})
					for y := 18; y <= 48; y++ {
						for x := 30; x <= 66; x++ {
							if c.px[y*96+x].A != 0 {
								t.Fatalf("pose %d prop %d outfit %d build %d covers face at (%d,%d)", pose, prop, outfit, build, x, y)
							}
						}
					}
				}
			}
		}
	}
}

func bodyDigest(c *harborCanvas) string {
	b := make([]byte, 0, len(c.px)*4)
	for _, p := range c.px {
		b = append(b, p.R, p.G, p.B, p.A)
	}
	return string(b)
}

func TestDollBodyPreview(t *testing.T) {
	path := os.Getenv("DOLL_BODY_PREVIEW")
	if path == "" {
		return
	}
	cols, rows, scale := 8, 4, 3
	sheet := image.NewRGBA(image.Rect(0, 0, cols*96*scale, rows*128*scale))
	for i := range sheet.Pix {
		sheet.Pix[i] = 0x1b
		if i%4 == 3 {
			sheet.Pix[i] = 255
		}
	}
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			d := dollSpec{Outfit: col, Dye: col, Race: (row*2 + col) % 6, Pose: (row + col) % 5, Prop: (row*2 + col) % 6}
			sp := dollSprite(d)
			for y := 0; y < 128; y++ {
				for x := 0; x < 96; x++ {
					co := sp.px[y*96+x]
					if co.A == 0 {
						continue
					}
					for sy := 0; sy < scale; sy++ {
						for sx := 0; sx < scale; sx++ {
							xx, yy := (col*96+x)*scale+sx, (row*128+y)*scale+sy
							sheet.SetRGBA(xx, yy, co)
						}
					}
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
