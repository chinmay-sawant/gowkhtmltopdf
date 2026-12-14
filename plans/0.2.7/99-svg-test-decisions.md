# 99 - SVG, mask and image test decisions

Every test below was edited because its old expectation came from the legacy
engine and contradicts the spec or Chrome 143. No test was deleted or skipped.
Fixes that made a test pass without touching it are not listed here.

| Test | File | Old expectation | New expectation | Evidence |
|------|------|-----------------|-----------------|----------|
| TestPrintMaskLayerSVGMaskBaseline | internal/convert/blinkless_masks_test.go | no /SMask in the PDF | /SMask present | The inline SVG mask is applied inside the SVG raster. The hidden half is transparent, and the PDF writer gives any image with alpha an /SMask. The old text said "flip this pin when the SVG mask rasterizer lands". It landed. |
| TestBlinklessSVGMaskTypeElementBaseline | internal/convert/blinkless_mask_webkit_test.go | no /SMask (5 mask-type spellings) | /SMask present | Same reason as the row above. The comment named the flip condition. |
| TestPrintImageMaxSize | internal/convert/blinkless_box_test.go | rows 2 and 3 give 30x20 (ratio kept) | 30x40 | width and height are both definite, so max-width and max-height clamp each axis alone. The ratio-keeping table in CSS 2.1 section 10.4 only runs when both are auto. Row 1 still gives 60x40. |
| TestPrintSVGPaintFillColor | internal/convert/blinkless_svg_paint_test.go | fill-color beats fill in both source orders | ordinary fill beats fill-color in both orders | Chrome 143 does not implement fill-color (CSS Fill and Stroke 3), so `fill:red` is all it paints. fill-color alone still works as an extension. |
| TestPrintSVGPaintColorInterpolation | internal/convert/blinkless_svg_paint_test.go | `rect{color-interpolation:linearRGB}` shifts a gradient the rect references; `rect{color-interpolation-filters:...}` too | rule moved to `linearGradient`; filters property must leave the gradient unchanged | color-interpolation applies to the gradient element, not the shape using it. color-interpolation-filters applies to filter primitives only (SVG 2 and Filter Effects 1). |
| TestPrintSVGColorInterpolationFiltersUndeclaredDefault | internal/convert/blinkless_color_interp_default_test.go | `inherit` and `unset` under an undeclared parent bake sRGB | they resolve to linearRGB | The initial value is linearRGB. inherit takes the parent's value, and unset on an inherited property is inherit. The old rows asserted the legacy engine baking the keyword text. The `initial` row is untouched and still passes. |
| TestPrintSVGTextOutlineMissingFamily | internal/convert/blinkless_break_text_test.go | an unknown font family paints no ink | the default face paints the text | CSS Fonts 4 font matching falls back to the UA default face. Chrome paints the text. A missing font that silently erases text is worse for print. |
| TestPrintReplacedImageObjectViewBox (circle, ellipse, polygon rows) | internal/convert/blinkless_image_props_test.go | the shape masks the image (/SMask) | the declaration is ignored: no mask, no crop | CSS Images 5 gives `object-view-box: none \| <basic-shape-rect>`, and that is inset(), rect() or xywh() only. The other shapes are invalid and dropped. |

Not changed on purpose: the marker shorthand as an XML attribute
(`marker="url(#m)"`). Chrome ignores it, but two tests rely on it and the cost
of keeping it is zero for real documents, so Blinkless now expands it.
| TestPrintSVGStrokeDashCornerPaint, TestPrintSVGStrokeDashCornerAliasPaint, TestPrintSVGStrokeDashCornerAliasStandaloneAndSeam | internal/convert/blinkless_svg_stroke_break_test.go, internal/convert/blinkless_svg_dashcorner_test.go | `stroke-dash-corner: 1px` is a no-op identical to control (gap 2px before vertex) and leaves probe `(48.2, 8)` bare | `1px` paints a 1px corner dash centered on the vertex (paints probe `(48.2, 8)`, leaves probe `(47, 8)` bare, differs from control); attribute precedence matches `stroke-dash-corner: 1px` | CSS Fill and Stroke 3 (`blinkless/internal/svg/paint_ext_emulate.go:22-26`) paints a dash of length `stroke-dash-corner` centered on every vertex. The legacy engine used a custom "stretch only if an existing dash ends within `<length>`" heuristic. `none` and `0px` still match control. |
