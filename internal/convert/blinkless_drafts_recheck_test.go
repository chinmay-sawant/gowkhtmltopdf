package convert

import (
	"reflect"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
)

// Recheck pins for the draft families that stay partial: 98.6.1 to 98.6.5
// (block-step family), 98.6.10 (line-grid), 98.6.14 (line-snap) and
// 102.7.1 to 102.7.12 (box-snap, continue, copy-into, flow-from, flow-into,
// flow-tolerance, region-fragment, wrap-after, wrap-before, wrap-flow,
// wrap-inside, wrap-through), plus the SVG arm of 98.7.17 (text-rendering).
//
// Upstream Blinkless at the pinned module version splits this set in two.
// Storage only upstream (declared_draft.go, declared_fields.go, no layout
// reader): block-step and its four longhands, line-grid, line-snap,
// box-snap and frame-sizing. Consumer exists upstream: flow-into,
// flow-from, region-fragment (named_flow.go), wrap-before, wrap-after and
// wrap-inside (wrap_break.go), wrap-flow and wrap-through (exclusion.go),
// flow-tolerance (masonry_tolerance.go) and continue (continue_clamp.go).
// copy-into sits between: upstream only exports named copies from
// frag_outline.go, it does not move flow content.
//
// Locally none of the 24 names has a layout consumer today. The draft
// family stores in CustomProps (internal/layout/draft_props.go) with no
// reader outside the validator. The named-flow family stores typed fields
// (internal/layout/style.go) behind a cascade gate and planner helpers
// (internal/layout/named_flows.go), but no layout, inline or paint code
// reads the fields and PlanNamedFlows has no production caller. These tests
// therefore pin the honest boundary with consumer-shaped fixtures: each
// HTML case below is one that upstream geometry would move, so a future
// local consumer that lands without updating this file fails here first.
// Storage survival alone does not flip any row; only a PDF-visible effect
// does, and none is claimed.
//
// Already pinned elsewhere and not duplicated here: valid block-step and
// line values in TestPrintTextWrapBalanceDraftPropsDoNotMoveInk,
// text-rendering HTML effects in TestPrintTextRenderingHonesty,
// frame-sizing in TestPrintFrameSizingNoEmbeddedDocumentNoEffect, the
// flattened math fallback in TestPrintRubyMathPDFMathControl, and the
// combined named-flow semantic control in TestPrintNamedFlowPDFControls.
// The new value here is per-property malformed and showcase-value handling
// for the draft family, geometry-level probes for 102.7, and the local
// SVG text path for text-rendering.

// TestPrintDraftRecheckBlockStepLineGridLineSnap pins 98.6.1, 98.6.2,
// 98.6.3, 98.6.4, 98.6.5, 98.6.10 and 98.6.14 at PDF level. Three showcase
// values in partial-98.html are outside the grammar and drop silently:
// block-step-align:left (align keywords are auto, center, start, end),
// block-step-insert:12px (insert keywords are the box names) and
// line-grid:20px (line-grid keywords are match-parent and create).
// Batch 7 landed the spec stepping consumer
// (internal/layout/draft_stepping.go): valid block-step declarations
// now move the paragraph text by the computed rounding delta, while
// dropped showcase values, malformed values and line-grid/line-snap
// in this single-paragraph fixture still leave the control text runs
// untouched. Full stepping proof lives in
// blinkless_draft_stepping_test.go; the grammar itself is
// normalizeDraftDeclared upstream and normalizeDraftPropDeclared in
// internal/layout/draft_props.go.
func TestPrintDraftRecheckBlockStepLineGridLineSnap(t *testing.T) {
	t.Parallel()

	const rules = "p{margin:0;width:120pt;font-size:12pt;line-height:16pt"

	const body = "<p>alpha beta gamma delta epsilon zeta</p>"

	control := printBoxOps(t, rules+"}", body, true)
	if len(control.Texts) == 0 {
		t.Fatal("draft recheck control: no text runs")
	}

	// Valid block-step declarations with a size now step the
	// paragraph box (batch 7): observed first-line Y deltas against
	// control are -2pt for the default align/round forms and +7pt
	// for margin-box center down. Valid-then-malformed keeps the
	// valid stepping. Everything else below keeps the control runs.
	for _, tc := range []struct {
		declaration string
		deltaY      float64
	}{
		{"block-step:24px", -2},
		{"block-step:24px margin-box center down", 7},
		{"block-step:24px;block-step:12px 14px", -2},
		{"block-step-size:24px", -2},
		{"block-step-size:24px;block-step-size:10%", -2},
	} {
		changed := printBoxOps(t, rules+";"+tc.declaration+"}", body, true)
		if len(changed.Texts) != len(control.Texts) || len(changed.Texts) == 0 {
			t.Errorf("%s: got %d runs, want control run count %d", tc.declaration, len(changed.Texts), len(control.Texts))

			continue
		}

		if !tableNear(changed.Texts[0].Y, control.Texts[0].Y+tc.deltaY) {
			t.Errorf("%s: first line Y %v, want control Y %v plus delta %v",
				tc.declaration, changed.Texts[0].Y, control.Texts[0].Y, tc.deltaY)
		}
	}

	for _, declaration := range []string{
		// block-step shorthand (98.6.1): malformed two-length form
		// alone drops and keeps the control runs.
		"block-step:12px 14px",
		// block-step-align (98.6.2): valid keyword, dropped showcase
		// value, valid then dropped.
		"block-step-align:start",
		"block-step-align:left",
		"block-step-align:start;block-step-align:left",
		// block-step-insert (98.6.3): valid keyword, dropped showcase
		// length, valid then dropped.
		"block-step-insert:content-box",
		"block-step-insert:12px",
		"block-step-insert:content-box;block-step-insert:12px",
		// block-step-round (98.6.4): showcase value, malformed alone,
		// valid then malformed.
		"block-step-round:down",
		"block-step-round:sideways",
		"block-step-round:down;block-step-round:sideways",
		// block-step-size (98.6.5): percentage alone is not a length
		// and drops; valid forms are in the moving loop above.
		"block-step-size:10%",
		// line-grid (98.6.10): valid keyword, dropped showcase length,
		// valid then dropped.
		"line-grid:create",
		"line-grid:20px",
		"line-grid:create;line-grid:20px",
		// line-snap (98.6.14): showcase value, malformed alone, valid
		// then malformed.
		"line-snap:baseline",
		"line-snap:grid",
		"line-snap:baseline;line-snap:grid",
	} {
		changed := printBoxOps(t, rules+";"+declaration+"}", body, true)
		if !reflect.DeepEqual(changed.Texts, control.Texts) {
			t.Errorf("%s moved text: got %+v, control %+v", declaration, changed.Texts, control.Texts)
		}
	}
}

// TestPrintNamedFlowRecheckGeometry pins 102.7.1 to 102.7.12 with fixtures
// shaped like the upstream consumers. Upstream Blinkless moves ink for
// wrap-before:line, wrap-after:line, a wrap-inside:avoid group that does
// not fit the line remainder, a wrap-flow:both exclusion, a
// draftsRecheckCase is one row of the recheck geometry table.
type draftsRecheckCase struct {
	name  string
	rules string
	body  string
	style string // inline style added to the marked element, empty for control
	mark  string // element substring the style attaches to; see impl below
}

// wrap-through:none subtree inside a float, flow-into content received by
// a flow-from region, continue:discard past a definite height, and
// flow-tolerance in a masonry grid. Batch 7 wired those consumers
// (internal/layout/flow_wrap_wire.go): the moved cases below now assert
// ops differ from control in the upstream direction, with exact
// geometry pinned in blinkless_flow_wrap_wire_test.go. The wrap-inside
// fixture puts its span on a fresh line either way and box-snap /
// copy-into are storage-only, so those still reproduce the control
// exactly. The continue control assert keeps that probe non-vacuous:
// the control box must paint overflow lines for the clamp to drop.
// draftsRecheckCases returns the recheck geometry table.
func draftsRecheckCases() []draftsRecheckCase {
	return []draftsRecheckCase{
		{
			name:  "wrap-before line",
			rules: "p{margin:0;width:200pt;font-size:12pt}",
			body:  `<p>alpha <span>beta</span></p>`,
			style: "wrap-before:line",
			mark:  "<span>",
		},
		{
			name:  "wrap-after line",
			rules: "p{margin:0;width:200pt;font-size:12pt}",
			body:  `<p><span>alpha</span> beta</p>`,
			style: "wrap-after:line",
			mark:  "<span>",
		},
		{
			name:  "wrap-inside avoid remainder",
			rules: "body{font-family:monospace;font-size:10pt;line-height:12pt;margin:0;width:200pt}p{margin:0}",
			body: `<p>aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa ` +
				`aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa ` +
				`<span>cccccccccccc dddddddddddd eeee</span></p>`,
			style: "wrap-inside:avoid",
			mark:  "<span>",
		},
		{
			name:  "wrap-flow both exclusion",
			rules: ".w{width:200pt}.exc{width:60pt;height:30pt}",
			body: `<div class="w"><div class="exc">EXC</div><p style="margin:0">alpha beta gamma delta epsilon zeta eta the` +
				`ta</p></div>`,
			style: "wrap-flow:both",
			mark:  `<div class="exc">`,
		},
		{
			name:  "wrap-through none inside float",
			rules: ".w{width:200pt}.f{float:left;width:60pt;height:30pt}",
			body:  `<div class="w"><div class="f">F</div><div>alpha beta gamma delta</div></div>`,
			style: "wrap-through:none",
			mark:  "<div>alpha",
		},
		{
			name:  "continue discard past height",
			rules: ".c{width:120pt;height:12pt;font-size:12pt;line-height:12pt}",
			body:  `<div class="c">alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu</div>`,
			style: "continue:discard",
			mark:  `<div class="c">`,
		},
		{
			name:  "box-snap and copy-into plain box",
			rules: ".b{width:120pt}",
			body:  `<div class="b">Alpha</div>`,
			style: "box-snap:block-start;copy-into:title content",
			mark:  `<div class="b">`,
		}}
}

func TestPrintNamedFlowRecheckGeometry(t *testing.T) {
	t.Parallel()

	cases := draftsRecheckCases()

	for _, tc := range cases {
		draftsRecheckCaseCheck(t, tc)
	}

	draftsRecheckCheckFlow(t)

	draftsRecheckCheckMasonry(t)
}

// draftsRecheckCaseCheck runs one recheck row against its control.
func draftsRecheckCaseCheck(t *testing.T, tc draftsRecheckCase) {
	t.Helper()

	control := printBoxOps(t, tc.rules, tc.body, true)
	if len(control.Texts) == 0 {
		t.Fatalf("%s: control has no text runs", tc.name)
	}

	if tc.name == "continue discard past height" && len(control.Texts) < 2 {
		t.Fatalf("%s: control paints %d runs, want overflow lines for a clamp probe", tc.name, len(control.Texts))
	}

	changedBody := tc.body
	if tc.style != "" {
		if !strings.Contains(changedBody, tc.mark) {
			t.Fatalf("%s: mark %q not in body %q", tc.name, tc.mark, changedBody)
		}

		changedBody = strings.Replace(changedBody, tc.mark,
			strings.Replace(tc.mark, ">", ` style="`+tc.style+`">`, 1), 1)
	}

	changed := printBoxOps(t, tc.rules, changedBody, true)
	moved := !reflect.DeepEqual(changed.Texts, control.Texts) || !reflect.DeepEqual(changed.Fills, control.Fills)

	draftsRecheckCheckMoved(t, tc.name, moved, changed, control)
}

// draftsRecheckCheckMoved pins whether the changed ops move
// from control for the named row.
func draftsRecheckCheckMoved(t *testing.T, name string, moved bool, changed, control *pdf.PageOps) {
	t.Helper()

	switch name {
	case "wrap-before line", "wrap-after line", "wrap-flow both exclusion",
		"wrap-through none inside float", "continue discard past height":
		if !moved {
			t.Errorf("%s: ops unchanged from control, want the wired consumer to move ink; texts %+v", name, changed.Texts)
		}
	default:
		if moved {
			t.Errorf("%s changed ops: got texts %+v fills %+v, control texts %+v fills %+v",
				name, changed.Texts, changed.Fills, control.Texts, control.Texts)
		}
	}
}

// draftsRecheckCheckFlow pins the flow-into/flow-from region
// replacement against its control.
func draftsRecheckCheckFlow(t *testing.T) {
	t.Helper()

	// Named-flow move: upstream flow-into content paints inside the
	// flow-from region and leaves the source position. Batch 7 wired
	// begin/finish (flow_wrap_wire.go), so the changed ops differ and
	// the region's own text is replaced by the flowed paragraph.
	const flowBody = `<div class="src"><p>Alpha</p></div><div class="reg">RegionOne</div>`

	flowControl := printBoxOps(t, "p{margin:0}.reg{height:40pt}", flowBody, true)
	if len(flowControl.Texts) == 0 {
		t.Fatal("flow recheck control: no text runs")
	}

	flowChanged := printBoxOps(t,
		"p{margin:0}.reg{height:40pt;flow-from:story;region-fragment:break}.src{flow-into:story}",
		flowBody, true)

	if reflect.DeepEqual(flowChanged.Texts, flowControl.Texts) {
		t.Errorf("flow-into/flow-from/region-fragment: ops unchanged from control, want flowed content in the region")
	}

	for _, run := range flowChanged.Texts {
		if strings.Contains(run.Text, "RegionOne") {
			t.Errorf("flow-into/flow-from: region own text %q still paints, want it replaced by flowed content", run.Text)
		}
	}
}

// draftsRecheckCheckMasonry pins the flow-tolerance infinite
// vs 0px placement difference.
func draftsRecheckCheckMasonry(t *testing.T) {
	t.Helper()

	// Masonry tolerance: upstream infinite lets item b leave the
	// shortest column while 0px keeps it there. Batch 7 reads the
	// tolerance in emitMasonryItems (flow_wrap_wire.go), so the two
	// forms must place item b differently from each other.
	const masonryRules = ".g{display:grid;grid-template-rows:masonry;grid-template-columns:100pt 100pt;column-gap:10pt" +
		";width:210pt}"

	const masonryBody = `<div class="g"><div style="height:20pt">item a</div><div style="height:60pt">item b</div></div>`

	masonryControl := printBoxOps(t, masonryRules, masonryBody, true)
	if len(masonryControl.Texts) == 0 {
		t.Fatal("masonry recheck control: no text runs")
	}

	infChanged := printBoxOps(t, masonryRules+".g{flow-tolerance:infinite}", masonryBody, true)
	zeroChanged := printBoxOps(t, masonryRules+".g{flow-tolerance:0px}", masonryBody, true)

	if reflect.DeepEqual(infChanged.Texts, zeroChanged.Texts) && reflect.DeepEqual(infChanged.Fills, zeroChanged.Fills) {
		t.Errorf("flow-tolerance infinite vs 0px paint identically, want different item b placement")
	}
}

// TestPrintTextRenderingSVGRecheck pins the local SVG arm of 98.7.17.
// Upstream bakes text-rendering into serialized SVG text and its raster
// test pins byte-identical output for the non-auto values
// (TestSVGPropertiesWithNoRenderingEffect). Locally the inline SVG path
// stores the HTML keyword but the SVG serializer has no text-rendering
// bake arm and the raster switch ignores the attribute, so SVG text must
// paint the same ops with and without the declaration.
func TestPrintTextRenderingSVGRecheck(t *testing.T) {
	t.Parallel()

	body := func(style string) string {
		return `<svg width="120" height="30" viewBox="0 0 120 30">` +
			`<text x="2" y="20" font-size="14" style="` + style + `">Wave Ab12</text></svg>`
	}

	control := printBoxOps(t, "body{margin:0}", body(""), true)
	if len(control.Texts) == 0 && len(control.Images) == 0 && len(control.Fills) == 0 {
		t.Fatal("svg text-rendering control: no ops at all")
	}

	for _, style := range []string{
		"text-rendering:optimizeSpeed",
		"text-rendering:optimizeLegibility",
		"text-rendering:geometricPrecision",
		"text-rendering:bogus",
	} {
		changed := printBoxOps(t, "body{margin:0}", body(style), true)
		if !reflect.DeepEqual(changed.Texts, control.Texts) ||
			!reflect.DeepEqual(changed.Fills, control.Fills) ||
			!reflect.DeepEqual(changed.Images, control.Images) ||
			!reflect.DeepEqual(changed.Strokes, control.Strokes) {
			t.Errorf("%s changed SVG ops: got %+v, control %+v", style, changed, control)
		}
	}
}
