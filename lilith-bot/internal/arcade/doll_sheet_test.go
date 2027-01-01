package arcade

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func dollSheetTestSpec(j int) dollSpec {
	val := func(field int) int {
		n := len(dollOptionNames[field])
		k := (j*5 + field*3) % 12
		return k * n / 12
	}
	return dollSpec{
		Gender: val(0), Race: val(1), Build: val(2), Skin: val(3),
		Hair: val(4), Color: val(5), Eye: val(6), Face: val(7),
		Outfit: val(8), Dye: val(9), Jewel: val(10), Pose: val(11),
		Prop: val(12), Scene: val(13),
	}
}

func dollSheetAllSpecs() []dollSpec {
	out := make([]dollSpec, 12)
	for j := range out {
		out[j] = dollSheetTestSpec(j)
	}
	return out
}

func dollSheetDecodePNG(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	return img
}

func TestDollSheetCoverage(t *testing.T) {
	specs := dollSheetAllSpecs()
	for field, opts := range dollOptionNames {
		seen := make([]bool, len(opts))
		for _, d := range specs {
			seen[dollRaw(d)[field]] = true
		}
		for i, ok := range seen {
			if !ok {
				t.Fatalf("field %d option %d (%s) not covered", field, i, opts[i])
			}
		}
	}
}

func TestDollSheetSpriteLayers(t *testing.T) {
	for j, d := range dollSheetAllSpecs() {
		sp := dollSprite(d)
		if sp.w != 96 || sp.h != 128 {
			t.Fatalf("spec %d: sprite %dx%d, want 96x128", j, sp.w, sp.h)
		}
		want := newHarborCanvas(96, 128, color.RGBA{})
		dollHead(want, dollNormalize(d), true)
		dollBody(want, dollNormalize(d))
		dollHead(want, dollNormalize(d), false)
		for i := range want.px {
			if want.px[i] != sp.px[i] {
				t.Fatalf("spec %d: layer mismatch at (%d,%d)", j, i%96, i/96)
			}
		}
		opaque := 0
		for _, co := range sp.px {
			if co.A != 0 {
				opaque++
			}
		}
		if opaque < 800 {
			t.Fatalf("spec %d: sprite too sparse (%d px)", j, opaque)
		}
		again := dollSprite(d)
		for i := range sp.px {
			if sp.px[i] != again.px[i] {
				t.Fatalf("spec %d: nondeterministic sprite at %d", j, i)
			}
		}
	}
}

func TestDollSheetCardPNG(t *testing.T) {
	specs := dollSheetAllSpecs()
	firsts := make([][]byte, len(specs))
	for j, d := range specs {
		card := dollCard(d)
		if len(card) == 0 {
			t.Fatalf("spec %d: empty card", j)
		}
		img := dollSheetDecodePNG(t, card)
		b := img.Bounds()
		if b.Dx() != 384 || b.Dy() != 512 {
			t.Fatalf("spec %d: card %dx%d, want 384x512", j, b.Dx(), b.Dy())
		}
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				_, _, _, a := img.At(x, y).RGBA()
				if a != 0xffff {
					t.Fatalf("spec %d: transparent pixel at (%d,%d), alpha=%d", j, x, y, a)
				}
			}
		}
		firsts[j] = card
		if again := dollCard(d); !bytes.Equal(card, again) {
			t.Fatalf("spec %d: nondeterministic card", j)
		}
		// 底部页脚必须有明亮文字与色盘像素（逻辑 y=121..127 对应输出 y=484..511）
		bright := 0
		for y := 121 * dollSheetScale; y < 128*dollSheetScale; y++ {
			for x := 0; x < 96*dollSheetScale; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				if r+g+bl > 0x24000 {
					bright++
				}
			}
		}
		if bright < 800 {
			t.Fatalf("spec %d: footer lacks readable code/swatches (%d bright px)", j, bright)
		}
		if j == 0 {
			// 4x 输出必须严格为 4x4 同色最近邻像素块。
			for ly := 0; ly < dollSheetH; ly++ {
				for lx := 0; lx < dollSheetW; lx++ {
					want := color.RGBAModel.Convert(img.At(lx*4, ly*4))
					for dy := 0; dy < 4; dy++ {
						for dx := 0; dx < 4; dx++ {
							if got := color.RGBAModel.Convert(img.At(lx*4+dx, ly*4+dy)); got != want {
								t.Fatalf("non-nearest block at logical (%d,%d) + (%d,%d)", lx, ly, dx, dy)
							}
						}
					}
				}
			}
		}
	}
	for i := range firsts {
		for k := i + 1; k < len(firsts); k++ {
			if bytes.Equal(firsts[i], firsts[k]) {
				t.Fatalf("specs %d and %d produced identical cards", i, k)
			}
		}
	}
}

func TestDollSheetNightBootContrast(t *testing.T) {
	d := dollSheetTestSpec(0)
	if d.Scene != 1 {
		t.Fatalf("test spec scene=%d, want night(1)", d.Scene)
	}
	sp := dollSprite(d)
	img := dollSheetDecodePNG(t, dollCard(d))
	luma := func(co color.RGBA) int {
		return (299*int(co.R) + 587*int(co.G) + 114*int(co.B)) / 1000
	}
	at := func(x, y int) color.RGBA {
		return color.RGBAModel.Convert(img.At(x*4+1, y*4+1)).(color.RGBA)
	}
	darkShoes := 0
	for y := 112; y <= 120; y++ {
		for x := 0; x < dollSheetW; x++ {
			co := sp.px[y*dollSheetW+x]
			if co.A != 0 && luma(co) < 85 {
				darkShoes++
			}
		}
	}
	if darkShoes < 20 {
		t.Fatalf("night card sample lacks dark boots (%d px)", darkShoes)
	}
	ringL, ringR := at(27, 117), at(69, 117)
	seaL, seaR := at(20, 117), at(76, 117)
	if luma(ringL)-luma(seaL) < 18 || luma(ringR)-luma(seaR) < 18 {
		t.Fatalf("night dais too dim: ring L/R %d/%d sea %d/%d", luma(ringL), luma(ringR), luma(seaL), luma(seaR))
	}
	if luma(ringL) < 88 || luma(ringR) < 88 {
		t.Fatalf("night dais not pale enough: L=%d R=%d", luma(ringL), luma(ringR))
	}
}

func TestDollSheetPreview(t *testing.T) {
	if os.Getenv("DOLL_PREVIEW") != "1" {
		return
	}
	specs := dollSheetAllSpecs()
	cards := make([][]byte, 12)
	for j, d := range specs {
		cards[j] = dollCard(d)
	}
	for i := 0; i < 3; i++ {
		path := filepath.Join("/tmp", "doll-"+string(rune('1'+i))+".png")
		if err := os.WriteFile(path, cards[i], 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	grid := image.NewRGBA(image.Rect(0, 0, 4*192, 3*256))
	for j, data := range cards {
		img := dollSheetDecodePNG(t, data)
		col, row := j%4, j/4
		// 生产卡 4x 最近邻降采样回 2x 逻辑像，每格仍为 192x256。
		for dy := 0; dy < 256; dy++ {
			for dx := 0; dx < 192; dx++ {
				grid.Set(col*192+dx, row*256+dy, img.At(dx*2, dy*2))
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, grid); err != nil {
		t.Fatalf("encode grid: %v", err)
	}
	if err := os.WriteFile("/tmp/doll-grid.png", buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write grid: %v", err)
	}
}
