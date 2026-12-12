package convert

import (
	"testing"
)

// 99.2.9 marker-side PDF proof: the property selects where a marked SVG
// shape takes its marker properties from. match-parent resolves the
// slots from the parent SVG element computed markers (backed by the
// layout bake in internal/layout/marker_side_resolve.go, onto the
// existing canvas marker rendering proven for stylesheet markers in
// blinkless_svg_stylesheet_cases_test.go); match-self, the initial
// value, keeps only markers the shape declares itself. HTML list
// markers are not SVG markers and stay put (pinned by
// TestPrintMarkerSideNoHTMLPlacement in blinkless_baseline_marker_test.go).
//
// Evidence is numeric red/blue pixel counts in windows around the
// shape vertices of the embedded raster (svgSheet101aCountNear).

// markerSideRectCorners are the rect vertex fractions for
// x=0 y=0 width=92 height=42 in the 100x60 test viewBox, in canvas
// path order: top-left, top-right, bottom-right, bottom-left. The
// rect sits at the origin on purpose: the pinned canvas draws a rect
// with DrawPath(x, y, Rectangle(w, h)) (renderers svg.go drawShape,
// rect case) while its marker defs place markers at path-local
// Coords (svg.go marker loop), so marker-end on a closed rect lands
// at local (0,0). At the origin that is the closing vertex itself
// (corner 0), which is where the exact assertions below pin it. A
// probe with the rect at x=8 y=18 measured the dot bounds at units
// x[0,6] y[0,6], confirming the local-origin placement.
func markerSideRectCorners() [][2]float64 {
	return [][2]float64{
		{0.0, 0.0}, {0.92, 0.0}, {0.92, 0.70}, {0.0, 0.70},
	}
}

func markerSideCounts(t *testing.T, label string, r svgGeomRaster, pts [][2]float64, pred func(int, int,
	int) bool) []int {
	t.Helper()

	counts := make([]int, len(pts))

	for i, p := range pts {
		counts[i] = svgSheet101aCountNear(r, p[0], p[1], pred)
	}

	t.Logf("%s counts=%v (raster %dx%d)", label, counts, r.w, r.h)

	return counts
}

func markerSideRect(t *testing.T, _, rules, inner string) svgGeomRaster {
	t.Helper()

	raster, _ := svgGeomRasterizeRules(t, rules, svgGeomSVG(svgGeomMarkerDefs+inner))

	return raster
}

func markerSideRectShape(style string) string {
	return `<rect x="0" y="0" width="92" height="42" fill="none" stroke="#000000" stroke-width="2" style="` + style + `"/>`
}

// markerSideParentSelfCase is one parent/self marker row.
type markerSideParentSelfCase struct {
	name      string
	rules     string
	inner     string
	wantRed   bool // some corner carries the red dotr marker
	wantBlue  bool // some corner carries the blue dotb marker
	wantExact int  // corner index carrying the marker, -1 for exact-zero cases
}

// markerSideCheckParentSelfCase runs one parent/self case as a subtest.
func markerSideCheckParentSelfCase(t *testing.T, tc markerSideParentSelfCase) {
	t.Helper()

	t.Run(tc.name, func(t *testing.T) {
		t.Parallel()

		raster := markerSideRect(t, tc.name, tc.rules, tc.inner)

		red := markerSideCounts(t, tc.name+" red", raster, markerSideRectCorners(), svgGeomIsRed)
		blue := markerSideCounts(t, tc.name+" blue", raster, markerSideRectCorners(), svgGeomIsBlue)

		redTotal, blueTotal := 0, 0

		for i := range red {
			redTotal += red[i]
			blueTotal += blue[i]
		}

		if tc.wantRed && redTotal == 0 {
			t.Errorf("%s: 0 red px at every rect corner, want end marker painted", tc.name)
		}

		if !tc.wantRed && redTotal != 0 {
			t.Errorf("%s: %d red px at rect corners %v, want 0", tc.name, redTotal, red)
		}

		if tc.wantBlue && blueTotal == 0 {
			t.Errorf("%s: 0 blue px at every rect corner, want own marker painted", tc.name)
		}

		if !tc.wantBlue && blueTotal != 0 {
			t.Errorf("%s: %d blue px at rect corners %v, want 0 (parent marker must win or none)", tc.name, blueTotal, blue)
		}

		markerSideCheckExact(t, tc.name, tc.wantBlue, tc.wantExact, red, blue)
	})
}

// markerSideCheckExact pins the exact marker corner counts.
func markerSideCheckExact(t *testing.T, name string, wantBlue bool, wantExact int, red, blue []int) {
	t.Helper()

	if wantExact >= 0 {
		counts := red
		if wantBlue {
			counts = blue
		}

		for i := range counts {
			if i == wantExact && counts[i] == 0 {
				t.Errorf("%s: corner %d has 0 marker px, want the end vertex marker", name, i)
			}

			if i != wantExact && counts[i] != 0 {
				t.Errorf("%s: corner %d has %d marker px, want only the end vertex", name, i, counts[i])
			}
		}
	}
}

// markerSideParentSelfCases returns the parent/self table.
func markerSideParentSelfCases() []markerSideParentSelfCase {
	return []markerSideParentSelfCase{
		{
			name:    "g attribute marker, rect match-parent paints",
			inner:   `<g marker-end="url(#dotr)">` + markerSideRectShape("marker-side:match-parent") + `</g>`,
			wantRed: true, wantBlue: false, wantExact: 0,
		},
		{
			name:    "g attribute marker, rect match-self paints nothing",
			inner:   `<g marker-end="url(#dotr)">` + markerSideRectShape("marker-side:match-self") + `</g>`,
			wantRed: false, wantBlue: false, wantExact: -1,
		},
		{
			name: "g attribute marker, rect own blue marker-end, match-parent uses parent red",
			inner: `<g marker-end="url(#dotr)">` + markerSideRectShape("marker-side:match-parent;marker-end:url(#dotb)") +
				`</g>`,
			wantRed: true, wantBlue: false, wantExact: 0,
		},
		{
			name: "g attribute marker, rect own blue marker-end, match-self keeps own blue",
			inner: `<g marker-end="url(#dotr)">` + markerSideRectShape("marker-side:match-self;marker-end:url(#dotb)") +
				`</g>`,
			wantRed: false, wantBlue: true, wantExact: 0,
		},
		{
			name:    "g stylesheet marker, rect match-parent paints",
			rules:   `g{marker-end:url(#dotr)}`,
			inner:   `<g>` + markerSideRectShape("marker-side:match-parent") + `</g>`,
			wantRed: true, wantBlue: false, wantExact: 0,
		},
		{
			name:    "g stylesheet marker, rect absent marker-side suppresses inheritance",
			rules:   `g{marker-end:url(#dotr)}`,
			inner:   `<g>` + markerSideRectShape("") + `</g>`,
			wantRed: false, wantBlue: false, wantExact: -1,
		},
		{
			name:    "malformed later marker-side keeps match-parent winner",
			inner:   `<g marker-end="url(#dotr)">` + markerSideRectShape("marker-side:match-parent;marker-side:bogus") + `</g>`,
			wantRed: true, wantBlue: false, wantExact: 0,
		},
		{
			name:    "showcase value above drops, no marker paints",
			inner:   `<g marker-end="url(#dotr)">` + markerSideRectShape("marker-side:above") + `</g>`,
			wantRed: false, wantBlue: false, wantExact: -1,
		}}
}

func TestPrintMarkerSideParentSelf(t *testing.T) {
	t.Parallel()

	cases := markerSideParentSelfCases()

	for _, tc := range cases {
		markerSideCheckParentSelfCase(t, tc)
	}

	// No parent marker at all: match-parent resolves to none.
	t.Run("match-parent with unmarked parent paints nothing", func(t *testing.T) {
		t.Parallel()

		raster := markerSideRect(t, "match-parent unmarked parent", "",
			`<g>`+markerSideRectShape("marker-side:match-parent;marker-end:url(#dotr)")+`</g>`)

		red := markerSideCounts(t, "unmarked parent red", raster, markerSideRectCorners(), svgGeomIsRed)

		for i, c := range red {
			if c != 0 {
				t.Errorf("corner %d: %d red px, want 0 (parent has no marker to match)", i, c)
			}
		}
	})
}

// Nested chain: the marked ancestor is two <g> levels up; the immediate
// parent carries nothing. match-parent on the path must walk to the
// outer computed marker and paint only the end vertex.
// markerSideCheckNestedCase runs one nested marker-side chain
// case as a subtest against its vertex expectations.
func markerSideCheckNestedCase(
	t *testing.T, name, inner string, wantRed [3]bool, vertices [][2]float64, vertexNames []string,
) {
	t.Helper()

	t.Run(name, func(t *testing.T) {
		t.Parallel()

		rules := ""

		if name == "outer g stylesheet, path match-parent" {
			rules = `g{marker-end:url(#dotr)}`
		}

		raster, _ := svgGeomRasterizeRules(t, rules, svgGeomSVG(svgGeomMarkerDefs+inner))

		red := markerSideCounts(t, name+" red", raster, vertices, svgGeomIsRed)
		blue := markerSideCounts(t, name+" blue", raster, vertices, svgGeomIsBlue)

		for i := range vertices {
			if wantRed[i] && red[i] == 0 {
				t.Errorf("%s at %s: 0 red px, want end marker from the outer g", name, vertexNames[i])
			}

			if !wantRed[i] && red[i] != 0 {
				t.Errorf("%s at %s: %d red px, want 0", name, vertexNames[i], red[i])
			}

			if blue[i] != 0 {
				t.Errorf("%s at %s: %d blue px, want 0", name, vertexNames[i], blue[i])
			}
		}
	})
}

func TestPrintMarkerSideNestedChain(t *testing.T) {
	t.Parallel()

	vertices := [][2]float64{{0.08, 0.75}, {0.50, 0.25}, {0.92, 0.75}}
	vertexNames := []string{"start", "mid", "end"}

	shape := func(style string) string {
		return `<path d="M8 45 L50 15 L92 45" fill="none" stroke="#000000" stroke-width="2" style="` + style + `"/>`
	}

	for _, tc := range []struct {
		name    string
		inner   string
		wantRed [3]bool
	}{
		{
			name:    "outer g attribute, inner g bare, path match-parent",
			inner:   `<g marker-end="url(#dotr)"><g>` + shape("marker-side:match-parent") + `</g></g>`,
			wantRed: [3]bool{false, false, true},
		},
		{
			name:    "outer g attribute, inner g bare, path match-self",
			inner:   `<g marker-end="url(#dotr)"><g>` + shape("marker-side:match-self") + `</g></g>`,
			wantRed: [3]bool{false, false, false},
		},
		{
			name:    "outer g stylesheet, path match-parent",
			inner:   `<g><g>` + shape("marker-side:match-parent") + `</g></g>`,
			wantRed: [3]bool{false, false, true},
		},
		{
			// Parent shorthand expands to all three slots; the shape
			// also carries the baked marker-side attribute, which the
			// multi-marker split must not mistake for a marker.
			name:    "outer g shorthand marker, path match-parent paints all vertices",
			inner:   `<g marker="url(#dotr)">` + shape("marker-side:match-parent") + `</g>`,
			wantRed: [3]bool{true, true, true},
		},
	} {
		markerSideCheckNestedCase(t, tc.name, tc.inner, tc.wantRed, vertices, vertexNames)
	}
}
