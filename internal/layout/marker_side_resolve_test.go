//nolint:all // inline SVG bake probes for marker-side resolution
package layout

import (
	"strings"
	"testing"
)

// svgTagSegment returns the serialized tag starting at tag (for example
// "<rect") up to its closing bracket, so marker assertions can be pinned
// to the shape instead of a marker-carrying ancestor <g>.
func svgTagSegment(t *testing.T, out, tag string) string {
	t.Helper()

	start := strings.Index(out, tag)
	if start < 0 {
		t.Fatalf("tag %s missing in %s", tag, out)
	}

	rest := out[start:]

	if end := strings.IndexByte(rest, '>'); end >= 0 {
		return rest[:end+1]
	}

	return rest
}

// 99.2.9 marker-side resolution at bake time: match-parent replaces the
// shape marker slots with the ancestor computed markers (even over an
// own declaration), match-self (initial) drops a stored slot that only
// arrived by inheritance, and a malformed later value keeps the earlier
// valid winner. Serialization level only; the PDF raster proof lives in
// internal/convert/blinkless_marker_side_test.go.
func TestSVGMarkerSideResolutionBake(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		src       string
		sheet     string
		tag       string
		wantHas   []string
		wantLacks []string
	}{
		{
			name: "match-parent takes attribute marker from g",
			src: `<html><body><svg width="200" height="60">` +
				`<g marker-end="url(#dotr)"><rect x="8" y="18" width="84" height="24" style="marker-side:match-parent"/></g></svg></body></html>`,
			sheet:   `body{margin:0}`,
			tag:     "<rect",
			wantHas: []string{`marker-end="url(#dotr)"`, `marker-side="match-parent"`},
		},
		{
			name: "match-self drops inherited attribute marker",
			src: `<html><body><svg width="200" height="60">` +
				`<g marker-end="url(#dotr)"><rect x="8" y="18" width="84" height="24" style="marker-side:match-self"/></g></svg></body></html>`,
			sheet:     `body{margin:0}`,
			tag:       "<rect",
			wantLacks: []string{"marker-end="},
			wantHas:   []string{`marker-side="match-self"`},
		},
		{
			name: "absent marker-side is match-self for CSS parent marker",
			src: `<html><body><svg width="200" height="60">` +
				`<g><rect x="8" y="18" width="84" height="24"/></g></svg></body></html>`,
			sheet:     `body{margin:0}g{marker-end:url(#dotr)}`,
			tag:       "<rect",
			wantLacks: []string{"marker-end="},
		},
		{
			name: "match-parent CSS parent marker beats own inline marker",
			src: `<html><body><svg width="200" height="60">` +
				`<g marker-end="url(#dotr)"><rect x="8" y="18" width="84" height="24" style="marker-side:match-parent;marker-end:url(#dotb)"/></g></svg></body></html>`,
			sheet:     `body{margin:0}`,
			tag:       "<rect",
			wantHas:   []string{`marker-end="url(#dotr)"`},
			wantLacks: []string{"dotb"},
		},
		{
			name: "match-self keeps own inline marker over parent marker",
			src: `<html><body><svg width="200" height="60">` +
				`<g marker-end="url(#dotr)"><rect x="8" y="18" width="84" height="24" style="marker-side:match-self;marker-end:url(#dotb)"/></g></svg></body></html>`,
			sheet:     `body{margin:0}`,
			tag:       "<rect",
			wantHas:   []string{`marker-end="url(#dotb)"`},
			wantLacks: []string{"dotr"},
		},
		{
			name: "match-self keeps own stylesheet marker differing from parent",
			src: `<html><body><svg width="200" height="60">` +
				`<g marker-end="url(#dotr)"><rect x="8" y="18" width="84" height="24"/></g></svg></body></html>`,
			sheet:     `body{margin:0}rect{marker-end:url(#dotb)}`,
			tag:       "<rect",
			wantHas:   []string{`marker-end="url(#dotb)"`},
			wantLacks: []string{"dotr"},
		},
		{
			name: "nested g chain walks to the marked ancestor",
			src: `<html><body><svg width="200" height="60">` +
				`<g marker-end="url(#dotr)"><g><rect x="8" y="18" width="84" height="24" style="marker-side:match-parent"/></g></g></svg></body></html>`,
			sheet:   `body{margin:0}`,
			tag:     "<rect",
			wantHas: []string{`marker-end="url(#dotr)"`},
		},
		{
			name: "malformed later marker-side keeps match-parent winner",
			src: `<html><body><svg width="200" height="60">` +
				`<g marker-end="url(#dotr)"><rect x="8" y="18" width="84" height="24" style="marker-side:match-parent;marker-side:bogus"/></g></svg></body></html>`,
			sheet:   `body{margin:0}`,
			tag:     "<rect",
			wantHas: []string{`marker-end="url(#dotr)"`, `marker-side="match-parent"`},
		},
		{
			name: "showcase value above drops to initial match-self",
			src: `<html><body><svg width="200" height="60">` +
				`<g marker-end="url(#dotr)"><rect x="8" y="18" width="84" height="24" style="marker-side:above"/></g></svg></body></html>`,
			sheet:     `body{margin:0}`,
			tag:       "<rect",
			wantLacks: []string{"marker-end=", "marker-side="},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			seg := svgTagSegment(t, serializeSVGForTest(t, tc.src, tc.sheet), tc.tag)

			for _, want := range tc.wantHas {
				if !strings.Contains(seg, want) {
					t.Errorf("%s: segment lacks %s: %s", tc.name, want, seg)
				}
			}

			for _, unwanted := range tc.wantLacks {
				if strings.Contains(seg, unwanted) {
					t.Errorf("%s: segment carries %s: %s", tc.name, unwanted, seg)
				}
			}
		})
	}
}
