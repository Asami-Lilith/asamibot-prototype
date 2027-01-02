package arcade

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

func TestSnowMounts(t *testing.T) {
	cfg := snowMounts()
	if cfg.Jewels[7].Kind != "cap" || cfg.Priority["body"] <= cfg.Priority["far"] {
		t.Fatal(cfg)
	}
	names := []string{"", "", "回眸", "背影", "抱膝", "撑伞", "碰拳"}
	im := image.NewRGBA(image.Rect(0, 0, 7*100, 4*94))
	draw.Draw(im, im.Bounds(), image.NewUniform(color.RGBA{251, 244, 238, 255}), image.Point{}, draw.Src)
	for row, n := range []int{0, 7, 13, 3} {
		for k, p := range names {
			d := dollSpec{Hair: 1, Race: 1, Jewel: n, Color: 3, Pose: k % 2, Outfit: 1}
			a := snowSprite(d, p)
			if a == nil {
				t.Fatal(p)
			}
			top := 18
			if p == "抱膝" {
				top = 75
			}
			draw.Draw(im, image.Rect(k*100, row*94, k*100+100, row*94+94), a, image.Pt(22, top), draw.Over)
		}
	}
	if root := os.Getenv("ATELIER_PREVIEW"); root != "" {
		f, err := os.Create(root + "/mount.png")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, im); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAllMountedWardrobe(t *testing.T) {
	for k, name := range []string{"", "", "", "", "", "回眸", "背影", "抱膝", "撑伞", "坐姿", "抱熊", "击掌", "碰拳", "牵手"} {
		for j := 0; j < 24; j++ {
			for race := 0; race < 6; race++ {
				d := dollSpec{Hair: j, Outfit: j, Jewel: j, Race: race, Pose: k % 5, Prop: j % 6, Tint: 1}
				if snowSprite(d, name) == nil {
					t.Fatalf("missing %s %v", name, d)
				}
			}
		}
	}
}
