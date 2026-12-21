package pdf

import (
	"sync"
	"testing"
)

// TestShapeSharedFontConcurrent shapes with one Font from many goroutines.
// go-text fills a per-face cmap cache lazily, so unserialized shaping trips
// the race detector (CI run 50761433710).
func TestShapeSharedFontConcurrent(t *testing.T) {
	t.Parallel()

	fnt := loadDejaVu(t)

	var wg sync.WaitGroup

	for range 8 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for range 20 {
				_ = ShapeTextFont("بب لا fi", fnt)
				_, _ = ShapeGlyphsWithFeaturesLanguage("office ffi", fnt, 12, nil, "TRK")
			}
		}()
	}

	wg.Wait()
}
