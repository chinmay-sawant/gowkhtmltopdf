package load

import (
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

const fileScheme = "file"

// localFileURL encodes an absolute local path as a file URL. Windows drive
// letters belong in the URL path, not in the host field.
func localFileURL(path string) string {
	slashPath := filepath.ToSlash(path)
	if hasWindowsDrivePath(slashPath) {
		slashPath = "/" + slashPath
	}

	var fileURL url.URL
	fileURL.Scheme = fileScheme
	fileURL.Path = slashPath

	return fileURL.String()
}

func hasWindowsDrivePath(path string) bool {
	if len(path) < 3 || path[1] != ':' || (path[2] != '/' && path[2] != '\\') {
		return false
	}

	return (path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')
}

func trimWindowsDriveSlash(path string) string {
	if strings.HasPrefix(path, "/") && hasWindowsDrivePath(path[1:]) {
		return path[1:]
	}

	return path
}

// filePathFromURL extracts the local filesystem path from a file:// URL
// (or passes a plain path through). Remote file hosts, other than empty and
// localhost, are refused.
func filePathFromURL(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		// Unparseable strings fall back to the plain path.
		return raw, nil //nolint:nilerr // deliberate: parse failure means plain path
	}

	if parsed.Scheme != fileScheme {
		return raw, nil
	}

	if parsed.Host != "" && parsed.Host != "localhost" {
		return "", fmt.Errorf("%w to %q", errBlockedFileAccess, raw)
	}

	if parsed.Path != "" {
		path := parsed.Path
		if runtime.GOOS == "windows" {
			path = trimWindowsDriveSlash(path)
		}

		return filepath.FromSlash(path), nil
	}

	return strings.TrimPrefix(raw, fileScheme+"://"), nil
}
