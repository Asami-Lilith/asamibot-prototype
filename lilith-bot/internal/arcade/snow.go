package arcade

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"image/png"
	"strings"
)

//go:embed snow/*.png
var snowFS embed.FS

const snowHelp = "**绵雪 · 拍照**\n\n单人　回眸 / 背影 / 撑伞 / 坐姿 / 抱膝 / 抱熊\n\n发送 `#捏人 拍照 回眸`，末尾可加「镜像」。\n\n双人　`#捏人 拍照 碰拳 对方外观码`\n\n仅使用草稿配色和长短发，不改变存档。"

func snowColors(s dollSpec) [55]color.RGBA {
	hair := [...]uint32{0x48516a, 0xdde9ef, 0x986953, 0xe4c1cb, 0xc46549, 0xbba4db, 0x6ab4af, 0xf2cc80, 0x99cdeb, 0x825e9d}
	dye := [...]uint32{0x445366, 0x9f4058, 0x387c78, 0x655172, 0xd1c9d4, 0xac7553, 0x373447, 0xb95d7e}
	eye := [...]uint32{0x469dc5, 0xcf883d, 0x41a385, 0x8855bb, 0xc14776, 0x8794a5, 0xdda031, 0x704439, 0x638bc1}
	skin := [...]uint32{0xffe9df, 0xfbd9ca, 0xe7b58f, 0xb27a61, 0x815044}
	accent := [...]uint32{0xda798b, 0xefb078, 0xe0b46e, 0x83c6c6, 0xb57ca3, 0x86a7bb, 0xce8188, 0x85afbe}
	base := []uint32{hair[s.Color], dye[s.Dye], accent[s.Dye], 0xf8f1e9, skin[s.Skin], eye[s.Eye], 0xedb553, dye[s.Dye], accent[s.Dye]}
	var ramp [55]color.RGBA
	for n, v := range base {
		for j, t := range []int{48, 70, 86, 100, 130, 171} {
			channel := func(b byte) uint8 {
				x := int(b)
				if t > 100 {
					return byte(x + (255-x)*(t-100)/100)
				}
				return byte(x * t / 100)
			}
			ramp[1+n*6+j] = color.RGBA{channel(byte(v >> 16)), channel(byte(v >> 8)), channel(byte(v)), 255}
		}
	}
	return ramp
}

func snowPhoto(s dollSpec, args string) Result {
	f := strings.Fields(args)
	help := Result{Text: snowHelp}
	if len(f) < 1 || len(f) > 2 {
		return help
	}
	pose := f[0]
	actors := []dollSpec{s}
	flip := len(f) == 2 && f[1] == "镜像"
	if pose == "碰拳" {
		if len(f) != 2 {
			return help
		}
		other, ok := dollDecode(f[1])
		if !ok {
			return Result{Text: "外观码无效。请让同伴用 #角色卡 查看完整外观码。"}
		}
		actors = append(actors, other)
	} else if len(f) == 2 && !flip {
		return help
	}
	if strings.ContainsAny(pose, "/\\") || len(pose) > 48 {
		return help
	}
	width := 144 + 102*(len(actors)-1)
	dst := image.NewRGBA(image.Rect(0, 0, width*3, 600))
	for n, a := range actors {
		suffix := "1"
		if a.Hair == 0 || a.Hair == 4 {
			suffix = "0"
		}
		data, err := snowFS.ReadFile("snow/" + pose + suffix + ".png")
		if err != nil {
			return help
		}
		src, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return help
		}
		ramp := snowColors(a)
		for y := 0; y < 200; y++ {
			for x := 0; x < 144; x++ {
				r, g, b, alpha := src.At(x, y).RGBA()
				if alpha == 0 {
					continue
				}
				v := color.RGBA{byte(r >> 8), byte(g >> 8), byte(b >> 8), 255}
				if v.B == 0 && v.G == 0 && v.R > 0 && v.R < 55 {
					v = ramp[v.R]
				}
				u := x
				if flip || n == 0 && len(actors) == 2 {
					u = 143 - x
				}
				for dy := 0; dy < 3; dy++ {
					for dx := 0; dx < 3; dx++ {
						dst.SetRGBA((u+n*102)*3+dx, y*3+dy, v)
					}
				}
			}
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, dst) != nil {
		return help
	}
	return Result{PNG: buf.Bytes(), Text: "**绵雪 · " + pose + "**\n\n草稿配色 · 试拍不存档\n\n`#捏人 拍照` 查看姿势"}
}
