package arcade

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"slices"
	"testing"
)

func cottonLocksTestSpec(style int) dollSpec {
	return dollSpec{
		Gender: 0, Race: 0, Build: 0, Skin: 0, Hair: style, Color: 5,
		Eye: 0, Face: 0, Outfit: 0, Dye: 0, Jewel: 0, Pose: 0, Prop: 0, Scene: 0,
	}
}

func cottonLocksSample(d dollSpec) *harborCanvas {
	return cottonSprite(d)
}

func TestCottonLocksPaletteAndLayers(t *testing.T) {
	seen := make(map[color.RGBA]int, len(cottonLHair))
	for i := range cottonLHair {
		p := cottonLPalette(dollSpec{Race: 0, Color: i})
		if prev, ok := seen[p.hair]; ok {
			t.Errorf("hair colors %d and %d collide: %+v", prev, i, p.hair)
		}
		seen[p.hair] = i
		if p.hair == p.shadow || p.hair == p.deep || p.shadow == p.deep {
			t.Errorf("hair color %d lacks distinct tone steps", i)
		}
	}
	catSakura := cottonLPalette(dollSpec{Race: 1, Hair: 0, Color: 3})
	if want := cottonLRGB(0xDF719A); catSakura.hair != want {
		t.Errorf("short cat sakura = %+v, want %+v", catSakura.hair, want)
	}
	humanBob := cottonLPalette(dollSpec{Race: 0, Hair: 4, Color: 3})
	if want := cottonLRGB(0xE7C5C8); humanBob.hair != want {
		t.Errorf("human bob sakura = %+v, want %+v", humanBob.hair, want)
	}

	sentinel := color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}
	for race := 0; race < 6; race++ {
		for style := 0; style < 8; style++ {
			d := cottonLocksTestSpec(style)
			d.Race = race
			c := newHarborCanvas(cottonSpriteW, cottonSpriteH, sentinel)
			for y := 0; y < cottonSpriteH; y++ {
				for x := 0; x < cottonSpriteW; x++ {
					if cottonLEarAt(d.Race, x, y) || !cottonLFrontGuardFor(d.Race, x, y) {
						c.set(x, y, sentinel)
					}
				}
			}
			cottonLocks(c, d, false)
			for y := 0; y < cottonSpriteH; y++ {
				for x := 0; x < cottonSpriteW; x++ {
					if cottonLEarAt(d.Race, x, y) || !cottonLFrontGuardFor(d.Race, x, y) {
						if got := c.px[y*cottonSpriteW+x]; got != sentinel {
							t.Fatalf("race %d style %d overwrote protected pixel (%d,%d): %+v", race, style, x, y, got)
						}
					}
				}
			}
		}
	}
}

func TestCottonLocksStylesDistinct(t *testing.T) {
	samples := make([]*harborCanvas, 8)
	for i := range samples {
		samples[i] = cottonLocksSample(cottonLocksTestSpec(i))
	}
	for i := 0; i < len(samples); i++ {
		for j := i + 1; j < len(samples); j++ {
			if slices.Equal(samples[i].px, samples[j].px) {
				t.Errorf("hair styles %d and %d render identically", i, j)
			}
		}
	}
}

func TestCottonLocksArtifact(t *testing.T) {
	if os.Getenv("DOLL_LOCKS") != "1" {
		t.Skip("set DOLL_LOCKS=1 to render /tmp/locks.png")
	}
	const scale = 4
	cellW, cellH := cottonSpriteW*scale, cottonSpriteH*scale
	grid := newHarborCanvas(cellW*4, cellH*2, cottonLRGB(0xF7F2ED))
	for style := 0; style < 8; style++ {
		sprite := cottonLocksSample(cottonLocksTestSpec(style))
		ox, oy := (style%4)*cellW, (style/4)*cellH
		for y := 0; y < cottonSpriteH; y++ {
			for x := 0; x < cottonSpriteW; x++ {
				co := sprite.px[y*cottonSpriteW+x]
				if co.A == 0 {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						grid.px[(oy+y*scale+dy)*grid.w+ox+x*scale+dx] = co
					}
				}
			}
		}
	}
	data := harborEncodePNG(grid, 1)
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode /tmp/locks.png: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 768 || b.Dy() != 512 {
		t.Fatalf("/tmp/locks.png dimensions = %dx%d, want 768x512", b.Dx(), b.Dy())
	}
	if err := os.WriteFile("/tmp/locks.png", data, 0o644); err != nil {
		t.Fatalf("write /tmp/locks.png: %v", err)
	}
	t.Log("/tmp/locks.png: 768x512, 4x2 cells, 192x256 per style")
}
