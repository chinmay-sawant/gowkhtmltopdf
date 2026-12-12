package layout

import (
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

func TestAllResetCascade(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		rules  string
		margin float64
		red    bool
	}{
		{"div { margin: 2pt; all: unset; margin-left: 7pt }", 7, true},
		{"div { margin: 2pt; all: INITIAL }", 0, false},
		{"div { margin: 2pt; all: invalid }", 2, true},
		{"div { margin: 2pt !important; all: initial }", 2, false},
		{"#item { all: unset } div { margin: 3pt }", 0, true},
		{"#item { margin: 4pt } div { all: unset }", 4, true},
		{"div { all: initial !important; all: unset; margin: 3pt }", 0, false},
		{"div { --gap: 9pt; all: initial; margin-left: var(--gap) }", 9, false},
	} {
		root, err := html.Parse(`<html><body><div id="item">Test</div></body></html>`)
		if err != nil {
			t.Fatal(err)
		}

		style := sheet(t, "body { color:red; direction:rtl } "+testCase.rules)
		styles := resolveStyles(root, []*css.Stylesheet{style}, "print", testViewport, 800)
		got := styles[findElementByName(root, "div")]

		if got.MarginLeft != testCase.margin || (got.Color[0] == 1) != testCase.red || got.Direction != "rtl" {
			t.Errorf("%s: margin %v, color %v, direction %v", testCase.rules, got.MarginLeft, got.Color, got.Direction)
		}
	}
}

func TestWebkitBackgroundCascade(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name, first, last, bad string
	}{
		{"background-clip", "border-box", "content-box", "none"},
		{"background-origin", "padding-box", "border-box", "text"},
		{"background-size", "cover", "25% 10pt", "-1px"},
	} {
		alias := "-webkit-" + testCase.name
		for _, pair := range [][2]string{{alias, testCase.name}, {testCase.name, alias}} {
			first := pair[0] + ":" + testCase.first
			last := pair[1] + ":" + testCase.last

			for decl, want := range map[string]string{
				first + ";" + last:                         testCase.last,
				first + " !important;" + last:              testCase.first,
				first + ";" + pair[1] + ":" + testCase.bad: testCase.first,
			} {
				style := styleForDecl(t, decl)
				values := map[string]string{
					"background-clip":   style.BackgroundClip,
					"background-origin": style.BackgroundOrigin,
					"background-size":   style.BackgroundSize,
				}

				if values[testCase.name] != want {
					t.Errorf("%s: got %q, want %q", decl, values[testCase.name], want)
				}
			}
		}
	}
}
