package arcade

import (
	"bytes"
	"image/png"
	"os"
	"testing"
)

func TestCottonSheetArtifacts(t *testing.T) {
	if os.Getenv("DOLL_COTTON") != "1" {
		t.Skip("set DOLL_COTTON=1 to render cotton PNG artifacts")
	}
	mainSpec := dollSpec{0, 1, 0, 0, 0, 3, 0, 0, 1, 7, 0, 0, 0, 0, 0, 0}
	softSpec := dollSpec{0, 0, 0, 0, 4, 3, 0, 0, 1, 6, 1, 0, 0, 0, 0, 0}
	examples := []dollSpec{
		mainSpec,
		softSpec,
		{0, 1, 0, 0, 1, 5, 2, 1, 2, 3, 4, 1, 1, 1, 0, 0},
		{0, 0, 1, 2, 2, 4, 1, 2, 0, 0, 2, 2, 2, 2, 0, 0},
		{0, 3, 2, 3, 5, 8, 3, 3, 3, 4, 3, 3, 4, 3, 0, 0},
		{0, 0, 0, 1, 7, 7, 4, 4, 6, 2, 6, 4, 5, 4, 0, 0},
	}

	sprite := cottonSprite(mainSpec)
	if sprite.w != 48 || sprite.h != 64 {
		t.Fatalf("sprite dimensions = %dx%d, want 48x64", sprite.w, sprite.h)
	}
	if sprite.px[0].A != 0 || sprite.px[47].A != 0 {
		t.Fatal("sprite corners must remain transparent")
	}
	double := cottonSprite2x(mainSpec)
	if double.w != 96 || double.h != 128 {
		t.Fatalf("2x dimensions = %dx%d, want 96x128", double.w, double.h)
	}
	for y := 0; y < 64; y++ {
		for x := 0; x < 48; x++ {
			want := sprite.px[y*48+x]
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					if got := double.px[(y*2+dy)*96+x*2+dx]; got != want {
						t.Fatalf("2x pixel (%d,%d) = %+v, want %+v", x*2+dx, y*2+dy, got, want)
					}
				}
			}
		}
	}

	card := cottonCard(mainSpec)
	if !bytes.Equal(card, cottonCard(mainSpec)) {
		t.Fatal("cottonCard is nondeterministic")
	}
	cottonTestPNG(t, card, 384, 512, 8)
	for scene := 0; scene < 5; scene++ {
		d := mainSpec
		d.Scene = scene
		if len(cottonCard(d)) == 0 {
			t.Fatalf("scene %d produced empty card", scene)
		}
	}

	if err := os.WriteFile("/tmp/cotton-main.png", card, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("/tmp/cotton-soft.png", cottonCard(softSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	grid := newHarborCanvas(48*3, 64*2, harborRGB(0xF7F2ED))
	for i, spec := range examples {
		tile := cottonSCardCanvas(spec)
		ox, oy := (i%3)*48, (i/3)*64
		for y := 0; y < 64; y++ {
			copy(grid.px[(oy+y)*grid.w+ox:(oy+y)*grid.w+ox+48], tile.px[y*48:(y+1)*48])
		}
	}
	gridPNG := harborEncodePNG(grid, 3)
	cottonTestPNG(t, gridPNG, 432, 384, 3)
	if err := os.WriteFile("/tmp/cotton-grid.png", gridPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("棉糖主样图外观码: %s", dollEncode(mainSpec))
}

func cottonTestPNG(t *testing.T, data []byte, width, height, scale int) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png decode: %v", err)
	}
	bounds := img.Bounds()
	if bounds.Dx() != width || bounds.Dy() != height {
		t.Fatalf("png dimensions = %dx%d, want %dx%d", bounds.Dx(), bounds.Dy(), width, height)
	}
	for y := 0; y < height/scale; y++ {
		for x := 0; x < width/scale; x++ {
			r, g, b, a := img.At(x*scale, y*scale).RGBA()
			if a != 0xffff {
				t.Fatalf("transparent card pixel at logical (%d,%d)", x, y)
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					rr, gg, bb, aa := img.At(x*scale+dx, y*scale+dy).RGBA()
					if rr != r || gg != g || bb != b || aa != a {
						t.Fatalf("non-nearest pixel block at logical (%d,%d)", x, y)
					}
				}
			}
		}
	}
}
