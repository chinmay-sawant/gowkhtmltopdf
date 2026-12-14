package pdfpaint

import blinklayout "github.com/chinmay-sawant/blinkless/layout"

// applyBlinklessAnchorVisible queues Blinkless anchor-visible pairs so the
// post-pagination pass (applyAnchorVisibleHides) can hide targets whose
// anchor lands on another page. Pair indices address res.boxes.
func applyBlinklessAnchorVisible(res *Result, display *blinklayout.Display) {
	if res == nil || display == nil {
		return
	}

	for _, pair := range display.AnchorVisible {
		if pair.Target < 0 || pair.Target >= len(res.boxes) || pair.Anchor < 0 || pair.Anchor >= len(res.boxes) {
			continue
		}

		res.anchorVisible = append(res.anchorVisible, anchorVisibleCandidate{
			target: res.boxes[pair.Target],
			anchor: res.boxes[pair.Anchor],
		})
	}
}
