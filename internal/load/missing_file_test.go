package load_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/load"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

// TestMissingLocalFile checks that a missing path the caller may read says it
// was not found, and that a denied path says access denied whether or not the
// file exists, so the error reveals nothing outside the ACL.
//
//nolint:cyclop,funlen // one table per ACL case
func TestMissingLocalFile(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	allowed, secret := filepath.Join(root, "allowed"), filepath.Join(root, "secret")

	for _, dir := range []string{allowed, secret} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(filepath.Join(secret, "there.html"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	for link, target := range map[string]string{
		"dir": secret, "live": filepath.Join(secret, "there.html"), "dangling": filepath.Join(secret, "gone.html"),
	} {
		if err := os.Symlink(target, filepath.Join(allowed, link)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}

	loader, err := load.NewLoaderWithError(settings.LoadGlobal{Allow: []string{allowed}})
	if err != nil {
		t.Fatal(err)
	}

	page := settings.DefaultLoadPage()

	for _, path := range []string{
		filepath.Join(secret, "there.html"), filepath.Join(secret, "gone.html"),
		filepath.Join(secret, "no", "dir.html"), filepath.Join(allowed, "live"),
		filepath.Join(allowed, "dangling"), filepath.Join(allowed, "dir", "there.html"),
		filepath.Join(allowed, "dir", "gone.html"),
	} {
		for _, input := range []string{path, "file://" + path} {
			if _, err := loader.Load(t.Context(), input, page); !errors.Is(err, load.ErrAccessDenied) {
				t.Errorf("%s: want access denied, got %v", input, err)
			}
		}
	}

	// ".." after a link must open what the ACL checked, not climb out of the
	// link's target. The URL form is built by hand so it is not cleaned first.
	inside := filepath.Join(secret, "sub")
	if err := os.Mkdir(inside, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(inside, filepath.Join(allowed, "sub")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	res, err := loader.Load(t.Context(), "file://"+allowed+"/sub/../there.html", page)
	if err == nil {
		t.Errorf("read through link/.. returned %q", res.Body)
	}

	named := page
	named.NamedInputs = []string{filepath.Join(secret, "gone.html")}

	for _, tc := range []struct {
		input string
		page  settings.LoadPage
	}{
		{filepath.Join(allowed, "gone.html"), page},
		{"file://" + filepath.Join(allowed, "gone.html"), page},
		{named.NamedInputs[0], named},
	} {
		if _, err := loader.Load(t.Context(), tc.input, tc.page); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: want not found, got %v", tc.input, err)
		}
	}
}
