package adapter

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Text describes how a text file was stored so it can be written back the same way.
type Text struct {
	Encoding string // utf8, utf8-bom, utf16le-bom
	CRLF     bool
	FinalNL  bool
}

var (
	bomUTF8    = []byte{0xEF, 0xBB, 0xBF}
	bomUTF16LE = []byte{0xFF, 0xFE}
)

// Decode detects BOM and line endings and returns LF-normalised text.
func Decode(b []byte) (string, Text, error) {
	var t Text
	var s string
	switch {
	case bytes.HasPrefix(b, bomUTF8):
		t.Encoding, s = "utf8-bom", string(b[3:])
	case bytes.HasPrefix(b, bomUTF16LE):
		t.Encoding = "utf16le-bom"
		body := b[2:]
		if len(body)%2 != 0 {
			return "", t, fmt.Errorf("invalid UTF-16LE length")
		}
		u := make([]uint16, len(body)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(body[2*i:])
		}
		s = string(utf16.Decode(u))
	default:
		t.Encoding, s = "utf8", string(b)
	}
	if t.Encoding != "utf16le-bom" && !utf8.ValidString(s) {
		return "", t, fmt.Errorf("file is not valid UTF-8 (use format opaque)")
	}
	t.CRLF = strings.Contains(s, "\r\n")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	t.FinalNL = strings.HasSuffix(s, "\n")
	return s, t, nil
}

// Encode writes LF text back using t's encoding and line endings.
func Encode(s string, t Text) []byte {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if t.CRLF {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	switch t.Encoding {
	case "utf8-bom":
		return append(append([]byte{}, bomUTF8...), s...)
	case "utf16le-bom":
		u := utf16.Encode([]rune(s))
		out := make([]byte, 2+2*len(u))
		copy(out, bomUTF16LE)
		for i, c := range u {
			binary.LittleEndian.PutUint16(out[2+2*i:], c)
		}
		return out
	}
	return []byte(s)
}
