package arcade

import (
	"bytes"
	"embed"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

//go:embed snow/*.png snow/mounts.json
var snowFS embed.FS

const snowHelp = "**绵雪 · 拍照**\n\n单人　回眸 / 背影 / 撑伞 / 坐姿 / 抱膝 / 抱熊\n\n发送 `#捏人 拍照 回眸`，末尾可加「镜像」。\n\n双人　碰拳 / 击掌 / 牵手\n`#捏人 拍照 碰拳 @群友`\n\n单人使用草稿，@合照使用当前装扮。"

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
	if snowPair(pose) {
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
	spacing := map[string]int{"碰拳": 102, "击掌": 94, "牵手": 95}[pose]
	width := 144 + spacing*(len(actors)-1)
	dst := image.NewRGBA(image.Rect(0, 0, width*3, 600))
	for n, a := range actors {
		src := snowSprite(a, pose)
		if src == nil {
			return help
		}
		for y := 0; y < 200; y++ {
			for x := 0; x < 144; x++ {
				v := src.RGBAAt(x, y)
				if v.A == 0 {
					continue
				}
				u := x
				if flip || n == 0 && len(actors) == 2 {
					u = 143 - x
				}
				for dy := 0; dy < 3; dy++ {
					for dx := 0; dx < 3; dx++ {
						dst.SetRGBA((u+n*spacing)*3+dx, y*3+dy, v)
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

// Immutable sparse masks avoid retaining transparent pixels in every sheet.
type snowDot struct {
	x, y int16
	v    color.RGBA
}

var snowMasks sync.Map

func snowMask(name string) [][]snowDot {
	if value, ok := snowMasks.Load(name); ok {
		return value.([][]snowDot)
	}
	data, err := snowFS.ReadFile("snow/" + name + ".png")
	if err != nil {
		return nil
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	rgba, ok := src.(image.RGBA64Image)
	if !ok || src.Bounds().Dy() != 200 || src.Bounds().Dx()%144 != 0 {
		return nil
	}
	masks := make([][]snowDot, src.Bounds().Dx()/144)
	for y := 0; y < 200; y++ {
		for x := 0; x < src.Bounds().Dx(); x++ {
			pixel := rgba.RGBA64At(x, y)
			if pixel.A == 0 {
				continue
			}
			masks[x/144] = append(masks[x/144], snowDot{int16(x % 144), int16(y), color.RGBA{byte(pixel.R >> 8), byte(pixel.G >> 8), byte(pixel.B >> 8), 255}})
		}
	}
	actual, _ := snowMasks.LoadOrStore(name, masks)
	return actual.([][]snowDot)
}

type snowSocket struct {
	Kind     string
	Priority int
}

func (s *snowSocket) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &[2]any{&s.Kind, &s.Priority})
}

type snowMountConfig struct {
	Priority  map[string]int
	Jewels    [24]snowSocket
	UnderCap  int
	TuckUnder []int
}

var snowMounts = sync.OnceValue(func() snowMountConfig {
	var cfg snowMountConfig
	data, err := snowFS.ReadFile("snow/mounts.json")
	if err != nil || json.Unmarshal(data, &cfg) != nil {
		panic("invalid embedded mount config")
	}
	return cfg
})

func snowSprite(d dollSpec, pose string) *image.RGBA {
	d = dollNormalize(d)
	card := pose == ""
	name := "photo" + pose
	const x, y = 20, 26
	if card {
		name = "card" + strconv.Itoa(d.Pose)
	}
	masks := snowMask(name)
	if len(masks) != 24 {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, 144, 200))
	ramp := snowColors(d)
	cfg := snowMounts()
	mounted := snowMask("mount" + name)
	if (!card && len(mounted) != 106) || (card && len(mounted) != 112) {
		return nil
	}
	type layer struct {
		z, x, y int
		dots    []snowDot
		tint    bool
	}
	layers := make([]layer, 0, 12)
	add := func(tag string, dots []snowDot, x, y int) {
		layers = append(layers, layer{cfg.Priority[tag], x, y, dots, false})
	}
	if card {
		add("scene", snowMask("scene")[d.Scene], x, y)
	}
	add("hair", mounted[len(mounted)-24+d.Hair], 0, 0)
	if card {
		add("body", masks[d.Outfit], x, y)
		add("shape", mounted[72+d.Shape], 0, 0)
		add("gender", snowMask("gender")[d.Gender], x, y)
		add("face", mounted[77+d.Face], 0, 0)
		add("prop", mounted[82+d.Prop], 0, 0)
	} else {
		add("body", masks[d.Outfit], 0, 0)
	}
	add("fringe", mounted[48+d.Hair], 0, 0)
	socket := cfg.Jewels[d.Jewel]
	ear := d.Race
	near := cfg.Priority["near"]
	if socket.Kind == "cap" {
		ear += 12
		near = cfg.UnderCap
		// Closed crowns and low umbrellas leave no room for protruding ears.
		if (d.Race == 1 || d.Race == 2 || d.Race == 5) && (pose == "撑伞" || slices.Contains(cfg.TuckUnder, d.Jewel)) {
			ear = 0
		}
	}
	add("far", mounted[ear], 0, 0)
	layers = append(layers, layer{near, 0, 0, mounted[ear+6], false}, layer{socket.Priority, 0, 0, mounted[24+d.Jewel], true})
	sort.SliceStable(layers, func(i, j int) bool { return layers[i].z < layers[j].z })
	accessory := ramp
	if d.Tint > 0 {
		alt := snowColors(dollSpec{Color: d.Tint - 1})
		for _, start := range []int{7, 13, 19, 31, 37} {
			copy(accessory[start:start+6], alt[1:7])
		}
	}
	for _, l := range layers {
		colors := &ramp
		if l.tint {
			colors = &accessory
		}
		for _, dot := range l.dots {
			v := dot.v
			if v.B == 0 && v.G == 0 && v.R > 0 && v.R < 55 {
				v = colors[v.R]
			}
			dst.SetRGBA(int(dot.x)+l.x, int(dot.y)+l.y, v)
		}
	}
	return dst
}

func snowCard(d dollSpec) []byte {
	sprite := snowSprite(d, "")
	if sprite == nil {
		return cottonCard(snowLegacy(d))
	}
	dst := image.NewRGBA(image.Rect(0, 0, 384, 512))
	for y := 0; y < 512; y++ {
		for x := 0; x < 384; x++ {
			sx := int(float64(x-192)/[3]float64{3, 2.8, 3.2}[d.Build] + 72)
			sy := y/3 + 22
			v := sprite.RGBAAt(sx, sy)
			dst.SetRGBA(x, y, v)
		}
	}
	var b bytes.Buffer
	if png.Encode(&b, dst) != nil {
		return nil
	}
	return b.Bytes()
}

func snowPair(p string) bool { return p == "碰拳" || p == "击掌" || p == "牵手" }
