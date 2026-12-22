package convert

import (
	"bytes"
	"strings"
	"testing"
)

// TestFailedFontFetchWarnsOnce checks that one bad @font-face gives one line,
// not one from the fetch hook and one from the font loader per layout pass.
func TestFailedFontFetchWarnsOnce(t *testing.T) {
	t.Parallel()

	req, _ := newCommand(t, `<!DOCTYPE html><html><head><style>
@font-face{font-family:x;src:url(nofont.ttf)} body{font-family:x;width:auto}
</style></head><body><p>body</p></body></html>`, "")
	req.Global.Header.HTMLURL = req.Objects[0].Page

	var log bytes.Buffer

	runPDFWithLog(t, req, &log)

	if got := strings.Count(log.String(), "warning:"); got != 1 {
		t.Errorf("%d warning lines, want 1:\n%s", got, log.String())
	}
}
