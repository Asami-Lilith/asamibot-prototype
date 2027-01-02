package arcade

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"lilith-bot/internal/guide"
	"os"
	"testing"
)

func TestSnowGallery(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 144*6, 200*4))
	draw.Draw(im, im.Bounds(), image.NewUniform(color.RGBA{250, 243, 240, 255}), image.Point{}, draw.Src)
	for i := 0; i < 24; i++ {
		d := dollSpec{Hair: i, Jewel: i, Outfit: i, Color: i % 10, Dye: i % 8, Pose: i % 5}
		if got, ok := dollDecode(dollEncode(d)); !ok || got != d {
			t.Fatal(i)
		}
		a := snowSprite(d, "")
		draw.Draw(im, image.Rect(i%6*144, i/6*200, i%6*144+144, i/6*200+200), a, image.Point{}, draw.Over)
	}
	for _, s := range []string{dollHelpText(), dollOptionsText(), socialGuide} {
		if len(guide.Render(s, guide.Default)) == 0 {
			t.Fatal("failed to render guide", len(s))
		}
	}
	if path := os.Getenv("ATELIER_PREVIEW"); path != "" {
		for _, pose := range []string{"击掌", "牵手", "碰拳"} {
			r := snowPhoto(dollSpec{Color: 3, Hair: 8, Outfit: 8, Jewel: 17}, pose+" "+dollEncode(dollSpec{Hair: 16, Outfit: 16, Jewel: 16, Dye: 3, Color: 5}))
			os.WriteFile(path+"/"+pose+".png", r.PNG, 0644)
		}
		os.WriteFile(path+"/options.png", guide.Render(dollOptionsText(), guide.Default), 0644)
		f, err := os.Create(path + "/wardrobe.png")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, im)
		os.WriteFile(path+"/help.png", guide.Render(dollHelpText(), guide.Default), 0644)
	}
}
