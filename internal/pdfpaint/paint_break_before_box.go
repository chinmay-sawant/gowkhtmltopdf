package pdfpaint

// breakBeforeContainer moves a pushed image's containers with it. When the
// image is the first content of a box that starts lower than the page top,
// Chrome breaks before that box, so its top padding opens the next page
// instead of staying behind. It reports whether it moved anything.
func breakBeforeContainer(res *Result, idx int, paintOp *Op, boundary float64) bool {
	if paintOp.Kind != OpImage {
		return false
	}

	var path []*box
	if !findBoxPathForOp(res.root, idx, &path) {
		return false
	}

	for _, boxNode := range path {
		if !opensWithImage(res, boxNode, paintOp, boundary) {
			continue
		}

		shiftFlowY(res, boxNode.opStart, boxNode.opEnd, boxNode.y, boundary-boxNode.y)

		return true
	}

	return false
}

// opensWithImage reports a padded box that starts on the page ending at
// boundary, holds no text or image above the pushed one, and still fits a page
// down to the bottom of that image.
func opensWithImage(res *Result, boxNode *box, image *Op, boundary float64) bool {
	contentH := res.flowPageSize
	gap := image.Y - boxNode.y

	if contentH <= 0 || gap <= layoutEpsilon || gap+image.H > contentH ||
		boxNode.y <= boundary-contentH+layoutEpsilon {
		return false
	}

	for i := max(boxNode.opStart, 0); i <= boxNode.opEnd && i < len(res.Ops); i++ {
		other := &res.Ops[i]
		if (other.Kind == OpText || other.Kind == OpImage) && other.Y < image.Y-layoutEpsilon {
			return false
		}
	}

	return true
}
