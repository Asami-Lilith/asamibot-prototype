package arcade

import (
	"image/color"
	"testing"
)

func TestDollShapeProfilesDistinctAndNatural(t *testing.T) {
	bottoms := []int{51, 52, 51, 50, 51}
	seen := make(map[string]int)
	for shape, wantBottom := range bottoms {
		d := dollSpec{Shape: shape}
		sig := make([]byte, 0, 36)
		maxHalf, bottom := 0, 16
		for y := 17; y <= 52; y++ {
			hw := dollHeadFaceHalf(d, y)
			sig = append(sig, byte(hw))
			if hw > 0 {
				bottom = y
				maxHalf = max(maxHalf, hw)
			}
		}
		if bottom != wantBottom {
			t.Fatalf("shape %d bottom = %d, want %d", shape, bottom, wantBottom)
		}
		if prev, ok := seen[string(sig)]; ok {
			t.Fatalf("shape %d duplicates shape %d silhouette", shape, prev)
		}
		seen[string(sig)] = shape
		switch shape {
		case 2:
			if maxHalf < 19 || dollHeadFaceHalf(d, 48) > 6 || dollHeadFaceHalf(d, 51) > 3 {
				t.Fatalf("peach-heart profile is not wide-cheeked and pointed: %v", sig)
			}
		case 4:
			if maxHalf > 17 || dollHeadFaceHalf(d, 48) > 6 || dollHeadFaceHalf(d, 51) > 3 {
				t.Fatalf("melon-seed profile is not slim and pointed: %v", sig)
			}
		}
	}
}

func TestDollSheetShapeSilhouettesDiffer(t *testing.T) {
	seen := make(map[uint64]int)
	for shape := 0; shape < 5; shape++ {
		head := dollSheetLayers(dollSpec{Shape: shape}).Head
		var hash uint64 = 1469598103934665603
		for y := 0; y < head.h; y++ {
			for x := 0; x < head.w; x++ {
				if head.px[y*head.w+x].A != 0 {
					hash ^= uint64(y*head.w + x + 1)
					hash *= 1099511628211
				}
			}
		}
		if prev, ok := seen[hash]; ok {
			t.Fatalf("shape %d and shape %d produce identical head layers", shape, prev)
		}
		seen[hash] = shape
	}
}

func TestDollBlushStaysInsideFace(t *testing.T) {
	for shape := 0; shape < 5; shape++ {
		d := dollSpec{Shape: shape}
		face := newHarborCanvas(dollSheetW, dollSheetH, color.RGBA{})
		inner := dollHeadFace(face, d, dollHeadSkins[0])
		blush := newHarborCanvas(dollSheetW, dollSheetH, color.RGBA{})
		dollHeadBlush(blush, 0, 0, inner)
		painted := 0
		for i, co := range blush.px {
			if co.A == 0 {
				continue
			}
			painted++
			if !inner[i] {
				t.Fatalf("shape %d blush escaped face at (%d,%d)", shape, i%dollSheetW, i/dollSheetW)
			}
		}
		if painted == 0 {
			t.Fatalf("shape %d rendered no cheek blush", shape)
		}
	}
}

func TestDollSheetBlushStaysInsideFace(t *testing.T) {
	sentinel := color.RGBA{R: 7, G: 11, B: 13, A: 255}
	for shape := 0; shape < 5; shape++ {
		d := dollSpec{Shape: shape}
		c := newHarborCanvas(dollSheetW, dollSheetH, sentinel)
		dollSheetBlush(c, d)
		changed := 0
		for y := 0; y < dollSheetH; y++ {
			for x := 0; x < dollSheetW; x++ {
				if c.px[y*dollSheetW+x] == sentinel {
					continue
				}
				changed++
				if !dollSheetHeadFaceInnerAt(d, x, y) {
					t.Fatalf("shape %d sheet blush escaped face at (%d,%d)", shape, x, y)
				}
			}
		}
		if changed == 0 {
			t.Fatalf("shape %d sheet rendered no cheek blush", shape)
		}
	}
}

func TestDollFooterD2CodeFullyReadable(t *testing.T) {
	for shape := 1; shape < 5; shape++ {
		d := dollSpec{Shape: shape}
		code := dollEncode(d)
		if len(code) != 16 || code[:3] != "D2-" || code[11] != '-' {
			t.Fatalf("shape %d code = %q, want D2-8-payload-4-check 16 chars", shape, code)
		}
		got, ok := dollDecode(code)
		if !ok || got != d {
			t.Fatalf("shape %d D2 round trip = %+v ok=%v, want %+v", shape, got, ok, d)
		}
		c := newHarborCanvas(dollSheetW, dollSheetH, color.RGBA{})
		dollSheetFooter(c, d, dollSheetPaletteFor(d.Scene))
		text := harborRGB(0xfff4e6)
		for i, ch := range []rune(code) {
			bits, ok := harborGlyphs[ch]
			if !ok {
				t.Fatalf("code glyph %q is missing", ch)
			}
			for row := 0; row < harborGlyphRows; row++ {
				for col := 0; col < 3; col++ {
					if bits[row*3+col] != '1' {
						continue
					}
					x, y := 2+i*4+col, 122+row
					if x >= dollSheetW || c.px[y*dollSheetW+x] != text {
						t.Fatalf("shape %d code pixel at (%d,%d) clipped or overwritten", shape, x, y)
					}
				}
			}
		}
	}
}
