package layout

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"

	blinklayout "github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

var errNilBlinklessDisplay = errors.New("layout: nil blinkless display")

// ResultFromBlinkless converts a Blinkless Display (laid out with
// Options.IncludePagination enabled) into a local layout.Result ready for
// Paint / PaintContext. Font faces are parsed once per unique Blinkless font
// handle so internal/pdf embeds the exact faces Blinkless shaped against.
func ResultFromBlinkless(display *blinklayout.Display) (*Result, error) {
	if display == nil {
		return nil, errNilBlinklessDisplay
	}

	defaultFont, err := pdf.DefaultFont()
	if err != nil {
		return nil, fmt.Errorf("layout: blinkless default font: %w", err)
	}

	fonts := make(map[any]*pdf.Font)
	groups := make(map[*blinklayout.DisplayGroup]*BlendGroup)

	ops := make([]Op, len(display.Ops))
	for i := range display.Ops {
		ops[i] = convertBlinklessOp(&display.Ops[i], fonts, groups, defaultFont)
	}

	res := &Result{
		Ops:    ops,
		Width:  float64(display.Width) * display.PointsPerPixel,
		Height: float64(display.Height) * display.PointsPerPixel,
	}

	if display.Pagination != nil {
		res.root, res.boxes = rebuildBlinklessBoxTree(display.Pagination)
		applyBlinklessMasks(res, groups)
		applyBlinklessAnchorVisible(res, display)
		applyBlinklessBackdropFilters(res)
	}

	return res, nil
}

func convertBlinklessOp(
	src *blinklayout.DisplayOp,
	fonts map[any]*pdf.Font,
	groups map[*blinklayout.DisplayGroup]*BlendGroup,
	defaultFont *pdf.Font,
) Op {
	op := Op{
		ID:                 src.ID,
		X:                  src.X,
		Y:                  src.Y,
		W:                  src.W,
		H:                  src.H,
		R:                  src.R,
		G:                  src.G,
		B:                  src.B,
		Alpha:              src.Alpha,
		Width:              src.Width,
		Size:               src.Size,
		LetterSpacing:      src.LetterSpacing,
		InkDescent:         src.InkDescent,
		Text:               src.Text,
		Radius:             src.Radius,
		RadiusTopLeft:      src.RadiusTopLeft,
		RadiusTopRight:     src.RadiusTopRight,
		RadiusBottomRight:  src.RadiusBottomRight,
		RadiusBottomLeft:   src.RadiusBottomLeft,
		RadiusY:            src.RadiusY,
		RadiusTopLeftY:     src.RadiusTopLeftY,
		RadiusTopRightY:    src.RadiusTopRightY,
		RadiusBottomRightY: src.RadiusBottomRightY,
		RadiusBottomLeftY:  src.RadiusBottomLeftY,
		StickyID:           src.StickyID,
		ZIndex:             int32(src.ZIndex),
		RotateDeg:          src.RotateDeg,
		Kind:               convertBlinklessKind(src.Kind),
		StrokeMask:         src.StrokeMask,
		LineInset:          src.LineInset,
		Bold:               src.Bold,
		FakeOblique:        src.FakeOblique,
		IsJPEG:             src.IsJPEG,
		IsBackground:       src.IsBackground,
		Fixed:              src.Fixed,
		Pinned:             src.Pinned,
		ZIndexSet:          src.ZIndexSet,
		Positioned:         src.Positioned,
		PositionedSeq:      int32(src.PositionedSeq),
		XformSet:           src.XformSet,
	}

	if src.Font != nil {
		op.Font = resolveBlinklessFont(src.Font, fonts, defaultFont)
	}

	if src.Grid != nil && len(src.Grid.Segs) > 0 {
		segs := make([]GridSeg, len(src.Grid.Segs))
		for i, s := range src.Grid.Segs {
			segs[i] = GridSeg{
				X: s.X, Y: s.Y, W: s.W, H: s.H,
				Width: s.Width, R: s.R, G: s.G, B: s.B,
				LineInset: s.LineInset,
			}
		}
		op.Grid = &GridRun{Segs: segs}
	}

	op.bindEmptyExtra()
	copyBlinklessExtra(&op, src, groups)

	return op
}

func convertBlinklessKind(kind blinklayout.DisplayKind) OpKind {
	switch kind {
	case blinklayout.DisplayOpFillRect:
		return OpFillRect
	case blinklayout.DisplayOpStrokeRect:
		return OpStrokeRect
	case blinklayout.DisplayOpLine:
		return OpLine
	case blinklayout.DisplayOpText:
		return OpText
	case blinklayout.DisplayOpImage:
		return OpImage
	case blinklayout.DisplayOpLinkURI:
		return OpLinkURI
	case blinklayout.DisplayOpBullet:
		return OpBullet
	case blinklayout.DisplayOpGridRun:
		return OpGridRun
	case blinklayout.DisplayOpNoop:
		return opKindNoop
	default:
		return OpUnknown
	}
}

func resolveBlinklessFont(
	src interface{ Bytes() []byte },
	cache map[any]*pdf.Font,
	fallback *pdf.Font,
) *pdf.Font {
	if cached, ok := cache[src]; ok {
		return cached
	}

	data := src.Bytes()
	if len(data) == 0 {
		cache[src] = fallback

		return fallback
	}

	parsed, err := pdf.ParseFontBytes(data)
	if err != nil || parsed == nil {
		cache[src] = fallback

		return fallback
	}

	// The Blinkless face lives in an internal package, so its exported
	// PostScriptName field (the PDF /BaseFont label, e.g. LiberationSans-Bold
	// or the @font-face family) is read by reflection. Re-parsing the bytes
	// alone loses it.
	if name := blinklessPostScriptName(src); name != "" {
		parsed.PostScriptName = name
	} else {
		parsed.LoadNames()
	}

	cache[src] = parsed

	return parsed
}

func blinklessPostScriptName(src any) string {
	v := reflect.ValueOf(src)
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return ""
		}

		v = v.Elem()
	}

	if v.Kind() != reflect.Struct {
		return ""
	}

	f := v.FieldByName("PostScriptName")
	if !f.IsValid() || f.Kind() != reflect.String {
		return ""
	}

	return f.String()
}

func copyBlinklessExtra(
	op *Op,
	src *blinklayout.DisplayOp,
	groups map[*blinklayout.DisplayGroup]*BlendGroup,
) {
	if uri := src.LinkURI(); uri != "" {
		op.setURI(uri)
	}

	if data, w, h := src.ImageBytes(); len(data) > 0 {
		op.setImage(data, w, h, src.ImageAlt())
	}

	if kw := src.ImageRendering(); kw != "" {
		*op = op.withImageRendering(kw)
	}

	if mode := src.BlendModeName(); mode != "" && mode != blendNormal {
		op.setBlendMode(mode)
	}

	if src.XformSet {
		m := src.Transform()
		op.setXform(Matrix2D{A: m.A, B: m.B, C: m.C, D: m.D, E: m.E, F: m.F})
	}

	if opacity := src.Opacity(); opacity > 0 && opacity < 1 {
		op.setPaintOpacity(opacity)
	}

	if ff := src.FontFeatures(); ff != "" {
		op.setFontFeatures(ff)
	}

	if lang := src.TextLanguage(); lang != "" {
		op.setTextLanguage(lang)
	}

	if tt := src.TextTransformValue(); tt != "" {
		op.setTextTransform(tt)
	}

	if src.IsCanvasBackground() {
		op.setCanvasBackground()
	}

	if g := src.Group(); g != nil {
		mapped := mapBlinklessGroup(g, groups)
		if mark := src.GroupBoundary(); mark != 0 {
			op.setGroupMark(mapped, mark)
		} else {
			op.setBlendGroup(mapped)
		}
	}
}

func mapBlinklessGroup(
	src *blinklayout.DisplayGroup,
	cache map[*blinklayout.DisplayGroup]*BlendGroup,
) *BlendGroup {
	if src == nil {
		return nil
	}

	if existing, ok := cache[src]; ok {
		return existing
	}

	dst := &BlendGroup{
		ID:             src.ID,
		Mode:           src.Mode,
		Isolate:        src.Isolate,
		BackdropFilter: src.BackdropFilter,
		Mask:           blinklessSoftMask(src.Mask),
	}
	cache[src] = dst

	if src.Parent != nil {
		dst.Parent = mapBlinklessGroup(src.Parent, cache)
	}

	return dst
}

func rebuildBlinklessBoxTree(meta *blinklayout.PaginationMeta) (*box, []*box) {
	if meta == nil || len(meta.Boxes) == 0 {
		return nil, nil
	}

	boxes := make([]*box, len(meta.Boxes))
	nodes := make([]*html.Node, len(meta.Boxes))

	for i, pb := range meta.Boxes {
		kind := boxKindBlock
		switch {
		case pb.IsTable:
			kind = boxKindTable
		case pb.IsTableCell:
			kind = boxKindCell
		}

		var attrs map[string]string
		if pb.ID != "" || pb.WKTarget != "" {
			attrs = make(map[string]string, 2)
			if pb.ID != "" {
				attrs["id"] = pb.ID
			}

			if pb.WKTarget != "" {
				attrs["data-wk-target"] = pb.WKTarget
			}
		}

		domNode := &html.Node{
			Type:  html.ElementNode,
			Name:  pb.Tag,
			Attrs: attrs,
		}
		nodes[i] = domNode

		sty := &ResolvedStyle{
			Opacity:         1,
			Display:         pb.Display,
			FlexWrap:        pb.FlexWrap,
			Position:        pb.Position,
			Overflow:        pb.Overflow,
			Float:           pb.Float,
			PageName:        pb.PageName,
			PageBreakBefore: pb.BreakBefore,
			PageBreakAfter:  pb.BreakAfter,
			PageBreakInside: pb.BreakInside,
			MarginBreak:     pb.MarginBreak,
			MarginTop:       pb.MarginTop,
			PaddingBottom:   pb.PaddingBottom,
			Height:          pb.StyleHeight,
			HeightPercent:   pb.StyleHeightPct,
			Orphans:         pb.Orphans,
			Widows:          pb.Widows,
		}
		if pb.Fixed {
			sty.Position = positionFixed
		}
		if pb.Sticky {
			sty.Position = positionSticky
			sty.Top, sty.TopAuto = pb.StickyInsets[0], !pb.StickySet[0]
			sty.Right, sty.RightAuto = pb.StickyInsets[1], !pb.StickySet[1]
			sty.Bottom, sty.BottomAuto = pb.StickyInsets[2], !pb.StickySet[2]
			sty.Left, sty.LeftAuto = pb.StickyInsets[3], !pb.StickySet[3]
		}
		if pb.HasCalloutChrome {
			sty.BGColor[3] = 1
			sty.BorderLeft.Style = solidKeyword
			sty.BorderLeft.Width = 3
		}
		if i == 0 {
			sty.ColorScheme = meta.RootColorScheme
			sty.ColorAdjust = meta.RootColorAdjust
		}

		boxes[i] = &box{
			node:      domNode,
			style:     sty,
			x:         pb.X,
			y:         pb.Y,
			w:         pb.W,
			height:    pb.H,
			kind:      kind,
			sticky:    pb.Sticky,
			stickyID:  pb.StickyID,
			stickyTop: pb.StickyInsets[0], stickyRight: pb.StickyInsets[1],
			stickyBottom: pb.StickyInsets[2], stickyLeft: pb.StickyInsets[3],
			stickyTopSet: pb.StickySet[0], stickyRightSet: pb.StickySet[1],
			stickyBottomSet: pb.StickySet[2], stickyLeftSet: pb.StickySet[3],
			opStart: pb.OpStart,
			opEnd:   pb.OpEnd,
		}
	}

	for i, pb := range meta.Boxes {
		if pb.ParentIndex >= 0 && pb.ParentIndex < len(boxes) {
			parent := boxes[pb.ParentIndex]
			parent.children = append(parent.children, boxes[i])
			nodes[i].Parent = nodes[pb.ParentIndex]
		}
	}

	return boxes[0], boxes
}

func blinklessSoftMask(src *blinklayout.MaskDescriptor) *pdf.SoftMask {
	if src == nil || src.Raster == nil || len(src.Raster.ImageBytes) == 0 {
		return nil
	}

	decoded, err := decodeImageBytes(src.Raster.ImageBytes)
	if err != nil {
		return nil
	}

	rgba := toNRGBA(decoded)
	bounds := rgba.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w < 1 || h < 1 {
		return nil
	}

	gray := make([]byte, w*h)
	for y := range h {
		for x := range w {
			gray[y*w+x] = rgba.NRGBAAt(bounds.Min.X+x, bounds.Min.Y+y).A
		}
	}

	return &pdf.SoftMask{Gray: gray, Width: w, Height: h} //nolint:exhaustruct // BBox set by painter
}

// applyBlinklessBackdropFilters propagates BackdropFilter from group begin
// markers onto their owning boxes and splices the filtered backdrop rasters
// into res.Ops so PDF output matches Blinkless/Skialess backdrop-filter blur.
func applyBlinklessBackdropFilters(res *Result) {
	if res == nil || res.root == nil || len(res.Ops) == 0 {
		return
	}

	hasBackdrop := false
	var maxID uint64
	for i := range res.Ops {
		if res.Ops[i].ID > maxID {
			maxID = res.Ops[i].ID
		}
	}

	for _, b := range res.boxes {
		if b == nil || b.style == nil || b.opStart < 0 || b.opStart >= len(res.Ops) {
			continue
		}

		op := &res.Ops[b.opStart]
		if g := op.Group(); g != nil && op.IsGroupBegin() && hasBackdropFilter(g.BackdropFilter) {
			b.style.BackdropFilter = g.BackdropFilter
			if b.style.FontSize <= 0 {
				b.style.FontSize = backdropFilterFontSize
			}
			hasBackdrop = true
		}
	}

	if !hasBackdrop {
		return
	}

	eng := &engine{ops: res.Ops, nextOpID: maxID}
	eng.applyBackdropFilters(res.root)
	res.Ops = eng.ops
}

// bridgeCellRows groups the cell children of a bridged table into rows. The
// Blinkless pagination metadata has no <tr> boxes, so cells hang directly off
// the table box; cells that share a top edge form one row. Returns false when
// the table has no cell children or holds anything besides cells and captions
// (the caller then falls back to the plain child walk).
func bridgeCellRows(table *box) ([][]*box, bool) {
	var rows [][]*box

	var rowY float64

	for _, child := range table.children {
		if child == nil {
			continue
		}

		if child.kind != boxKindCell {
			if child.node != nil && strings.EqualFold(child.node.Name, htmlCaption) {
				continue
			}

			return nil, false
		}

		if len(rows) == 0 || math.Abs(child.y-rowY) > 0.5 {
			rows = append(rows, nil)
			rowY = child.y
		}

		rows[len(rows)-1] = append(rows[len(rows)-1], child)
	}

	return rows, len(rows) > 0
}
