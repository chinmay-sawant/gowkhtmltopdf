package pdf

import (
	"strings"
	"unicode/utf8"
)

// PDFDocEncoding (ISO 32000-1, table D.2) is the single-byte encoding of
// document strings: titles, outlines and annotation text. It is neither
// WinAnsi nor Latin-1, so these runs list the characters at the codes where
// they differ, in code order.
const (
	pdfDocAccents    = "˘ˇˆ˙˝˛˚˜"
	pdfDocAccentBase = 0x18
	pdfDocHigh       = "•†‡…—–ƒ⁄‹›−‰„“”‘’‚™ﬁﬂŁŒŠŸŽıłœšž"
	pdfDocHighBase   = 0x80
	pdfDocEuro       = 0xA0
)

// pdfDocEncodingFold maps a character above U+00FF to its PDFDocEncoding
// byte, falling back to the WinAnsi punctuation folds.
func pdfDocEncodingFold(rVal rune) rune {
	if rVal == '€' {
		return pdfDocEuro
	}

	if at := strings.IndexRune(pdfDocHigh, rVal); at >= 0 {
		return pdfDocHighBase + rune(utf8.RuneCountInString(pdfDocHigh[:at]))
	}

	if at := strings.IndexRune(pdfDocAccents, rVal); at >= 0 {
		return pdfDocAccentBase + rune(utf8.RuneCountInString(pdfDocAccents[:at]))
	}

	return winAnsiFold(rVal)
}

// pdfDocDiffers reports a Latin-1 code point whose own byte reads back as
// another character, or as none, in PDFDocEncoding.
func pdfDocDiffers(rVal rune) bool {
	const (
		del        = 0x7F
		noBreak    = 0xA0
		softHyphen = 0xAD
	)

	return rVal >= pdfDocAccentBase && rVal < ' ' ||
		rVal >= del && rVal <= noBreak || rVal == softHyphen
}

// pdfDocLatin1 replaces those code points for documents that predate the
// Unicode text strings.
func pdfDocLatin1(text string) string {
	return strings.Map(func(rVal rune) rune {
		switch {
		case !pdfDocDiffers(rVal):
			return rVal
		case rVal == '\u00A0' || rVal < ' ':
			return ' '
		case rVal == '\u00AD':
			return '-'
		default:
			return '?'
		}
	}, text)
}
