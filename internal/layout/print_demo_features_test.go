package layout

import (
	"fmt"
	"testing"
)

func countOps(res *Result, kind OpKind) int {
	n := 0

	for _, op := range res.Ops {
		if op.Kind == kind {
			n++
		}
	}

	return n
}

// TestTextEmphasisSkipNoneMarksSpaces proves text-emphasis-skip:none draws a
// mark over a space while the default (spaces skipped) does not.
func TestTextEmphasisSkipNoneMarksSpaces(t *testing.T) {
	t.Parallel()

	const tpl = `<html><body><p style="margin:0;font-size:12pt;text-emphasis-style:filled circle;` +
		`text-emphasis-skip:%s">ab cd</p></body></html>`

	skipSpaces := countOps(layoutHTML(t, fmt.Sprintf(tpl, "spaces")), OpFillRect)
	skipNone := countOps(layoutHTML(t, fmt.Sprintf(tpl, "none")), OpFillRect)

	if skipNone != skipSpaces+1 {
		t.Fatalf("skip none dots = %d, skip spaces dots = %d, want exactly one more", skipNone, skipSpaces)
	}
}

// textRunXs returns the X of every OpText op, in paint order.
func textRunXs(res *Result) []float64 {
	var xs []float64

	for _, op := range res.Ops {
		if op.Kind == OpText {
			xs = append(xs, op.X)
		}
	}

	return xs
}

func lastTextEnd(res *Result) float64 {
	end := 0.0

	for _, op := range res.Ops {
		if op.Kind == OpText && op.X+op.W > end {
			end = op.X + op.W
		}
	}

	return end
}

// TestTextSpacingTrimAdjacentBrackets proves text-spacing: normal and
// text-spacing-trim: normal pull adjacent fullwidth brackets together,
// while none and space-all keep every blank half.
func TestTextSpacingTrimAdjacentBrackets(t *testing.T) {
	t.Parallel()

	const tpl = `<html><body><p style="margin:0;font-size:20pt;white-space:nowrap;%s">` +
		"「中」「文」</p></body></html>"

	none := layoutHTML(t, fmt.Sprintf(tpl, "text-spacing:none"))
	normal := layoutHTML(t, fmt.Sprintf(tpl, "text-spacing:normal"))
	spaceAll := layoutHTML(t, fmt.Sprintf(tpl, "text-spacing-trim:space-all"))
	trimNormal := layoutHTML(t, fmt.Sprintf(tpl, "text-spacing-trim:normal"))

	if len(textRunXs(normal)) <= len(textRunXs(none)) {
		t.Fatalf("normal should split runs at trims: %d vs %d", len(textRunXs(normal)), len(textRunXs(none)))
	}

	// two trims of half an em (10pt in px-scaled units) shorten the line.
	if got, base := lastTextEnd(normal), lastTextEnd(none); base-got < 10 {
		t.Fatalf("text-spacing:normal end %.2f not left of none end %.2f by two half-ems", got, base)
	}

	if got, base := lastTextEnd(trimNormal), lastTextEnd(spaceAll); base-got < 10 {
		t.Fatalf("trim normal end %.2f not left of space-all end %.2f", got, base)
	}
}

// firstLineText joins the OpText ops that share the first op's baseline.
func firstLineText(res *Result) string {
	var line string

	firstY := -1.0

	for _, op := range res.Ops {
		if op.Kind != OpText {
			continue
		}

		if firstY < 0 {
			firstY = op.Y
		}

		if op.Y == firstY {
			line += op.Text
		}
	}

	return line
}

// TestWordBreakBreakAllFillsLineBeforeLongWord documents the visible
// difference between break-all and normal: break-all splits the long word to
// fill the first line, normal wraps the word whole to the next line (and only
// emergency-splits it when it is wider than a full line).
func TestWordBreakBreakAllFillsLineBeforeLongWord(t *testing.T) {
	t.Parallel()

	const tpl = `<html><body><div style="width:92px;font-size:9pt;word-break:%s">` +
		`aa bbbbbbbbbbbbbb cc</div></body></html>`

	all := firstLineText(layoutHTML(t, fmt.Sprintf(tpl, "break-all")))
	normal := firstLineText(layoutHTML(t, fmt.Sprintf(tpl, "normal")))

	if len(all) <= len(normal) || normal != "aa " && normal != "aa" {
		t.Fatalf("break-all first line %q should run into the long word, normal first line %q should not", all, normal)
	}
}

// TestTextFitGrowEnlargesText proves text-fit: grow scales text up while the
// non-spec keyword fill is ignored.
func TestTextFitGrowEnlargesText(t *testing.T) {
	t.Parallel()

	const tpl = `<html><body><div style="width:300px;font-size:11pt;text-align:center;text-fit:%s">` +
		`Stretch to fill</div></body></html>`

	sizeOf := func(res *Result) float64 {
		for _, op := range res.Ops {
			if op.Kind == OpText {
				return op.Size
			}
		}

		return 0
	}

	grow := sizeOf(layoutHTML(t, fmt.Sprintf(tpl, "grow")))
	fill := sizeOf(layoutHTML(t, fmt.Sprintf(tpl, "fill")))

	if grow <= fill {
		t.Fatalf("text-fit grow size %.2f should exceed the unscaled size %.2f", grow, fill)
	}
}
