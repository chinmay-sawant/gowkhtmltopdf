package layout

import "strings"

const svgVectorEffectProperty = "vector-effect"

// SVG geometry property handlers (101.1). Values store canonical
// forms from the same validators the inline-style scan in
// layout_svg.go uses, so stylesheet declarations and inline styles
// agree. Malformed values store nothing.
//
//nolint:cyclop,funlen // applySVGGeometryProps keeps its decision branches together
func applySVGGeometryProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case "cx":
		if v, ok := svgGeomLengthValue(value); ok {
			style.SVGCx = v
		}
	case "cy":
		if v, ok := svgGeomLengthValue(value); ok {
			style.SVGCy = v
		}
	case "r":
		if v, ok := svgGeomNonNegativeLength(value); ok {
			style.SVGR = v
		}
	case "rx":
		if v, ok := svgGeomNonNegativeLength(value); ok {
			style.SVGRx = v
		}
	case "ry":
		if v, ok := svgGeomNonNegativeLength(value); ok {
			style.SVGRy = v
		}
	case "x":
		if v, ok := svgGeomLengthValue(value); ok {
			style.SVGX = v
		}
	case "y":
		if v, ok := svgGeomLengthValue(value); ok {
			style.SVGY = v
		}
	case "d":
		if v, ok := svgGeomPathData(value); ok {
			style.SVGD = v
		}
	case "path-length":
		if v, ok := svgGeomPathLengthValue(value); ok {
			style.SVGPathLength = v
		}
	case svgVectorEffectProperty:
		if v, ok := svgGeomVectorEffectValue(value); ok {
			style.SVGVectorEffect = v
		}
	case "marker":
		if v, ok := svgMarkerValue(value); ok {
			style.SVGMarkerStart = v
			style.SVGMarkerMid = v
			style.SVGMarkerEnd = v
		}
	case "marker-start":
		if v, ok := svgMarkerValue(value); ok {
			style.SVGMarkerStart = v
		}
	case "marker-mid":
		if v, ok := svgMarkerValue(value); ok {
			style.SVGMarkerMid = v
		}
	case "marker-end":
		if v, ok := svgMarkerValue(value); ok {
			style.SVGMarkerEnd = v
		}
	default:
		return false
	}

	return true
}

// validSVGGeometryCascadeValue gates the 101.1 property names at
// cascade time, delegating to the shared validators.
func validSVGGeometryCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	switch prop {
	case "cx", "cy", "x", "y":
		_, ok := svgGeomLengthValue(value)

		return ok
	case "r", "rx", "ry":
		_, ok := svgGeomNonNegativeLength(value)

		return ok
	case "d":
		_, ok := svgGeomPathData(value)

		return ok
	case "path-length":
		_, ok := svgGeomPathLengthValue(value)

		return ok
	case svgVectorEffectProperty:
		_, ok := svgGeomVectorEffectValue(value)

		return ok
	case "marker", "marker-start", "marker-mid", "marker-end":
		_, ok := svgMarkerValue(value)

		return ok
	default:
		return true
	}
}
