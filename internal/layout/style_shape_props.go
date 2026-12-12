//nolint:cyclop,mnd,varnamelen // shape-outside / shape-margin parsers
package layout

import (
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// CSS Shapes apply group (css-shapes lite):
//   - shape-outside: none | circle() | ellipse() | inset() | polygon()
//     [ || <shape-box> ] | url() image mask
//   - shape-margin: <length-percentage>
//   - shape-inside: auto | outside-shape | circle() | ellipse() |
//     inset() | polygon() [ || <shape-box> ] (consumer:
//     buildShapeInside in shape_exclusion.go)
//   - shape-padding: <length-percentage>, shrinks the inside contour
//   - shape-image-threshold: <number> | <percentage>, 0..1 alpha cutoff
//     for the url() mask (consumer: buildShapeMaskRows)
//
// path() parses as rejected (leave prior value).

const (
	shapeOutsideNone = "none"
	shapeBoxMargin   = "margin-box"
	shapeBoxBorder   = "border-box"
	shapeBoxPadding  = "padding-box"
	shapeBoxContent  = "content-box"
)

// applyShapeProps owns shape-outside, shape-margin, shape-inside,
// shape-padding, and shape-image-threshold.
func applyShapeProps(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case "shape-outside":
		if canonical, ok := parseShapeOutside(value); ok {
			style.ShapeOutside = canonical
		}
	case "shape-margin":
		if pt, pct, ok := parseShapeMargin(value, fsize, ctx); ok {
			style.ShapeMargin = pt
			style.ShapeMarginPercent = pct
		}
	case "shape-inside":
		if inside, box, outside, ok := parseShapeInside(value); ok {
			style.ShapeInside = inside
			style.ShapeInsideBox = box
			style.ShapeInsideOutside = outside
		}
	case "shape-padding":
		if pt, pct, ok := parseShapePadding(value, fsize, ctx); ok {
			style.ShapePadding = pt
			style.ShapePaddingPercent = pct
		}
	case "shape-image-threshold":
		if threshold, ok := parseShapeImageThreshold(value); ok {
			style.ShapeImageThreshold = threshold
		}
	default:
		return false
	}

	return true
}

// parseShapeOutside validates and canonicalizes the supported shape-outside
// subset. Shape-box keywords are accepted and stored; resolution always uses
// the float margin box at place time (lite).
func parseShapeOutside(raw string) (string, bool) {
	// url() first, on the raw text: the address can be a data: URL
	// whose base64 payload is case-sensitive, and normalizeCSSValue
	// lowercases. A trailing shape-box keyword is ignored (lite, as
	// for the other shape functions at place time).
	if canonical, ok := canonicalShapeURLValue(raw); ok {
		return canonical, true
	}

	value := normalizeCSSValue(raw)
	if value == "" {
		return "", false
	}

	if value == shapeOutsideNone {
		return shapeOutsideNone, true
	}

	shape, box, ok := splitShapeOutsideParts(value)
	if !ok {
		return "", false
	}

	name, args, ok := splitShapeFunction(shape)
	if !ok {
		return "", false
	}

	var canonical string

	switch name {
	case listStyleCircle:
		canonical, ok = canonicalShapeCircle(args)
	case shapeEllipseKeyword:
		canonical, ok = canonicalShapeEllipse(args)
	case "inset":
		canonical, ok = canonicalShapeInset(args)
	case polygonKeyword:
		canonical, ok = canonicalShapePolygon(args)
	case urlKeyword:
		// Image-mask shape: kept verbatim for buildShapeImageMask.
		canonical, ok = canonicalShapeURL(args)
	default:
		return "", false
	}

	if !ok {
		return "", false
	}

	if box != "" {
		return canonical + " " + box, true
	}

	return canonical, true
}

func splitShapeOutsideParts(value string) (string, string, bool) {
	box := ""
	rest := value

	for _, keyword := range []string{shapeBoxMargin, shapeBoxBorder, shapeBoxPadding, shapeBoxContent} {
		if rest == keyword {
			return "", "", false // box alone is not a supported lite shape
		}

		prefix := keyword + " "
		suffix := " " + keyword

		switch {
		case strings.HasPrefix(rest, prefix):
			box = keyword
			rest = strings.TrimSpace(rest[len(prefix):])
		case strings.HasSuffix(rest, suffix):
			box = keyword
			rest = strings.TrimSpace(rest[:len(rest)-len(suffix)])
		}
	}

	if rest == "" || !strings.Contains(rest, "(") {
		return "", "", false
	}

	return rest, box, true
}

func splitShapeFunction(value string) (string, string, bool) {
	open := strings.IndexByte(value, '(')
	if open <= 0 || !strings.HasSuffix(value, ")") {
		return "", "", false
	}

	name := strings.TrimSpace(value[:open])
	args := strings.TrimSpace(value[open+1 : len(value)-1])

	if name == "" || strings.ContainsAny(name, "()") {
		return "", "", false
	}

	if !balancedParens(args) {
		return "", "", false
	}

	return name, args, true
}

func canonicalShapeCircle(args string) (string, bool) {
	if args == "" {
		return "circle()", true
	}

	radius, position, ok := splitShapeRadiusPosition(args, 1)
	if !ok {
		return "", false
	}

	out := "circle(" + strings.Join(radius, " ")
	if position != "" {
		out += " at " + position
	}

	return out + ")", true
}

func canonicalShapeEllipse(args string) (string, bool) {
	if args == "" {
		return "ellipse()", true
	}

	radii, position, ok := splitShapeRadiusPosition(args, 2)
	if !ok {
		return "", false
	}

	out := "ellipse(" + strings.Join(radii, " ")
	if position != "" {
		out += " at " + position
	}

	return out + ")", true
}

func canonicalShapeInset(args string) (string, bool) {
	main, _ := splitViewBoxRound(args) // ignore round radii in lite wrap
	parts := strings.Fields(main)

	if len(parts) < 1 || len(parts) > 4 {
		return "", false
	}

	for _, part := range parts {
		if !validShapeLength(part) {
			return "", false
		}
	}

	return "inset(" + strings.Join(parts, " ") + ")", true
}

// canonicalShapePolygon validates polygon() points: an optional fill-rule
// keyword, then at least three "x y" length-percentage points.
func canonicalShapePolygon(args string) (string, bool) {
	segments := strings.Split(args, ",")
	points := make([]string, 0, len(segments))
	fillRule := ""

	for _, segment := range segments {
		fields := strings.Fields(strings.TrimSpace(segment))

		switch {
		case len(fields) == 1 && (fields[0] == "nonzero" || fields[0] == "evenodd") && len(points) == 0 && fillRule == "":
			fillRule = fields[0]
		case len(fields) == 2 && validShapeLength(fields[0]) && validShapeLength(fields[1]):
			points = append(points, fields[0]+" "+fields[1])
		default:
			return "", false
		}
	}

	if len(points) < shapePolygonMinPoints {
		return "", false
	}

	body := strings.Join(points, ", ")
	if fillRule != "" {
		body = fillRule + ", " + body
	}

	return "polygon(" + body + ")", true
}

// validShapeCascadeValue gates shape-outside / shape-margin at cascade time
// so a malformed later declaration cannot evict an earlier valid winner.
// Wiring lives in validCascadeValue (style_cascade.go); see the 99.5 report.
func validShapeCascadeValue(prop, value string) bool {
	if containsVarFunc(value) {
		return true
	}

	switch prop {
	case "shape-outside":
		_, ok := parseShapeOutside(value)

		return ok
	case "shape-margin":
		_, _, ok := parseShapeMargin(value, 0, nil)

		return ok
	case "shape-inside":
		_, _, _, ok := parseShapeInside(value)

		return ok
	case "shape-padding":
		_, _, ok := parseShapePadding(value, 0, nil)

		return ok
	case "shape-image-threshold":
		_, ok := parseShapeImageThreshold(value)

		return ok
	default:
		return true
	}
}

func splitShapeRadiusPosition(args string, wantRadii int) ([]string, string, bool) {
	at := strings.Index(args, " at ")
	main := args
	position := ""

	if at >= 0 {
		main = strings.TrimSpace(args[:at])
		position = strings.TrimSpace(args[at+4:])

		if position == "" || !validShapePosition(position) {
			return nil, "", false
		}
	}

	fields := strings.Fields(main)
	if len(fields) == 0 {
		// Empty or "at …" alone → default closest-side radii.
		return nil, position, true
	}

	if len(fields) != wantRadii {
		return nil, "", false
	}

	for _, field := range fields {
		if field == "closest-side" || field == "farthest-side" {
			continue
		}

		if !validShapeLength(field) {
			return nil, "", false
		}
	}

	return fields, position, true
}

func validShapePosition(position string) bool {
	fields := strings.Fields(position)
	if len(fields) == 0 || len(fields) > 4 {
		return false
	}

	for _, field := range fields {
		switch field {
		case "left", "right", "top", "bottom", "center":
			continue
		default:
			if !validShapeLength(field) {
				return false
			}
		}
	}

	return true
}

func validShapeLength(token string) bool {
	if token == "0" {
		return true
	}

	val, unit, ok := css.ParseLength(token)
	if !ok || val < 0 {
		return false
	}

	switch unit {
	case "", "px", "pt", "em", remUnit, "ex", "ch", "cm", "mm", "in", "pc", "q", "%":
		return true
	default:
		return false
	}
}

func parseShapeMargin(raw string, fsize float64, ctx *styleContext) (float64, float64, bool) {
	value := normalizeCSSValue(raw)
	if value == "" {
		return 0, -1, false
	}

	val, unit, ok := css.ParseLength(value)
	if !ok || val < 0 {
		return 0, -1, false
	}

	if unit == "%" {
		return 0, val, true
	}

	pt, converted := lengthToPt(val, unit, fsize)
	if !converted {
		return 0, -1, false
	}

	_ = ctx // percentages of viewport are not used; % is shape-reference relative

	return pt, -1, true
}

// shapeReferenceDiagonal returns the CSS Shapes %-basis: sqrt(w²+h²)/√2.
func shapeReferenceDiagonal(w, h float64) float64 {
	return math.Sqrt(w*w+h*h) / math.Sqrt2
}

// canonicalShapeURLValue extracts a url() image-mask shape from raw
// declaration text without case-folding the address.
func canonicalShapeURLValue(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(trimmed), "url(") {
		return "", false
	}

	end := strings.LastIndexByte(trimmed, ')')
	if end < len("url(") {
		return "", false
	}

	src := strings.TrimSpace(trimmed[len("url("):end])
	if src == "" || !balancedParens(src) {
		return "", false
	}

	return "url(" + src + ")", true
}

// canonicalShapeURL keeps a url() image-mask shape verbatim. The
// address (quoted or not, data: URLs included) must be non-empty;
// buildShapeImageMask resolves it at float placement time.
func canonicalShapeURL(args string) (string, bool) {
	src := strings.TrimSpace(args)
	if src == "" || !balancedParens(src) {
		return "", false
	}

	return "url(" + src + ")", true
}

// parseShapeInside validates and canonicalizes the supported
// shape-inside subset. auto clears the inside shape; outside-shape
// sets the copy flag and leaves ShapeInside at auto (the flag is the
// discriminator). A rejected token reports ok = false so the caller
// keeps the earlier stored value.
func parseShapeInside(raw string) (string, string, bool, bool) {
	value := normalizeCSSValue(raw)
	if value == "" {
		return "", "", false, false
	}

	if value == shapeInsideAuto {
		return shapeInsideAuto, "", false, true
	}

	if value == shapeInsideOutsideShape {
		return shapeInsideAuto, "", true, true
	}

	shape, box, ok := splitShapeOutsideParts(value)
	if !ok {
		return "", "", false, false
	}

	name, args, ok := splitShapeFunction(shape)
	if !ok {
		return "", "", false, false
	}

	canonical, ok := canonicalShapeInsideFunction(name, args)
	if !ok {
		return "", "", false, false
	}

	return canonical, box, false, true
}

// canonicalShapeInsideFunction canonicalizes the supported inside
// shape functions. path(), url() images, and display report false.
func canonicalShapeInsideFunction(name, args string) (string, bool) {
	switch name {
	case listStyleCircle:
		return canonicalShapeCircle(args)
	case shapeEllipseKeyword:
		return canonicalShapeEllipse(args)
	case "inset":
		return canonicalShapeInset(args)
	case polygonKeyword:
		return canonicalShapePolygon(args)
	default:
		return "", false
	}
}

// parseShapePadding accepts a non-negative length or percentage: the
// same grammar as shape-margin, resolved later against the inside
// reference diagonal (resolveShapePadding in shape_exclusion.go). A
// negative or unparseable value reports ok = false so the earlier
// padding survives.
func parseShapePadding(raw string, fsize float64, ctx *styleContext) (float64, float64, bool) {
	return parseShapeMargin(raw, fsize, ctx)
}

// parseShapeImageThreshold accepts an opacity value: a number or a
// percentage, clamped to 0..1. Zero is the initial value. A rejected
// token reports ok = false so the earlier threshold survives.
func parseShapeImageThreshold(raw string) (float64, bool) {
	value := normalizeCSSValue(raw)
	if value == "" {
		return 0, false
	}

	// Bare numbers are unitless here; css.ParseLength defaults them
	// to px, so parse the raw token instead.
	numberText := value
	percent := strings.HasSuffix(numberText, "%")

	if percent {
		numberText = strings.TrimSuffix(numberText, "%")
	}

	val, err := strconv.ParseFloat(numberText, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, false
	}

	if percent {
		val /= 100
	}

	return math.Min(math.Max(val, 0), 1), true
}
