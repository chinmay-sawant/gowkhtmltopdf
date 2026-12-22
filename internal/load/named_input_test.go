package load

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

// TestNamedInputGrantIsExact covers the CLI grant: the typed file loads, and
// nothing else does, including siblings and any subresource fetch.
func TestNamedInputGrantIsExact(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	page := filepath.Join(dir, "page.html")
	sibling := filepath.Join(dir, "secret.txt")

	for _, path := range []string{page, sibling} {
		if err := os.WriteFile(path, []byte("<p>x</p>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	link := filepath.Join(dir, "link.html")
	if err := os.Symlink(sibling, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	loader, err := NewLoaderWithError(settings.LoadGlobal{})
	if err != nil {
		t.Fatal(err)
	}

	lp := settings.DefaultLoadPage()
	lp.NamedInputs = []string{page}

	res, err := loader.Load(t.Context(), page, lp)
	if err != nil {
		t.Fatalf("named page: %v", err)
	}

	// Another primary input (for example header HTML) gets nothing.
	for _, other := range []string{sibling, link, localFileURL(page), dir + "/./page.html"} {
		if _, err := loader.Load(t.Context(), other, lp); !errors.Is(err, ErrAccessDenied) {
			t.Errorf("Load(%q) = %v, want ErrAccessDenied", other, err)
		}
	}

	assertNoSubresourceGrant(t, loader, res.Base, lp, page, sibling, link)
}

// assertNoSubresourceGrant checks that FetchSub never sees the grant, not even
// for the named page itself, from that page or from a remote document.
func assertNoSubresourceGrant(
	t *testing.T, loader *Loader, pageBase string, lp settings.LoadPage, paths ...string,
) {
	t.Helper()

	for _, path := range paths {
		for _, base := range []string{pageBase, "http://example.test/doc.html"} {
			ref := localFileURL(path)
			if _, err := loader.FetchSub(t.Context(), base, ref, lp); !errors.Is(err, ErrAccessDenied) {
				t.Errorf("FetchSub(%q, %q) = %v, want ErrAccessDenied", base, ref, err)
			}
		}

		ref := filepath.Base(path)
		if _, err := loader.FetchSub(t.Context(), pageBase, ref, lp); !errors.Is(err, ErrAccessDenied) {
			t.Errorf("FetchSub(relative %q) = %v, want ErrAccessDenied", ref, err)
		}
	}
}
