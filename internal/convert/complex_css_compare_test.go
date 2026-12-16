package convert_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const complexCSSSheetRows = 8

var complexCSSPageSizes = []int{2, 10, 50, 100} //nolint:gochecknoglobals // fixed benchmark matrix

// TestCompareComplexCSSWithWkhtmltopdfBinary times bin/gowkhtmltopdf against
// wkhtmltopdf on a page that uses flexbox gap, CSS grid, custom properties,
// calc/clamp, gradients, shadows, transforms and pseudo-elements.
// wkhtmltopdf's Qt WebKit predates most of that, so it renders the page
// differently and may not produce the same page count; the table reports each
// engine's own page count instead of failing on a mismatch. Set
// GOWKHTMLTOPDF_CLI_COMPARE=1 for the full matrix and artifact files.
//
//nolint:paralleltest // process-level comparison writes artifacts
func TestCompareComplexCSSWithWkhtmltopdfBinary(t *testing.T) {
	wkPath, err := exec.LookPath("wkhtmltopdf")
	if err != nil {
		t.Skip("wkhtmltopdf binary not found in PATH")
	}

	gowkPath := filepath.Join("..", "..", "bin", "gowkhtmltopdf")
	if _, statErr := os.Stat(gowkPath); statErr != nil {
		t.Skip("bin/gowkhtmltopdf not found; run make build")
	}

	sizes := []int{2}
	runs := 1
	full := os.Getenv(cliCompareEnv) == "1"

	if full {
		sizes = complexCSSPageSizes
		runs = cliCompareRuns
	}

	tmpDir := t.TempDir()
	tpl := loadBenchmarkTemplate(t, "complex-css.html.tmpl")
	wkVersion := wkhtmltopdfVersion(t, wkPath)
	rows := make([]cliCompareRow, 0, len(sizes))

	for _, sheets := range sizes {
		pages := benchmarkPages(sheets)
		for i := range pages {
			pages[i].Rows = pages[i].Rows[:complexCSSSheetRows]
		}

		htmlFile := filepath.Join(tmpDir, fmt.Sprintf("complex_%d.html", sheets))
		html := executeBenchmarkTemplate(t, tpl, benchmarkTemplateData{Pages: pages})

		if writeErr := os.WriteFile(htmlFile, html, 0o600); writeErr != nil {
			t.Fatalf("write html: %v", writeErr)
		}

		gowk := timeCLIMedian(t, gowkPath, htmlFile, filepath.Join(tmpDir, "gowk.pdf"), 0, runs)
		wkhtml := timeCLIMedian(t, wkPath, htmlFile, filepath.Join(tmpDir, "wk.pdf"), 0, runs)

		if gowk.pages != sheets {
			t.Errorf("gowk produced %d pages for %d sheets", gowk.pages, sheets)
		}

		rows = append(rows, cliCompareRow{
			pages: sheets, gowk: gowk, wkhtml: wkhtml, gowkPath: gowkPath, wkhtmlBin: wkPath,
		})

		t.Logf("%d sheets: gowk %s %d pages, wkhtml %s %d pages",
			sheets, formatMs(gowk.elapsed), gowk.pages, formatMs(wkhtml.elapsed), wkhtml.pages)
	}

	if !full {
		return
	}

	writeComplexCSSArtifacts(t, rows, wkVersion)
}

func writeComplexCSSArtifacts(tb testing.TB, rows []cliCompareRow, wkVersion string) {
	tb.Helper()

	dir := filepath.Join("..", "..", "testdata", "golden", "benchmarks")
	files := map[string][]byte{
		"complex-css-compare-results.csv": renderComplexCSSCSV(rows),
		"complex-css-compare.md":          renderComplexCSSMarkdown(rows, wkVersion),
	}

	for name, data := range files {
		if writeErr := os.WriteFile(filepath.Join(dir, name), data, 0o600); writeErr != nil {
			tb.Fatalf("write %s: %v", name, writeErr)
		}
	}
}

func renderComplexCSSCSV(rows []cliCompareRow) []byte {
	var out bytes.Buffer

	out.WriteString("sheets,gowk_ms,wkhtml_ms,speedup,gowk_rss_kib,wkhtml_rss_kib,")
	out.WriteString("gowk_pages,wkhtml_pages,gowk_pdf_bytes,wkhtml_pdf_bytes\n")

	for _, row := range rows {
		fmt.Fprintf(&out, "%d,%d,%d,%.3f,%d,%d,%d,%d,%d,%d\n",
			row.pages,
			row.gowk.elapsed.Round(time.Millisecond).Milliseconds(),
			row.wkhtml.elapsed.Round(time.Millisecond).Milliseconds(),
			float64(row.wkhtml.elapsed)/float64(row.gowk.elapsed),
			row.gowk.rssKiB, row.wkhtml.rssKiB,
			row.gowk.pages, row.wkhtml.pages,
			row.gowk.pdfSize, row.wkhtml.pdfSize)
	}

	return out.Bytes()
}

func renderComplexCSSMarkdown(rows []cliCompareRow, wkVersion string) []byte {
	var out bytes.Buffer

	out.WriteString("# Complex CSS comparison: gowkhtmltopdf vs wkhtmltopdf\n\n")
	out.WriteString("Each sheet is one print page of flexbox gap, CSS grid with named areas, custom properties,\n")
	out.WriteString("calc and clamp, gradients, box shadows, a rotated stamp, pseudo-elements and :nth-child /\n")
	out.WriteString(":not selectors (`templates/complex-css.html.tmpl`). wkhtmltopdf's Qt WebKit predates most of\n")
	out.WriteString("this CSS, so it lays the page out differently and its page count can differ; the output is\n")
	out.WriteString("not equivalent, so read the times as time to produce a PDF, not as like-for-like work.\n")
	out.WriteString("Median of three timed runs after one warmup; RSS is peak resident set (KiB).\n\n")
	fmt.Fprintf(&out, "- gowkhtmltopdf: `%s`\n- wkhtmltopdf: `%s` (%s)\n", rows[0].gowkPath, rows[0].wkhtmlBin, wkVersion)
	out.WriteString("- Reproduce: `make bench-complex-css`\n\n")
	out.WriteString("| Sheets | Gowk time | wkhtmltopdf time | Speedup | Gowk RSS |")
	out.WriteString(" wkhtmltopdf RSS | Gowk pages | wkhtmltopdf pages |\n")
	out.WriteString("|---:|---:|---:|---:|---:|---:|---:|---:|\n")

	for _, row := range rows {
		fmt.Fprintf(&out, "| %d | %s | %s | %.2fx | %s | %s | %d | %d |\n",
			row.pages, formatMs(row.gowk.elapsed), formatMs(row.wkhtml.elapsed),
			float64(row.wkhtml.elapsed)/float64(row.gowk.elapsed),
			formatKiB(row.gowk.rssKiB), formatKiB(row.wkhtml.rssKiB),
			row.gowk.pages, row.wkhtml.pages)
	}

	return out.Bytes()
}
