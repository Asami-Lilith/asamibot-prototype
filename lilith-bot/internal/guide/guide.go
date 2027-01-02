// Package guide lays out chat help as one mobile-width PNG.
package guide

import (
	"bytes"
	_ "embed"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"
)

//go:embed medium.ttf
var data []byte
var parsed = sync.OnceValue(func() *opentype.Font { f, _ := opentype.Parse(data); return f })

// Serialize large canvases and retain only the last public help sheet.
var lock sync.Mutex
var last struct {
	source string
	theme  Theme
	png    []byte
}

type Theme struct {
	Width, Margin, Indent, Title, Body, Gap int
	Ink, Paper, Accent, Highlight, Muted    color.RGBA
}

func rgb(n uint32) color.RGBA { return color.RGBA{byte(n >> 16), byte(n >> 8), byte(n), 255} }

var Default = Theme{900, 48, 24, 48, 30, 17, rgb(0x292942), rgb(0xfffbf6), rgb(0x006a68), rgb(0xa43c58), rgb(0x645e72)}

func Render(source string, t Theme) []byte {
	if len(source) > 8192 || t.Width < 480 || t.Width > 1200 || t.Title < 20 || t.Title > 80 || t.Body < 18 || t.Body > 48 || t.Margin < 0 || t.Margin > 100 || t.Indent < 0 || t.Indent > 80 || t.Gap < 0 || t.Gap > 48 {
		return nil
	}
	lock.Lock()
	defer lock.Unlock()
	if last.source == source && last.theme == t {
		return last.png
	}
	f := parsed()
	if f == nil {
		return nil
	}
	face := func(size int) font.Face {
		v, _ := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
		return v
	}
	title, body, small := face(t.Title), face(t.Body), face(21)
	defer title.Close()
	defer body.Close()
	defer small.Close()
	type span struct {
		x, y int
		face font.Face
		ink  color.RGBA
		text string
	}
	var spans []span
	var rules []int
	margin := t.Margin
	y := 52
	spans = append(spans, span{margin, y, small, t.Accent, "ASAMI    /    游戏手册"})
	sourceClean := strings.NewReplacer("**", "", "`", "", "\r", "").Replace(source)
	sourceClean = strings.TrimSpace(sourceClean)
	if strings.HasPrefix(sourceClean, "【") {
		if h, rest, ok := strings.Cut(sourceClean, "】"); ok {
			sourceClean = h + "】\n" + strings.TrimSpace(rest)
		}
	}
	lines := strings.Split(sourceClean, "\n")
	heading := strings.Trim(lines[0], "【】 ")
	if sourceClean == "" {
		return nil
	}
	if len(lines) < 2 || font.MeasureString(title, heading).Ceil() > t.Width-2*margin {
		heading = "玩法说明"
		lines = append([]string{heading}, lines...)
	}
	y += t.Title + 20
	if font.MeasureString(title, heading).Ceil() > t.Width-2*margin {
		return nil
	}
	spans = append(spans, span{margin, y, title, t.Ink, heading})
	y += 24
	for _, raw := range lines[1:] {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		rules = append(rules, y)
		y += t.Body + t.Gap
		label, value, ok := strings.Cut(line, "：")
		if !ok || len([]rune(label)) > 17 {
			label, value, ok = strings.Cut(line, "｜")
		}
		if !ok || font.MeasureString(body, label).Ceil() > t.Width-2*margin-t.Indent {
			label = ""
			value = line
		}
		x := margin
		if label != "" {
			ink := t.Accent
			if strings.HasPrefix(label, "下一步") || label == "示例" || label == "用法" {
				ink = t.Highlight
			}
			spans = append(spans, span{x, y, body, ink, label})
			x += font.MeasureString(body, label).Ceil() + t.Indent
			if x > t.Width/2 || font.MeasureString(body, value).Ceil() > t.Width-x-margin {
				x = margin + t.Indent
				y += t.Body + 10
			}
		}
		ink := t.Ink
		if strings.HasPrefix(value, "#") || label == "示例" || label == "下一步" {
			ink = t.Highlight
		}
		// Keep numbered wardrobe options and short commands together.
		for i, word := range strings.Fields(value) {
			length := font.MeasureString(body, word).Ceil()
			if i > 0 {
				space := t.Body / 2
				if x+space+length > t.Width-margin && length <= t.Width-2*margin-t.Indent {
					x = margin + t.Indent
					y += t.Body + 11
				} else {
					x += space
				}
			}
			for _, r := range word {
				adv, ok := body.GlyphAdvance(r)
				if !ok {
					r = '·'
					adv, _ = body.GlyphAdvance(r)
				}
				if x+adv.Ceil() > t.Width-margin {
					x = margin + t.Indent
					y += t.Body + 11
				}
				if x == margin+t.Indent && r == ' ' {
					continue
				}
				spans = append(spans, span{x, y, body, ink, string(r)})
				x += adv.Ceil()
			}
		}
		y += t.Gap + 7
		if y > 3900 {
			return nil
		}
	}
	if len(rules) == 0 {
		return nil
	}
	im := image.NewRGBA(image.Rect(0, 0, t.Width, y+62))
	fill := func(r image.Rectangle, c color.RGBA) { draw.Draw(im, r, image.NewUniform(c), image.Point{}, draw.Src) }
	fill(im.Bounds(), t.Paper)
	fill(image.Rect(0, 0, t.Width, 9), t.Accent)
	for i, v := range rules {
		fill(image.Rect(margin, v, t.Width-margin, v+1), rgb(0xe7dfdb))
		if i == 0 {
			fill(image.Rect(margin, v, margin+72, v+4), t.Accent)
		}
	}
	spans = append(spans, span{margin, y + 32, small, t.Muted, "群聊先 @机器人    ·    指令以 / 或 # 开头"})
	for _, s := range spans {
		pen := font.Drawer{Dst: im, Src: image.NewUniform(s.ink), Face: s.face, Dot: fixed.P(s.x, s.y)}
		pen.DrawString(s.text)
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&buf, im) != nil {
		return nil
	}
	last.source = source
	last.theme = t
	last.png = buf.Bytes()
	return last.png
}
