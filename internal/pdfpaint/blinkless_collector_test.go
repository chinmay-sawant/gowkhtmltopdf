package pdfpaint

import (
	"reflect"
	"testing"

	blinkcss "github.com/chinmay-sawant/blinkless/css"
	blinkhtml "github.com/chinmay-sawant/blinkless/html"
	blinklayout "github.com/chinmay-sawant/blinkless/layout"
)

const collectorFixture = `<!DOCTYPE html><html><head><style>
	body { margin: 0; }
	section { break-inside: avoid; }
	table { width: 100%; border-collapse: collapse; }
</style></head><body>
	<section id="a" class="x"><h1>Title</h1>
		<table><thead><tr><th>Col</th></tr></thead>
		<tbody><tr><td>Val</td></tr><tr><td>Two</td></tr></tbody></table>
	</section>
	<section id="b"><h2>Second</h2><p>Text</p></section>
</body></html>`

type boxSummary struct {
	Kind                  boxKind
	X, Y, W, H            float64
	OpStart, OpEnd        int
	Children, HeaderRows  int
	Name                  string
	Parent                int
	SharedStyleDisplay    string
	SharedStyleBreakInner string
}

func parentIndex(res *Result, boxNode *box) int {
	if boxNode.node == nil || boxNode.node.Parent == nil {
		return -1
	}

	for idx, other := range res.boxes {
		if other.node == boxNode.node.Parent {
			return idx
		}
	}

	return -1
}

func summarizeBoxes(res *Result) []boxSummary {
	index := make(map[*box]int, len(res.boxes))
	for idx, boxNode := range res.boxes {
		index[boxNode] = idx
	}

	out := make([]boxSummary, 0, len(res.boxes))

	for _, boxNode := range res.boxes {
		sum := boxSummary{
			Kind: boxNode.kind, X: boxNode.x, Y: boxNode.y, W: boxNode.w, H: boxNode.height,
			OpStart: boxNode.opStart, OpEnd: boxNode.opEnd,
			Children: len(boxNode.children), HeaderRows: boxNode.headerRows, Parent: -1,
		}

		if boxNode.node != nil {
			sum.Name = boxNode.node.Name

			sum.Parent = parentIndex(res, boxNode)
		}

		if boxNode.style != nil {
			sum.SharedStyleDisplay = boxNode.style.Display
			sum.SharedStyleBreakInner = boxNode.style.PageBreakInside
		}

		out = append(out, sum)
	}

	return out
}

// bridgeBoth lays the fixture out twice and bridges it through both paths:
// from Pagination.Boxes, and through a visitor that keeps no PrintBox slice.
func bridgeBoth(t *testing.T) (*Result, *Result) {
	t.Helper()

	doc, err := blinkhtml.Parse([]byte(collectorFixture))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	styled, err := blinkcss.Apply(t.Context(), doc, blinkcss.Options{WidthPx: 600, HeightPx: 800, Media: "print"})
	if err != nil {
		t.Fatalf("css: %v", err)
	}

	plainDisplay, err := blinklayout.DisplayListOptions(t.Context(), styled,
		blinklayout.Options{IncludePagination: true, SkipBoxes: true})
	if err != nil {
		t.Fatalf("plain display: %v", err)
	}
	defer plainDisplay.Release()

	plain, err := ResultFromBlinkless(plainDisplay)
	if err != nil {
		t.Fatalf("plain bridge: %v", err)
	}

	collector := NewBlinklessCollector()

	streamedDisplay, err := blinklayout.DisplayListOptions(t.Context(), styled, blinklayout.Options{
		IncludePagination: true, SkipBoxes: true, PaginationVisitor: collector.Visit,
	})
	if err != nil {
		t.Fatalf("streamed display: %v", err)
	}
	defer streamedDisplay.Release()

	if len(streamedDisplay.Pagination.Boxes) != 0 {
		t.Fatalf("streamed display kept %d pagination boxes", len(streamedDisplay.Pagination.Boxes))
	}

	streamed, err := ResultFromBlinklessCollected(streamedDisplay, collector)
	if err != nil {
		t.Fatalf("collected bridge: %v", err)
	}

	return plain, streamed
}

// TestCollectorMatchesPlainBridge pins that bridging through a visitor builds
// the same box tree, header rows and heading metadata as bridging from
// Pagination.Boxes.
func TestCollectorMatchesPlainBridge(t *testing.T) {
	t.Parallel()

	want, got := bridgeBoth(t)

	if len(want.boxes) < 8 {
		t.Fatalf("fixture produced only %d boxes; test would prove little", len(want.boxes))
	}

	if !reflect.DeepEqual(summarizeBoxes(want), summarizeBoxes(got)) {
		t.Fatalf("box trees differ\nwant %+v\n got %+v", summarizeBoxes(want), summarizeBoxes(got))
	}

	if len(want.headingMeta) == 0 {
		t.Fatal("fixture produced no heading metadata")
	}

	if wantHeads, gotHeads := headingTexts(want), headingTexts(got); !reflect.DeepEqual(wantHeads, gotHeads) {
		t.Fatalf("heading metadata differs: want %v got %v", wantHeads, gotHeads)
	}

	if len(want.Ops) != len(got.Ops) {
		t.Fatalf("op counts differ: %d vs %d", len(want.Ops), len(got.Ops))
	}
}

func headingTexts(res *Result) []string {
	out := make([]string, 0, len(res.headingMeta))

	for _, boxNode := range res.boxes {
		if meta, ok := res.headingMeta[boxNode.node]; ok {
			out = append(out, meta.tag+":"+meta.text)
		}
	}

	return out
}
