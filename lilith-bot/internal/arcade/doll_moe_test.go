package arcade

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
)

// 砂糖星屑六套展示造型，依次为猫灵、月兔、精灵、海妖、龙裔与人族。
var dollMoeShowSpecs = []dollSpec{
	{0, 1, 1, 0, 2, 3, 0, 1, 1, 7, 1, 1, 2, 4, 0, 0},
	{0, 2, 1, 0, 4, 6, 3, 2, 4, 4, 4, 4, 0, 0, 0, 0},
	{0, 3, 1, 0, 6, 7, 5, 1, 6, 4, 2, 4, 3, 1, 0, 0},
	{0, 4, 0, 0, 5, 5, 4, 0, 2, 3, 6, 2, 3, 2, 0, 0},
	{0, 5, 1, 0, 3, 1, 2, 2, 7, 4, 5, 3, 2, 3, 0, 0},
	{0, 0, 1, 1, 0, 2, 1, 1, 0, 5, 7, 1, 5, 2, 0, 0},
}

// 主视觉：樱粉猫耳、异瞳双马尾、星夹学院裙装和手提灯。
var dollMoeMainSpec = dollSpec{0, 1, 0, 0, 2, 3, 8, 1, 1, 7, 1, 3, 1, 4, 0, 0}

func dollMoeCommand(d dollSpec) string {
	raw := dollRaw(dollNormalize(d))
	parts := make([]string, 0, dollFieldCount*2)
	for field := 0; field < dollFieldCount; field++ {
		parts = append(parts, dollFieldNames[field], dollOptionNames[field][raw[field]])
	}
	return "#捏人 " + strings.Join(parts, " ")
}

func dollMoeMix(a, b color.RGBA, num, den int) color.RGBA {
	mix := func(x, y uint8) uint8 {
		return uint8((int(x)*(den-num) + int(y)*num + den/2) / den)
	}
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 255}
}

func dollMoeShowPNG() []byte {
	const cols, rows = 3, 2
	top := [rows * cols]color.RGBA{
		{255, 226, 237, 255}, {224, 247, 236, 255}, {255, 244, 214, 255},
		{240, 230, 252, 255}, {226, 244, 255, 255}, {255, 235, 222, 255},
	}
	bottom := [rows * cols]color.RGBA{
		{255, 248, 236, 255}, {255, 249, 238, 255}, {255, 248, 238, 255},
		{255, 246, 240, 255}, {255, 248, 240, 255}, {255, 247, 238, 255},
	}
	c := newHarborCanvas(dollSheetW*cols, dollSheetH*rows, color.RGBA{255, 247, 238, 255})
	for i, d := range dollMoeShowSpecs {
		ox, oy := (i%cols)*dollSheetW, (i/cols)*dollSheetH
		for y := 0; y < dollSheetH; y++ {
			co := dollMoeMix(top[i], bottom[i], y, dollSheetH-1)
			for x := 0; x < dollSheetW; x++ {
				c.set(ox+x, oy+y, co)
			}
		}
		sp := dollSprite(d)
		for y := 0; y < sp.h; y++ {
			for x := 0; x < sp.w; x++ {
				if co := sp.px[y*sp.w+x]; co.A != 0 {
					c.set(ox+x, oy+y, co)
				}
			}
		}
	}
	return harborEncodePNG(c, 2)
}

func dollMoeDecodePNG(t *testing.T, data []byte, w, h int) image.Image {
	t.Helper()
	if len(data) == 0 {
		t.Fatal("empty png")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if b := img.Bounds(); b.Dx() != w || b.Dy() != h {
		t.Fatalf("png %dx%d, want %dx%d", b.Dx(), b.Dy(), w, h)
	}
	return img
}

func TestDollMoeCodeContracts(t *testing.T) {
	if len(dollMoeShowSpecs) != 6 {
		t.Fatalf("show specs = %d, want 6", len(dollMoeShowSpecs))
	}
	seen := map[string]bool{}
	for i, d := range append(append([]dollSpec{}, dollMoeShowSpecs...), dollMoeMainSpec) {
		if dollNormalize(d) != d {
			t.Fatalf("spec %d out of range: %v", i, d)
		}
		if parsed, msg := dollApplyFields(dollSpec{}, strings.TrimPrefix(dollMoeCommand(d), "#捏人 ")); msg != "" || parsed != d {
			t.Fatalf("spec %d command mismatch: %v (%s)", i, parsed, msg)
		}
		code := dollEncode(d)
		if seen[code] {
			t.Fatalf("duplicate code %q", code)
		}
		seen[code] = true
		got, ok := dollDecode(code)
		if !ok || got != d {
			t.Fatalf("spec %d round trip %q => %v ok=%v", i, code, got, ok)
		}
		t.Logf("moe spec %d: %s | %s", i, code, dollMoeCommand(d))
	}
	legacy := []struct {
		code string
		spec dollSpec
	}{
		{"D1-0000000-0W55", dollSpec{}},
		{"D1-2TXP33Z-FSPF", dollSpec{0, 1, 1, 2, 2, 3, 4, 1, 2, 1, 2, 1, 1, 0, 0, 0}},
		{"D1-YAKFZZZ-KEHQ", dollSpec{2, 5, 2, 4, 7, 9, 8, 4, 7, 7, 7, 4, 5, 4, 0, 0}},
	}
	for _, tc := range legacy {
		if dollEncode(tc.spec) != tc.code {
			t.Fatalf("legacy spec drift: %q != %q", dollEncode(tc.spec), tc.code)
		}
		got, ok := dollDecode(tc.code)
		if !ok || got != tc.spec || dollEncode(got) != tc.code {
			t.Fatalf("legacy code %q => %v ok=%v re-encode=%q", tc.code, got, ok, dollEncode(got))
		}
	}
}

func TestDollMoeArtifacts(t *testing.T) {
	if os.Getenv("DOLL_MOE") != "1" {
		t.Skip("set DOLL_MOE=1 to render /tmp/moe-show.png and /tmp/moe-main.png")
	}
	show := dollMoeShowPNG()
	grid := dollMoeDecodePNG(t, show, 576, 512)
	for i := 0; i < 6; i++ {
		ox, oy := (i%3)*192, (i/3)*256
		plain, colored := 0, 0
		var base color.RGBA
		for y := 0; y < 256; y++ {
			base = color.RGBAModel.Convert(grid.At(ox, oy+y)).(color.RGBA)
			for x := 0; x < 192; x++ {
				_, _, _, a := grid.At(ox+x, oy+y).RGBA()
				if a != 0xffff {
					t.Fatalf("cell %d transparent at (%d,%d)", i, x, y)
				}
				co := color.RGBAModel.Convert(grid.At(ox+x, oy+y)).(color.RGBA)
				if co == base {
					plain++
				} else {
					colored++
				}
			}
		}
		if colored < 192*256/4 {
			t.Fatalf("cell %d too sparse: plain=%d colored=%d", i, plain, colored)
		}
	}
	if err := os.WriteFile("/tmp/moe-show.png", show, 0o644); err != nil {
		t.Fatalf("write /tmp/moe-show.png: %v", err)
	}
	main := cottonCard(dollMoeMainSpec)
	card := dollMoeDecodePNG(t, main, 384, 512)
	for y := 0; y < 512; y++ {
		for x := 0; x < 384; x++ {
			if _, _, _, a := card.At(x, y).RGBA(); a != 0xffff {
				t.Fatalf("main card transparent at (%d,%d)", x, y)
			}
		}
	}
	if again := cottonCard(dollMoeMainSpec); !bytes.Equal(main, again) {
		t.Fatal("main card is not deterministic")
	}
	if err := os.WriteFile("/tmp/moe-main.png", main, 0o644); err != nil {
		t.Fatalf("write /tmp/moe-main.png: %v", err)
	}
	cmd := dollMoeCommand(dollMoeMainSpec)
	res := doll(dollTestInput(nil, "moe-user", "捏人", strings.TrimPrefix(cmd, "#捏人 ")))
	if len(res.PNG) == 0 || !bytes.Equal(res.PNG, snowCard(dollMoeMainSpec)) {
		t.Fatal("main command output differs from snowCard")
	}
	if dollTestCode(t, res.Text) != dollEncode(dollMoeMainSpec) {
		t.Fatalf("main command code mismatch: %q", res.Text)
	}
	imp := doll(dollTestInput(nil, "moe-import", "捏人", "导入 "+dollEncode(dollMoeMainSpec)))
	if len(imp.PNG) == 0 || !bytes.Equal(imp.PNG, snowCard(dollMoeMainSpec)) {
		t.Fatal("main import output differs from snowCard")
	}
	star := doll(dollTestInput(dollTestRaw(t, res), "moe-user", "捏人", "星屑"))
	if star.State != nil || len(star.PNG) == 0 || !bytes.Equal(star.PNG, dollCard(dollMoeMainSpec)) {
		t.Fatal("star view output differs from refined dollCard")
	}
}
