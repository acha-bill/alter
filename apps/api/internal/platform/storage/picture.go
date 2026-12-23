package storage

import (
	"bytes"
	"encoding/binary"
)

// clean returns a JPEG, PNG or still WebP picture without anything but what is
// needed to draw it, and its real content type. Camera details, places, comments,
// previews and trailing bytes are left out. The type is empty for any other file.
func clean(b []byte) (picture []byte, contentType string) {
	switch {
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		if out := cleanJPEG(b); out != nil {
			return out, "image/jpeg"
		}
	case bytes.HasPrefix(b, []byte(pngStart)):
		if out := cleanPNG(b); out != nil {
			return out, "image/png"
		}
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		if out := cleanWebP(b); out != nil {
			return out, "image/webp"
		}
	}
	return nil, ""
}

// cleanJPEG keeps the segments that hold the picture, the JFIF and Adobe headers
// and the colour profile. It returns nil when the file is damaged.
func cleanJPEG(b []byte) []byte {
	out := []byte{0xff, 0xd8}
	scanned := false
	for i := 2; i+1 < len(b); {
		if b[i] != 0xff {
			return nil
		}
		m := b[i+1]
		if m == 0xff { // padding
			i++
			continue
		}
		if m == 0xd9 {
			if !scanned {
				return nil
			}
			return append(out, 0xff, 0xd9)
		}
		if i+4 > len(b) {
			return nil
		}
		end := i + 2 + int(binary.BigEndian.Uint16(b[i+2:]))
		if end < i+4 || end > len(b) || m < 0xc0 || m >= 0xd0 && m <= 0xd8 {
			return nil
		}
		body := b[i+4 : end]
		switch {
		case m == 0xe0 || m == 0xee, m == 0xe2 && bytes.HasPrefix(body, []byte("ICC_PROFILE\x00")), m < 0xe0:
			out = append(out, b[i:end]...)
		}
		i = end
		if m != 0xda {
			continue
		}
		// The compressed picture runs to the next marker that is not part of it.
		scanned = true
		for end = i; end+1 < len(b) && (b[end] != 0xff || b[end+1] == 0 || b[end+1] >= 0xd0 && b[end+1] <= 0xd7); end++ {
		}
		out = append(out, b[i:end]...)
		i = end
	}
	return nil
}

const pngStart = "\x89PNG\r\n\x1a\n"

var pngKeep = map[string]bool{"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, "tRNS": true, "gAMA": true, "cHRM": true, "sRGB": true, "iCCP": true, "sBIT": true}

func cleanPNG(b []byte) []byte {
	out := []byte(pngStart)
	drawn := false
	for i := len(pngStart); i+12 <= len(b); {
		size := int64(binary.BigEndian.Uint32(b[i:]))
		if size > int64(len(b)-i-12) {
			return nil
		}
		end := i + 12 + int(size)
		name := string(b[i+4 : i+8])
		if (name == "IHDR") != (i == len(pngStart)) {
			return nil
		}
		drawn = drawn || name == "IDAT"
		if pngKeep[name] {
			out = append(out, b[i:end]...)
		}
		if name == "IEND" {
			if !drawn {
				return nil
			}
			return out
		}
		i = end
	}
	return nil
}

func cleanWebP(b []byte) []byte {
	out := append([]byte(nil), b[:12]...)
	drawn := false
	for i := 12; i+8 <= len(b); {
		size := int64(binary.LittleEndian.Uint32(b[i+4:]))
		if size > int64(len(b)-i-8) {
			return nil
		}
		end := i + 8 + int(size)
		name := string(b[i : i+4])
		switch name {
		case "VP8 ", "VP8L", "VP8X", "ALPH", "ICCP":
			at := len(out)
			out = append(out, b[i:end]...)
			if size%2 == 1 {
				out = append(out, 0)
			}
			if name == "VP8X" {
				if size < 10 {
					return nil
				}
				out[at+8] &^= 0x08 | 0x04 | 0x02 // no camera details, XMP or animation
			}
			drawn = drawn || name == "VP8 " || name == "VP8L"
		}
		i = end + int(size%2)
	}
	if !drawn {
		return nil
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out
}
