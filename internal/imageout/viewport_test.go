package imageout

import (
	"bytes"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

func TestResolveImageViewport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		width, height int
		want          imageViewport
	}{
		{
			name: "defaults",
			want: imageViewport{WidthPx: 1024, HeightPx: 0, WidthPt: 768, HeightPt: 768},
		},
		{
			name:  "width only",
			width: 1400,
			want:  imageViewport{WidthPx: 1400, HeightPx: 0, WidthPt: 1050, HeightPt: 1050},
		},
		{
			name:   "width and height",
			width:  1024,
			height: 900,
			want:   imageViewport{WidthPx: 1024, HeightPx: 900, WidthPt: 768, HeightPt: 675},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := resolveImageViewport(testCase.width, testCase.height); got != testCase.want {
				t.Fatalf("resolveImageViewport(%d, %d) = %+v, want %+v",
					testCase.width, testCase.height, got, testCase.want)
			}
		})
	}
}

// TestLinkMediaUsesLayoutViewport checks that linked stylesheet media queries
// evaluate against the layout viewport: at Width 1024px, (max-width: 1100px)
// matches (paints red) and (min-width: 1100px) does not (does not paint blue).
func TestLinkMediaUsesLayoutViewport(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/index.html":
			writer.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(writer, `<html><head>
<link rel="stylesheet" media="(max-width: 1100px)" href="/max-1100.css">
<link rel="stylesheet" media="(min-width: 1100px)" href="/min-1100.css">
</head><body style="margin:0"><div class="box" style="width:40px;height:40px"></div></body></html>`)
		case "/max-1100.css":
			writer.Header().Set("Content-Type", "text/css")
			_, _ = io.WriteString(writer, ".box { background: #ff0000 }")
		case "/min-1100.css":
			writer.Header().Set("Content-Type", "text/css")
			_, _ = io.WriteString(writer, ".box { background: #0000ff }")
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)

	global := settings.DefaultPdfGlobal()
	global.Background = true

	imgSet := settings.DefaultImageGlobal()
	imgSet.Width = 1024
	imgSet.Height = 60
	imgSet.SmartWidth = false

	obj := settings.PdfObject{
		Page: server.URL + "/index.html",
		Load: settings.DefaultLoadPage(),
	}

	var out bytes.Buffer
	req := NewRequest(global, imgSet, []settings.PdfObject{obj}, &out)

	if err := RunRequest(t.Context(), req, io.Discard); err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}

	got, _ := color.NRGBAModel.Convert(img.At(20, 20)).(color.NRGBA)
	if got.R < 200 || got.B > 50 {
		t.Fatalf("box pixel = %+v, want red from (max-width: 1100px)", got)
	}
}
