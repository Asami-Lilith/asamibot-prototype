package media

import (
	"encoding/binary"
	"strings"
)

// ImageMeta is the minimal type information the media code needs. Width and
// Height are zero when the header is too short or uses an unsupported variant.
type ImageMeta struct {
	Ext         string
	ContentType string
	Width       int
	Height      int
}

// ImageContentType maps a supported extension to its MIME type.
func ImageContentType(ext string) string { return mimeForExt(ext) }

// SniffImage identifies an image from its magic bytes and returns "jpg",
// "png", "gif", "webp" or "bmp"; an unknown buffer returns "".
func SniffImage(data []byte) string {
	if len(data) < 2 {
		return ""
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "jpg"
	}
	if len(data) >= 8 &&
		data[0] == 0x89 && data[1] == 0x50 && data[2] == 0x4e && data[3] == 0x47 &&
		data[4] == 0x0d && data[5] == 0x0a && data[6] == 0x1a && data[7] == 0x0a {
		return "png"
	}
	if len(data) >= 4 && string(data[:4]) == "GIF8" {
		return "gif"
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "webp"
	}
	if data[0] == 'B' && data[1] == 'M' {
		return "bmp"
	}
	return ""
}

// DetectImage sniffs the type and reads dimensions from the image header. It
// never decodes the full image and never trusts the declared MIME type.
func DetectImage(data []byte) (ImageMeta, bool) {
	ext := SniffImage(data)
	if ext == "" {
		return ImageMeta{}, false
	}
	w, h := sniffImageDimensions(data, ext)
	return ImageMeta{Ext: ext, ContentType: mimeForExt(ext), Width: w, Height: h}, true
}

// SniffSize returns pixel dimensions for a supported image header.
func SniffSize(data []byte) (width, height int, ok bool) {
	ext := SniffImage(data)
	if ext == "" {
		return 0, 0, false
	}
	w, h := sniffImageDimensions(data, ext)
	if w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}

func sniffImageDimensions(data []byte, ext string) (int, int) {
	switch ext {
	case "png":
		if len(data) < 24 {
			return 0, 0
		}
		return int(binary.BigEndian.Uint32(data[16:20])), int(binary.BigEndian.Uint32(data[20:24]))
	case "gif":
		if len(data) < 10 {
			return 0, 0
		}
		return int(binary.LittleEndian.Uint16(data[6:8])), int(binary.LittleEndian.Uint16(data[8:10]))
	case "webp":
		return webpDimensions(data)
	case "jpg":
		return jpegDimensions(data)
	case "bmp":
		if len(data) < 26 {
			return 0, 0
		}
		w := int(int32(binary.LittleEndian.Uint32(data[18:22])))
		h := int(int32(binary.LittleEndian.Uint32(data[22:26])))
		if h < 0 {
			h = -h
		}
		return w, h
	}
	return 0, 0
}

func webpDimensions(data []byte) (int, int) {
	if len(data) < 16 {
		return 0, 0
	}
	chunk := string(data[12:16])
	switch chunk {
	case "VP8X":
		if len(data) < 30 {
			return 0, 0
		}
		w := 1 + int(uint32(data[24])|uint32(data[25])<<8|uint32(data[26])<<16)
		h := 1 + int(uint32(data[27])|uint32(data[28])<<8|uint32(data[29])<<16)
		return w, h
	case "VP8 ":
		if len(data) < 30 {
			return 0, 0
		}
		return int(binary.LittleEndian.Uint16(data[26:28]) & 0x3fff),
			int(binary.LittleEndian.Uint16(data[28:30]) & 0x3fff)
	case "VP8L":
		if len(data) < 25 || data[20] != 0x2f {
			return 0, 0
		}
		bits := binary.LittleEndian.Uint32(data[21:25])
		return int(bits&0x3fff) + 1, int((bits>>14)&0x3fff) + 1
	}
	return 0, 0
}

func jpegDimensions(data []byte) (int, int) {
	offset := 2
	for offset+1 < len(data) {
		if data[offset] != 0xff {
			offset++
			continue
		}
		for offset < len(data) && data[offset] == 0xff {
			offset++
		}
		if offset >= len(data) {
			break
		}
		marker := data[offset]
		offset++
		if marker == 0xd8 || marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			continue
		}
		if marker == 0xd9 || marker == 0xda {
			break
		}
		if offset+2 > len(data) {
			break
		}
		length := int(binary.BigEndian.Uint16(data[offset : offset+2]))
		if length < 2 || offset+length > len(data) {
			break
		}
		if marker >= 0xc0 && marker <= 0xc3 {
			if offset+7 > len(data) {
				return 0, 0
			}
			h := int(binary.BigEndian.Uint16(data[offset+3 : offset+5]))
			w := int(binary.BigEndian.Uint16(data[offset+5 : offset+7]))
			return w, h
		}
		offset += length
	}
	return 0, 0
}

// IsSupportedImageExt reports whether ext is an image extension supported by
// the media package. A leading dot and case are ignored.
func IsSupportedImageExt(ext string) bool {
	return supportedExt(strings.TrimPrefix(ext, "."))
}
