package layout

import "testing"

// TestFirstLetterPseudoStylesTheFirstLetter checks that ::first-letter splits
// the first letter off with its own size and that text order is unchanged.
func TestFirstLetterPseudoStylesTheFirstLetter(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><p>Hello world</p></body></html>`,
		sheet(t, `body{margin:0;font-size:10pt} p::first-letter{font-size:30pt}`))

	if got := joinedPaintText(res); got != "Hello world" {
		t.Fatalf("text %q, want %q", got, "Hello world")
	}

	var letter, body float64

	for _, op := range res.Ops {
		if op.Kind != OpText {
			continue
		}

		if op.Text == "H" {
			letter = op.Size
		} else if body == 0 {
			body = op.Size
		}
	}

	if letter < 2.5*body || body == 0 {
		t.Fatalf("first letter size %.1f, body %.1f: want about 3x", letter, body)
	}
}

func TestFirstLetterCarriesLeadingQuote(t *testing.T) {
	t.Parallel()

	if got := firstLetterEnd(`"Quoted`); got != 2 {
		t.Fatalf("first-letter prefix of a quoted word is %d bytes, want 2", got)
	}

	if got := firstLetterEnd("  x"); got != 0 {
		t.Fatalf("leading space should not start a first letter, got %d", got)
	}
}

// TestInitialLetterWrapsTextBesideTheLetter checks that the default drop cap
// leaves room beside the letter instead of printing text underneath it.
func TestInitialLetterWrapsTextBesideTheLetter(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t,
		`<html><body><p>Drop caps span lines and the text must sit beside the big letter here.</p></body></html>`,
		sheet(t, `body{margin:0;font-size:10pt} p{width:200pt} p::first-letter{initial-letter:3;font-weight:bold}`))

	var letterRight, firstTextLeft float64

	for _, op := range res.Ops {
		if op.Kind != OpText {
			continue
		}

		if op.Text == "D" {
			letterRight = op.X + op.W
		} else if firstTextLeft == 0 {
			firstTextLeft = op.X
		}
	}

	if letterRight == 0 || firstTextLeft < letterRight-0.5 {
		t.Fatalf("text starts at %.1f, before the letter ends at %.1f", firstTextLeft, letterRight)
	}
}

func TestMaskBorderSourceAcceptsGradient(t *testing.T) {
	t.Parallel()

	if !validMaskBorderSourceValue("linear-gradient(90deg, #1f4b99, #f2b705)") {
		t.Fatal("gradient mask-border-source rejected")
	}

	if validMaskBorderSourceValue("not-an-image") {
		t.Fatal("garbage mask-border-source accepted")
	}
}

// TestMaskBorderGradientPaintsFrame checks that a gradient mask-border-source,
// rejected before, now paints: the ordinary border strokes plus a group
// soft mask composed from the gradient (mask_border_group.go), with no
// frame image pieces.
func TestMaskBorderGradientPaintsFrame(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><div style="width:80pt;height:30pt;border:6pt solid #1f4b99;`+
		`mask-border:linear-gradient(90deg,#000,#fff) 30"></div></body></html>`, sheet(t, `body{margin:0}`))

	images, strokes, masked := 0, 0, false

	for _, op := range res.Ops {
		if op.Kind == OpImage {
			images++
		}

		if op.Kind == OpStrokeRect || op.Kind == OpLine {
			strokes++
		}

		if group := op.Group(); group != nil && group.Mask != nil {
			masked = true
		}
	}

	if images != 0 {
		t.Errorf("gradient mask-border painted %d frame image pieces, want group mask only", images)
	}

	if strokes == 0 {
		t.Error("gradient mask-border painted no ordinary border strokes")
	}

	if !masked {
		t.Fatal("gradient mask-border attached no group soft mask")
	}
}
