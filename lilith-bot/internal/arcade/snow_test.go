package arcade

import (
	"bytes"
	"image/png"
	"testing"
)

func TestSnowPhoto(t *testing.T) {
	for _, p := range []string{"坐姿", "回眸 镜像", "背影", "抱熊", "撑伞", "抱膝", "碰拳 " + dollEncode(dollSpec{Hair: 1, Shape: 3})} {
		r := doll(Input{Command: "捏人", Args: "拍照 " + p})
		a, e := png.Decode(bytes.NewReader(r.PNG))
		if e != nil || a.Bounds().Dy() != 600 {
			t.Fatal(p, e)
		}
	}
	for _, p := range []string{"碰拳", "碰拳 abc", "../回眸", "回眸 xxx", "背影 镜像 多余"} {
		if len(snowPhoto(dollSpec{}, p).PNG) != 0 {
			t.Fatal(p)
		}
	}
}
