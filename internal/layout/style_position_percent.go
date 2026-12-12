package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// insetPercent is a bare percentage given to top, right, bottom or left.
// The cascade cannot resolve it because the base is the containing block,
// which only layout knows. The plain offset fields keep the viewport guess so
// consumers that never see a containing block (sticky, pseudo-elements) still
// get a number.
type insetPercent struct {
	Value float64 // percent number, 10 for 10%
	Set   bool
}

type insetSide int

const (
	insetTop insetSide = iota
	insetRight
	insetBottom
	insetLeft
)

// insetSlot returns the offset, auto flag and percent slot of one side.
func (s *ResolvedStyle) insetSlot(side insetSide) (*float64, *bool, *insetPercent) {
	switch side {
	case insetTop:
		return &s.Top, &s.TopAuto, &s.TopPct
	case insetRight:
		return &s.Right, &s.RightAuto, &s.RightPct
	case insetBottom:
		return &s.Bottom, &s.BottomAuto, &s.BottomPct
	case insetLeft:
	}

	return &s.Left, &s.LeftAuto, &s.LeftPct
}

// setInset stores one inset value. A bare percentage is also remembered as a
// percentage for layout; any other value clears an earlier percentage, so the
// last declaration wins.
func (s *ResolvedStyle) setInset(side insetSide, value string, fsize, viewport float64) {
	offset, auto, pct := s.insetSlot(side)

	*offset, *auto = marginLenAuto(value, fsize, viewport)
	*pct = insetPercent{Value: 0, Set: false}

	if number, ok := barePercent(value); ok && !*auto {
		*pct = insetPercent{Value: number, Set: true}
	}
}

// barePercent parses "10%" or "-2.5%". calc() and other expressions that
// contain a percentage are not bare and keep the viewport guess.
func barePercent(value string) (float64, bool) {
	number, unit, parsed := css.ParseLength(strings.TrimSpace(value))

	return number, parsed && unit == "%"
}

// resolveInsetPercents turns percentage insets into point offsets against a
// containing block of cbW by cbH (already scaled, like box coordinates). The
// left and right offsets use the width, top and bottom use the height. A
// vertical percentage with no known height (cbH <= 0) resolves to auto, as
// CSS does for a relative box whose containing block height is indefinite.
func (e *engine) resolveInsetPercents(sty ResolvedStyle, cbW, cbH float64) ResolvedStyle {
	if e.scale <= 0 {
		return sty
	}

	for _, side := range []insetSide{insetTop, insetRight, insetBottom, insetLeft} {
		offset, auto, pct := sty.insetSlot(side)
		if !pct.Set {
			continue
		}

		base := cbW
		if side == insetTop || side == insetBottom {
			base = cbH
		}

		if base <= 0 && (side == insetTop || side == insetBottom) {
			*offset, *auto = 0, true

			continue
		}

		*offset, *auto = pct.Value*base/oneHundred/e.scale, false
	}

	return sty
}

// outOfFlowCBHeight is the height of the padding box an absolute box resolves
// against, or 0 when it is not known yet. Fixed boxes use the page height.
// Otherwise the order is: the height measured when the parent is the
// containing block, a specified height of the containing block ancestor, and
// the page height when no positioned ancestor exists (initial containing
// block).
func (e *engine) outOfFlowCBHeight(node *html.Node, viewportFixed bool) float64 {
	if viewportFixed {
		return e.opts.Height
	}

	if height := e.absCBHeights[node]; height > 0 {
		return height
	}

	if n := len(e.absFrames); n > 0 {
		return e.absFrames[n-1].height
	}

	return e.opts.Height
}

// specifiedPaddingBoxHeight is the padding box height of a box whose height
// is a plain length, or 0 when the height is auto or a percentage. Content
// that overflows a specified height is not counted here.
func (e *engine) specifiedPaddingBoxHeight(sty ResolvedStyle) float64 {
	if sty.Height < 0 {
		return 0
	}

	height := e.scalePt(sty.Height)
	if sty.BoxSizing == borderBox {
		height -= e.scalePt(borderLayoutWidth(&sty, sty.BorderTop) + borderLayoutWidth(&sty, sty.BorderBottom))
	} else {
		height += e.scalePt(sty.PaddingTop + sty.PaddingBottom)
	}

	return max(height, 0)
}

// resolveOutOfFlowInsets prepares the style of an absolute or fixed box for
// placement: percentage insets become points against the containing block,
// then an auto height between two definite vertical offsets is stretched.
func (e *engine) resolveOutOfFlowInsets(
	node *html.Node, sty ResolvedStyle, cbW float64, viewportFixed bool,
) ResolvedStyle {
	cbH := e.outOfFlowCBHeight(node, viewportFixed)

	return e.stretchAbsHeight(node, e.resolveInsetPercents(sty, cbW, cbH), cbH)
}
