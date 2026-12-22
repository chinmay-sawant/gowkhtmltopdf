package cli

import "testing"

// TestHeaderFlagsApplyToEveryObject checks that a page-scoped flag before
// --header-html does not move the header off the --toc object.
func TestHeaderFlagsApplyToEveryObject(t *testing.T) {
	t.Parallel()

	for _, earlier := range [][]string{nil, {"--allow-local-files"}, {"--zoom", "1.2"}} {
		argv := append(append([]string{}, earlier...),
			"--header-html", "h.html", "--footer-center", "[page]", "--toc", "-o", "out.pdf", "page.html")

		cmd, err := Parse(argv, ModePDF)
		if err != nil {
			t.Fatalf("%v: %v", earlier, err)
		}

		for _, obj := range cmd.Objects {
			header, footer := obj.HeaderFor(cmd.Global), obj.FooterFor(cmd.Global)
			if header.HTMLURL != "h.html" || footer.Center != "[page]" {
				t.Errorf("%v: toc=%v got header %q footer %q",
					earlier, obj.IsTableOfContent, header.HTMLURL, footer.Center)
			}
		}
	}
}
