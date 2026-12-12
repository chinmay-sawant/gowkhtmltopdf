// Mask property handlers for the CSS Masking family (phase 101.5):
// mask, mask-image, mask-mode, mask-composite, mask-position,
// mask-repeat, mask-size, mask-origin, mask-clip, mask-type and the
// -webkit-mask spellings of the shorthand and every longhand except
// mask-type/mask-mode (no prefixed forms in the row list).
//
// Integration point: ResolvedStyle has no Mask* fields yet, and shared
// files are owned by the integrator. The handler core below writes a
// maskStyleValues carrier (value types only: strings). The integrator
// patch adds the same nine string fields to ResolvedStyle, rewires
// applyMaskProps to copy between the struct fields and the carrier
// (exact code is in the phase 101.5 report), registers applyMaskProps
// in styleGroups, adds the -webkit-mask aliases to cascadeProperty /
// normalizeVendorPrefix, and gates validCascadeValue on
// validMaskCascadeValue. Until then applyMaskProps validates and
// claims the properties without storing them, so a masked document
// paints exactly like the control (rows stay Open; see
// internal/convert/blinkless_masks_test.go).
//
// Upstream reference (Blinkless 12057074894d): style_mask_props.go
// (applyMaskProps field dispatch), style_mask_accept.go (validators
// and shorthand grammar), mask_paint.go (maskDescriptor, layer value
// cycling, resolveMaskLayer), css_behavior_mask_test.go.
package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
)

// maskStyleValues carries the resolved mask longhands. Field names and
// types mirror the proposed ResolvedStyle additions one for one.
type maskStyleValues struct {
	MaskImage     string
	MaskMode      string
	MaskComposite string
	MaskPosition  string
	MaskRepeat    string
	MaskSize      string
	MaskOrigin    string
	MaskClip      string
	// MaskType is the specified alpha/luminance for SVG mask sources;
	// empty means the author did not declare it (upstream default).
	MaskType string
}

// defaultMaskStyleValues returns the CSS initial values.
func defaultMaskStyleValues() maskStyleValues {
	return maskStyleValues{ //nolint:exhaustruct // every field is an initial value
		MaskImage:     cssDisplayNone,
		MaskMode:      maskModeMatchSource,
		MaskComposite: maskCompositeAdd,
		MaskPosition:  maskInitialPosition,
		MaskRepeat:    maskRepeatRepeat,
		MaskSize:      "auto",
		MaskOrigin:    "border-box",
		MaskClip:      "border-box",
		MaskType:      "",
	}
}

const (
	maskModeMatchSource    = "match-source"
	maskModeAlpha          = "alpha"
	maskModeLuminance      = "luminance"
	maskCompositeAdd       = "add"
	maskCompositeSubtract  = "subtract"
	maskCompositeExclude   = "exclude"
	maskCompositeIntersect = "intersect"
	maskRepeatRepeat       = "repeat"
	maskRepeatNoRepeat     = "no-repeat"
	maskInitialPosition    = "0% 0%"

	maskShorthandProperty = "mask"
	maskImageProperty     = "mask-image"
	maskModeProperty      = "mask-mode"
	maskCompositeProperty = "mask-composite"
	maskPositionProperty  = "mask-position"
	maskRepeatProperty    = "mask-repeat"
	maskSizeProperty      = "mask-size"
	maskOriginProperty    = "mask-origin"
	maskClipProperty      = "mask-clip"
	maskTypeProperty      = "mask-type"
)

// maskStyleField returns dst's field pointer for a longhand, or nil.
func maskStyleField(dst *maskStyleValues, prop string) *string {
	switch prop {
	case maskImageProperty:
		return &dst.MaskImage
	case maskModeProperty:
		return &dst.MaskMode
	case maskCompositeProperty:
		return &dst.MaskComposite
	case maskPositionProperty:
		return &dst.MaskPosition
	case maskRepeatProperty:
		return &dst.MaskRepeat
	case maskSizeProperty:
		return &dst.MaskSize
	case maskOriginProperty:
		return &dst.MaskOrigin
	case maskClipProperty:
		return &dst.MaskClip
	case maskTypeProperty:
		return &dst.MaskType
	default:
		return nil
	}
}

func maskStyleInitial(prop string) string {
	// mask-type resolves wide keywords to luminance (upstream
	// style_mask_props.go:136); the untouched stored field stays ""
	// in defaultMaskStyleValues, matching upstream MaskType "".
	if prop == maskTypeProperty {
		return maskModeLuminance
	}

	var values maskStyleValues

	values = defaultMaskStyleValues()
	if field := maskStyleField(&values, prop); field != nil {
		return *field
	}

	return ""
}

// applyMaskProps is the styleGroups-shaped handler. It claims every
// mask property (prefixed spellings normalize to the same longhands)
// and returns false for anything else. A malformed value is claimed
// without writing, so the earlier winner survives; validCascadeValue
// gating (integrator patch) stops it winning at cascade time too.
func applyMaskProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool {
	if !isMaskProperty(prop) {
		return false
	}

	dst := maskStyleValues{
		MaskImage: style.MaskImage, MaskMode: style.MaskMode,
		MaskComposite: style.MaskComposite, MaskPosition: style.MaskPosition,
		MaskRepeat: style.MaskRepeat, MaskSize: style.MaskSize,
		MaskOrigin: style.MaskOrigin, MaskClip: style.MaskClip, MaskType: style.MaskType,
	}

	var parentValues *maskStyleValues

	if parent != nil {
		parentValues = &maskStyleValues{
			MaskImage: parent.MaskImage, MaskMode: parent.MaskMode,
			MaskComposite: parent.MaskComposite, MaskPosition: parent.MaskPosition,
			MaskRepeat: parent.MaskRepeat, MaskSize: parent.MaskSize,
			MaskOrigin: parent.MaskOrigin, MaskClip: parent.MaskClip, MaskType: parent.MaskType,
		}
	}

	ok := applyMaskValues(&dst, parentValues, prop, value, hasParent)
	style.MaskImage, style.MaskMode = dst.MaskImage, dst.MaskMode
	style.MaskComposite, style.MaskPosition = dst.MaskComposite, dst.MaskPosition
	style.MaskRepeat, style.MaskSize = dst.MaskRepeat, dst.MaskSize
	style.MaskOrigin, style.MaskClip, style.MaskType = dst.MaskOrigin, dst.MaskClip, dst.MaskType

	return ok
}

// applyMaskValues is the handler core. dst receives the new values;
// parent supplies inherit/unset resolution. Returns true when prop
// is a mask property, whether or not the value was accepted.
func applyMaskValues(dst, parent *maskStyleValues, prop, value string, hasParent bool) bool {
	base, known := canonicalMaskProperty(prop)
	if !known {
		return false
	}

	webkit := strings.HasPrefix(prop, "-webkit-")

	if base == maskShorthandProperty {
		applyMaskShorthand(dst, parent, value, webkit, hasParent)

		return true
	}

	field := maskStyleField(dst, base)
	if field == nil {
		return false
	}

	trimmed := strings.TrimSpace(value)

	var parentValue string

	if parent != nil {
		if parentField := maskStyleField(parent, base); parentField != nil {
			parentValue = *parentField
		}
	}

	if wide, ok := cssWideValue(trimmed, parentValue, maskStyleInitial(base), hasParent); ok {
		*field = wide

		return true
	}

	if !validMaskLonghandValue(base, webkit, trimmed) {
		return true // malformed: keep the earlier winner
	}

	if base == maskCompositeProperty && webkit {
		trimmed = remapWebkitMaskCompositeValue(trimmed)
	}

	if maskStyleLowercase(base) {
		trimmed = strings.ToLower(trimmed)
	}

	*field = trimmed

	return true
}

func maskStyleLowercase(prop string) bool {
	switch prop {
	case maskModeProperty, maskCompositeProperty, maskRepeatProperty,
		maskOriginProperty, maskClipProperty, maskTypeProperty:
		return true
	default:
		return false
	}
}

// isMaskProperty reports whether prop is any spelling in rows 101.5.1-18.
// canonicalMaskProperty (mask_webkit.go) carries the spelling table:
// the five webkit longhands alias the standard fields, and there is
// no -webkit-mask-type or -webkit-mask-mode spelling upstream.
func isMaskProperty(prop string) bool {
	_, known := canonicalMaskProperty(prop)

	return known
}

// --- cascade validation -------------------------------------------------

// validMaskCascadeValue gates mask declarations before the cascade
// picks a winner, so a malformed later declaration cannot evict an
// earlier valid one. Wire it into validCascadeValue for every name
// isMaskProperty accepts (integrator patch). var() and CSS-wide
// keywords pass; they resolve after substitution like every family.
func validMaskCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	webkit := strings.HasPrefix(prop, "-webkit-")
	base := strings.TrimPrefix(prop, "-webkit-")
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return false
	}

	if base == maskShorthandProperty {
		_, ok := parseMaskShorthandList(trimmed, webkit)

		return ok
	}

	if !isMaskProperty(prop) {
		return true
	}

	return validMaskLonghandValue(base, webkit, trimmed)
}

func validMaskLonghandValue(base string, webkit bool, value string) bool {
	switch base {
	case maskImageProperty:
		return validMaskImageList(value)
	case maskModeProperty:
		return maskLayerListAccepted(value, func(layer string) bool {
			switch strings.ToLower(strings.TrimSpace(layer)) {
			case maskModeMatchSource, maskModeAlpha, maskModeLuminance:
				return true
			default:
				return false
			}
		})
	case maskCompositeProperty:
		return maskLayerListAccepted(value, func(layer string) bool {
			_, ok := maskCompositeKeyword(layer)

			return ok
		})
	case maskTypeProperty:
		return maskTypeValueAccepted(value)
	case maskOriginProperty:
		return maskLayerListAccepted(value, func(layer string) bool {
			return validMaskBoxToken(layer, webkit)
		})
	case maskClipProperty:
		return maskLayerListAccepted(value, func(layer string) bool {
			if !webkit && strings.EqualFold(strings.TrimSpace(layer), "no-clip") {
				return true
			}

			return validMaskBoxToken(layer, webkit)
		})
	case maskRepeatProperty:
		return maskLayerListAccepted(value, validMaskRepeatLayer)
	case maskSizeProperty:
		return maskLayerListAccepted(value, validMaskSizeLayer)
	case maskPositionProperty:
		return maskLayerListAccepted(value, validMaskPositionLayer)
	default:
		return false
	}
}

func maskLayerListAccepted(value string, accepted func(string) bool) bool {
	layers := splitCommaLayers(value)
	if len(layers) == 0 {
		return false
	}

	for _, layer := range layers {
		if !accepted(strings.TrimSpace(layer)) {
			return false
		}
	}

	return true
}

// validMaskImageList accepts none, url(...), *-gradient(...) and a
// non-empty image-set(...) per layer (upstream
// maskImageLayerValueAccepted subset). Anything else, including a
// bare function name like not-an-image(), is rejected.
func validMaskImageList(value string) bool {
	return maskLayerListAccepted(value, func(layer string) bool {
		if layer == "" {
			return false
		}

		lower := strings.ToLower(layer)

		switch {
		case strings.EqualFold(layer, cssDisplayNone):
			return true
		case strings.HasPrefix(lower, "url("):
			return strings.HasSuffix(layer, ")") && len(layer) > len("url()")
		case strings.HasPrefix(lower, "image-set("):
			if !strings.HasSuffix(layer, ")") {
				return false
			}

			inner := strings.TrimSpace(layer[len("image-set(") : len(layer)-1])

			return inner != ""
		case isGradientFunc(layer):
			return true
		default:
			return false
		}
	})
}

func validMaskBoxToken(token string, webkit bool) bool {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case "border-box", "padding-box", "content-box":
		return true
	case "fill-box", "stroke-box", "view-box":
		return !webkit
	default:
		return false
	}
}

func validMaskRepeatLayer(layer string) bool {
	tokens := strings.Fields(strings.ToLower(layer))
	if len(tokens) == 0 || len(tokens) > 2 {
		return false
	}

	for _, token := range tokens {
		switch token {
		case maskRepeatRepeat, maskRepeatNoRepeat, "repeat-x", "repeat-y", "space", "round":
		default:
			return false
		}
	}

	if len(tokens) == 2 {
		for _, token := range tokens {
			if token == "repeat-x" || token == "repeat-y" {
				return false
			}
		}
	}

	return true
}

func validMaskSizeLayer(layer string) bool {
	lower := strings.ToLower(strings.TrimSpace(layer))
	if lower == "cover" || lower == "contain" {
		return true
	}

	tokens := strings.Fields(lower)
	if len(tokens) == 0 || len(tokens) > 2 {
		return false
	}

	for _, token := range tokens {
		if token == "auto" {
			continue
		}

		value, _, ok := css.ParseLength(token)
		if !ok || value < 0 {
			return false
		}
	}

	return true
}

func validMaskPositionLayer(layer string) bool {
	tokens := strings.Fields(strings.ToLower(layer))
	if len(tokens) == 0 || len(tokens) > 4 {
		return false
	}

	for _, token := range tokens {
		switch token {
		case "left", "right", "center", "top", "bottom":
			continue
		}

		if _, _, ok := css.ParseLength(token); !ok {
			return false
		}
	}

	return true
}

// maskCompositeKeyword maps one composite layer to the standard
// mask-composite keyword. The four renames mirror upstream
// webkitMaskCompositeKeyword (style_mask_accept.go); the remaining
// Porter-Duff operators and the standard keywords pass through.
// Note: upstream keeps the grammars spellings apart (standard rejects
// source-over, -webkit- rejects add); this local gate accepts the
// union and the handler maps, which is the documented simplification
// until the integrator splits the cascade gate by original spelling.
func maskCompositeKeyword(layer string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(layer)) {
	case "source-over":
		return maskCompositeAdd, true
	case "source-out":
		return maskCompositeSubtract, true
	case "source-in":
		return maskCompositeIntersect, true
	case "xor":
		return maskCompositeExclude, true
	case maskCompositeAdd, maskCompositeSubtract, maskCompositeIntersect, maskCompositeExclude,
		"source-atop", "destination-over", "destination-in", "destination-out",
		"destination-atop", clearKeyword, "copy":
		return strings.ToLower(strings.TrimSpace(layer)), true
	default:
		return "", false
	}
}

func remapWebkitMaskCompositeValue(value string) string {
	layers := splitCommaLayers(value)
	if len(layers) == 0 {
		return value
	}

	for idx, layer := range layers {
		mapped, ok := maskCompositeKeyword(layer)
		if !ok {
			return value
		}

		layers[idx] = mapped
	}

	return strings.Join(layers, ", ")
}

// --- mask shorthand -----------------------------------------------------

// maskShorthandLayer is one parsed shorthand layer with spec defaults.
type maskShorthandLayer struct {
	image     string
	mode      string
	position  string
	size      string
	repeat    string
	origin    string
	clip      string
	composite string
}

// applyMaskShorthand expands mask / -webkit-mask into the longhands.
// A malformed shorthand leaves every field untouched.
func applyMaskShorthand(dst, parent *maskStyleValues, value string, webkit, hasParent bool) {
	trimmed := strings.TrimSpace(value)

	// CSS-wide keywords reset (or inherit) every longhand at once.
	if _, ok := cssWideValue(trimmed, "", "", hasParent); ok {
		defaults := defaultMaskStyleValues()
		if parent != nil && hasParent && tableWideKeyword(strings.ToLower(trimmed)) {
			// inherit/unset on the shorthand copies the parent lists.
			if lower := strings.ToLower(trimmed); lower == inheritKeyword || lower == cssKeywordUnset {
				*dst = *parent

				return
			}
		}

		*dst = defaults

		return
	}

	layers, ok := parseMaskShorthandList(trimmed, webkit)
	if !ok || len(layers) == 0 {
		return
	}

	join := func(pick func(maskShorthandLayer) string) string {
		parts := make([]string, len(layers))
		for idx, layer := range layers {
			parts[idx] = pick(layer)
		}

		return strings.Join(parts, ", ")
	}

	dst.MaskImage = join(func(layer maskShorthandLayer) string { return layer.image })
	dst.MaskMode = join(func(layer maskShorthandLayer) string { return layer.mode })
	dst.MaskPosition = join(func(layer maskShorthandLayer) string { return layer.position })
	dst.MaskSize = join(func(layer maskShorthandLayer) string { return layer.size })
	dst.MaskRepeat = join(func(layer maskShorthandLayer) string { return layer.repeat })
	dst.MaskOrigin = join(func(layer maskShorthandLayer) string { return layer.origin })
	dst.MaskClip = join(func(layer maskShorthandLayer) string { return layer.clip })
	dst.MaskComposite = join(func(layer maskShorthandLayer) string { return layer.composite })
}

// parseMaskShorthandList parses the comma-separated mask layer list.
// Grammar per layer (local subset of upstream parseMaskShorthand):
// image, mode, composite, repeat (1-2 tokens), one or two box tokens
// (with no-clip for the unprefixed spelling), a position run, and an
// optional "/" size run that must follow the position. Unknown or
// duplicated components reject the whole shorthand.
func parseMaskShorthandList(value string, webkit bool) ([]maskShorthandLayer, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.HasPrefix(trimmed, ",") || strings.HasSuffix(trimmed, ",") {
		return nil, false
	}

	parts := splitCommaLayers(trimmed)
	if len(parts) == 0 {
		return nil, false
	}

	layers := make([]maskShorthandLayer, 0, len(parts))

	for _, part := range parts {
		layer, ok := parseMaskShorthandLayer(strings.TrimSpace(part), webkit)
		if !ok {
			return nil, false
		}

		layers = append(layers, layer)
	}

	return layers, true
}

func parseMaskShorthandLayer(part string, webkit bool) (maskShorthandLayer, bool) {
	layer := maskShorthandLayer{ //nolint:exhaustruct // defaults filled below
		image:     cssDisplayNone,
		mode:      maskModeMatchSource,
		position:  maskInitialPosition,
		size:      "auto",
		repeat:    maskRepeatRepeat,
		origin:    "border-box",
		clip:      "border-box",
		composite: maskCompositeAdd,
	}

	tokens := maskLayerTokens(part)
	if len(tokens) == 0 {
		return layer, false
	}

	var (
		positionTokens []string
		repeatTokens   []string
		boxes          []string
		imageSeen      bool
		modeSeen       bool
		compositeSeen  bool
		noClip         bool
		afterSlash     bool
		sizeSeen       bool
	)

	flushPosition := func() bool {
		if len(positionTokens) == 0 {
			return true
		}

		joined := strings.Join(positionTokens, " ")
		if !validMaskPositionLayer(joined) {
			return false
		}

		layer.position = joined
		positionTokens = nil

		return true
	}

	for idx := 0; idx < len(tokens); idx++ {
		token := tokens[idx]
		lower := strings.ToLower(token)

		if afterSlash && validMaskSizeToken(lower) {
			if sizeSeen && len(strings.Fields(layer.size)) >= 2 {
				return layer, false
			}

			if sizeSeen {
				layer.size += " " + token
			} else {
				layer.size = token
				sizeSeen = true
			}

			continue
		}

		// A non-size token ends the size run (repeat, box, mode and
		// composite may still follow the size in the shorthand).
		afterSlash = false

		switch {
		case token == "/":
			if len(positionTokens) == 0 || sizeSeen {
				return layer, false
			}

			if !flushPosition() {
				return layer, false
			}

			afterSlash = true
		case isMaskImageToken(token) && !imageSeen:
			imageSeen = true
			layer.image = token
		case lower == maskModeAlpha || lower == maskModeLuminance || lower == maskModeMatchSource:
			if modeSeen {
				return layer, false
			}

			modeSeen = true
			layer.mode = lower
		case isMaskCompositeToken(lower):
			if compositeSeen {
				return layer, false
			}

			mapped, _ := maskCompositeKeyword(lower)
			compositeSeen = true
			layer.composite = mapped
		case isMaskRepeatToken(lower):
			if len(repeatTokens) >= 2 {
				return layer, false
			}

			repeatTokens = append(repeatTokens, lower)
		case validMaskBoxToken(token, webkit):
			if len(boxes) >= 2 {
				return layer, false
			}

			boxes = append(boxes, lower)
		case !webkit && lower == "no-clip":
			if noClip {
				return layer, false
			}

			noClip = true
		case isMaskPositionToken(lower):
			if len(repeatTokens) > 0 {
				return layer, false
			}

			positionTokens = append(positionTokens, lower)

			if len(positionTokens) > 4 {
				return layer, false
			}
		default:
			return layer, false
		}
	}

	if afterSlash && !sizeSeen {
		return layer, false
	}

	if !flushPosition() {
		return layer, false
	}

	if len(repeatTokens) == 2 && (repeatTokens[0] == "repeat-x" || repeatTokens[0] == "repeat-y" ||
		repeatTokens[1] == "repeat-x" || repeatTokens[1] == "repeat-y") {
		return layer, false
	}

	if len(repeatTokens) > 0 {
		layer.repeat = strings.Join(repeatTokens, " ")
	}

	// One box sets origin and clip; the second box overrides clip
	// (upstream applyMaskShorthandBoxDefaults).
	if len(boxes) > 0 {
		layer.origin = boxes[0]
		layer.clip = boxes[0]
	}

	if len(boxes) == 2 {
		layer.clip = boxes[1]
	}

	if noClip {
		layer.clip = "no-clip"
	}

	return layer, true
}

// maskLayerTokens splits one shorthand layer on top-level spaces,
// keeping parenthesized functions intact and emitting "/" as its own
// token so `center/cover` and `center / cover` parse alike.
func maskLayerTokens(part string) []string {
	var tokens []string

	depth := 0
	start := -1

	flush := func(end int) {
		if start >= 0 && end > start {
			tokens = append(tokens, part[start:end])
		}

		start = -1
	}

	for idx := 0; idx < len(part); idx++ {
		char := part[idx]

		switch char {
		case '(':
			depth++

			if start < 0 {
				start = idx
			}
		case ')':
			if depth > 0 {
				depth--
			}
		case '/':
			if depth == 0 {
				flush(idx)
				tokens = append(tokens, "/")

				continue
			}

			if start < 0 {
				start = idx
			}
		case ' ', '\t', '\n':
			if depth == 0 {
				flush(idx)

				continue
			}

			if start < 0 {
				start = idx
			}
		default:
			if start < 0 {
				start = idx
			}
		}
	}

	flush(len(part))

	return tokens
}

func isMaskImageToken(token string) bool {
	lower := strings.ToLower(token)

	return strings.EqualFold(token, cssDisplayNone) ||
		strings.HasPrefix(lower, "url(") ||
		strings.HasPrefix(lower, "image-set(") ||
		isGradientFunc(token)
}

func isMaskCompositeToken(lower string) bool {
	_, ok := maskCompositeKeyword(lower)

	return ok
}

func isMaskRepeatToken(lower string) bool {
	switch lower {
	case maskRepeatRepeat, maskRepeatNoRepeat, "repeat-x", "repeat-y", "space", "round":
		return true
	default:
		return false
	}
}

func isMaskPositionToken(lower string) bool {
	switch lower {
	case "left", "right", "center", "top", "bottom":
		return true
	}

	_, _, ok := css.ParseLength(lower)

	return ok
}

func validMaskSizeToken(lower string) bool {
	if lower == "cover" || lower == "contain" || lower == "auto" {
		return true
	}

	value, _, ok := css.ParseLength(lower)

	return ok && value >= 0
}

// --- paint-side helpers -------------------------------------------------

// maskImageEnabled reports whether a mask-image list paints anything
// (upstream maskImageEnabled fast path: "" and a lone "none" never do).
func maskImageEnabled(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, cssDisplayNone) {
		return false
	}

	layers := splitCommaLayers(trimmed)
	for _, layer := range layers {
		if !strings.EqualFold(strings.TrimSpace(layer), cssDisplayNone) {
			return true
		}
	}

	return false
}

// maskLayerValues is one layer with every longhand resolved by
// cycling the comma lists (upstream maskLayerValue rule).
type maskLayerValues struct {
	Source    string
	Mode      string
	Composite string
	Position  string
	Repeat    string
	Size      string
	Origin    string
	Clip      string
}

// maskLayersFromValues expands the carrier into per-layer values.
func maskLayersFromValues(values maskStyleValues) []maskLayerValues {
	if !maskImageEnabled(values.MaskImage) {
		return nil
	}

	images := splitCommaLayers(values.MaskImage)
	layers := make([]maskLayerValues, 0, len(images))

	for idx, source := range images {
		layers = append(layers, maskLayerValues{ //nolint:exhaustruct // resolved layer record
			Source:    strings.TrimSpace(source),
			Mode:      maskLayerValue(values.MaskMode, idx, maskModeMatchSource),
			Composite: maskLayerValue(values.MaskComposite, idx, maskCompositeAdd),
			Position:  maskLayerValue(values.MaskPosition, idx, maskInitialPosition),
			Repeat:    maskLayerValue(values.MaskRepeat, idx, maskRepeatRepeat),
			Size:      maskLayerValue(values.MaskSize, idx, "auto"),
			Origin:    maskLayerValue(values.MaskOrigin, idx, "border-box"),
			Clip:      maskLayerValue(values.MaskClip, idx, "border-box"),
		})
	}

	return layers
}

func maskLayerValue(list string, index int, initial string) string {
	values := splitCommaLayers(list)
	if len(values) == 0 {
		return initial
	}

	return strings.TrimSpace(values[index%len(values)])
}

// resolvedMaskLayer is a layer whose raster bytes were fetched through
// the existing image cache. Data is nil for a missing resource, a
// gradient source (no local rasterizer; see report) or a none layer:
// the paint hook treats nil data as a fully transparent layer, so a
// missing mask terminates safely and leaves siblings untouched.
type resolvedMaskLayer struct {
	Source    string
	Mode      string
	Composite string
	Data      []byte
	Width     int
	Height    int
}

// resolveMaskLayers fetches each layer through engine.resolveImage
// (cached, one fetch per source). It allocates no new decode path.
func (e *engine) resolveMaskLayers(values maskStyleValues) []resolvedMaskLayer {
	layers := maskLayersFromValues(values)
	if len(layers) == 0 {
		return nil
	}

	resolved := make([]resolvedMaskLayer, 0, len(layers))

	for _, layer := range layers {
		entry := resolvedMaskLayer{ //nolint:exhaustruct // Data stays nil until fetched
			Source:    layer.Source,
			Mode:      effectiveMaskSampleMode(layer.Mode, values.MaskType, maskSourceHasFragment(layer.Source)),
			Composite: layer.Composite,
		}

		if e != nil && !isGradientFunc(layer.Source) {
			if target := backgroundImageSrc(layer.Source); target != "" {
				if ref := e.resolveImage(target); ref != nil {
					entry.Data = ref.data
					entry.Width = ref.w
					entry.Height = ref.h
				}
			}
		}

		resolved = append(resolved, entry)
	}

	return resolved
}

// maskSampleAlpha converts one decoded pixel (0..1 channels) to a
// mask alpha under mode. Alpha uses the pixel alpha; luminance uses
// relative luminance times alpha (upstream svg maskPixelAlpha,
// Rec.709 coefficients, sRGB gamma space unless linearrgb).
// match-source resolves to alpha for raster images (upstream
// resolveRasterMaskLayer) and to the mask-type for SVG sources; the
// caller passes alpha/luminance here after that resolution.
func maskSampleAlpha(mode string, red, green, blue, alpha float64) float64 {
	if strings.EqualFold(strings.TrimSpace(mode), maskModeLuminance) {
		lum := 0.2126*red + 0.7152*green + 0.0722*blue

		return clampMaskAlpha(lum * alpha)
	}

	return clampMaskAlpha(alpha)
}

func clampMaskAlpha(alpha float64) float64 {
	if alpha < 0 {
		return 0
	}

	if alpha > 1 {
		return 1
	}

	return alpha
}

// composeMaskAlpha folds one layer alpha (next) into the accumulated
// mask alpha (acc) under a mask-composite operation. add is
// source-over; subtract keeps acc outside next; intersect keeps
// only the overlap; exclude is the symmetric difference. Unknown
// operators (the unmapped Porter-Duff spellings) fall back to add.
func composeMaskAlpha(composite string, acc, next float64) float64 {
	acc = clampMaskAlpha(acc)
	next = clampMaskAlpha(next)

	switch strings.ToLower(strings.TrimSpace(composite)) {
	case maskCompositeSubtract:
		return clampMaskAlpha(acc * (1 - next))
	case maskCompositeIntersect:
		return clampMaskAlpha(acc * next)
	case maskCompositeExclude:
		return clampMaskAlpha(acc + next - 2*acc*next)
	default:
		return clampMaskAlpha(acc + next - acc*next)
	}
}

// composeMaskAlphas folds sampled per-layer alphas at one point into
// the final mask alpha. The first layer is the base; each later
// layer applies its own composite. This is the sampling core the
// reported paint hook (paint_groups.go closeReady plus a pdf soft
// mask writer patch) consumes per pixel; the hook itself cannot
// land until internal/pdf grows an ExtGState /SMask API.
func composeMaskAlphas(samples []float64, composites []string) float64 {
	if len(samples) == 0 {
		return 0
	}

	acc := clampMaskAlpha(samples[0])

	for idx := 1; idx < len(samples); idx++ {
		composite := maskCompositeAdd
		if idx < len(composites) {
			composite = composites[idx]
		}

		acc = composeMaskAlpha(composite, acc, samples[idx])
	}

	return acc
}
