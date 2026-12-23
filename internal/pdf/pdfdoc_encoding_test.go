package pdf

import (
	"strings"
	"testing"
)

// Bytes from ISO 32000-1 table D.2: they differ from WinAnsi and Latin-1.
func TestTextStringUsesPDFDocEncodingBytes(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]byte{
		"•": 0x80, "†": 0x81, "‡": 0x82, "…": 0x83, "—": 0x84, "–": 0x85,
		"ƒ": 0x86, "⁄": 0x87, "‹": 0x88, "›": 0x89, "−": 0x8A, "‰": 0x8B,
		"„": 0x8C, "“": 0x8D, "”": 0x8E, "‘": 0x8F, "’": 0x90, "‚": 0x91,
		"™": 0x92, "ﬁ": 0x93, "ﬂ": 0x94, "Ł": 0x95, "Œ": 0x96, "Š": 0x97,
		"Ÿ": 0x98, "Ž": 0x99, "ı": 0x9A, "ł": 0x9B, "œ": 0x9C, "š": 0x9D,
		"ž": 0x9E, "€": 0xA0, "˘": 0x18, "˜": 0x1F,
		// Latin-1 code points whose byte means something else or nothing.
		"\u00a0": ' ', "\u00ad": '-', "\u0085": '?',
	} {
		expected := "(" + string(appendPDFLiteralByte(nil, want)) + ")"
		if got := encodeTextString(text, PDF14); got != expected {
			t.Errorf("encodeTextString(%+q) = %q, want %q", text, got, expected)
		}
	}
}

// From PDF 1.7 a byte PDFDocEncoding cannot express is written as Unicode.
func TestTextStringKeepsNoBreakSpaceAsUnicode(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"a\u00a0b", "a\u00adb"} {
		if got := encodeTextString(text, PDF17); !strings.HasPrefix(got, "<FEFF") {
			t.Errorf("encodeTextString(%+q) = %q, want UTF-16", text, got)
		}
	}
}
