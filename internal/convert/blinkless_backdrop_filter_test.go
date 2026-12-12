package convert

import (
	"image"
	"image/color"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/imageout"
)

// backdropPixelSource mirrors the compositing fixture in imageout
// coordinates: red/blue stripe backdrop (seam at x=80px), translucent
// white shape across the seam (x=60..100px, y=12..36px), lime sibling
// below (y=48..60px). Inline styles only: imageout.Render does not
// collect <style> sheets, same constraint as blinkless_clipping_test.go.
func backdropPixelSource(shapeDecl string) string {
	return `<html><head></head><body style="margin:0">` +
		`<div style="position:relative;width:160px;height:48px">` +
		`<div style="float:left;width:80px;height:48px;background:red"></div>` +
		`<div style="float:left;width:80px;height:48px;background:blue"></div>` +
		`<div style="position:absolute;left:60px;top:12px;width:40px;height:24px;` +
		`background:rgba(255,255,255,0.5);` + shapeDecl + `"></div></div>` +
		`<div style="width:160px;height:12px;background:#0f0"></div>` +
		`</body></html>`
}

func backdropPixelRender(t *testing.T, shapeDecl string) image.Image {
	t.Helper()

	root, err := html.Parse(backdropPixelSource(shapeDecl))
	if err != nil {
		t.Fatal(err)
	}

	img, err := imageout.Render(root, imageout.RenderOptions{
		Width: 200, Background: true, Images: clipDataURIImages,
	})

	if err != nil {
		t.Fatalf("render: %v", err)
	}

	return img
}

func backdropPixelAt(img image.Image, x, y int) color.NRGBA {
	c, ok := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	if !ok {
		return color.NRGBA{}
	}

	return c
}

// TestPrintBackdropFilterPixels proves row 100.4.1 at the pixel level:
// with blur(12px) the backdrop behind the translucent shape mixes
// across the red/blue seam. The center sample sits at the seam
// (x=80px, the shape center): control is 50% white over blue, blur
// mixes red in (red up, blue down). The halo sample 6px left of the
// seam gains blue from the blur. The lime sibling and a stripe point
// outside the shape are pixel-identical to the control render.
func TestPrintBackdropFilterPixels(t *testing.T) {
	t.Parallel()

	control := backdropPixelRender(t, "")
	blurred := backdropPixelRender(t, "backdrop-filter:blur(12px);")

	// Center sample at the seam.
	controlCenter := backdropPixelAt(control, 80, 24)
	blurCenter := backdropPixelAt(blurred, 80, 24)

	if int(blurCenter.R)-int(controlCenter.R) < 30 {
		t.Errorf("center red: blur %v, control %v, want blur at least 30 higher",
			blurCenter, controlCenter)
	}

	if int(controlCenter.B)-int(blurCenter.B) < 30 {
		t.Errorf("center blue: blur %v, control %v, want blur at least 30 lower",
			blurCenter, controlCenter)
	}

	// Halo sample 6px left of the seam (red side in the control).
	controlHalo := backdropPixelAt(control, 74, 24)
	blurHalo := backdropPixelAt(blurred, 74, 24)

	if int(blurHalo.B)-int(controlHalo.B) < 8 {
		t.Errorf("halo blue: blur %v, control %v, want blur at least 8 higher",
			blurHalo, controlHalo)
	}

	if int(controlHalo.R)-int(blurHalo.R) < 8 {
		t.Errorf("halo red: blur %v, control %v, want blur at least 8 lower",
			blurHalo, controlHalo)
	}

	// The lime sibling after the backdrop paints identically.
	if got, want := backdropPixelAt(blurred, 80, 54), backdropPixelAt(control, 80, 54); got != want {
		t.Errorf("lime sibling pixel: blur %v, control %v, want identical", got, want)
	}

	// A stripe point outside the shape rect is untouched.
	if got, want := backdropPixelAt(blurred, 20, 24), backdropPixelAt(control, 20, 24); got != want {
		t.Errorf("outside-shape stripe pixel: blur %v, control %v, want identical", got, want)
	}
}
