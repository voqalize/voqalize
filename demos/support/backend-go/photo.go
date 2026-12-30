package support

import (
	"errors"
	"strings"
)

var (
	errNoImage   = errors.New("no image data")
	errNotBase64 = errors.New("the image is not base64")
)

// readPhoto takes a data: URL apart: "data:image/png;base64,iVBOR…". Of another text it
// reads what follows the first comma, as a JPEG.
func readPhoto(dataURL string) (image []byte, mimeType string, err error) {
	header, encoded, _ := strings.Cut(dataURL, ",")
	if encoded == "" {
		return nil, "", errNoImage
	}
	mimeType = "image/jpeg"
	if rest, ok := strings.CutPrefix(header, "data:"); ok {
		if named, _, ok := strings.Cut(rest, ";"); ok && named != "" {
			mimeType = named
		}
	}
	image, err = lenientBase64(encoded)
	return image, mimeType, err
}

// lenientBase64 is Python's base64.b64decode(s), which the page's photos have always been
// read with. It passes over every ASCII character that is not in the alphabet, so "????" is
// an empty image and the - and _ of URLs are dropped; it stops at the padding that ends a
// group; and it refuses a group left unfinished, and any text beyond ASCII. No decoder of
// encoding/base64 does the same.
func lenientBase64(s string) ([]byte, error) {
	out := make([]byte, 0, len(s)/4*3+3)
	var group uint32 // the bits of the group under way
	digits, pads := 0, 0
	done := false
	for i := range len(s) {
		c := s[i]
		if c >= 0x80 {
			return nil, errNotBase64 // also after the end
		}
		if done {
			continue
		}
		if c == '=' {
			if digits >= 2 {
				pads++
				done = digits+pads >= 4
			}
			continue
		}
		v, ok := base64Digit(c)
		if !ok {
			continue
		}
		pads = 0
		group = group<<6 | uint32(v)
		if digits++; digits == 4 {
			out = append(out, byte(group>>16), byte(group>>8), byte(group))
			group, digits = 0, 0
		}
	}
	if digits != 0 && !done {
		return nil, errNotBase64
	}
	switch digits {
	case 2:
		out = append(out, byte(group>>4))
	case 3:
		out = append(out, byte(group>>10), byte(group>>2))
	}
	return out, nil
}

func base64Digit(c byte) (byte, bool) {
	switch {
	case 'A' <= c && c <= 'Z':
		return c - 'A', true
	case 'a' <= c && c <= 'z':
		return c - 'a' + 26, true
	case '0' <= c && c <= '9':
		return c - '0' + 52, true
	case c == '+':
		return 62, true
	case c == '/':
		return 63, true
	}
	return 0, false
}
