package arcade

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func TestCottonAdapterCardAndDefaults(t *testing.T) {
	const user = "cotton-default"
	res := doll(dollTestInput(nil, user, "#捏人", ""))
	defaultCard := cottonCard(dollSpec{})
	if len(defaultCard) == 0 || !bytes.Equal(res.PNG, defaultCard) {
		t.Fatal("default #捏人 did not use cottonCard")
	}
	if !strings.Contains(dollHelpText(), "#捏人 猫糖") ||
		!strings.Contains(dollHelpText(), "#捏人 奶樱") ||
		!strings.Contains(dollHelpText(), "#捏人 星屑") {
		t.Fatalf("help missing cotton commands: %q", dollHelpText())
	}

	raw := dollTestRaw(t, res)
	card := doll(dollTestInput(raw, user, "#角色卡", ""))
	if len(card.PNG) == 0 || !bytes.Equal(card.PNG, defaultCard) {
		t.Fatal("#角色卡 did not use cottonCard")
	}
	star := doll(dollTestInput(raw, user, "#捏人", "星屑"))
	if star.State != nil || !strings.Contains(star.Text, "星屑") {
		t.Fatalf("star view was not read-only: %+v", star)
	}
	if !bytes.Equal(star.PNG, dollCard(dollSpec{})) || bytes.Equal(star.PNG, defaultCard) {
		t.Fatal("#捏人 星屑 did not keep refined dollCard")
	}
	emptyStar := doll(dollTestInput(nil, "cotton-star-empty", "#捏人", "星屑"))
	if emptyStar.State != nil || len(emptyStar.PNG) == 0 {
		t.Fatalf("star view without draft mutated state: %+v", emptyStar)
	}
}

func TestCottonAdapterCardPNG(t *testing.T) {
	specs := []dollSpec{
		{},
		{Scene: 1},
		{Scene: 4},
	}
	cards := make([][]byte, len(specs))
	for i, d := range specs {
		data := cottonCard(d)
		if len(data) == 0 {
			t.Fatalf("spec %d produced empty card", i)
		}
		if again := cottonCard(d); !bytes.Equal(data, again) {
			t.Fatalf("spec %d card is nondeterministic", i)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("spec %d decode: %v", i, err)
		}
		b := img.Bounds()
		if b.Dx() != 384 || b.Dy() != 512 {
			t.Fatalf("spec %d size %dx%d, want 384x512", i, b.Dx(), b.Dy())
		}
		for y := 0; y < 128; y++ {
			for x := 0; x < 96; x++ {
				r0, g0, b0, a0 := img.At(x*4, y*4).RGBA()
				if a0 != 0xffff {
					t.Fatalf("spec %d transparent pixel at logical (%d,%d)", i, x, y)
				}
				for dy := 0; dy < 4; dy++ {
					for dx := 0; dx < 4; dx++ {
						r, g, bl, a := img.At(x*4+dx, y*4+dy).RGBA()
						if r != r0 || g != g0 || bl != b0 || a != a0 {
							t.Fatalf("spec %d non-nearest block at (%d,%d)", i, x, y)
						}
					}
				}
			}
		}
		cards[i] = data
	}
	for i := range cards {
		for j := i + 1; j < len(cards); j++ {
			if bytes.Equal(cards[i], cards[j]) {
				t.Fatalf("specs %d and %d produced identical cards", i, j)
			}
		}
	}
}

func TestCottonAdapterPresets(t *testing.T) {
	cases := []struct {
		name string
		want dollSpec
	}{
		{"猫糖", dollSpec{0, 1, 0, 0, 0, 3, 0, 0, 1, 7, 0, 0, 0, 0, 0}},
		{"奶樱", dollSpec{0, 0, 0, 0, 4, 3, 0, 0, 1, 6, 1, 0, 0, 0, 0}},
	}
	for _, tc := range cases {
		user := "cotton-preset-" + tc.name
		res := doll(dollTestInput(nil, user, "#捏人", ""))
		raw := dollTestRaw(t, res)
		res = doll(dollTestInput(raw, user, "#捏人", "使用"))
		raw = dollTestRaw(t, res)
		res = doll(dollTestInput(raw, user, "#捏人", "保存 1"))
		raw = dollTestRaw(t, res)

		res = doll(dollTestInput(raw, user, "#捏人", tc.name))
		if len(res.PNG) == 0 || !bytes.Equal(res.PNG, cottonCard(tc.want)) {
			t.Fatalf("%s preset did not render cottonCard", tc.name)
		}
		if !strings.Contains(res.Text, "外观码："+dollEncode(tc.want)) ||
			!strings.Contains(res.Text, tc.name) {
			t.Fatalf("%s preset text = %q", tc.name, res.Text)
		}
		u := mustDollStore(t, dollTestRaw(t, res)).Users[dollUserKey(user)]
		if u.Draft != dollEncode(tc.want) {
			t.Fatalf("%s draft = %q, want %q", tc.name, u.Draft, dollEncode(tc.want))
		}
		defaultCode := dollEncode(dollSpec{})
		if u.Current != defaultCode || u.Slots[0] != defaultCode || u.Slots[1] != "" || u.Slots[2] != "" {
			t.Fatalf("%s preset changed current or slots: %+v", tc.name, u)
		}
		bad := doll(dollTestInput(dollTestRaw(t, res), user, "#捏人", tc.name+" extra"))
		if bad.State != nil || bad.PNG != nil || !strings.Contains(bad.Text, "用法") {
			t.Fatalf("%s preset accepted extra args: %+v", tc.name, bad)
		}
	}
}
