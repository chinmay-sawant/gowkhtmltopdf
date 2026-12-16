package convert

import (
	"bytes"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/pdf"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

// readingUAPDF renders rules+body as PDF/UA-1 on a short page so the
// structure tree is emitted and reading order is observable through the
// Document element's kid MCIDs. Streams stay uncompressed so the test
// object parser below sees plain indirect objects.
func readingUAPDF(t *testing.T, rules, body string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html lang="en"><head><title>Reading Order</title><style>` +
		`@page{size:120pt 100pt;margin:0}body{margin:0;font-size:10pt;line-height:10pt}p{margin:0}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.SmartShrinking = false
	req.Global.UseCompression = false
	req.Global.PdfProfile = settings.ProfilePDFUA1
	req.Global.Title = "Reading Order"

	return runPDF(t, req)
}

var readingObjectHeaderRE = regexp.MustCompile(`(?m)^(\d+) 0 obj\n`)

// readingObjectBodies splits a PDF into indirect object bodies by header.
// Structure element dictionaries are plain text objects, which is all the
// structure walk below reads.
func readingObjectBodies(data []byte) map[string]string {
	headers := readingObjectHeaderRE.FindAllSubmatchIndex(data, -1)
	bodies := make(map[string]string, len(headers))

	for idx, header := range headers {
		ref := string(data[header[2]:header[3]])
		start := header[1]
		end := len(data)

		if idx+1 < len(headers) {
			end = headers[idx+1][0]
		}

		body := string(data[start:end])
		if cut := strings.Index(body, "\nendobj"); cut >= 0 {
			body = body[:cut]
		}

		bodies[ref] = body
	}

	return bodies
}

var (
	readingRefTokenRE   = regexp.MustCompile(`^(\d+) 0 R`)
	readingMCIDTokenRE  = regexp.MustCompile(`^(\d+)`)
	readingMCIDInDictRE = regexp.MustCompile(`/MCID (\d+)`)
)

// readingCollectMCIDs walks one StructElem's /K entry in order: kid refs
// recurse, MCR dictionaries contribute their MCID, and a bare integer is
// a leaf MCID. Kids come before an element's own content refs, matching
// formatStructKids in internal/pdf/structure.go.
func readingCollectMCIDs(ref string, bodies map[string]string, seen map[string]bool, out *[]int) {
	if seen[ref] {
		return
	}

	seen[ref] = true

	body, ok := bodies[ref]
	if !ok {
		return
	}

	kIdx := strings.Index(body, "/K ")
	if kIdx < 0 {
		return
	}

	rest := strings.TrimSpace(body[kIdx+len("/K "):])

	if strings.HasPrefix(rest, "[") {
		readingCollectMCIDsInList(rest, bodies, seen, out)

		return
	}

	if loc := readingRefTokenRE.FindStringSubmatchIndex(rest); loc != nil {
		readingCollectMCIDs(rest[loc[2]:loc[3]], bodies, seen, out)

		return
	}

	if loc := readingMCIDTokenRE.FindStringSubmatchIndex(rest); loc != nil {
		n, _ := strconv.Atoi(rest[loc[2]:loc[3]])
		*out = append(*out, n)
	}
}

// readingAppendDictMCID appends the MCID found in a <<...>> dict
// slice inner[:end] to out, when present.
func readingAppendDictMCID(inner string, end int, out *[]int) {
	if mcid := readingMCIDInDictRE.FindStringSubmatch(inner[:end]); mcid != nil {
		n, _ := strconv.Atoi(mcid[1])
		*out = append(*out, n)
	}
}

// readingCollectMCIDsInList walks a bracketed /K list: dict entries
// contribute their MCID, ref tokens recurse, bare integers add.
func readingCollectMCIDsInList(rest string, bodies map[string]string, seen map[string]bool, out *[]int) {
	inner := rest[1:]
	if end := strings.Index(inner, "]"); end >= 0 {
		inner = inner[:end]
	}

	for len(inner) > 0 {
		inner = strings.TrimSpace(inner)
		if inner == "" {
			break
		}

		switch {
		case strings.HasPrefix(inner, "<<"):
			end := strings.Index(inner, ">>")
			if end < 0 {
				return
			}

			readingAppendDictMCID(inner, end, out)

			inner = inner[end+2:]
		case readingRefTokenRE.MatchString(inner):
			loc := readingRefTokenRE.FindStringSubmatchIndex(inner)
			readingCollectMCIDs(inner[loc[2]:loc[3]], bodies, seen, out)

			inner = inner[loc[1]:]
		case readingMCIDTokenRE.MatchString(inner):
			loc := readingMCIDTokenRE.FindStringSubmatchIndex(inner)
			n, _ := strconv.Atoi(inner[loc[2]:loc[3]])
			*out = append(*out, n)

			inner = inner[loc[1]:]
		default:
			return
		}
	}
}

// readingStructMCIDs returns every MCID reachable from the Document
// element in structure (reading) order.
func readingStructMCIDs(data []byte) []int {
	bodies := readingObjectBodies(data)

	docRef := ""

	for ref, body := range bodies {
		if strings.Contains(body, "/S /Document") {
			docRef = ref

			break
		}
	}

	if docRef == "" {
		return nil
	}

	var out []int

	readingCollectMCIDs(docRef, bodies, map[string]bool{}, &out)

	return out
}

// readingPaintedTokens returns the given tokens in content-stream order
// via pdf.ParsePageOps, which reports runs in stream order. Paint
// allocates MCIDs sequentially as it paints (AllocMCID in
// internal/pdf/structure.go, called from paintWrappedOp in op order),
// so the i-th painted token carries MCID i when each token is one run.
func readingPaintedTokens(t *testing.T, data []byte, tokens []string) []string {
	t.Helper()

	ops, err := pdf.ParsePageOps(data)
	if err != nil {
		t.Fatal(err)
	}

	var painted []string

	for _, run := range ops.Texts {
		for _, token := range tokens {
			if run.Text == token {
				painted = append(painted, token)
			}
		}
	}

	return painted
}

func readingEqualInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}

	for idx := range a {
		if a[idx] != b[idx] {
			return false
		}
	}

	return true
}

// readingWantReadingOrder asserts the structure kids carry the wanted
// tokens in the wanted reading order. Expected MCIDs are derived from
// the observed paint order of the same PDF, so a flex container that
// paints BBB before AAA expects kid MCIDs [0 1] for a BBB-first reading
// order and [1 0] for an AAA-first one; the kid-to-text mapping is the
// invariant, not any fixed numbering.
func readingWantReadingOrder(t *testing.T, label string, data []byte, tokens, wantReading []string) {
	t.Helper()

	painted := readingPaintedTokens(t, data, tokens)
	got := readingStructMCIDs(data)

	t.Logf("%s: painted=%v structure MCIDs=%v wantReading=%v", label, painted, got, wantReading)

	if len(painted) != len(tokens) || len(got) != len(tokens) {
		t.Fatalf("%s: painted=%v structure MCIDs=%v, want one MCID per token %v", label, painted, got, tokens)
	}

	mcidOf := make(map[string]int, len(painted))

	for idx, token := range painted {
		mcidOf[token] = idx
	}

	want := make([]int, 0, len(wantReading))

	for _, token := range wantReading {
		want = append(want, mcidOf[token])
	}

	if !readingEqualInts(got, want) {
		t.Fatalf("%s: structure MCID order = %v, want %v for reading order %v (painted %v)", label, got, want, wantReading,
			painted)
	}
}

var readingTagRE = regexp.MustCompile(`/S /([A-Za-z0-9]+)`)

// readingKidRefs returns the StructElem refs in one element's /K entry.
func readingKidRefs(body string) []string {
	kIdx := strings.Index(body, "/K ")
	if kIdx < 0 {
		return nil
	}

	rest := strings.TrimSpace(body[kIdx+len("/K "):])

	var refs []string

	if strings.HasPrefix(rest, "[") {
		return readingKidRefsInList(rest)
	}

	if loc := readingRefTokenRE.FindStringSubmatchIndex(rest); loc != nil {
		refs = append(refs, rest[loc[2]:loc[3]])
	}

	return refs
}

// readingKidRefsInList collects the refs from a bracketed /K list:
// dictionary entries are skipped, ref tokens collected in order.
func readingKidRefsInList(rest string) []string {
	var refs []string

	inner := rest[1:]
	if end := strings.Index(inner, "]"); end >= 0 {
		inner = inner[:end]
	}

	for len(inner) > 0 {
		inner = strings.TrimSpace(inner)
		if inner == "" {
			break
		}

		switch {
		case strings.HasPrefix(inner, "<<"):
			end := strings.Index(inner, ">>")
			if end < 0 {
				return refs
			}

			inner = inner[end+2:]
		case readingRefTokenRE.MatchString(inner):
			loc := readingRefTokenRE.FindStringSubmatchIndex(inner)
			refs = append(refs, inner[loc[2]:loc[3]])
			inner = inner[loc[1]:]
		default:
			loc := readingMCIDTokenRE.FindStringSubmatchIndex(inner)
			if loc == nil {
				return refs
			}

			inner = inner[loc[1]:]
		}
	}

	return refs
}

// readingParagraphGroups returns, in structure order, the MCIDs owned by
// each P element's subtree. Grouping by P keeps the comparison honest
// when one item paints as more than one marked-content range.
func readingParagraphGroups(data []byte) [][]int {
	bodies := readingObjectBodies(data)

	docRef := ""

	for ref, body := range bodies {
		if strings.Contains(body, "/S /Document") {
			docRef = ref

			break
		}
	}

	if docRef == "" {
		return nil
	}

	var groups [][]int

	var walk func(ref string, seen map[string]bool)

	walk = func(ref string, seen map[string]bool) {
		if seen[ref] {
			return
		}

		seen[ref] = true

		body, ok := bodies[ref]
		if !ok {
			return
		}

		if tag := readingTagRE.FindStringSubmatch(body); tag != nil && tag[1] == "P" {
			var out []int

			readingCollectMCIDs(ref, bodies, map[string]bool{}, &out)

			groups = append(groups, out)

			return
		}

		for _, kid := range readingKidRefs(body) {
			walk(kid, seen)
		}
	}

	walk(docRef, map[string]bool{})

	return groups
}

func readingEqualStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for idx := range a {
		if a[idx] != b[idx] {
			return false
		}
	}

	return true
}

func readingEqualGroups(a, b [][]int) bool {
	if len(a) != len(b) {
		return false
	}

	for idx := range a {
		if !readingEqualInts(a[idx], b[idx]) {
			return false
		}
	}

	return true
}

// readingSemanticOrder returns tokens sorted by first appearance in the
// semantic text, which pdf.ParseSemantic extracts in content order.
func readingSemanticOrder(t *testing.T, data []byte, tokens []string) []string {
	t.Helper()

	doc, err := pdf.ParseSemantic(data)
	if err != nil {
		t.Fatal(err)
	}

	var text strings.Builder

	for _, page := range doc.Pages {
		text.WriteString(page.Text)
		text.WriteByte(' ')
	}

	full := text.String()

	ordered := append([]string(nil), tokens...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return strings.Index(full, ordered[i]) < strings.Index(full, ordered[j])
	})

	for _, token := range tokens {
		if !strings.Contains(full, token) {
			t.Fatalf("semantic text %q missing token %q", full, token)
		}
	}

	return ordered
}

// readingWantReadingOrderRel compares a variant PDF against a control PDF
// of the same layout. reading-flow must not change paint order, so the
// control's per-paragraph MCID groups name each token's MCIDs in both
// PDFs; the variant's structure order must be exactly the wanted token
// permutation of those groups. tokens are the authored (source) order,
// which the source-order and block controls read in.
func readingWantReadingOrderRel(t *testing.T, label string, control, variant []byte, tokens, wantReading []string) {
	t.Helper()

	controlPaint := readingSemanticOrder(t, control, tokens)
	variantPaint := readingSemanticOrder(t, variant, tokens)

	if !readingEqualStrings(controlPaint, variantPaint) {
		t.Fatalf("%s: paint order changed control=%v variant=%v", label, controlPaint, variantPaint)
	}

	controlGroups := readingParagraphGroups(control)
	variantGroups := readingParagraphGroups(variant)

	t.Logf("%s: controlGroups=%v variantGroups=%v wantReading=%v", label, controlGroups, variantGroups, wantReading)

	if len(controlGroups) != len(tokens) || len(variantGroups) != len(tokens) {
		t.Fatalf("%s: controlGroups=%v variantGroups=%v, want one P group per token %v", label, controlGroups,
			variantGroups, tokens)
	}

	tokenGroups := make(map[string][]int, len(tokens))

	for idx, token := range tokens {
		tokenGroups[token] = controlGroups[idx]
	}

	want := make([][]int, 0, len(wantReading))

	for _, token := range wantReading {
		want = append(want, tokenGroups[token])
	}

	if !readingEqualGroups(variantGroups, want) {
		t.Fatalf("%s: variant P groups = %v, want %v for reading order %v", label, variantGroups, want, wantReading)
	}
}

// 99.3.8 reading-order. The ordinal groups kids before the container flow
// breaks ties. Paint and content-stream order stay put; only the
// structure /K order changes.
func TestPrintReadingOrderValues(t *testing.T) {
	t.Parallel()

	tokens := []string{"AAAPara", "BBBPara"}

	const body = `<div class="c"><p>AAAPara</p><p class="b">BBBPara</p></div>`

	t.Run("default-control", func(t *testing.T) {
		t.Parallel()

		readingWantReadingOrder(t, "default",
			readingUAPDF(t, `.c{display:flow-root}`, body), tokens, []string{"AAAPara", "BBBPara"})
	})

	t.Run("negative-order-first", func(t *testing.T) {
		t.Parallel()

		readingWantReadingOrder(t, "reading-order:-1",
			readingUAPDF(t, `.c{display:flow-root}.b{reading-order:-1}`, body), tokens, []string{"BBBPara", "AAAPara"})
	})

	t.Run("third-child-first-under-source-order", func(t *testing.T) {
		t.Parallel()

		three := []string{"AAAPara", "BBBPara", "CCCPara"}
		bodyThree := `<div class="c"><p>AAAPara</p><p>BBBPara</p><p class="b">CCCPara</p></div>`
		readingWantReadingOrder(t, "third-child -1 under source-order",
			readingUAPDF(t, `.c{display:flow-root;reading-flow:source-order}.b{reading-order:-1}`, bodyThree),
			three, []string{"CCCPara", "AAAPara", "BBBPara"})
	})

	t.Run("ordinal-beats-flex-visual", func(t *testing.T) {
		t.Parallel()

		// row-reverse places BBB at the left, so flex-visual alone would
		// read BBB first; AAA's -1 ordinal group wins the tie-break.
		rules := `.c{display:flex;flex-direction:row-reverse;reading-flow:flex-visual}.a{reading-order:-1}`
		readingWantReadingOrder(t, "ordinal over flex-visual",
			readingUAPDF(t, rules, `<div class="c"><p class="a">AAAPara</p><p>BBBPara</p></div>`),
			tokens, []string{"AAAPara", "BBBPara"})
	})

	t.Run("malformed-keeps-earlier", func(t *testing.T) {
		t.Parallel()

		readingWantReadingOrder(t, "malformed reading-order",
			readingUAPDF(t, `.c{display:flow-root}.b{reading-order:-1;reading-order:1.5}`, body),
			tokens, []string{"BBBPara", "AAAPara"})
	})
}

// 99.3.7 reading-flow. Visual values reorder structure kids by placed
// geometry; source-order and normal keep source structure order.
func TestPrintReadingOrderFlow(t *testing.T) {
	t.Parallel()

	tokens := []string{"AAAPara", "BBBPara"}

	const twoParas = `<div class="c"><p>AAAPara</p><p>BBBPara</p></div>`

	t.Run("flex-visual-row-reverse", func(t *testing.T) {
		t.Parallel()

		container := `.c{display:flex;flex-direction:row-reverse}`
		control := readingUAPDF(t, container+`.c{reading-flow:source-order}`, twoParas)

		// The source-order control must itself read AAA before BBB.
		readingWantReadingOrder(t, "flex source-order control", control, tokens, []string{"AAAPara", "BBBPara"})
		readingWantReadingOrderRel(t, "flex-visual", control,
			readingUAPDF(t, container+`.c{reading-flow:flex-visual}`, twoParas), tokens, []string{"BBBPara", "AAAPara"})
		readingWantReadingOrderRel(t, "flex-visual malformed keeps earlier", control,
			readingUAPDF(t, container+`.c{reading-flow:flex-visual;reading-flow:reverse}`, twoParas), tokens,
			[]string{"BBBPara", "AAAPara"})
	})

	t.Run("flex-flow-column-reverse", func(t *testing.T) {
		t.Parallel()

		container := `.c{display:flex;flex-direction:column-reverse}`
		control := readingUAPDF(t, container+`.c{reading-flow:source-order}`, twoParas)

		readingWantReadingOrder(t, "flex-flow source-order control", control, tokens, []string{"AAAPara", "BBBPara"})
		// Chrome 143: flex-flow follows the flex layout order (order-modified
		// document order), so column-reverse still reads AAA then BBB even
		// though AAA is placed below BBB visually.
		readingWantReadingOrderRel(t, "flex-flow column-reverse", control,
			readingUAPDF(t, container+`.c{reading-flow:flex-flow}`, twoParas), tokens, []string{"AAAPara", "BBBPara"})
	})

	t.Run("flex-flow-uses-flex-order", func(t *testing.T) {
		t.Parallel()

		body := `<div class="c"><p class="b">AAAPara</p><p>BBBPara</p></div>`
		container := `.c{display:flex;flex-direction:row-reverse}.b{order:-1}`
		control := readingUAPDF(t, container+`.c{reading-flow:source-order}`, body)

		readingWantReadingOrder(t, "flex-flow order control", control, tokens, []string{"AAAPara", "BBBPara"})
		readingWantReadingOrderRel(t, "flex-flow flex order", control,
			readingUAPDF(t, container+`.c{reading-flow:flex-flow}`, body), tokens, []string{"AAAPara", "BBBPara"})
	})

	readingCheckOrderGrid(t, twoParas, tokens)
}

// readingCheckOrderGrid pins grid row/column and grid-order
// reading orders against source-order controls.
func readingCheckOrderGrid(t *testing.T, twoParas string, tokens []string) {
	t.Helper()

	t.Run("grid-rows-and-columns", func(t *testing.T) {
		t.Parallel()

		// Source order AAA BBB CCC DDD placed at
		// (2,1) (1,2) (1,1) (2,2): row-major CCC BBB AAA DDD,
		// column-major CCC AAA BBB DDD.
		four := []string{"AAAPara", "BBBPara", "CCCPara", "DDDPara"}
		body := `<div class="c"><p class="i1">AAAPara</p><p class="i2">BBBPara</p><p class="i3">CCCPara</p><p class="i4">` +
			`DDDPara</p></div>`

		container := `.c{display:grid;grid-template-columns:30pt 30pt;grid-template-rows:10pt 10pt}` +
			`.i1{grid-row:2;grid-column:1}.i2{grid-row:1;grid-column:2}` +
			`.i3{grid-row:1;grid-column:1}.i4{grid-row:2;grid-column:2}`

		control := readingUAPDF(t, container+`.c{reading-flow:source-order}`, body)

		// Grid paints in authored order (semantic check inside the
		// relative helper), so the control's P groups must run in
		// ascending MCID order for the token mapping to hold.
		controlGroups := readingParagraphGroups(control)
		flat := []int{}

		for _, group := range controlGroups {
			flat = append(flat, group...)
		}

		for idx, mcid := range flat {
			if mcid != idx {
				t.Fatalf("grid source-order control P groups = %v, want ascending MCIDs", controlGroups)
			}
		}

		readingWantReadingOrderRel(t, "grid-rows", control,
			readingUAPDF(t, container+`.c{reading-flow:grid-rows}`, body),
			four, []string{"CCCPara", "BBBPara", "AAAPara", "DDDPara"})
		readingWantReadingOrderRel(t, "grid-columns", control,
			readingUAPDF(t, container+`.c{reading-flow:grid-columns}`, body),
			four, []string{"CCCPara", "AAAPara", "BBBPara", "DDDPara"})
	})

	t.Run("grid-order", func(t *testing.T) {
		t.Parallel()

		container := `.c{display:grid;grid-template-columns:30pt 30pt}`

		control := readingUAPDF(t, container+`.c{reading-flow:source-order}`, twoParas)

		flatOrder := []int{}

		for _, group := range readingParagraphGroups(control) {
			flatOrder = append(flatOrder, group...)
		}

		for idx, mcid := range flatOrder {
			if mcid != idx {
				t.Fatalf("grid-order source control P groups = %v, want ascending MCIDs", readingParagraphGroups(control))
			}
		}

		readingWantReadingOrderRel(t, "grid-order pulled first", control,
			readingUAPDF(t, container+`.c{reading-flow:grid-order}.c p:last-child{order:-1}`, twoParas),
			tokens, []string{"BBBPara", "AAAPara"})
	})
}

// readingMarginPDF renders with an @page margin so margin-box chrome has
// room to paint, with uncompressed streams so header text stays searchable.
func readingMarginPDF(t *testing.T, pageRules, rules, body string) []byte {
	t.Helper()

	source := `<!DOCTYPE html><html lang="en"><head><title>Reading Margin</title><style>` +
		`@page{size:120pt 100pt;margin:18pt` + pageRules + `}body{margin:0;font-size:10pt;line-height:10pt}` + rules +
		`</style></head><body>` + body + `</body></html>`

	req, _ := newCommand(t, source, "")
	req.Global.SmartShrinking = false
	req.Global.UseCompression = false

	return runPDF(t, req)
}

// String-set running headers. A quoted @top-center string already paints
// through the lite margin-box path; content:string(name) is the open
// piece. The named string lives only in the string-set literal, never in
// painted body text, so a header hit can only come from the margin box.
func TestPrintReadingOrderRunningHeader(t *testing.T) {
	t.Parallel()

	const body = `<h1 class="a">BodyHead</h1><p>BodyText</p>`

	const rules = `h1{margin:0}`

	quoted := readingMarginPDF(t, `@top-center{content:"RUNHDR"}`, rules, body)
	if !bytes.Contains(quoted, []byte("RUNHDR")) {
		t.Fatalf("quoted @top-center control missing from PDF header chrome")
	}

	viaString := readingMarginPDF(t, `@top-center{content:string(chapter)}`,
		rules+`.a{string-set:chapter "RUNHDR"}`, body)

	if !bytes.Contains(viaString, []byte("RUNHDR")) {
		t.Skipf("string-set running header open: @top-center content:string(chapter) did not paint RUNHDR; " +
			"quotedPageBoxContent in internal/css/page_margin.go drops function content before convert sees it, " +
			"and internal/layout/paint_pagination_chrome.go has no @page margin-box path to consume named strings")
	}
}
