package layout

import (
	"math"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// Position-tail helpers for phase 102.1.6/102.1.8 and the preserve-3d
// composition step of 102.2.10: @position-try dashed-ident resolution
// against the css rule store, nominal-page-band evaluation of
// position-visibility anchor-visible, and absolute-bake 3D chain helpers
// the stamp walk threads through preserve-3d subtrees.

// lookupPositionTryRule finds the last @position-try rule with the given
// dashed-ident name across sheets in order. Later sheets win, matching
// cascade order. Unknown idents return nil so the fallback entry is
// skipped.
func lookupPositionTryRule(sheets []*css.Stylesheet, name string) *css.PositionTryRule {
	var found *css.PositionTryRule

	for _, sheet := range sheets {
		if sheet == nil {
			continue
		}

		if rule := sheet.PositionTry(name); rule != nil {
			found = rule
		}
	}

	return found
}

// resolvePositionTryIdentArea resolves one dashed-ident fallback entry to
// its @position-try position-area. It reports false when the ident has no
// stored rule or the stored area is empty or invalid, so the caller
// skips the entry instead of guessing.
func resolvePositionTryIdentArea(ident string, sheets []*css.Stylesheet) (string, bool) {
	rule := lookupPositionTryRule(sheets, strings.ToLower(strings.TrimSpace(ident)))
	if rule == nil {
		return "", false
	}

	area := strings.ToLower(strings.TrimSpace(rule.Area))
	if area == "" || area == "none" || !validAnchorAreaTokens(area) {
		return "", false
	}

	return area, true
}

// anchorVisibilityRequiresAnchor reports whether a stored
// position-visibility value demands a resolvable anchor: anchor-valid
// (anchor exists) or anchor-visible (anchor exists and is visible).
func anchorVisibilityRequiresAnchor(visibility string) bool {
	return anchorVisibilityHas(visibility, "anchor-valid") ||
		anchorVisibilityHas(visibility, "anchor-visible")
}

// anchorVisibleOnPlacedPage reports whether anchor and the placed target
// share one nominal page band. Bands are pageH-tall slices of document
// space starting at y=0 (pageH is Options.Height, which convert sets to
// the @page content height). The anchor is visible on the target's page
// when both intervals intersect a common band. A non-positive pageH
// cannot be evaluated and reports visible so placement keeps painting.
//
// Bounded scope: bands ignore forced page breaks, named pages and
// break-avoid snapping, because the true page assignment is only built
// later by paginateOps (paint_pagination_fixpoint.go) and is not
// reachable from placeAnchorTarget, which runs in finalizeResult before
// pagination. Fixing that residual needs the paginate-time page index
// handed to the anchor pass, or the hide decision deferred to paginate.
func anchorVisibleOnPlacedPage(anchorY, anchorH, placedY, placedH, pageH float64) bool {
	if pageH <= 0 || math.IsNaN(pageH) || math.IsInf(pageH, 0) {
		return true
	}

	intervalsShareBand := func(y0, h0, y1, h1 float64) bool {
		if h0 < 0 {
			h0 = 0
		}

		if h1 < 0 {
			h1 = 0
		}

		first := math.Floor(y0 / pageH)
		last := first

		if h0 > 0 {
			last = math.Floor((y0 + h0 - 1e-9) / pageH)
		}

		otherFirst := math.Floor(y1 / pageH)
		otherLast := otherFirst

		if h1 > 0 {
			otherLast = math.Floor((y1 + h1 - 1e-9) / pageH)
		}

		return first <= otherLast && otherFirst <= last
	}

	return intervalsShareBand(anchorY, anchorH, placedY, placedH)
}

// --- preserve-3d chain helpers (102.2.10) ---

// translation3DMat returns a 3D translation matrix.
func translation3DMat(tx, ty, tz float64) matrix3D {
	return matrix3D{
		1, 0, 0, tx,
		0, 1, 0, ty,
		0, 0, 1, tz,
		0, 0, 0, 1,
	}
}

// liftAffineTo3D embeds a 2D affine in a 3D matrix (z unchanged).
func liftAffineTo3D(mat Matrix2D) matrix3D {
	return matrix3D{
		mat.A, mat.C, 0, mat.E,
		mat.B, mat.D, 0, mat.F,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

// bakedBox3DAbsolute returns one box's local transform in absolute
// (document) coordinates: its 2D list lifted to 3D times its stored 3D
// side matrix, origin-baked in 3D about (originX, originY). Compose two
// such matrices and flatten once to get preserve-3d composition through
// the existing flatten3D path.
func bakedBox3DAbsolute(boxNode *box, originX, originY float64) matrix3D {
	sty := boxNode.style
	if sty == nil {
		return identity3D()
	}

	local := identity3D()
	if sty.HasTransform {
		local = liftAffineTo3D(withPercentTranslate(sty, boxNode))
	}

	if sty.HasTransform3D {
		local = local.mul(matrix3D(sty.Transform3D))
	}

	toOrigin := translation3DMat(originX, originY, 0)
	fromOrigin := translation3DMat(-originX, -originY, 0)

	return toOrigin.mul(local).mul(fromOrigin)
}

// flattenAbsoluteChain projects an absolute-space 3D chain onto the page
// plane under the nearest ancestor perspective camera (or an in-list
// perspective() distance recovered from the chain), with the vanishing
// point in absolute coordinates.
func flattenAbsoluteChain(chain matrix3D, perspAncestor *box, originX, originY float64) Matrix2D {
	dist, vanishX, vanishY := perspectiveCameraForBox(perspAncestor, chain, originX, originY)
	proj, _ := chain.flatten3D(vanishX, vanishY, dist)

	return proj
}

// boxHasMotionTransform mirrors the motion test in boxTransformAccum.
// Motion-path boxes stay on the flat path: the preserve chain flattens
// at their boundary instead of composing through them.
func boxHasMotionTransform(sty *ResolvedStyle) bool {
	if sty == nil {
		return false
	}

	return sty.Offset != "" || sty.OffsetPath != "" || sty.OffsetDistance != "" ||
		sty.OffsetRotate != "" || sty.OffsetAnchor != "" || sty.OffsetPosition != ""
}

// preserveBackfaceCulledWithFacing reports backface culling for one box,
// using the composed chain facing when the preserve path supplied one
// and the box's own side matrix otherwise.
func preserveBackfaceCulledWithFacing(boxNode *box, facing float64, useFacing bool) bool {
	if !useFacing {
		return backfaceCulledForBox(boxNode)
	}

	sty := boxNode.style
	if sty == nil || !boxOwnsOps(boxNode) {
		return false
	}

	return BackfaceCulled(facing, sty.BackfaceVisibility)
}
