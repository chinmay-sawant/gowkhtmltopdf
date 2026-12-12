package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// marker-side resolution (99.2.9) for the SVG bake.
//
// Upstream blinkless stores marker-side (grammar in
// internal/layout/declared_svg.go:90-99, accepted values match-self and
// match-parent) and bakes it verbatim on marked shapes
// (internal/layout/svgleft_attrs.go:67). It has no resolution consumer:
// its raster test pins identical output for both values
// (internal/svg/text_outline_test.go:189-227). The resolved Declared
// store also keeps marker-side out of its inheriting names
// (internal/layout/declared_fields.go:523-531).
//
// Locally marker-start, marker-mid and marker-end are inherited by the
// cascade (style_cascade.go, the marker group in
// inheritablePropGroups), so a parent marker already lands in the
// shape style before the bake. Resolution therefore runs at bake time
// in svgComputeOverrides, where the own sources can still be told
// apart: inline declarations on the shape, presentation attributes on
// the shape, and the stored post-cascade values.
//
//   - match-parent: every slot takes the parent SVG element computed
//     markers (nearest ancestor value per slot, walking up to the svg
//     root), including slots the shape declares itself. An empty
//     parent slot resolves to none and suppresses the shape own
//     attribute.
//   - match-self (initial, also the absent and malformed-dropped
//     case): a stored slot that exactly equals the ancestor value is
//     pure inheritance and is cleared, so an own presentation
//     attribute can show through and otherwise nothing paints. A
//     stored slot differing from the ancestor value, or with no
//     ancestor value, is an own stylesheet declaration and stays,
//     as do inline declarations on the shape.
//
// The canvas rasterizer clears its active marker defs after every
// element, so a marker left on the parent tag never reaches the
// shape; suppressing or replacing the shape attributes above is
// sufficient. Non-shape elements keep the existing bake unchanged.
//
//nolint:cyclop // applyMarkerSideResolution keeps its decision branches together
func (e *engine) applyMarkerSideResolution(node *html.Node, overrides *svgGeomOverrides) {
	if node == nil || overrides == nil || !svgMarkedShapeName(strings.ToLower(node.Name)) {
		return
	}

	ancestors := e.svgAncestorMarkers(node)

	if svgMarkerSideAttr(e.stylePtr(node)) == matchParentKeyword {
		for markerIdx := range overrides.markers {
			if ancestors[markerIdx] != "" {
				overrides.markers[markerIdx] = ancestors[markerIdx]
			} else {
				overrides.markers[markerIdx] = "none"
			}

			overrides.markerSet[markerIdx] = true
		}

		return
	}

	// match-self: inline declarations on the shape are own by
	// construction and keep the seeded slot untouched.
	var inline svgGeomOverrides

	svgInlineMarkerValues(node.Attrs["style"], &inline)

	stored := [3]string{
		e.stylePtr(node).SVGMarkerStart,
		e.stylePtr(node).SVGMarkerMid,
		e.stylePtr(node).SVGMarkerEnd,
	}

	for markerIdx := range stored {
		if inline.markerSet[markerIdx] || stored[markerIdx] == "" {
			continue
		}

		if ancestors[markerIdx] != "" && stored[markerIdx] == ancestors[markerIdx] {
			overrides.markers[markerIdx], overrides.markerSet[markerIdx] = "", false
		}
	}
}

// svgAncestorMarkers returns the computed marker values an SVG shape
// inherits from its ancestors: per slot, the nearest ancestor carrying
// a value wins, walking up to and including the svg root. An explicit
// none counts as a value and stops the walk for that slot.
func (e *engine) svgAncestorMarkers(node *html.Node) [3]string {
	var result [3]string

	for anc := node.Parent; anc != nil && anc.Type == html.ElementNode; anc = anc.Parent {
		vals := e.svgElementMarkers(anc)

		for i := range result {
			if result[i] == "" {
				result[i] = vals[i]
			}
		}

		if result[0] != "" && result[1] != "" && result[2] != "" {
			break
		}

		if strings.EqualFold(anc.Name, cssTagSVG) {
			break
		}
	}

	return result
}

// svgElementMarkers reads one ancestor marker set in serializer
// priority order: presentation attributes first, then the stored
// post-cascade values, then inline declarations on the element.
func (e *engine) svgElementMarkers(node *html.Node) [3]string {
	var result [3]string

	if v, ok := svgMarkerValue(node.Attrs["marker"]); ok {
		result = [3]string{v, v, v}
	}

	for i, prop := range [3]string{"marker-start", "marker-mid", "marker-end"} {
		if v, ok := svgMarkerValue(node.Attrs[prop]); ok {
			result[i] = v
		}
	}

	if e.hasStyle(node) {
		st := e.stylePtr(node)
		stored := [3]string{st.SVGMarkerStart, st.SVGMarkerMid, st.SVGMarkerEnd}

		for i := range stored {
			if stored[i] != "" {
				result[i] = stored[i]
			}
		}
	}

	var inline svgGeomOverrides

	svgInlineMarkerValues(node.Attrs["style"], &inline)

	for i := range inline.markers {
		if inline.markerSet[i] {
			result[i] = inline.markers[i]
		}
	}

	return result
}
