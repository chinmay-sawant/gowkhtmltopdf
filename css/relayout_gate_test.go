package css_test

import (
	"encoding/base64"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pubstate"
)

// TestRelayoutRegatesMediaSheets verifies that Relayout succeeds across
// viewport transitions for both media-gated <link> and @import stylesheets.
func TestRelayoutRegatesMediaSheets(t *testing.T) {
	t.Parallel()

	linkBody := base64.StdEncoding.EncodeToString([]byte("#bar { background-color: #123456 }"))
	importBody := base64.StdEncoding.EncodeToString([]byte("#bar { color: #123456 }"))

	cases := []struct {
		name   string
		source string
	}{
		{
			name: "linked",
			source: `<link rel="stylesheet" media="(min-width:400px)" href="data:text/css;base64,` +
				linkBody + `"><div id="bar">x</div>`,
		},
		{
			name: "imported",
			source: `<style>@import url("data:text/css;base64,` + importBody +
				`") (min-width:400px);</style><div id="bar">x</div>`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			styled, err := css.Apply(t.Context(), mustDoc(t, tc.source),
				css.Options{WidthPx: 200, HeightPx: 100, Media: "screen"})
			if err != nil {
				t.Fatal(err)
			}

			wide, err := css.Relayout(t.Context(), styled, 800, 600, "", "", "")
			if err != nil {
				t.Fatal(err)
			}

			narrow, err := css.Relayout(t.Context(), wide, 200, 100, "", "", "")
			if err != nil {
				t.Fatal(err)
			}

			again, err := css.Relayout(t.Context(), narrow, 800, 600, "", "", "")
			if err != nil {
				t.Fatal(err)
			}

			got, ok := pubstate.StyledOf(again)
			if !ok || got.Doc == nil {
				t.Fatal("expected valid Blinkless styled document after relayout")
			}
		})
	}
}
