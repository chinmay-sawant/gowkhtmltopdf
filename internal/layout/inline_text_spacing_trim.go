package layout

// text-spacing-trim between adjacent fullwidth punctuation (CSS Text 4
// section 8.1). The engine default is space-all (nothing trimmed); the
// keywords below turn on the adjacent-pair trim. A trim shows up as a
// negative gap between two runes, which textAutospaceGap folds into every
// width measure, and splitTextRuns cuts the painted run at the same points
// so the glyphs after the cut really move left.

// spacingTrimHalfEm is the blank half of a fullwidth punctuation cell.
const spacingTrimHalfEm = 0.5
const faceRunInitialCapacity = 2

const (
	spacingTrimSpaceFirst = "space-first"
	spacingTrimAuto       = "trim-auto"
)

// spacingTrimAdjacent reports whether the style asks for adjacent-pair trim.
func spacingTrimAdjacent(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	switch style.TextSpacingTrim {
	case contentNormal, spacingTrimSpaceFirst, textBoxTrimStartKeyword, textBoxTrimBothKeyword,
		spaceOrTrimKeyword, trimAllKeyword, spacingTrimAuto:
		return true
	default:
		return false
	}
}

func isFullwidthStopPunct(r rune) bool {
	switch r {
	case '、', '。', '，', '．':
		return true
	default:
		return false
	}
}

// spacingTrimGap returns the (zero or negative) advance change between prev
// and cur. A closing bracket or stop loses its blank right half before
// another bracket or stop; an opening bracket loses its blank left half
// after another opening bracket.
func spacingTrimGap(style *ResolvedStyle, prev, cur rune, emSize float64) float64 {
	if prev == 0 || cur == 0 || !spacingTrimAdjacent(style) {
		return 0
	}

	if trimsFullwidthPair(prev, cur) {
		return -emSize * spacingTrimHalfEm
	}

	return 0
}

func trimsFullwidthPair(prev, cur rune) bool {
	nextPunct := isFullwidthOpenPunct(cur) || isFullwidthClosePunct(cur) || isFullwidthStopPunct(cur)
	trimPrevious := (isFullwidthClosePunct(prev) || isFullwidthStopPunct(prev)) && nextPunct
	trimOpenPair := isFullwidthOpenPunct(prev) && isFullwidthOpenPunct(cur)

	return trimPrevious || trimOpenPair
}

// splitTextRuns is splitTextByFace plus the cuts needed to paint
// text-spacing-trim: each run is split before every rune whose gap is a trim.
func (e *engine) splitTextRuns(text string, sty *ResolvedStyle) []faceRun {
	runs := e.splitTextByFace(text, sty)
	if !spacingTrimAdjacent(sty) {
		return runs
	}

	out := make([]faceRun, 0, len(runs))
	for _, run := range runs {
		out = append(out, e.splitRunAtTrim(run, sty)...)
	}

	return out
}

func (e *engine) splitRunAtTrim(run faceRun, sty *ResolvedStyle) []faceRun {
	if run.face == nil {
		return []faceRun{run}
	}

	size := sty.FontSize * e.scale
	pieces := make([]faceRun, 0, faceRunInitialCapacity)
	start := 0
	acc := 0.0

	var prev rune

	for idx, runic := range run.text {
		gap := spacingTrimGap(sty, prev, runic, size)
		if gap < 0 && idx > start {
			pieces = append(pieces, faceRun{text: run.text[start:idx], face: run.face, w: acc + gap})
			start = idx
			acc = 0
		}

		acc += run.face.AdvanceInPoints(runic, size) + sty.LetterSpacing*e.scale
		if runic == ' ' {
			acc += sty.WordSpacing * e.scale
		}

		prev = runic
	}

	if len(pieces) == 0 {
		return []faceRun{run}
	}

	pieces = append(pieces, faceRun{text: run.text[start:], face: run.face, w: acc})

	// Keep the run total identical to the measured width (shaping, kerning).
	sum := 0.0
	for _, piece := range pieces {
		sum += piece.w
	}

	pieces[len(pieces)-1].w += run.w - sum

	return pieces
}
