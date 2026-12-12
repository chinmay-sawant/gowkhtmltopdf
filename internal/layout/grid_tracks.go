package layout

import (
	"math"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// resolveGridRows sizes the row tracks, returning the final row count and
// whether preferred-height growth should be locked (fixed template / auto-rows).
//
//nolint:cyclop,gocognit,funlen // row sizing has separate definite, auto, and padding branches
func resolveGridRows(
	eng *engine,
	sty ResolvedStyle,
	kids []*html.Node,
	numRows int,
	contentH, rowGap float64,
	definiteRows bool,
) ([]float64, int, bool) {
	var rows []float64

	lockRows := false

	if definiteRows {
		rowDefs := parseGridTrackDefs(sty.GridTemplateRows)
		// Pad/truncate defs to placed row count when template is shorter.
		for len(rowDefs) < numRows {
			rowDefs = append(rowDefs, gridAutoTrackDef(sty.GridAutoRows))
		}

		rowIntrinsics := measureTrackIntrinsics(eng, kids, len(rowDefs), false)
		rows = resolveGridTrackSizes(rowDefs, contentH, rowGap, eng, rowIntrinsics)
		lockRows = true
	}

	switch {
	case len(rows) == 0:
		rows = make([]float64, numRows)

		if mins := parseGridTrackFixedMins(sty.GridTemplateRows, eng); len(mins) > 0 {
			for rowIndex := range numRows {
				if rowIndex >= len(mins) {
					break
				}

				if mins[rowIndex] > 0 {
					rows[rowIndex] = mins[rowIndex]
				}
			}
		}

		if autoPt := gridAutoFixedPt(sty.GridAutoRows, eng); autoPt > 0 {
			templateCount := len(parseGridTrackDefs(sty.GridTemplateRows))
			for i := range numRows {
				if i >= templateCount && rows[i] == 0 {
					rows[i] = autoPt
				}
			}

			if templateCount == 0 {
				for i := range numRows {
					if rows[i] == 0 {
						rows[i] = autoPt
					}
				}
			}

			lockRows = true
		}
	case len(rows) < numRows:
		rows = padGridRowSizes(rows, numRows)
		if autoPt := gridAutoFixedPt(sty.GridAutoRows, eng); autoPt > 0 {
			for i := range rows {
				if rows[i] == 0 {
					rows[i] = autoPt
				}
			}

			lockRows = true
		}
	case len(rows) > numRows:
		numRows = len(rows)
	}

	return rows, numRows, lockRows
}

// gridAutoFixedPt returns a fixed grid-auto-rows/columns length in scaled pt,
// or 0 when the value is auto/fr/intrinsic.
func gridAutoFixedPt(raw string, eng *engine) float64 {
	def := gridAutoTrackDef(raw)
	if def.min.kind == trackFixed && def.max.kind == trackFixed &&
		nearFloat(def.min.val, def.max.val) {
		if eng == nil {
			return def.min.val
		}

		return eng.scalePt(def.min.val)
	}

	return 0
}

func nearFloat(left, right float64) bool {
	const eps = 1e-6

	if left > right {
		return left-right < eps
	}

	return right-left < eps
}

// padGridRowSizes extends a row-size slice to n entries, zero-filling.
func padGridRowSizes(rows []float64, n int) []float64 {
	padded := make([]float64, n)
	copy(padded, rows)

	return padded
}

type trackIntrinsic struct {
	minContent float64
	maxContent float64
}

// measureTrackIntrinsics estimates min/max-content contributions per track
// using text measure APIs. Spanning items contribute to the first track only
// (lite). axisColumns=true measures widths through measureCellMinMax, so
// minContent is the true min-content width (longest word, with inline
// min-intrinsic compression already applied there); false measures
// preferred heights with the single-line approximation for both bounds.
// resolveTrackSide keeps auto track bases at the old max-content value,
// so only min-content tracks change size when this measure splits.
func measureTrackIntrinsics(eng *engine, kids []*html.Node, nTracks int, axisColumns bool) []trackIntrinsic {
	if nTracks < 1 {
		return nil
	}

	out := make([]trackIntrinsic, nTracks)
	if eng == nil || len(kids) == 0 {
		return out
	}

	for i, kid := range kids {
		cstate := eng.stylePtr(kid)
		tidx := i % nTracks

		var minVal, maxVal float64

		if axisColumns {
			minVal, maxVal = eng.measureCellMinMax(kid, *cstate)
		} else {
			// Height intrinsic: single-line text approximation via font size.
			maxVal = eng.scalePt(cstate.FontSize) * textLineHeightFactor
			maxVal += eng.scalePt(cstate.PaddingTop) + eng.scalePt(cstate.PaddingBottom) +
				eng.scalePt(cstate.BorderTop.Width) + eng.scalePt(cstate.BorderBottom.Width)
			minVal = maxVal
		}

		if minVal > out[tidx].minContent {
			out[tidx].minContent = minVal
		}

		if maxVal > out[tidx].maxContent {
			out[tidx].maxContent = maxVal
		}
	}

	return out
}

// gridTrackPlan holds the resolved base/limit sizes and fr factors for the
// tracks of one axis.
type gridTrackPlan struct {
	base, limit, frCoef []float64
	frSum               float64
}

// planGridTrackSides resolves each track's base/limit sizes and fr factors.
func planGridTrackSides(
	defs []gridTrackDef,
	contentSize float64,
	definite bool,
	eng *engine,
	intrinsics []trackIntrinsic,
) gridTrackPlan {
	node := len(defs)

	plan := gridTrackPlan{
		base:   make([]float64, node),
		limit:  make([]float64, node),
		frCoef: make([]float64, node),
		frSum:  0,
	}

	for idx, def := range defs {
		var intr trackIntrinsic
		if idx < len(intrinsics) {
			intr = intrinsics[idx]
		}

		plan.base[idx] = resolveTrackSide(def.min, contentSize, definite, eng, intr, true)
		lim := resolveTrackSide(def.max, contentSize, definite, eng, intr, false)

		switch {
		case def.max.kind == trackFr:
			plan.frCoef[idx] = def.max.val
			if plan.frCoef[idx] <= 0 {
				plan.frCoef[idx] = 1
			}

			plan.frSum += plan.frCoef[idx]
			plan.limit[idx] = math.Inf(1)
		case def.min.kind == trackFr:
			// Rare minmax(1fr, 200px): treat fr as flex with max cap.
			plan.frCoef[idx] = def.min.val
			if plan.frCoef[idx] <= 0 {
				plan.frCoef[idx] = 1
			}

			plan.frSum += plan.frCoef[idx]
			plan.base[idx] = 0
			plan.limit[idx] = lim
		default:
			plan.limit[idx] = lim
			if plan.limit[idx] < plan.base[idx] {
				plan.limit[idx] = plan.base[idx]
			}
		}
		// Auto max with auto/fixed min -> growable to content (use max-content as soft limit).
		applyAutoSoftLimit(plan.limit, def, intr, idx)
	}

	return plan
}

// applyAutoSoftLimit caps growable auto/max-content tracks at their measured
// max-content size.
func applyAutoSoftLimit(limit []float64, def gridTrackDef, intr trackIntrinsic, idx int) {
	if def.max.kind != trackAuto && def.max.kind != trackMaxContent {
		return
	}

	if intr.maxContent <= limit[idx] && !math.IsInf(limit[idx], 1) {
		return
	}

	if def.max.kind == trackMaxContent && intr.maxContent > 0 {
		limit[idx] = intr.maxContent
	}
}

// distributeGridTracks shares leftover space between fr tracks, or between
// growable auto tracks when no fr tracks exist.
func distributeGridTracks(defs []gridTrackDef, base, limit, frCoef []float64, frSum, free float64) []float64 {
	out := make([]float64, len(defs))

	if frSum > 0 && free > 0 {
		for idx := range out {
			out[idx] = base[idx]
			if frCoef[idx] > 0 {
				out[idx] += free * (frCoef[idx] / frSum)
			}

			if out[idx] > limit[idx] {
				out[idx] = limit[idx]
			}
		}

		return out
	}

	return distributeAutoGridTracks(defs, base, limit, free, frSum)
}

// isAutoTrackKind reports whether a track can absorb leftover space.
func isAutoTrackKind(kind trackSizeKind) bool {
	return kind == trackAuto || kind == trackMaxContent || kind == trackMinContent
}

// distributeAutoGridTracks shares leftover space equally among auto tracks.
func distributeAutoGridTracks(defs []gridTrackDef, base, limit []float64, free, frSum float64) []float64 {
	out := make([]float64, len(defs))
	autoIdx := []int{}

	for i, d := range defs {
		out[i] = base[i]

		if isAutoTrackKind(d.max.kind) {
			autoIdx = append(autoIdx, i)
		}
	}

	if free > 0 && len(autoIdx) > 0 && frSum == 0 {
		each := free / float64(len(autoIdx))
		for _, i := range autoIdx {
			out[i] += each
			if out[i] > limit[i] && !math.IsInf(limit[i], 1) {
				out[i] = limit[i]
			}
		}
	}

	return out
}

// sanitizeGridTrackSizes clamps NaN/negative track sizes to zero.
func sanitizeGridTrackSizes(out []float64) {
	for i := range out {
		if out[i] < 0 || math.IsNaN(out[i]) {
			out[i] = 0
		}
	}
}

// resolveGridTrackSizes distributes free space with fr, honoring minmax floors.
// Percent mins/maxes require a definite contentSize (>=0); otherwise % -> auto.
func resolveGridTrackSizes( //nolint:cyclop // grid track sizing has independent definite/negative/fr branches
	defs []gridTrackDef,
	contentSize, gap float64,
	eng *engine,
	intrinsics []trackIntrinsic,
) []float64 {
	node := len(defs)
	if node == 0 {
		return nil
	}

	gapTotal := 0.0
	if node > 1 {
		gapTotal = gap * float64(node-1)
	}

	definite := contentSize >= 0 && !math.IsNaN(contentSize) && !math.IsInf(contentSize, 0)

	plan := planGridTrackSides(defs, contentSize, definite, eng, intrinsics)

	fixedSum := 0.0
	for i := range plan.base {
		fixedSum += plan.base[i]
	}

	free := contentSize - gapTotal - fixedSum
	if !definite {
		free = 0
	}

	if free < 0 {
		// A bare fr track is flexible when the definite grid container is
		// narrower than its intrinsic contributions. Let the fr tracks absorb
		// the available space instead of allowing an auto minimum to make the
		// whole grid overflow and trigger document-wide smart shrinking.
		if plan.frSum > 0 {
			fixedSum = 0

			for idx, coef := range plan.frCoef {
				if coef == 0 {
					fixedSum += plan.base[idx]

					continue
				}

				plan.base[idx] = 0
			}

			free = contentSize - gapTotal - fixedSum
		}

		if free < 0 {
			free = 0
		}
	}

	out := distributeGridTracks(defs, plan.base, plan.limit, plan.frCoef, plan.frSum, free)
	sanitizeGridTrackSizes(out)

	return out
}

// resolveTrackSide resolves one min or max track size.
// pctSentinel: trackFixed with val < 0 stores -percent.
func resolveTrackSide(
	size gridTrackSize,
	contentSize float64,
	definite bool,
	eng *engine,
	intr trackIntrinsic,
	isMin bool,
) float64 {
	switch size.kind {
	case trackUnknown:
		// Zero-value size: never produced by parseTrackSize; resolves to zero.
		return 0
	case trackFixed:
		return resolveTrackFixedSide(size, contentSize, definite, eng, isMin)
	case trackFr:
		if isMin {
			return 0
		}

		return math.Inf(1)
	case trackMinContent:
		return intr.minContent
	case trackMaxContent:
		return intr.maxContent
	case trackAuto:
		if isMin {
			// Bounded change: auto bases keep the pre-split max-content
			// measure, so auto and fr tracks in indefinite containers do
			// not shrink to their longest word. Only trackMinContent
			// sides above read the true min-content measure.
			return intr.maxContent
		}

		return math.Inf(1)
	}

	return 0
}

// resolveTrackFixedSide resolves a fixed (or percentage) track side.
// Percentage: cyclic honesty - indefinite container -> auto (0 min / inf max).
func resolveTrackFixedSide(size gridTrackSize, contentSize float64, definite bool, eng *engine, isMin bool) float64 {
	if size.val < 0 {
		if !definite || contentSize < 0 {
			if isMin {
				return 0
			}

			return math.Inf(1)
		}

		pct := -size.val

		return contentSize * pct / oneHundred
	}

	if eng != nil {
		return eng.scalePt(size.val)
	}

	return size.val
}
