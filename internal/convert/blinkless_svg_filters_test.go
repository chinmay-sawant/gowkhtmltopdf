package convert

import (
	"bytes"
	"compress/zlib"
	"image/png"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/svg"
)

// Phase 101.3 subset B tests: feFlood, diffuse lighting (distant and
// point), and fill tiling for url() gradient paints.
//
// Reachability note, probed before writing these: canvas alone ignores
// the filter graph and every fill tiling property (the flood body paints
// its green shape fill, the lighting body paints white, tiling attrs
// change nothing), and a bare linearGradient outside <defs> paints
// black. The emulation rewrites (svg.EmulateSVGFilters,
// svg.EmulateSVGFillTiles) now run inside Rasterize, so the direct
// tests apply them explicitly and the PDF tests at the end exercise
// the same code through the full converter path.

var (
	ftWidthRe  = regexp.MustCompile(`/Width (\d+)`)
	ftHeightRe = regexp.MustCompile(`/Height (\d+)`)
	ftLengthRe = regexp.MustCompile(`/Length (\d+)`)
)

type ftImage struct {
	width, height int
	gray          bool
	data          []byte
}

func ftPDF(t *testing.T, rules, body string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html><head><style>@page{size:200pt 200pt;margin:0}body{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.Background = true
	req.Global.SmartShrinking = false

	return runPDF(t, req)
}

// ftDictAtoi parses one integer field from an image dict.
func ftDictAtoi(t *testing.T, dict string, re *regexp.Regexp) int {
	t.Helper()

	match := re.FindStringSubmatch(dict)

	if match == nil {
		t.Fatalf("image dict %q lacks a field", dict)
	}

	value, err := strconv.Atoi(match[1])
	if err != nil {
		t.Fatal(err)
	}

	return value
}

func ftImages(t *testing.T, raw []byte) []ftImage {
	t.Helper()

	var out []ftImage

	for search := 0; ; {
		idx := bytes.Index(raw[search:], []byte("/Subtype /Image"))
		if idx < 0 {
			break
		}

		start := search + idx
		dictEnd := bytes.Index(raw[start:], []byte("stream\n"))

		if dictEnd < 0 {
			t.Fatal("image dict without stream")
		}

		dict := string(raw[start : start+dictEnd])
		dataStart := start + dictEnd + len("stream\n")

		length := ftDictAtoi(t, dict, ftLengthRe)
		if dataStart+length > len(raw) {
			t.Fatal("image stream runs past the PDF")
		}

		data := raw[dataStart : dataStart+length]
		if strings.Contains(dict, "/FlateDecode") {
			reader, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}

			data, err = io.ReadAll(reader)
			_ = reader.Close()

			if err != nil {
				t.Fatal(err)
			}
		}

		out = append(out, ftImage{
			width:  ftDictAtoi(t, dict, ftWidthRe),
			height: ftDictAtoi(t, dict, ftHeightRe),
			gray:   strings.Contains(dict, "/DeviceGray"),
			data:   data,
		})

		search = dataStart + length
	}

	if len(out) == 0 {
		t.Fatal("no image XObject in PDF")
	}

	return out
}

func ftPixel(t *testing.T, raw []byte, fracX, fracY float64) ([3]byte, int) {
	t.Helper()

	images := ftImages(t, raw)

	var rgb, gray *ftImage

	for i := range images {
		img := &images[i]
		if img.gray {
			if gray == nil {
				gray = img
			}
		} else if rgb == nil {
			rgb = img
		}
	}

	if rgb == nil {
		t.Fatalf("no RGB image in %d images", len(images))
	}

	x := int(fracX * float64(rgb.width-1))
	y := int(fracY * float64(rgb.height-1))
	off := (y*rgb.width + x) * 3

	if off+3 > len(rgb.data) {
		t.Fatalf("pixel %d,%d outside %dx%d payload", x, y, rgb.width, rgb.height)
	}

	color := [3]byte{rgb.data[off], rgb.data[off+1], rgb.data[off+2]}
	mask := ftMaskAt(gray, rgb, x, y)

	return color, mask
}

// ftMaskAt returns the gray mask byte at (x, y), or 255 when the
// image carries no same-size mask (opaque).
func ftMaskAt(gray, rgb *ftImage, x, y int) int {
	mask := 255

	if gray != nil && gray.width == rgb.width && gray.height == rgb.height {
		if goff := y*gray.width + x; goff < len(gray.data) {
			mask = int(gray.data[goff])
		}
	}

	return mask
}

func ftPNGPixel(t *testing.T, svgSrc []byte, fracX, fracY float64) ([3]byte, int) {
	t.Helper()

	pngBytes, _, _, err := svg.Rasterize(svgSrc, 512)
	if err != nil {
		t.Fatalf("rasterize: %v", err)
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}

	b := img.Bounds()
	x := int(fracX * float64(b.Dx()-1))
	y := int(fracY * float64(b.Dy()-1))
	r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()

	return [3]byte{byte(r >> 8), byte(g >> 8), byte(bl >> 8)}, int(a >> 8)
}

// ftEmulatedPixel applies both emulation rewrites, then rasterizes. This
// is the composition the raster hook installs.
func ftEmulatedPixel(t *testing.T, src string, fracX, fracY float64) ([3]byte, int) {
	t.Helper()

	rewritten := svg.EmulateSVGFillTiles(svg.EmulateSVGFilters([]byte(src)))

	return ftPNGPixel(t, rewritten, fracX, fracY)
}

func ftNear(got, want [3]byte, tol int) bool {
	for i := range got {
		diff := int(got[i]) - int(want[i])
		if diff < 0 {
			diff = -diff
		}

		if diff > tol {
			return false
		}
	}

	return true
}

func ftCloseF(t *testing.T, what string, got, want float64) {
	t.Helper()

	if math.Abs(got-want) > 0.01 {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

const ftGradDefs = `<defs><linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="0%">` +
	`<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/>` +
	`</linearGradient></defs>`

func TestPrintSVGFilterTileFlood(t *testing.T) {
	t.Parallel()

	body := func(floodAttrs, filterAttrs string) string {
		return `<svg width="60" height="60" viewBox="0 0 60 60">` +
			`<filter id="f" ` + filterAttrs + `><feFlood ` + floodAttrs + `/>` +
			`<feComposite operator="in" in2="SourceGraphic"/></filter>` +
			`<rect width="60" height="60" fill="#00ff00" filter="url(#f)"/></svg>`
	}

	t.Run("flood-color fills the region", func(t *testing.T) {
		t.Parallel()

		blue, _ := ftEmulatedPixel(t, body(`flood-color="#0000ff" flood-opacity="1"`, ""), 0.5, 0.5)
		if !ftNear(blue, [3]byte{0, 0, 255}, 30) {
			t.Errorf("blue flood at center: got %v, want blue-ish", blue)
		}

		red, _ := ftEmulatedPixel(t, body(`flood-color="#ff0000" flood-opacity="1"`, ""), 0.5, 0.5)
		if !ftNear(red, [3]byte{255, 0, 0}, 30) {
			t.Errorf("red flood at center: got %v, want red-ish", red)
		}

		named, _ := ftEmulatedPixel(t, body(`flood-color="red" flood-opacity="1"`, ""), 0.5, 0.5)
		if !ftNear(named, [3]byte{255, 0, 0}, 30) {
			t.Errorf("named flood-color at center: got %v, want red-ish", named)
		}
	})

	t.Run("flood-opacity zero fades the fill", func(t *testing.T) {
		t.Parallel()

		_, alpha := ftEmulatedPixel(t, body(`flood-color="#ff0000" flood-opacity="0"`, ""), 0.5, 0.5)
		if alpha > 40 {
			t.Errorf("flood-opacity 0 alpha %d, want near transparent", alpha)
		}

		_, halfAlpha := ftEmulatedPixel(t, body(`flood-color="#ff0000" flood-opacity="0.5"`, ""), 0.5, 0.5)
		if halfAlpha < 90 || halfAlpha > 170 {
			t.Errorf("flood-opacity 0.5 alpha %d, want about 128", halfAlpha)
		}
	})

	ftCheckTileFloodTail(t, body)
}

// ftCheckTileFloodTail pins filter-region clipping and the
// style flood-color reading.
func ftCheckTileFloodTail(t *testing.T, body func(floodAttrs, filterAttrs string) string) {
	t.Helper()

	t.Run("filter region clips the flood rect", func(t *testing.T) {
		t.Parallel()

		src := body(`flood-color="#ff0000" flood-opacity="1"`, `x="0" y="0" width="50%" height="50%"`)

		inside, _ := ftEmulatedPixel(t, src, 0.25, 0.25)
		if !ftNear(inside, [3]byte{255, 0, 0}, 30) {
			t.Errorf("inside region: got %v, want red-ish", inside)
		}

		_, outsideAlpha := ftEmulatedPixel(t, src, 0.75, 0.75)
		if outsideAlpha > 40 {
			t.Errorf("outside region alpha %d, want near transparent", outsideAlpha)
		}
	})

	t.Run("style flood-color reads like the attribute", func(t *testing.T) {
		t.Parallel()

		src := `<svg width="60" height="60" viewBox="0 0 60 60">` +
			`<filter id="f"><feFlood style="flood-color:#ff0000;flood-opacity:1"/></filter>` +
			`<rect width="60" height="60" fill="#00ff00" filter="url(#f)"/></svg>`

		got, _ := ftEmulatedPixel(t, src, 0.5, 0.5)
		if !ftNear(got, [3]byte{255, 0, 0}, 30) {
			t.Errorf("style flood-color: got %v, want red-ish", got)
		}
	})
}

func TestPrintSVGFilterTileLightingDistant(t *testing.T) {
	t.Parallel()

	body := func(lightAttrs, extraFilter string) string {
		return `<svg width="60" height="60" viewBox="0 0 60 60">` +
			`<filter id="f" ` + extraFilter + `><feDiffuseLighting ` + lightAttrs + `>` +
			`<feDistantLight azimuth="45" elevation="60"/></feDiffuseLighting></filter>` +
			`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`
	}

	t.Run("lighting-color tints the flat interior", func(t *testing.T) {
		t.Parallel()

		blue, _ := ftEmulatedPixel(t, body(`lighting-color="#0000ff" diffuseConstant="2"`, ""), 0.5, 0.5)
		if !ftNear(blue, [3]byte{0, 0, 255}, 40) {
			t.Errorf("blue lighting at center: got %v, want blue-ish", blue)
		}

		red, _ := ftEmulatedPixel(t, body(`lighting-color="#ff0000" diffuseConstant="2"`, ""), 0.5, 0.5)
		if !ftNear(red, [3]byte{255, 0, 0}, 40) {
			t.Errorf("red lighting at center: got %v, want red-ish", red)
		}
	})

	t.Run("linear interpolation reads brighter than srgb", func(t *testing.T) {
		t.Parallel()

		linear := svg.EmulatedLighting{
			SurfaceScale: 1, Diffuse: 0.5, Elevation: 60, Color: [3]float64{0, 0, 1}, Linear: true,
		}

		srgb := linear
		srgb.Linear = false

		linPix := linear.ShadeAt(0, 0, 0, 0)
		srgbPix := srgb.ShadeAt(0, 0, 0, 0)

		if int(linPix[2]) < int(srgbPix[2])+20 {
			t.Errorf("linear blue %v should sit well above srgb blue %v", linPix, srgbPix)
		}

		// The outline band shade differs from the flat interior shade.
		flat := svg.EmulatedLighting{
			SurfaceScale: 1, Diffuse: 1, Azimuth: 45, Elevation: 60, Color: [3]float64{1, 1, 1},
		}

		if flat.ShadeAt(1, 0, 0, 0) == flat.ShadeAt(0, 0, 0, 0) {
			t.Error("band shade should differ from the flat interior shade")
		}
	})
}

func TestPrintSVGFilterTileLightingPoint(t *testing.T) {
	t.Parallel()

	body := func(lightAttrs string) string {
		return `<svg width="60" height="60" viewBox="0 0 60 60">` +
			`<filter id="f"><feDiffuseLighting ` + lightAttrs + `>` +
			`<fePointLight x="30" y="30" z="80"/></feDiffuseLighting></filter>` +
			`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`
	}

	t.Run("point light at the center lights the center full", func(t *testing.T) {
		t.Parallel()

		blue, _ := ftEmulatedPixel(t, body(`lighting-color="#0000ff" diffuseConstant="2"`), 0.5, 0.5)
		if !ftNear(blue, [3]byte{0, 0, 255}, 40) {
			t.Errorf("point blue at center: got %v, want blue-ish", blue)
		}

		red, _ := ftEmulatedPixel(t, body(`lighting-color="#ff0000" diffuseConstant="2"`), 0.5, 0.5)
		if !ftNear(red, [3]byte{255, 0, 0}, 40) {
			t.Errorf("point red at center: got %v, want red-ish", red)
		}
	})

	t.Run("point light falls off away from the center", func(t *testing.T) {
		t.Parallel()

		// The rewrite paints the flat interior with the center sample,
		// so falloff is a ShadeAt property, not a pixel property here.
		light := svg.EmulatedLighting{
			SurfaceScale: 1, Diffuse: 0.5, Point: true,
			PointX: 30, PointY: 30, PointZ: 80,
			Color: [3]float64{0, 0, 1}, Linear: false,
		}

		center := light.ShadeAt(0, 0, 30, 30)
		corner := light.ShadeAt(0, 0, 3, 3)

		if int(corner[2]) >= int(center[2])-5 {
			t.Errorf("corner shade %v should sit below center shade %v", corner, center)
		}
	})
}

func TestPrintSVGFilterTileFillTiling(t *testing.T) {
	t.Parallel()

	body := func(rectAttrs string) string {
		return `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<rect width="60" height="60" fill="url(#g)" ` + rectAttrs + `/></svg>`
	}

	t.Run("repeat wraps the gradient per tile", func(t *testing.T) {
		t.Parallel()

		control, _ := ftPNGPixel(t, []byte(body("")), 0.75, 0.5)
		if int(control[2]) <= int(control[0]) {
			t.Fatalf("control at 0.75 should be blue-dominant, got %v", control)
		}

		tiled, _ := ftEmulatedPixel(t, body(`fill-size="20px 60px" fill-repeat="repeat"`), 0.75, 0.5)
		if int(tiled[0]) <= int(tiled[2]) {
			t.Errorf("tiled at 0.75 (tile local 0.25) should be red-dominant, got %v", tiled)
		}
	})

	t.Run("no-repeat leaves the rest unpainted", func(t *testing.T) {
		t.Parallel()

		src := body(`fill-size="20px 60px" fill-repeat="no-repeat" fill-position="0 0"`)

		_, insideAlpha := ftEmulatedPixel(t, src, 0.17, 0.5)
		if insideAlpha < 200 {
			t.Errorf("inside the single tile alpha %d, want opaque", insideAlpha)
		}

		_, outsideAlpha := ftEmulatedPixel(t, src, 0.75, 0.5)
		if outsideAlpha > 40 {
			t.Errorf("outside the single tile alpha %d, want near transparent", outsideAlpha)
		}
	})

	ftCheckTileFillTilingTail(t, body)
}

// ftCheckTileFillTilingTail pins centered positioning and the
// cover-without-natural-size full tile.
func ftCheckTileFillTilingTail(t *testing.T, body func(rectAttrs string) string) {
	t.Helper()

	t.Run("center position moves the single tile", func(t *testing.T) {
		t.Parallel()

		src := body(`fill-size="20px 60px" fill-repeat="no-repeat" fill-position="center"`)

		_, leftAlpha := ftEmulatedPixel(t, src, 0.17, 0.5)
		if leftAlpha > 40 {
			t.Errorf("left of centered tile alpha %d, want near transparent", leftAlpha)
		}

		_, midAlpha := ftEmulatedPixel(t, src, 0.5, 0.5)
		if midAlpha < 200 {
			t.Errorf("center tile alpha %d, want opaque", midAlpha)
		}
	})

	t.Run("cover without a natural size is one full tile", func(t *testing.T) {
		t.Parallel()

		control, _ := ftPNGPixel(t, []byte(body("")), 0.75, 0.5)
		covered, _ := ftEmulatedPixel(t, body(`fill-size="cover"`), 0.75, 0.5)

		if !ftNear(covered, control, 12) {
			t.Errorf("cover pixel %v should match control %v", covered, control)
		}
	})
}

func TestPrintSVGFilterTileLayoutMath(t *testing.T) {
	t.Parallel()

	box := svg.TileRect{X0: 0, Y0: 0, X1: 100, Y1: 60}

	t.Run("space spreads tiles edge to edge", func(t *testing.T) {
		t.Parallel()

		rects, ok := svg.TileRects(svg.FillTileSpec{Repeat: "space", Size: "30px 60px"}, box, box, svg.NaturalTileSize{})
		if !ok || len(rects) != 3 {
			t.Fatalf("space layout: rects %v ok %v, want 3 tiles", rects, ok)
		}

		for i, wantX := range []float64{0, 35, 70} {
			ftCloseF(t, "space tile x", rects[i].X0, wantX)
		}
	})

	t.Run("round rescales tiles to fit whole", func(t *testing.T) {
		t.Parallel()

		rects, ok := svg.TileRects(svg.FillTileSpec{Repeat: "round", Size: "30px 60px"}, box, box, svg.NaturalTileSize{})
		if !ok || len(rects) != 3 {
			t.Fatalf("round layout: rects %v ok %v, want 3 tiles", rects, ok)
		}

		ftCloseF(t, "round tile width", rects[0].W(), 100.0/3)
		ftCloseF(t, "round last tile end", rects[2].X1, 100)
	})

	t.Run("repeat-x tiles one axis only", func(t *testing.T) {
		t.Parallel()

		rects, ok := svg.TileRects(svg.FillTileSpec{Repeat: "repeat-x", Size: "20px 20px"}, box, box, svg.NaturalTileSize{})
		if !ok || len(rects) != 5 {
			t.Fatalf("repeat-x layout: rects %v ok %v, want 5 tiles", rects, ok)
		}
	})

	ftCheckTilePositions(t, box)

	ftCheckTileSizesInvalid(t, box)
}

// ftCheckTilePositions pins right/bottom and percent tile positions.
func ftCheckTilePositions(t *testing.T, box svg.TileRect) {
	t.Helper()

	t.Run("right bottom and percent positions", func(t *testing.T) {
		t.Parallel()

		rects, ok := svg.TileRects(svg.FillTileSpec{
			Repeat: "no-repeat", Size: "20px 20px", Position: "right bottom",
		}, box, box, svg.NaturalTileSize{})

		if !ok || len(rects) != 1 {
			t.Fatalf("right bottom layout: rects %v ok %v", rects, ok)
		}

		ftCloseF(t, "right bottom x", rects[0].X0, 80)
		ftCloseF(t, "right bottom y", rects[0].Y0, 40)

		rects, ok = svg.TileRects(svg.FillTileSpec{
			Repeat: "no-repeat", Size: "20px 20px", Position: "50% 50%",
		}, box, box, svg.NaturalTileSize{})

		if !ok || len(rects) != 1 {
			t.Fatalf("percent layout: rects %v ok %v", rects, ok)
		}

		ftCloseF(t, "percent x", rects[0].X0, 40)
		ftCloseF(t, "percent y", rects[0].Y0, 20)
	})
}

// ftCheckTileSizesInvalid pins percent/auto/cover/contain sizes
// and invalid layout rejection.
func ftCheckTileSizesInvalid(t *testing.T, box svg.TileRect) {
	t.Helper()

	t.Run("sizes percent auto cover contain", func(t *testing.T) {
		t.Parallel()

		single := func(spec svg.FillTileSpec, nat svg.NaturalTileSize) svg.TileRect {
			rects, ok := svg.TileRects(spec, box, box, nat)

			if !ok || len(rects) == 0 {
				t.Fatalf("layout %v: rects %v ok %v", spec, rects, ok)
			}

			return rects[0]
		}

		noNat := svg.FillTileSpec{Repeat: "no-repeat", Size: "50% auto"}
		first := single(noNat, svg.NaturalTileSize{})
		ftCloseF(t, "50% width", first.W(), 50)
		ftCloseF(t, "auto height from box", first.H(), 60)

		oneLen := svg.FillTileSpec{Repeat: "no-repeat", Size: "30px"}
		first = single(oneLen, svg.NaturalTileSize{})
		ftCloseF(t, "one length width", first.W(), 30)
		ftCloseF(t, "one length height", first.H(), 60)

		nat := svg.NaturalTileSize{W: 20, H: 20}
		cover := single(svg.FillTileSpec{Repeat: "no-repeat", Size: "cover"}, nat)
		ftCloseF(t, "cover width", cover.W(), 100)
		ftCloseF(t, "cover height", cover.H(), 100)

		contain := single(svg.FillTileSpec{Repeat: "no-repeat", Size: "contain"}, nat)
		ftCloseF(t, "contain width", contain.W(), 60)
		ftCloseF(t, "contain height", contain.H(), 60)
	})

	t.Run("invalid and oversized layouts fail", func(t *testing.T) {
		t.Parallel()

		if _, ok := svg.TileRects(svg.FillTileSpec{Repeat: "bogus", Size: "20px 20px"}, box, box, svg.NaturalTileSize{}); ok {
			t.Error("bogus repeat should fail")
		}

		if _, ok := svg.TileRects(svg.FillTileSpec{Size: "bogus"}, box, box, svg.NaturalTileSize{}); ok {
			t.Error("bogus size should fail")
		}

		if _, ok := svg.TileRects(svg.FillTileSpec{Size: "1px 1px"}, box, box, svg.NaturalTileSize{}); ok {
			t.Error("layout past the tile bound should fail")
		}
	})
}

func TestPrintSVGFilterTileOriginAndBreak(t *testing.T) {
	t.Parallel()

	t.Run("stroke-box origin grows the fill box", func(t *testing.T) {
		t.Parallel()

		fillBox := svg.TileRect{X0: 10, Y0: 10, X1: 70, Y1: 70}

		got := svg.FillOriginBox("stroke-box", fillBox, 10)
		if got != (svg.TileRect{X0: 5, Y0: 5, X1: 75, Y1: 75}) {
			t.Errorf("stroke-box: got %v, want grown by 5", got)
		}

		if got := svg.FillOriginBox("border-box", fillBox, 10); got != (svg.TileRect{X0: 5, Y0: 5, X1: 75, Y1: 75}) {
			t.Errorf("border-box: got %v, want grown by 5", got)
		}

		for _, origin := range []string{"fill-box", "content-box", "padding-box", "match-parent", ""} {
			if got := svg.FillOriginBox(origin, fillBox, 10); got != fillBox {
				t.Errorf("origin %q: got %v, want the fill box", origin, got)
			}
		}
	})

	t.Run("origin box moves the tile start", func(t *testing.T) {
		t.Parallel()

		body := func(origin string) string {
			return `<svg width="100" height="100" viewBox="0 0 100 100">` + ftGradDefs +
				`<rect x="20" y="0" width="60" height="100" fill="url(#g)" stroke-width="20" ` +
				`fill-size="20px 100px" fill-repeat="no-repeat" fill-position="0 0" fill-origin="` + origin + `"/></svg>`
		}

		// Stroke-box starts the tile at x=10, so x=25 sits at tile
		// fraction 0.75 (blue side). Fill-box starts at x=20, so x=25
		// sits at fraction 0.25 (red side).
		strokeBox, _ := ftEmulatedPixel(t, body("stroke-box"), 0.25, 0.5)
		if int(strokeBox[2]) <= int(strokeBox[0]) {
			t.Errorf("stroke-box origin at x=25: got %v, want blue-dominant", strokeBox)
		}

		fillBox, _ := ftEmulatedPixel(t, body("fill-box"), 0.25, 0.5)
		if int(fillBox[0]) <= int(fillBox[2]) {
			t.Errorf("fill-box origin at x=25: got %v, want red-dominant", fillBox)
		}
	})

	ftCheckTileBreakPlacement(t)

	t.Run("break alone does not move a single shape", func(t *testing.T) {
		t.Parallel()

		src := `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
			`<rect width="60" height="60" fill="url(#g)" fill-break="slice"/></svg>`

		want, _ := ftPNGPixel(t, []byte(src), 0.75, 0.5)
		got, _ := ftEmulatedPixel(t, src, 0.75, 0.5)

		if !ftNear(got, want, 12) {
			t.Errorf("fill-break slice on one rect: got %v, want control %v", got, want)
		}
	})
}

// ftCheckTileBreakPlacement pins slice/clone/bounding-box
// fragment placement and the single-fragment identity.
func ftCheckTileBreakPlacement(t *testing.T) {
	t.Helper()

	t.Run("break placement for fragments", func(t *testing.T) {
		t.Parallel()

		frags := []svg.TileRect{{X0: 0, Y0: 0, X1: 10, Y1: 10}, {X0: 20, Y0: 0, X1: 50, Y1: 10}}

		slice, ok := svg.FillBreakPlacement("slice", frags, 1)
		if !ok || slice != (svg.TileRect{X0: 10, Y0: 0, X1: 50, Y1: 10}) {
			t.Errorf("slice fragment 1: got %v ok %v, want the strip box", slice, ok)
		}

		clone, ok := svg.FillBreakPlacement("clone", frags, 1)
		if !ok || clone != frags[1] {
			t.Errorf("clone fragment 1: got %v ok %v, want its own box", clone, ok)
		}

		whole, ok := svg.FillBreakPlacement("bounding-box", frags, 1)
		if !ok || whole != (svg.TileRect{X0: 0, Y0: 0, X1: 50, Y1: 10}) {
			t.Errorf("bounding-box: got %v ok %v, want the union", whole, ok)
		}

		// One shape is one fragment: every mode gives its own box.
		for _, mode := range []string{"slice", "clone", "bounding-box"} {
			box, ok := svg.FillBreakPlacement(mode, frags[:1], 0)
			if !ok || box != frags[0] {
				t.Errorf("single fragment %s: got %v ok %v", mode, box, ok)
			}
		}
	})
}

func TestPrintSVGFilterTilePDFToday(t *testing.T) {
	t.Parallel()

	// The raster hook is in Rasterize now, so the PDF path goes through
	// the same emulate rewrites as the direct tests above. These pixel
	// checks pin the full path: CSS cascade and serializer bake in
	// layout, then svg.EmulateSVGFilters and svg.EmulateSVGFillTiles,
	// then canvas and the PDF image writer.
	const floodBody = `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feFlood flood-color="#0000ff" flood-opacity="1"/>` +
		`<feComposite operator="in" in2="SourceGraphic"/></filter>` +
		`<rect width="60" height="60" fill="#00ff00" filter="url(#f)"/></svg>`

	blue, mask := ftPixel(t, ftPDF(t, "", floodBody), 0.5, 0.5)
	if !ftNear(blue, [3]byte{0, 0, 255}, 30) || mask < 200 {
		t.Errorf("PDF flood control: got %v mask %d, want blue-ish opaque", blue, mask)
	}

	red, _ := ftPixel(t, ftPDF(t, "feFlood{flood-color:#ff0000}", floodBody), 0.5, 0.5)
	if !ftNear(red, [3]byte{255, 0, 0}, 30) {
		t.Errorf("PDF flood-color override: got %v, want red-ish", red)
	}

	_, fadedMask := ftPixel(t, ftPDF(t, "feFlood{flood-opacity:0}", floodBody), 0.5, 0.5)
	if fadedMask > 40 {
		t.Errorf("PDF flood-opacity:0 mask %d, want near transparent", fadedMask)
	}

	const lightBody = `<svg width="60" height="60" viewBox="0 0 60 60">` +
		`<filter id="f"><feDiffuseLighting lighting-color="#0000ff" diffuseConstant="2">` +
		`<feDistantLight azimuth="45" elevation="60"/></feDiffuseLighting>` +
		`<feComposite operator="in" in2="SourceGraphic"/></filter>` +
		`<rect width="60" height="60" fill="#ffffff" filter="url(#f)"/></svg>`

	blueLight, _ := ftPixel(t, ftPDF(t, "", lightBody), 0.5, 0.5)
	if !ftNear(blueLight, [3]byte{0, 0, 255}, 40) {
		t.Errorf("PDF lighting control: got %v, want blue-ish", blueLight)
	}

	redLight, _ := ftPixel(t, ftPDF(t, "feDiffuseLighting{lighting-color:#ff0000}", lightBody), 0.5, 0.5)
	if !ftNear(redLight, [3]byte{255, 0, 0}, 40) {
		t.Errorf("PDF lighting-color override: got %v, want red-ish", redLight)
	}

	const tileBody = `<svg width="60" height="60" viewBox="0 0 60 60">` + ftGradDefs +
		`<rect width="60" height="60" fill="url(#g)" fill-size="20px 60px" fill-repeat="repeat"/></svg>`

	control, _ := ftPixel(t, ftPDF(t, "", `<svg width="60" height="60" viewBox="0 0 60 60">`+ftGradDefs+
		`<rect width="60" height="60" fill="url(#g)"/></svg>`), 0.75, 0.5)

	if int(control[2]) <= int(control[0]) {
		t.Fatalf("PDF tile control at 0.75 should be blue-dominant, got %v", control)
	}

	tiled, tileMask := ftPixel(t, ftPDF(t, "", tileBody), 0.75, 0.5)
	if int(tiled[0]) <= int(tiled[2]) {
		t.Errorf("PDF tiled at 0.75 (tile local 0.25): got %v, want red-dominant", tiled)
	}

	if tileMask < 200 {
		t.Errorf("PDF tile center mask %d, want an embedded opaque raster", tileMask)
	}
}
