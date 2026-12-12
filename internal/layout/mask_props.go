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
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/svg"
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
	return maskStyleValues{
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

	maskBoxFill           = "fill-box"
	maskBoxView           = "view-box"
	maskBoxStroke         = "stroke-box"
	maskRepeatMaxTokens   = 2
	maskBoxMaxTokens      = 2
	maskSizeMaxTokens     = 2
	maskPositionMaxTokens = 4
	maskRootHintCapacity  = 4
	maskOpaqueChannel     = 255
	maskLuminanceRed      = 0.2126
	maskLuminanceGreen    = 0.7152
	maskLuminanceBlue     = 0.0722
)

// maskStyleField returns dst's field pointer for a longhand, or nil.
func maskStyleField(dst *maskStyleValues, prop string) *string {
	if field := maskStyleFieldPrimary(dst, prop); field != nil {
		return field
	}

	return maskStyleFieldSecondary(dst, prop)
}

func maskStyleFieldPrimary(dst *maskStyleValues, prop string) *string {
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
	default:
		return nil
	}
}

func maskStyleFieldSecondary(dst *maskStyleValues, prop string) *string {
	switch prop {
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

	values := defaultMaskStyleValues()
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

	applied := applyMaskValues(&dst, parentValues, prop, value, hasParent)
	style.MaskImage, style.MaskMode = dst.MaskImage, dst.MaskMode
	style.MaskComposite, style.MaskPosition = dst.MaskComposite, dst.MaskPosition
	style.MaskRepeat, style.MaskSize = dst.MaskRepeat, dst.MaskSize
	style.MaskOrigin, style.MaskClip, style.MaskType = dst.MaskOrigin, dst.MaskClip, dst.MaskType

	return applied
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

	parentValue := maskParentValue(parent, base)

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

func maskParentValue(parent *maskStyleValues, base string) string {
	if parent == nil {
		return ""
	}

	if parentField := maskStyleField(parent, base); parentField != nil {
		return *parentField
	}

	return ""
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

func validMaskModeLayer(layer string) bool {
	switch strings.ToLower(strings.TrimSpace(layer)) {
	case maskModeMatchSource, maskModeAlpha, maskModeLuminance:
		return true
	default:
		return false
	}
}

func validMaskCompositeLayer(layer string) bool {
	_, ok := maskCompositeKeyword(layer)

	return ok
}

func validMaskClipLayer(layer string, webkit bool) bool {
	if !webkit && strings.EqualFold(strings.TrimSpace(layer), "no-clip") {
		return true
	}

	return validMaskBoxToken(layer, webkit)
}

func validMaskLonghandValue(base string, webkit bool, value string) bool {
	if matched, valid := validMaskLonghandPrimary(base, webkit, value); matched {
		return valid
	}

	if matched, valid := validMaskLonghandSecondary(base, webkit, value); matched {
		return valid
	}

	return false
}

func validMaskLonghandPrimary(base string, _ bool, value string) (bool, bool) {
	switch base {
	case maskImageProperty:
		return true, validMaskImageList(value)
	case maskModeProperty:
		return true, maskLayerListAccepted(value, validMaskModeLayer)
	case maskCompositeProperty:
		return true, maskLayerListAccepted(value, validMaskCompositeLayer)
	case maskTypeProperty:
		return true, maskTypeValueAccepted(value)
	default:
		return false, false
	}
}

func validMaskLonghandSecondary(base string, webkit bool, value string) (bool, bool) {
	switch base {
	case maskOriginProperty:
		return true, maskLayerListAccepted(value, func(layer string) bool {
			return validMaskBoxToken(layer, webkit)
		})
	case maskClipProperty:
		return true, maskLayerListAccepted(value, func(layer string) bool {
			return validMaskClipLayer(layer, webkit)
		})
	case maskRepeatProperty:
		return true, maskLayerListAccepted(value, validMaskRepeatLayer)
	case maskSizeProperty:
		return true, maskLayerListAccepted(value, validMaskSizeLayer)
	case maskPositionProperty:
		return true, maskLayerListAccepted(value, validMaskPositionLayer)
	default:
		return false, false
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
	case maskBoxFill, maskBoxStroke, maskBoxView:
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
		case maskRepeatRepeat, maskRepeatNoRepeat, "repeat-x", "repeat-y", "space", cornerShapeKeywordRound:
		default:
			return false
		}
	}

	if len(tokens) == maskRepeatMaxTokens {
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
	layer := maskShorthandLayer{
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

	state := maskShorthandParseState{
		layer:          layer,
		webkit:         webkit,
		positionTokens: nil,
		repeatTokens:   nil,
		boxes:          nil,
		imageSeen:      false,
		modeSeen:       false,
		compositeSeen:  false,
		noClip:         false,
		afterSlash:     false,
		sizeSeen:       false,
	}

	for _, token := range tokens {
		if !state.applyToken(token) {
			return state.layer, false
		}
	}

	return state.finish()
}

type maskShorthandParseState struct {
	layer          maskShorthandLayer
	webkit         bool
	positionTokens []string
	repeatTokens   []string
	boxes          []string
	imageSeen      bool
	modeSeen       bool
	compositeSeen  bool
	noClip         bool
	afterSlash     bool
	sizeSeen       bool
}

func (state *maskShorthandParseState) applyToken(token string) bool {
	lower := strings.ToLower(token)

	if handled, ok := state.applySizeToken(token, lower); handled {
		return ok
	}

	state.afterSlash = false

	if handled, ok := state.applySlashToken(token); handled {
		return ok
	}

	if handled, ok := state.applyNamedToken(token, lower); handled {
		return ok
	}

	if handled, ok := state.applyRepeatBoxToken(token, lower); handled {
		return ok
	}

	if handled, ok := state.applyPositionToken(lower); handled {
		return ok
	}

	return false
}

func (state *maskShorthandParseState) applySizeToken(token, lower string) (bool, bool) {
	if !state.afterSlash || !validMaskSizeToken(lower) {
		return false, true
	}

	if state.sizeSeen && len(strings.Fields(state.layer.size)) >= maskSizeMaxTokens {
		return true, false
	}

	if state.sizeSeen {
		state.layer.size += " " + token
	} else {
		state.layer.size = token
		state.sizeSeen = true
	}

	return true, true
}

func (state *maskShorthandParseState) applySlashToken(token string) (bool, bool) {
	if token != "/" {
		return false, true
	}

	if len(state.positionTokens) == 0 || state.sizeSeen {
		return true, false
	}

	if !state.flushPosition() {
		return true, false
	}

	state.afterSlash = true

	return true, true
}

func (state *maskShorthandParseState) applyNamedToken(token, lower string) (bool, bool) {
	switch {
	case isMaskImageToken(token) && !state.imageSeen:
		state.imageSeen = true
		state.layer.image = token

		return true, true
	case lower == maskModeAlpha || lower == maskModeLuminance || lower == maskModeMatchSource:
		if state.modeSeen {
			return true, false
		}

		state.modeSeen = true
		state.layer.mode = lower

		return true, true
	case isMaskCompositeToken(lower):
		if state.compositeSeen {
			return true, false
		}

		mapped, _ := maskCompositeKeyword(lower)
		state.compositeSeen = true
		state.layer.composite = mapped

		return true, true
	default:
		return false, true
	}
}

func (state *maskShorthandParseState) applyRepeatBoxToken(token, lower string) (bool, bool) {
	switch {
	case isMaskRepeatToken(lower):
		if len(state.repeatTokens) >= maskRepeatMaxTokens {
			return true, false
		}

		state.repeatTokens = append(state.repeatTokens, lower)

		return true, true
	case validMaskBoxToken(token, state.webkit):
		if len(state.boxes) >= maskBoxMaxTokens {
			return true, false
		}

		state.boxes = append(state.boxes, lower)

		return true, true
	case !state.webkit && lower == "no-clip":
		if state.noClip {
			return true, false
		}

		state.noClip = true

		return true, true
	default:
		return false, true
	}
}

func (state *maskShorthandParseState) applyPositionToken(lower string) (bool, bool) {
	if !isMaskPositionToken(lower) {
		return false, true
	}

	if len(state.repeatTokens) > 0 {
		return true, false
	}

	state.positionTokens = append(state.positionTokens, lower)

	if len(state.positionTokens) > maskPositionMaxTokens {
		return true, false
	}

	return true, true
}

func (state *maskShorthandParseState) flushPosition() bool {
	if len(state.positionTokens) == 0 {
		return true
	}

	joined := strings.Join(state.positionTokens, " ")

	if !validMaskPositionLayer(joined) {
		return false
	}

	state.layer.position = joined
	state.positionTokens = nil

	return true
}

func (state *maskShorthandParseState) finish() (maskShorthandLayer, bool) {
	if state.afterSlash && !state.sizeSeen {
		return state.layer, false
	}

	if !state.flushPosition() {
		return state.layer, false
	}

	if maskRepeatPairInvalid(state.repeatTokens) {
		return state.layer, false
	}

	if len(state.repeatTokens) > 0 {
		state.layer.repeat = strings.Join(state.repeatTokens, " ")
	}

	// One box sets origin and clip; the second box overrides clip
	// (upstream applyMaskShorthandBoxDefaults).
	if len(state.boxes) > 0 {
		state.layer.origin = state.boxes[0]
		state.layer.clip = state.boxes[0]
	}

	if len(state.boxes) == maskBoxMaxTokens {
		state.layer.clip = state.boxes[1]
	}

	if state.noClip {
		state.layer.clip = "no-clip"
	}

	return state.layer, true
}

func maskRepeatPairInvalid(repeatTokens []string) bool {
	if len(repeatTokens) != maskRepeatMaxTokens {
		return false
	}

	for _, token := range repeatTokens {
		if token == "repeat-x" || token == "repeat-y" {
			return true
		}
	}

	return false
}

// maskLayerTokens splits one shorthand layer on top-level spaces,
// keeping parenthesized functions intact and emitting "/" as its own
// token so `center/cover` and `center / cover` parse alike.
func maskLayerTokens(part string) []string {
	scanner := maskTokenScanner{
		part:   part,
		tokens: nil,
		depth:  0,
		start:  -1,
	}

	for idx := range len(part) {
		scanner.scanByte(idx)
	}

	scanner.flush(len(part))

	return scanner.tokens
}

type maskTokenScanner struct {
	part   string
	tokens []string
	depth  int
	start  int
}

func (scanner *maskTokenScanner) flush(end int) {
	if scanner.start >= 0 && end > scanner.start {
		scanner.tokens = append(scanner.tokens, scanner.part[scanner.start:end])
	}

	scanner.start = -1
}

func (scanner *maskTokenScanner) scanByte(idx int) {
	switch scanner.part[idx] {
	case '(':
		scanner.scanOpenParen(idx)
	case ')':
		scanner.scanCloseParen()
	case '/':
		scanner.scanSlash(idx)
	case ' ', '\t', '\n':
		scanner.scanSpace(idx)
	default:
		scanner.scanPlain(idx)
	}
}

func (scanner *maskTokenScanner) ensureStart(idx int) {
	if scanner.start < 0 {
		scanner.start = idx
	}
}

func (scanner *maskTokenScanner) scanOpenParen(idx int) {
	scanner.depth++
	scanner.ensureStart(idx)
}

func (scanner *maskTokenScanner) scanCloseParen() {
	if scanner.depth > 0 {
		scanner.depth--
	}
}

func (scanner *maskTokenScanner) scanSlash(idx int) {
	if scanner.depth == 0 {
		scanner.flush(idx)

		scanner.tokens = append(scanner.tokens, "/")

		return
	}

	scanner.ensureStart(idx)
}

func (scanner *maskTokenScanner) scanSpace(idx int) {
	if scanner.depth == 0 {
		scanner.flush(idx)

		return
	}

	scanner.ensureStart(idx)
}

func (scanner *maskTokenScanner) scanPlain(idx int) {
	scanner.ensureStart(idx)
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
	case maskRepeatRepeat, maskRepeatNoRepeat, "repeat-x", "repeat-y", "space", cornerShapeKeywordRound:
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
		layers = append(layers, maskLayerValues{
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
//
// Fragment sources (mask-image:url(...#id)) take the SVG mask branch
// instead, mirroring upstream resolveMaskLayer (mask_paint.go:243-259
// there): splitMaskSourceURL separates the fragment, and a non-empty
// fragment resolves through svg.RasterizeMask by mask element id.
// The effective mode already encodes the precedence upstream applies
// in resolveSVGMaskLayer (mask_paint.go:261-295 there): an explicit
// mask-mode wins, a specified CSS mask-type replaces match-source,
// and an empty result passes match-source through to the SVG
// rasterizer, where the mask element itself decides. Non-fragment
// sources keep the raster path above byte-identical.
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

		e.fetchMaskLayerData(&entry, layer.Source)

		resolved = append(resolved, entry)
	}

	return resolved
}

func (e *engine) fetchMaskLayerData(entry *resolvedMaskLayer, source string) {
	if e == nil || isGradientFunc(source) {
		return
	}

	target := backgroundImageSrc(source)

	if target == "" {
		return
	}

	resource, fragment := splitMaskSourceFragment(target)

	if fragment != "" {
		if data, width, height, ok := e.resolveSVGMaskLayerData(resource, fragment, entry.Mode); ok {
			entry.Data, entry.Width, entry.Height = data, width, height
		}

		return
	}

	if ref := e.resolveImage(target); ref != nil {
		entry.Data = ref.data
		entry.Width = ref.w
		entry.Height = ref.h
	}
}

// splitMaskSourceFragment splits a mask source target at the first
// # into resource and fragment, mirroring upstream
// splitMaskSourceURL (mask_paint.go:315-325 there). A missing or
// trailing bare # yields no fragment, so the raster path handles it
// exactly as before.
func splitMaskSourceFragment(target string) (string, string) {
	idx := strings.IndexByte(target, '#')
	if idx < 0 || idx+1 >= len(target) {
		return target, ""
	}

	return target[:idx], target[idx+1:]
}

// resolveSVGMaskLayerData rasterizes one SVG mask element source.
// An empty resource is a same-document reference: the mask element
// is collected from an inline <svg> in the document (serialized by
// serializeInlineSVG, the same bytes buildInlineSVG rasterizes) and
// the sampled result feeds the normal decoded-layer sampling in
// mask_place.go. When no mask element carries the id, upstream
// leaves the layer unresolved and the group paints unmasked
// (resolveSVGMaskLayer returns the layer with no raster); the local
// pipeline always emits a mask raster once mask-image is enabled,
// so this branch returns a 1x1 opaque carrier instead, which keeps
// the observable result unmasked (every sample is 1) without
// touching mask_place.go. A non-empty resource is fetched raw
// through the image resolver (resolveImage would hand back the
// rasterized PNG, not the SVG source upstream reads from
// ref.sourceData); a fetch or rasterize failure there keeps the
// local legacy outcome (nil data, transparent layer).
func (e *engine) resolveSVGMaskLayerData(resource, fragment, mode string) ([]byte, int, int, bool) {
	if resource == "" {
		if data, w, h, found := e.sameDocSVGMask(fragment, mode); found {
			return data, w, h, true
		}

		if data := svgMaskUnmaskedPNG(); data != nil {
			return data, 1, 1, true
		}

		return nil, 0, 0, false
	}

	if e == nil || !e.hasImageResolver() || e.checkContext() {
		return nil, 0, 0, false
	}

	raw, err := e.resolveImageData(resource)
	if err != nil || len(raw) == 0 {
		return nil, 0, 0, false
	}

	data, w, h, err := svg.RasterizeMask(raw, fragment, 0, 0, mode)
	if err != nil {
		return nil, 0, 0, false
	}

	return data, w, h, true
}

// sameDocSVGMask rasterizes the inline <mask> element with the
// given id for a mode already resolved by effectiveMaskSampleMode.
// Under match-source the element mask-type decides: the cascaded
// mask-type of the mask node (stylesheet or inline style), then its
// style attribute, then its mask-type attribute, mirroring upstream
// svgMaskProperty precedence. Results memoize in the engine image
// cache under a NUL-prefixed key no CSS source can collide with.
func (e *engine) sameDocSVGMask(fragment, mode string) ([]byte, int, int, bool) {
	if e == nil {
		return nil, 0, 0, false
	}

	svgNode, maskNode := e.findSameDocMask(fragment)
	if maskNode == nil {
		return nil, 0, 0, false
	}

	finalMode := e.svgMaskFinalMode(maskNode, mode)

	cacheKey := "\x00svgmask#" + fragment + "|" + finalMode

	if e.imgCache == nil {
		e.imgCache = map[string]*imageRef{}
	}

	if ref, ok := e.imgCache[cacheKey]; ok && ref != nil && len(ref.data) > 0 {
		return ref.data, ref.w, ref.h, true
	}

	data, width, height, err := svg.RasterizeMask(e.serializeInlineSVG(svgNode), fragment, 0, 0, finalMode)
	if err != nil {
		return nil, 0, 0, false
	}

	cachedRef := &imageRef{src: cacheKey, data: data, w: width, h: height} //nolint:exhaustruct // intentional zero fields
	e.imgCache[cacheKey] = cachedRef

	return data, width, height, true
}

func (e *engine) svgMaskFinalMode(maskNode *html.Node, mode string) string {
	finalMode := strings.ToLower(strings.TrimSpace(mode))

	if finalMode != maskModeAlpha && finalMode != maskModeLuminance {
		if elemMode := e.svgMaskElementMode(maskNode); elemMode != "" {
			return elemMode
		}

		return maskModeMatchSource
	}

	return finalMode
}

// findSameDocMask locates the first <mask> element carrying the
// fragment id in document order and its enclosing <svg> node. The
// walk starts at every distinct tree root reachable from the
// resolved style map: climbing from one arbitrary map node is not
// enough, because the map also holds nodes of detached subtrees
// (parser-cloned fragments) whose climb never reaches the document
// root that owns the inline <svg>.
func (e *engine) findSameDocMask(fragment string) (*html.Node, *html.Node) {
	roots := make([]*html.Node, 0, maskRootHintCapacity)
	seen := map[*html.Node]bool{}

	for node := range e.styles {
		root := node

		for root.Parent != nil {
			root = root.Parent
		}

		if !seen[root] {
			seen[root] = true

			roots = append(roots, root)
		}
	}

	var stray *html.Node

	for _, root := range roots {
		svgNode, maskNode := findMaskInTree(root, fragment)
		if maskNode == nil {
			continue
		}

		if svgNode != nil {
			return svgNode, maskNode
		}

		if stray == nil {
			stray = maskNode
		}
	}

	return nil, stray
}

// findMaskInTree walks one tree in document order for a <mask>
// element with the fragment id and returns it with its enclosing
// <svg> node (nil svg when the mask sits outside any svg).
func findMaskInTree(root *html.Node, fragment string) (*html.Node, *html.Node) {
	stack := []*html.Node{root}

	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if node.Type == html.ElementNode && node.Name == "mask" && node.Attribute("id") == fragment {
			for anc := node.Parent; anc != nil; anc = anc.Parent {
				if anc.Name == cssTagSVG {
					return anc, node
				}
			}

			return nil, node
		}

		for idx := len(node.Children) - 1; idx >= 0; idx-- {
			stack = append(stack, node.Children[idx])
		}
	}

	return nil, nil
}

// svgMaskElementMode reads the mask-type an inline <mask> element
// declares for itself: the cascaded MaskType field first (this
// covers stylesheet rules the upstream raw-XML reader cannot see),
// then the style attribute declaration, then the mask-type
// attribute. Empty means the element declares nothing.
func (e *engine) svgMaskElementMode(maskNode *html.Node) string {
	if st := e.stylePtr(maskNode); st != nil {
		switch strings.ToLower(strings.TrimSpace(st.MaskType)) {
		case maskModeAlpha, maskModeLuminance:
			return strings.ToLower(strings.TrimSpace(st.MaskType))
		}
	}

	if value := svgNodeStyleProp(maskNode.Attribute("style"), maskTypeProperty); value != "" {
		switch strings.ToLower(value) {
		case maskModeAlpha, maskModeLuminance:
			return strings.ToLower(value)
		}
	}

	switch strings.ToLower(strings.TrimSpace(maskNode.Attribute(maskTypeProperty))) {
	case maskModeAlpha, maskModeLuminance:
		return strings.ToLower(strings.TrimSpace(maskNode.Attribute(maskTypeProperty)))
	default:
		return ""
	}
}

// svgNodeStyleProp returns the last declaration value for prop in
// one inline style attribute, or "" when absent.
func svgNodeStyleProp(styleAttr, prop string) string {
	value := ""

	for _, declaration := range strings.Split(styleAttr, ";") {
		name, item, ok := strings.Cut(declaration, ":")
		if ok && strings.EqualFold(strings.TrimSpace(name), prop) {
			value = strings.TrimSpace(item)
		}
	}

	return value
}

// svgMaskUnmaskedPNG encodes the 1x1 opaque white carrier a missing
// same-document mask element resolves to (see
// resolveSVGMaskLayerData): every placed sample reads alpha 1, so
// the element paints exactly as if it carried no mask.
func svgMaskUnmaskedPNG() []byte {
	var buf bytes.Buffer

	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: maskOpaqueChannel, G: maskOpaqueChannel, B: maskOpaqueChannel, A: maskOpaqueChannel})

	if err := png.Encode(&buf, img); err != nil {
		return nil
	}

	return buf.Bytes()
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
		lum := maskLuminanceRed*red + maskLuminanceGreen*green + maskLuminanceBlue*blue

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
