package imageout

import (
	"image"
	"reflect"
	"testing"
)

// The PDF writer shapes Hebrew and Arabic; image output must draw the same
// visual form, so logical text and its visual spelling under a left-to-right
// override render identically.
func TestRenderHTMLTurnsHebrewRightToLeft(t *testing.T) {
	t.Parallel()

	render := func(body string) image.Image {
		img, err := RenderHTML(t.Context(),
			[]byte(`<!DOCTYPE html><body style="margin:0;font-size:24px">`+body),
			RenderOptions{Width: 200})
		if err != nil {
			t.Fatal(err)
		}

		return img
	}

	logical := render("<p>אבג</p>")
	overridden := render(`<p style="unicode-bidi:bidi-override;direction:ltr">גבא</p>`)

	if !reflect.DeepEqual(logical, overridden) {
		t.Error("logical Hebrew does not draw as its visual spelling")
	}
}
