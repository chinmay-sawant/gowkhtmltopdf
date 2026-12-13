package layout

import (
	"strings"
	"testing"
)

// hangingRunBaselines lays out "A <span>mid</span> B" at the given span
// size with alignment-baseline: hanging and returns the A and mid text op
// baselines (canvas points, y down).
func hangingRunBaselines(t *testing.T, spanSize string) (float64, float64) {
	t.Helper()

	res := layoutHTML(t, `<html><body><div style="font-size:22px;line-height:36px">A `+
		`<span style="font-size:`+spanSize+`;alignment-baseline:hanging">mid</span> B</div></body></html>`,
		sheet(t, `body{margin:0}`))

	var aY, midY float64

	var haveA, haveMid bool

	for _, op := range res.Ops {
		if op.Kind != OpText {
			continue
		}

		text := strings.TrimSpace(op.Text)
		if text == "A" {
			aY, haveA = op.Y, true
		}

		if strings.Contains(text, "mid") {
			midY, haveMid = op.Y, true
		}
	}

	if !haveA || !haveMid {
		t.Fatalf("missing A or mid text op (A=%v mid=%v)", haveA, haveMid)
	}

	return aY, midY
}

// TestAlignmentBaselineHangingDemoStructure mirrors the prop-003 demo
// cell (table, flex pair, fixed-height boxes) and checks the hanging run
// lifts there too.
func TestAlignmentBaselineHangingDemoStructure(t *testing.T) {
	t.Parallel()

	boxStyle := "height:40px;background:#eef2f8;border-bottom:1px solid #e4572e;" +
		"line-height:36px;padding-left:6px;font-size:22px;color:#1a1f24;"
	spanBase := `<span style="font-size:10px;alignment-baseline:baseline;">mid</span>`
	spanHang := `<span style="font-size:10px;alignment-baseline:hanging;">mid</span>`
	src := `<html><body><table style="width:100%;border-collapse:collapse"><tr><td>` +
		`<div style="display:flex;gap:6px">` +
		`<div style="flex:1"><div style="` + boxStyle + `">A ` + spanBase + ` B</div></div>` +
		`<div style="flex:1"><div style="` + boxStyle + `">A ` + spanHang + ` B</div></div>` +
		`</div></td></tr></table></body></html>`

	res := layoutHTML(t, src, sheet(t, `body{margin:0}`))

	var mids [][2]float64

	for _, op := range res.Ops {
		if op.Kind == OpText && strings.Contains(op.Text, "mid") {
			mids = append(mids, [2]float64{op.X, op.Y})
		}
	}

	if len(mids) != 2 {
		t.Fatalf("found %d mid ops, want 2", len(mids))
	}

	// Left box is the baseline control, right box is hanging.
	if lift := mids[0][1] - mids[1][1]; lift < 4 {
		t.Errorf("demo-structure hanging lift = %.2fpt, want at least 4pt", lift)
	}
}

// TestAlignmentBaselineHangingAuditCell mirrors the exact prop-003 audit
// table cell (fixed layout, four columns, trimmed demo styles).
func TestAlignmentBaselineHangingAuditCell(t *testing.T) {
	t.Parallel()

	css := `table.audit{width:100%;border-collapse:collapse;table-layout:fixed}` +
		`table.audit td{border:1px solid #b8c0cc;vertical-align:top;padding:6px 7px}` +
		`td.idx{width:36px}td.prop{width:22%}td.desc{width:38%;font-size:8.5pt}td.effect{width:34%}` +
		`.pair{display:flex;gap:6px}.pair>div{flex:1}` +
		`.cap{font-size:7pt;display:block;margin-bottom:2px}`

	boxStyle := "height:40px;background:#eef2f8;border-bottom:1px solid #e4572e;" +
		"line-height:36px;padding-left:6px;font-size:22px;color:#1a1f24;"
	spanBase := `<span style="font-size:10px;alignment-baseline:baseline;">mid</span>`
	spanHang := `<span style="font-size:10px;alignment-baseline:hanging;">mid</span>`
	src := `<html><body><table class="audit"><tr>` +
		`<td class="idx">28</td><td class="prop"><code>alignment-baseline</code></td>` +
		`<td class="desc">In the left box the small word mid sits on the baseline.</td>` +
		`<td class="effect"><div class="pair">` +
		`<div><span class="cap">baseline</span><div style="` + boxStyle + `">A ` + spanBase + ` B</div></div>` +
		`<div><span class="cap">hanging</span><div style="` + boxStyle + `">A ` + spanHang + ` B</div></div>` +
		`</div></td></tr></table></body></html>`

	res := layoutHTML(t, src, sheet(t, `body{margin:0}`+css))

	var mids [][2]float64

	for _, op := range res.Ops {
		if op.Kind == OpText && op.Size < 8 && strings.Contains(op.Text, "mid") {
			mids = append(mids, [2]float64{op.X, op.Y})
		}
	}

	if len(mids) != 2 {
		t.Fatalf("found %d mid ops, want 2", len(mids))
	}

	if lift := mids[0][1] - mids[1][1]; lift < 4 {
		t.Errorf("audit-cell hanging lift = %.2fpt, want at least 4pt", lift)
	}
}

// TestAlignmentBaselineHangingAlignsToParent checks that a smaller run
// with alignment-baseline: hanging lifts so its hanging baseline meets
// the parent's, instead of rising by only its own hanging offset.
func TestAlignmentBaselineHangingAlignsToParent(t *testing.T) {
	t.Parallel()

	aY, midY := hangingRunBaselines(t, "10px")

	// 0.8 * (ascent at 22px deviating from ascent at 10px) is roughly
	// 6pt of lift here; the old own-size shift was about 2.3pt.
	if lift := aY - midY; lift < 4 {
		t.Errorf("hanging lift = %.2fpt, want at least 4pt above the A baseline", lift)
	}

	sameA, sameMid := hangingRunBaselines(t, "22px")

	if drift := sameA - sameMid; drift < -2 || drift > 2 {
		t.Errorf("same-size hanging drift = %.2fpt, want near zero", drift)
	}
}
