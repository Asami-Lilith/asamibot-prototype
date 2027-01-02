package arcade

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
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
	for field, opts := range dollOptionNames[:dollLegacyFieldCount] {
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

func TestDollSheetOuterHairBounds(t *testing.T) {
	if got := dollSheetHeadSourceX(48); math.Abs(got-48) > 1e-9 {
		t.Fatalf("head scale moved x centre: got %.3f, want 48", got)
	}
	for x := 17; x <= 79; x++ {
		want := 48 + (float64(x)-48)/dollSheetHeadScale
		if got := dollSheetHeadSourceX(x); math.Abs(got-want) > 1e-9 {
			t.Fatalf("centre band x=%d changed: got %.3f, want %.3f", x, got, want)
		}
	}
	if left, right := dollSheetHeadSourceX(2), dollSheetHeadSourceX(93); left != 0 || right != 95 {
		t.Fatalf("outer endpoints map to %.3f..%.3f, want 0..95", left, right)
	}
	if left, right := dollSheetHeadSourceX(1), dollSheetHeadSourceX(94); left >= 0 || right <= 95 {
		t.Fatalf("outside safe range must be empty, got source %.3f..%.3f", left, right)
	}
	prev := dollSheetHeadSourceX(2)
	for x := 3; x <= 93; x++ {
		got := dollSheetHeadSourceX(x)
		if got <= prev {
			t.Fatalf("outer compression not monotonic at x=%d: %.3f <= %.3f", x, got, prev)
		}
		if got < 0 || got > 95 {
			t.Fatalf("safe x=%d maps outside source: %.3f", x, got)
		}
		prev = got
	}

	twintail := dollSpec{0, 1, 0, 0, 2, 3, 8, 1, 1, 7, 1, 3, 1, 4, 0, 0}
	specs := append(dollSheetAllSpecs(), twintail)
	for j, d := range specs {
		layers := dollSheetLayers(d)
		for name, layer := range map[string]*harborCanvas{"back": layers.Back, "head": layers.Head} {
			minX, _, maxX, _ := dollSheetOpaqueBounds(layer)
			if minX < dollSheetOuterMinX || maxX > dollSheetOuterMaxX {
				t.Fatalf("spec %d %s horizontal bounds %d..%d, want within %d..%d",
					j, name, minX, maxX, dollSheetOuterMinX, dollSheetOuterMaxX)
			}
		}
	}
}

func TestDollSheetLowerOuterHairBehindBody(t *testing.T) {
	headColor := color.RGBA{R: 0x91, G: 0x21, B: 0x33, A: 0xFF}
	bodyColor := color.RGBA{R: 0x12, G: 0x82, B: 0x44, A: 0xFF}
	synthetic := func() dollSheetLayerSet {
		layers := dollSheetLayerSet{
			Back: newHarborCanvas(dollSheetW, dollSheetH, color.RGBA{}),
			Body: newHarborCanvas(dollSheetW, dollSheetH, color.RGBA{}),
			Head: newHarborCanvas(dollSheetW, dollSheetH, color.RGBA{}),
		}
		put := func(c *harborCanvas, x, y int, co color.RGBA) { c.px[y*dollSheetW+x] = co }
		put(layers.Head, 23, 67, headColor)
		put(layers.Head, 73, 67, headColor)
		put(layers.Body, 73, 67, bodyColor)
		put(layers.Head, 73, 66, headColor)
		put(layers.Body, 73, 66, bodyColor)
		put(layers.Head, 48, 67, headColor)
		put(layers.Body, 48, 67, bodyColor)
		put(layers.Head, 72, 67, headColor)
		put(layers.Body, 72, 67, bodyColor)
		return layers
	}
	raw := dollSheetComposite(synthetic())
	if got := raw.px[67*dollSheetW+23]; got != headColor {
		t.Fatalf("moved left outer hair vanished without body overlap: %v", got)
	}
	for _, tc := range []struct {
		x, y int
		want color.RGBA
	}{
		{73, 67, bodyColor},
		{73, 66, headColor},
		{48, 67, headColor},
		{72, 67, headColor},
	} {
		if got := raw.px[tc.y*dollSheetW+tc.x]; got != tc.want {
			t.Fatalf("composite order at (%d,%d)=%v, want %v", tc.x, tc.y, got, tc.want)
		}
	}

	twintail := dollSpec{0, 1, 0, 0, 2, 3, 8, 1, 1, 7, 1, 3, 1, 4, 0, 0}
	layers := dollSheetLayers(twintail)
	raw = dollSheetComposite(layers)
	protected := 0
	for y := dollSheetOuterHairY; y < dollSheetH; y++ {
		for x := 0; x < dollSheetW; x++ {
			if !dollSheetOuterLowerHair(x, y) {
				continue
			}
			body := layers.Body.px[y*dollSheetW+x]
			if body.A != 0 {
				protected++
				if got := raw.px[y*dollSheetW+x]; got != body {
					t.Fatalf("outer prop covered at (%d,%d): got %v, want body %v", x, y, got, body)
				}
			}
		}
	}
	if protected < 40 {
		t.Fatalf("twintail sample has too few protected outer prop pixels: %d", protected)
	}
}

func TestDollSheetSpriteLayers(t *testing.T) {
	for j, d := range dollSheetAllSpecs() {
		layers := dollSheetLayers(d)
		for name, layer := range map[string]*harborCanvas{
			"back": layers.Back, "body": layers.Body, "head": layers.Head,
		} {
			if layer.w != 96 || layer.h != 128 {
				t.Fatalf("spec %d %s: layer %dx%d, want 96x128", j, name, layer.w, layer.h)
			}
			opaque, clear := 0, 0
			for _, co := range layer.px {
				if co.A == 0 {
					clear++
				} else {
					opaque++
				}
			}
			if opaque < 120 || clear < 6000 {
				t.Fatalf("spec %d %s: expected transparent sparse layer, opaque=%d clear=%d", j, name, opaque, clear)
			}
		}
		backMinY, backMaxY := 128, -1
		for y := 0; y < 128; y++ {
			for x := 0; x < 96; x++ {
				if layers.Back.px[y*96+x].A != 0 {
					backMinY, backMaxY = min(backMinY, y), max(backMaxY, y)
				}
			}
		}
		if backMinY < 0 || backMaxY > 112 || backMaxY < 65 {
			t.Fatalf("spec %d: back hair vertical bounds %d..%d", j, backMinY, backMaxY)
		}
		headMaxY, headMinY, faceMaxY := -1, 128, -1
		for y := 0; y < 128; y++ {
			for x := 0; x < 96; x++ {
				if layers.Head.px[y*96+x].A != 0 {
					headMinY, headMaxY = min(headMinY, y), max(headMaxY, y)
					if x >= 43 && x <= 52 {
						faceMaxY = max(faceMaxY, y)
					}
				}
			}
		}
		shape := dollHeadIndex(d.Shape, len(dollOptionNames[14]))
		faceBottoms := [...]int{65, 67, 65, 64, 65}
		wantFaceBottom := faceBottoms[shape]
		if headMinY < 1 || headMinY > 18 || headMaxY > 82 || faceMaxY != wantFaceBottom {
			t.Fatalf("spec %d shape %d: head=%d..%d face bottom=%d, want uncropped top and face bottom %d",
				j, shape, headMinY, headMaxY, faceMaxY, wantFaceBottom)
		}
		bodyMaxY, neck := -1, 0
		for y := 0; y < 128; y++ {
			for x := 0; x < 96; x++ {
				if layers.Body.px[y*96+x].A != 0 {
					bodyMaxY = max(bodyMaxY, y)
				}
				if x >= 42 && x <= 53 && y >= 62 && y <= 68 && layers.Body.px[y*96+x].A != 0 {
					neck++
				}
			}
		}
		if bodyMaxY != 117 || neck < 20 {
			t.Fatalf("spec %d: body bottom=%d neck/shoulder px=%d, want 117 and filled join", j, bodyMaxY, neck)
		}

		raw := dollSheetComposite(layers)
		sp := dollSprite(d)
		if sp.w != 96 || sp.h != 128 {
			t.Fatalf("spec %d: sprite %dx%d, want 96x128", j, sp.w, sp.h)
		}
		outline, shadow := 0, 0
		for i := range sp.px {
			if raw.px[i].A != 0 && sp.px[i] != raw.px[i] {
				t.Fatalf("spec %d: composite layer mismatch at (%d,%d)", j, i%96, i/96)
			}
			if raw.px[i].A == 0 {
				if sp.px[i] == dollSheetCream {
					outline++
				}
				if sp.px[i].A > 0 && sp.px[i].A < 255 {
					shadow++
				}
			}
		}
		if outline < 140 || shadow < 120 {
			t.Fatalf("spec %d: sticker edge px=%d shadow px=%d", j, outline, shadow)
		}
		opaque := 0
		for _, co := range raw.px {
			if co.A != 0 {
				opaque++
			}
		}
		if opaque < 800 {
			t.Fatalf("spec %d: figure too sparse (%d px)", j, opaque)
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

func TestDollSheetPastelStickerContrast(t *testing.T) {
	d := dollSheetTestSpec(0)
	if d.Scene != 1 {
		t.Fatalf("test spec scene=%d, want night(1)", d.Scene)
	}
	layers := dollSheetLayers(d)
	raw := dollSheetComposite(layers)
	sp := dollSprite(d)
	img := dollSheetDecodePNG(t, dollCard(d))
	luma := func(co color.RGBA) int {
		return (299*int(co.R) + 587*int(co.G) + 114*int(co.B)) / 1000
	}
	at := func(x, y int) color.RGBA {
		return color.RGBAModel.Convert(img.At(x*4+1, y*4+1)).(color.RGBA)
	}
	darkBoots, creamEdge, softShadow := 0, 0, 0
	for y := 108; y <= 117; y++ {
		for x := 0; x < dollSheetW; x++ {
			co := layers.Body.px[y*dollSheetW+x]
			if co.A != 0 && luma(co) < 145 {
				darkBoots++
			}
		}
	}
	for i, co := range sp.px {
		if raw.px[i].A == 0 && co == dollSheetCream {
			creamEdge++
		}
		if raw.px[i].A == 0 && co.A > 0 && co.A < 180 {
			softShadow++
		}
	}
	if darkBoots < 18 {
		t.Fatalf("night card sample lacks dark cocoa boots (%d px)", darkBoots)
	}
	if creamEdge < 140 || softShadow < 120 {
		t.Fatalf("sticker treatment too weak: outline=%d shadow=%d", creamEdge, softShadow)
	}
	ringL, ringR := at(27, 117), at(69, 117)
	seaL, seaR := at(20, 117), at(76, 117)
	if luma(ringL)-luma(seaL) < 12 || luma(ringR)-luma(seaR) < 12 {
		t.Fatalf("night dais too dim: ring L/R %d/%d sea %d/%d", luma(ringL), luma(ringR), luma(seaL), luma(seaR))
	}
	if luma(ringL) < 170 || luma(ringR) < 170 {
		t.Fatalf("night dais not pastel enough: L=%d R=%d", luma(ringL), luma(ringR))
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
