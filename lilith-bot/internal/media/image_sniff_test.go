package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"testing"
)

func TestDetectImageMagicAndDimensions(t *testing.T) {
	pngData := testPNG(t, 13, 17, 1)
	if meta, ok := DetectImage(pngData); !ok || meta.Ext != "png" || meta.Width != 13 || meta.Height != 17 {
		t.Fatalf("png detect = %+v, %v", meta, ok)
	}

	img := image.NewRGBA(image.Rect(0, 0, 9, 11))
	for y := 0; y < 11; y++ {
		for x := 0; x < 9; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 20), G: uint8(y * 20), B: 80, A: 255})
		}
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, img, nil); err != nil {
		t.Fatal(err)
	}
	if meta, ok := DetectImage(jpg.Bytes()); !ok || meta.Ext != "jpg" || meta.Width != 9 || meta.Height != 11 {
		t.Fatalf("jpeg detect = %+v, %v", meta, ok)
	}

	gifImg := image.NewPaletted(image.Rect(0, 0, 4, 6), color.Palette{color.Black, color.White})
	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, gifImg, nil); err != nil {
		t.Fatal(err)
	}
	if meta, ok := DetectImage(gifBuf.Bytes()); !ok || meta.Ext != "gif" || meta.Width != 4 || meta.Height != 6 {
		t.Fatalf("gif detect = %+v, %v", meta, ok)
	}

	webp := make([]byte, 30)
	copy(webp[0:4], "RIFF")
	copy(webp[8:12], "WEBP")
	copy(webp[12:16], "VP8X")
	webp[24], webp[25], webp[26] = byte((320-1)&0xff), byte(((320-1)>>8)&0xff), byte(((320-1)>>16)&0xff)
	webp[27], webp[28], webp[29] = byte((240-1)&0xff), byte(((240-1)>>8)&0xff), byte(((240-1)>>16)&0xff)
	if meta, ok := DetectImage(webp); !ok || meta.Ext != "webp" || meta.Width != 320 || meta.Height != 240 {
		t.Fatalf("webp detect = %+v, %v", meta, ok)
	}

	// VP8L: bits carry width-1 (14 bits) and height-1 (14 bits) after 0x2f.
	vp8l := make([]byte, 25)
	copy(vp8l[0:4], "RIFF")
	copy(vp8l[8:12], "WEBP")
	copy(vp8l[12:16], "VP8L")
	vp8l[20] = 0x2f
	bits := uint32(5-1) | uint32(7-1)<<14
	binary.LittleEndian.PutUint32(vp8l[21:25], bits)
	if meta, ok := DetectImage(vp8l); !ok || meta.Width != 5 || meta.Height != 7 {
		t.Fatalf("vp8l detect = %+v, %v", meta, ok)
	}

	bmp := make([]byte, 26)
	copy(bmp[0:2], "BM")
	binary.LittleEndian.PutUint32(bmp[18:22], 12)
	binary.LittleEndian.PutUint32(bmp[22:26], 21)
	if meta, ok := DetectImage(bmp); !ok || meta.Ext != "bmp" || meta.Width != 12 || meta.Height != 21 {
		t.Fatalf("bmp detect = %+v, %v", meta, ok)
	}

	if _, ok := DetectImage([]byte("<html>not an image</html>")); ok {
		t.Fatal("HTML was detected as an image")
	}
}
