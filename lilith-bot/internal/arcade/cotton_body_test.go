package arcade

import (
	"hash/fnv"
	"image/color"
	"testing"
)

func cottonBTestRender(d dollSpec) *harborCanvas {
	c := newHarborCanvas(48, 64, color.RGBA{})
	cottonBody(c, d)
	return c
}

func cottonBTestHash(c *harborCanvas) uint64 {
	h := fnv.New64a()
	for _, p := range c.px {
		_, _ = h.Write([]byte{p.R, p.G, p.B, p.A})
	}
	return h.Sum64()
}

func cottonBTestMask(c *harborCanvas) string {
	b := make([]byte, len(c.px))
	for i, p := range c.px {
		b[i] = '0'
		if p.A != 0 {
			b[i] = '1'
		}
	}
	return string(b)
}

func cottonBTestRegion(c *harborCanvas, x0, y0, x1, y1 int) (uint64, int) {
	h := fnv.New64a()
	n := 0
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			p := c.px[y*c.w+x]
			if p.A == 0 {
				continue
			}
			n++
			_, _ = h.Write([]byte{p.R, p.G, p.B, p.A})
		}
	}
	return h.Sum64(), n
}

func cottonBTestConnected(c *harborCanvas) bool {
	seen := make([]bool, len(c.px))
	start := -1
	total := 0
	for i, p := range c.px {
		if p.A != 0 {
			total++
			if start < 0 {
				start = i
			}
		}
	}
	if start < 0 {
		return false
	}
	q := []int{start}
	seen[start] = true
	count := 1
	for len(q) > 0 {
		i := q[0]
		q = q[1:]
		x, y := i%c.w, i/c.w
		for _, p := range [][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
			if p[0] < 0 || p[1] < 0 || p[0] >= c.w || p[1] >= c.h {
				continue
			}
			j := p[1]*c.w + p[0]
			if !seen[j] && c.px[j].A != 0 {
				seen[j] = true
				count++
				q = append(q, j)
			}
		}
	}
	return count == total
}

func cottonBTestUnique(t *testing.T, label string, seen map[uint64]int, got uint64) {
	t.Helper()
	if prev, ok := seen[got]; ok {
		t.Fatalf("%s variant %d duplicates variant %d", label, len(seen), prev)
	}
	seen[got] = len(seen)
}

func TestCottonBodyAllVariants(t *testing.T) {
	base := dollSpec{
		Gender: 0, Race: 1, Build: 0, Skin: 1, Hair: 2, Color: 3,
		Outfit: 1, Dye: 0, Jewel: 0, Pose: 0, Prop: 0,
	}
	t.Run("outfits", func(t *testing.T) {
		masks, hashes := map[string]int{}, map[uint64]int{}
		for i := 0; i < 8; i++ {
			d := base
			d.Outfit = i
			c := cottonBTestRender(d)
			m := cottonBTestMask(c)
			if prev, ok := masks[m]; ok {
				t.Fatalf("outfit %d duplicates silhouette %d", i, prev)
			}
			masks[m] = i
			cottonBTestUnique(t, "outfit color", hashes, cottonBTestHash(c))
		}
	})
	t.Run("dyes_per_outfit", func(t *testing.T) {
		for outfit := 0; outfit < 8; outfit++ {
			seen := map[uint64]int{}
			for dye := 0; dye < 8; dye++ {
				d := base
				d.Outfit, d.Dye = outfit, dye
				cottonBTestUnique(t, "dye", seen, cottonBTestHash(cottonBTestRender(d)))
			}
		}
	})
	t.Run("builds", func(t *testing.T) {
		masks, hashes := map[string]int{}, map[uint64]int{}
		for i := 0; i < 3; i++ {
			d := base
			d.Build = i
			c := cottonBTestRender(d)
			m := cottonBTestMask(c)
			if prev, ok := masks[m]; ok {
				t.Fatalf("build %d duplicates silhouette %d", i, prev)
			}
			masks[m] = i
			cottonBTestUnique(t, "build", hashes, cottonBTestHash(c))
		}
	})
	t.Run("genders", func(t *testing.T) {
		masks, hashes := map[string]int{}, map[uint64]int{}
		for i := 0; i < 3; i++ {
			d := base
			d.Gender = i
			c := cottonBTestRender(d)
			m := cottonBTestMask(c)
			if prev, ok := masks[m]; ok {
				t.Fatalf("gender %d duplicates silhouette %d", i, prev)
			}
			masks[m] = i
			cottonBTestUnique(t, "gender", hashes, cottonBTestHash(c))
		}
	})
	t.Run("genders_per_outfit", func(t *testing.T) {
		for outfit := 0; outfit < 8; outfit++ {
			masks, hashes := map[string]int{}, map[uint64]int{}
			for gender := 0; gender < 3; gender++ {
				d := base
				d.Outfit, d.Gender = outfit, gender
				c := cottonBTestRender(d)
				m := cottonBTestMask(c)
				if prev, ok := masks[m]; ok {
					t.Fatalf("outfit %d gender %d duplicates silhouette %d", outfit, gender, prev)
				}
				masks[m] = gender
				cottonBTestUnique(t, "gender color", hashes, cottonBTestHash(c))
			}
		}
	})
	t.Run("skins", func(t *testing.T) {
		seen, skins := map[uint64]int{}, map[color.RGBA]int{}
		want := [5]color.RGBA{
			harborRGB(0xFFE6D2), harborRGB(0xFFD5BF), harborRGB(0xE8B48F),
			harborRGB(0xBF8365), harborRGB(0x855548),
		}
		for i := 0; i < 5; i++ {
			d := base
			d.Skin = i
			c := cottonBTestRender(d)
			cottonBTestUnique(t, "skin", seen, cottonBTestHash(c))
			p := c.px[41*48+15]
			if p != want[i] {
				t.Fatalf("skin %d hand = %#v, want %#v", i, p, want[i])
			}
			if prev, ok := skins[p]; ok {
				t.Fatalf("skin %d duplicates hand color of %d", i, prev)
			}
			skins[p] = i
		}
	})
	t.Run("race_tail", func(t *testing.T) {
		var noTailHash, catHash uint64
		haveNoTail := false
		for race := 0; race < 6; race++ {
			d := base
			d.Race = race
			c := cottonBTestRender(d)
			_, n := cottonBTestRegion(c, 36, 47, 39, 56)
			if race == 1 {
				if n == 0 {
					t.Fatal("catling tail region is empty")
				}
				catHash = cottonBTestHash(c)
				continue
			}
			if n != 0 {
				t.Fatalf("race %d has %d tail pixels", race, n)
			}
			h := cottonBTestHash(c)
			if haveNoTail && h != noTailHash {
				t.Fatalf("non-catling race %d differs from race 0", race)
			}
			noTailHash, haveNoTail = h, true
		}
		if haveNoTail && catHash == noTailHash {
			t.Fatal("catling did not differ from non-catling")
		}
	})
	t.Run("hair_tail_colors", func(t *testing.T) {
		seen := map[uint64]int{}
		wantMain := [10]color.RGBA{
			harborRGB(0x3A4D70), harborRGB(0xDFE1E8), harborRGB(0x9B6A52),
			harborRGB(0xDF719A), harborRGB(0xC96D54), harborRGB(0xB79AD8),
			harborRGB(0x65B5A0), harborRGB(0xE6B857), harborRGB(0x8DC8DF),
			harborRGB(0x8C6A9C),
		}
		wantShadow := [10]color.RGBA{
			harborRGB(0x28354F), harborRGB(0xB7BBC9), harborRGB(0x744A3B),
			harborRGB(0xAF547B), harborRGB(0x98503F), harborRGB(0x8A6FAF),
			harborRGB(0x448676), harborRGB(0xB9853E), harborRGB(0x619BB8),
			harborRGB(0x664A74),
		}
		for i := 0; i < 10; i++ {
			d := base
			d.Color = i
			c := cottonBTestRender(d)
			h, n := cottonBTestRegion(c, 36, 47, 39, 56)
			if n == 0 {
				t.Fatalf("tail color %d produced no tail pixels", i)
			}
			cottonBTestUnique(t, "tail color", seen, h)
			main, shadow, line := false, false, false
			for y := 47; y <= 56; y++ {
				for x := 36; x <= 39; x++ {
					p := c.px[y*48+x]
					main = main || p == wantMain[i]
					shadow = shadow || p == wantShadow[i]
					line = line || p == cottonBInk
				}
			}
			if !main || !shadow || !line {
				t.Fatalf("tail color %d missing synced palette main=%v shadow=%v line=%v",
					i, main, shadow, line)
			}
		}
	})
	t.Run("poses_props_jewels", func(t *testing.T) {
		poseMasks, poseHashes := map[string]int{}, map[uint64]int{}
		for i := 0; i < 5; i++ {
			d := base
			d.Pose = i
			c := cottonBTestRender(d)
			m := cottonBTestMask(c)
			if prev, ok := poseMasks[m]; ok {
				t.Fatalf("pose %d duplicates silhouette %d", i, prev)
			}
			poseMasks[m] = i
			cottonBTestUnique(t, "pose", poseHashes, cottonBTestHash(c))
		}
		props := map[uint64]int{}
		for i := 0; i < 6; i++ {
			d := base
			d.Prop = i
			cottonBTestUnique(t, "prop", props, cottonBTestHash(cottonBTestRender(d)))
		}
		jewels := map[uint64]int{}
		for i := 0; i < 8; i++ {
			d := base
			d.Jewel = i
			cottonBTestUnique(t, "jewel", jewels, cottonBTestHash(cottonBTestRender(d)))
		}
	})
	t.Run("all_combinations", func(t *testing.T) {
		for build := 0; build < 3; build++ {
			for outfit := 0; outfit < 8; outfit++ {
				for dye := 0; dye < 8; dye++ {
					for gender := 0; gender < 3; gender++ {
						for pose := 0; pose < 5; pose++ {
							for prop := 0; prop < 6; prop++ {
								d := base
								d.Build, d.Outfit, d.Dye = build, outfit, dye
								d.Gender, d.Pose, d.Prop = gender, pose, prop
								c := cottonBTestRender(d)
								if len(c.px) != 48*64 {
									t.Fatal("unexpected canvas size")
								}
							}
						}
					}
				}
			}
		}
	})
	t.Run("pixel_connectivity", func(t *testing.T) {
		for build := 0; build < 3; build++ {
			for outfit := 0; outfit < 8; outfit++ {
				for gender := 0; gender < 3; gender++ {
					for pose := 0; pose < 5; pose++ {
						for prop := 0; prop < 6; prop++ {
							for race := 0; race < 2; race++ {
								d := base
								d.Build, d.Outfit, d.Gender = build, outfit, gender
								d.Pose, d.Prop, d.Race = pose, prop, race
								d.Dye, d.Skin = prop, build
								c := cottonBTestRender(d)
								if !cottonBTestConnected(c) {
									t.Fatalf("disconnected body build=%d outfit=%d gender=%d pose=%d prop=%d race=%d",
										build, outfit, gender, pose, prop, race)
								}
							}
						}
					}
				}
			}
		}
	})
	t.Run("grounded_body_y34_to_y57", func(t *testing.T) {
		for build := 0; build < 3; build++ {
			for outfit := 0; outfit < 8; outfit++ {
				for gender := 0; gender < 3; gender++ {
					d := base
					d.Build, d.Outfit, d.Gender = build, outfit, gender
					c := cottonBTestRender(d)
					for y := 34; y <= 57; y++ {
						rowHasPixel := false
						for x := 0; x < 48; x++ {
							if c.px[y*48+x].A != 0 {
								rowHasPixel = true
								break
							}
						}
						if !rowHasPixel {
							t.Fatalf("empty body row y=%d build=%d outfit=%d gender=%d",
								y, build, outfit, gender)
						}
					}
					if !cottonBTestConnected(c) {
						t.Fatalf("grounded body disconnected build=%d outfit=%d gender=%d",
							build, outfit, gender)
					}
				}
			}
		}
	})
	t.Run("two_dark_stockings", func(t *testing.T) {
		b := cottonBBuildSpec(0)
		c := cottonBTestRender(dollSpec{Race: 0, Outfit: 0})
		for _, x := range []int{b.BootL + 2, b.BootR + 2} {
			if got := c.px[50*48+x]; got != cottonBSkirtSh {
				t.Fatalf("stocking pixel at x=%d = %#v, want %#v", x, got, cottonBSkirtSh)
			}
		}
	})
	cottonBody(nil, base)
}
