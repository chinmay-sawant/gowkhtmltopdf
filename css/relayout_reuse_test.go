package css_test

import (
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/css"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pubstate"
)

func TestRelayoutProducesNewStyledDocument(t *testing.T) {
	t.Parallel()

	styled, err := css.Apply(t.Context(), mustDoc(t, `<style>p { color: #123456 }</style><p>Hi</p>`),
		css.Options{WidthPx: 200, HeightPx: 100, Media: "screen"})
	if err != nil {
		t.Fatal(err)
	}

	next, err := css.Relayout(t.Context(), styled, 320, 240, "", "", "")
	if err != nil {
		t.Fatal(err)
	}

	before, okBefore := pubstate.StyledOf(styled)
	after, okAfter := pubstate.StyledOf(next)

	if !okBefore || !okAfter || before.Doc == nil || after.Doc == nil {
		t.Fatal("expected valid Blinkless styled documents before and after relayout")
	}

	if after.WidthPx != 320 || after.HeightPx != 240 {
		t.Fatalf("viewport = %dx%d, want 320x240", after.WidthPx, after.HeightPx)
	}
}
