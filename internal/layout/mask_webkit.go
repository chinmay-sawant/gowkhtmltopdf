// Webkit mask aliases and mask-type resolution (phase 101.5.10,
// 101.5.12, 101.5.15, 101.5.16, 101.5.17, 101.5.18).
//
// Upstream reference (Blinkless 12057074894d):
//   - internal/layout/style_cascade.go:1665
//     normalizeWebkitMaskSharedProperty maps -webkit-mask-clip,
//     -webkit-mask-origin, -webkit-mask-position, -webkit-mask-repeat
//     and -webkit-mask-size onto the unprefixed longhand names, so the
//     alias and the standard spelling compete for one stored field.
//     There is no -webkit-mask-type or -webkit-mask-mode case.
//   - internal/layout/style_mask_accept.go:1017
//     webkitMaskLegacyValueAccepted keeps the legacy box grammar for
//     -webkit-mask-origin and -webkit-mask-clip (border-box,
//     padding-box, content-box only); the position, repeat and size
//     longhands reuse the standard grammar after normalization
//     (internal/layout/style_value_accept.go:429-448).
//   - internal/layout/style_mask_accept.go:639 maskTypeValueAccepted
//     accepts only alpha and luminance for mask-type.
//   - internal/layout/style_mask_props.go:136-137 maskStyleInitial
//     gives mask-type the wide-keyword initial luminance, while the
//     untouched field stays empty (style_groups.go:281).
//   - internal/layout/mask_paint.go:271 resolveSVGMaskLayer lets a
//     specified mask-type replace match-source for SVG sources only;
//     an explicit mask-mode already on the layer wins. Raster sources
//     resolve match-source to alpha in resolveRasterMaskLayer
//     (mask_paint.go:298).
package layout

import "strings"

const (
	webkitMaskProp          = "-webkit-mask"
	webkitMaskClipProp      = "-webkit-mask-clip"
	webkitMaskCompositeProp = "-webkit-mask-composite"
	webkitMaskImageProp     = "-webkit-mask-image"
	webkitMaskOriginProp    = "-webkit-mask-origin"
	webkitMaskPositionProp  = "-webkit-mask-position"
	webkitMaskRepeatProp    = "-webkit-mask-repeat"
	webkitMaskSizeProp      = "-webkit-mask-size"
)

// canonicalMaskProperty resolves a mask property spelling to its
// canonical longhand name. Both spellings of a webkit longhand return
// the same name, which is what makes them share one stored field in
// applyMaskValues. mask-type and mask-mode have no webkit spelling
// upstream, so the prefixed forms report false here.
//
//nolint:cyclop // canonicalMaskProperty keeps its decision branches together
func canonicalMaskProperty(prop string) (string, bool) {
	switch prop {
	case webkitMaskProp:
		return maskShorthandProperty, true
	case webkitMaskClipProp:
		return maskClipProperty, true
	case webkitMaskCompositeProp:
		return maskCompositeProperty, true
	case webkitMaskImageProp:
		return maskImageProperty, true
	case webkitMaskOriginProp:
		return maskOriginProperty, true
	case webkitMaskPositionProp:
		return maskPositionProperty, true
	case webkitMaskRepeatProp:
		return maskRepeatProperty, true
	case webkitMaskSizeProp:
		return maskSizeProperty, true
	case maskShorthandProperty, maskImageProperty, maskModeProperty,
		maskCompositeProperty, maskPositionProperty, maskRepeatProperty,
		maskSizeProperty, maskOriginProperty, maskClipProperty, maskTypeProperty:
		return prop, true
	default:
		return "", false
	}
}

// maskTypeValueAccepted reports whether value is a valid mask-type:
// alpha or luminance only (upstream style_mask_accept.go:639).
// match-source is a mask-mode keyword, never a mask-type value.
func maskTypeValueAccepted(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case maskModeAlpha, maskModeLuminance:
		return true
	default:
		return false
	}
}

// effectiveMaskSampleMode resolves one layer's sampling mode the way
// upstream mask_paint.go does. An explicit alpha or luminance
// mask-mode wins. Under match-source, a specified mask-type replaces
// it for SVG fragment sources only; with no mask-type the SVG mask
// element decides (its own default is luminance, applied inside the
// SVG rasterizer, so match-source passes through). Raster and
// gradient sources resolve match-source to alpha.
func effectiveMaskSampleMode(layerMode, maskType string, svgSource bool) string {
	switch strings.ToLower(strings.TrimSpace(layerMode)) {
	case maskModeAlpha, maskModeLuminance:
		return strings.ToLower(strings.TrimSpace(layerMode))
	}

	if svgSource {
		switch strings.ToLower(strings.TrimSpace(maskType)) {
		case maskModeAlpha, maskModeLuminance:
			return strings.ToLower(strings.TrimSpace(maskType))
		default:
			return maskModeMatchSource
		}
	}

	return maskModeAlpha
}

// maskSourceHasFragment reports whether a mask layer source carries a
// #fragment, which marks an SVG mask-element reference upstream
// (splitMaskSourceURL in mask_paint.go). A trailing bare # does not
// count.
func maskSourceHasFragment(source string) bool {
	target := backgroundImageSrc(source)
	for idx := range len(target) {
		if target[idx] == '#' && idx+1 < len(target) {
			return true
		}
	}

	return false
}
