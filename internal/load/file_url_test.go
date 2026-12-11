package load

import (
	"net/url"
	"testing"
)

func TestLocalFileURLKeepsWindowsDriveOutOfHost(t *testing.T) {
	t.Parallel()

	got := localFileURL("C:/Temp/invoice.html")
	want := "file:///C:/Temp/invoice.html"

	if got != want {
		t.Fatalf("localFileURL() = %q, want %q", got, want)
	}

	parsed, err := url.Parse(got)

	if err != nil {
		t.Fatal(err)
	}

	if parsed.Host != "" {
		t.Fatalf("file URL host = %q, want empty", parsed.Host)
	}

	if parsed.Path != "/C:/Temp/invoice.html" {
		t.Fatalf("file URL path = %q, want /C:/Temp/invoice.html", parsed.Path)
	}
}

func TestTrimWindowsDriveSlash(t *testing.T) {
	t.Parallel()

	got := trimWindowsDriveSlash("/C:/Temp/invoice.html")
	want := "C:/Temp/invoice.html"

	if got != want {
		t.Fatalf("trimWindowsDriveSlash() = %q, want %q", got, want)
	}

	const posixPath = "/tmp/invoice.html"

	if got := trimWindowsDriveSlash(posixPath); got != posixPath {
		t.Fatalf("trimWindowsDriveSlash(%q) = %q", posixPath, got)
	}
}

func TestWindowsDrivePathsAreLocalPaths(t *testing.T) {
	t.Parallel()

	for _, path := range []string{`C:\Temp\invoice.html`, "C:/Temp/invoice.html"} {
		if !isLocalPath(path) {
			t.Errorf("isLocalPath(%q) = false, want true", path)
		}

		if guessHostPort(path) {
			t.Errorf("guessHostPort(%q) = true, want false", path)
		}
	}
}
