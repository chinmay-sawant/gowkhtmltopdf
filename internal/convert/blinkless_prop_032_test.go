package convert

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/imageout"
)

const prop032MaskGradient = "linear-gradient(90deg,#000,transparent 65%)"

// TestPropertyDemoProp032MaskFixtures checks the two mask demo fixes in
// prop-032: row 398 uses the stated gradient (default first stop at 0,
// transparent at 65%), and the .m81dots helper used by rows 402 and 403
// paints a solid background so the mask tile is the only dot pattern.
func TestPropertyDemoProp032MaskFixtures(t *testing.T) {
	t.Parallel()

	source, err := os.ReadFile(filepath.Join("..", "..", "testdata", "properties", "html", "prop-032.html"))
	if err != nil {
		t.Fatal(err)
	}

	html := string(source)
	if !strings.Contains(html, "mask-image:"+prop032MaskGradient+";") {
		t.Fatalf("prop-032 row 398 does not apply mask-image:%s", prop032MaskGradient)
	}

	if strings.Contains(html, "linear-gradient(90deg,#000 65%,transparent 95%)") {
		t.Fatal("prop-032 row 398 still uses the 65% to 95% fade")
	}

	helperStart := strings.Index(html, ".m81dots {")
	if helperStart < 0 {
		t.Fatal("prop-032 has no .m81dots helper")
	}

	helperEnd := strings.Index(html[helperStart:], "}")
	if helperEnd < 0 {
		t.Fatal("prop-032 .m81dots helper is unterminated")
	}

	helper := html[helperStart : helperStart+helperEnd]
	if strings.Contains(helper, "background-image") || strings.Contains(helper, "radial-gradient") {
		t.Fatalf(".m81dots still carries a background dot pattern: %s", helper)
	}

	if !strings.Contains(helper, "background-color: #1f4b99") {
		t.Fatalf(".m81dots lacks the solid blue background: %s", helper)
	}

	if got := strings.Count(html, `class="m81dots"`); got != 4 {
		t.Fatalf("prop-032 m81dots demos = %d, want 4 across rows 402 and 403", got)
	}
}

// TestPropertyDemoProp032MaskGradientStops renders the row 398 declaration
// through the image path and probes the default first stop and the 65% stop.
func TestPropertyDemoProp032MaskGradientStops(t *testing.T) {
	t.Parallel()

	page := `<!DOCTYPE html><html><body style="margin:0;background:#ffffff">` +
		`<div style="width:200px;height:20px;background:#ff0000;mask-image:` + prop032MaskGradient + `;"></div>` +
		`</body></html>`

	img, err := imageout.RenderHTML(t.Context(), []byte(page), imageout.RenderOptions{
		Width: 200, Height: 20, Background: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	greenAt := func(x int) uint8 {
		t.Helper()

		pixel, ok := color.NRGBAModel.Convert(img.At(x, 10)).(color.NRGBA)
		if !ok {
			t.Fatalf("pixel (%d,10) is not NRGBA", x)
		}

		return pixel.G
	}

	if got := greenAt(1); got > 5 {
		t.Errorf("left edge green = %d, want near 0 for an opaque start stop", got)
	}

	if got := greenAt(65); got < 120 || got > 136 {
		t.Errorf("midpoint green = %d, want about 128 for a 0 to 65%% fade", got)
	}

	for _, x := range []int{130, 160, 199} {
		got, ok := color.NRGBAModel.Convert(img.At(x, 10)).(color.NRGBA)
		if !ok {
			t.Fatalf("pixel (%d,10) is not NRGBA", x)
		}

		if got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
			t.Errorf("pixel (%d,10) = %v, want white at or beyond the 65%% stop", x, got)
		}
	}
}

// TestPropertyDemoProp032MaskGradientStopsPDF checks the same gradient in
// the PDF soft mask: alpha falls linearly from 1 at the default first stop
// to 0 at 65% and stays 0 past it.
func TestPropertyDemoProp032MaskGradientStopsPDF(t *testing.T) {
	t.Parallel()

	_, alpha := maskPlaceRender(t, maskLayerBase,
		"mask-image:"+prop032MaskGradient+";mask-repeat:no-repeat;")

	const transitionEnd = 96 * 0.65

	assertMaskAlpha(t, "start", alpha(1, 24), 1-1.5/transitionEnd)
	assertMaskAlpha(t, "mid", alpha(31, 24), 1-31.5/transitionEnd)
	assertMaskAlpha(t, "at 65%", alpha(62, 24), 0)
	assertMaskAlpha(t, "past 65%", alpha(90, 24), 0)
}
