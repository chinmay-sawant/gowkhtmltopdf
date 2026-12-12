package layout

import (
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/html"
)

// isCanvasBackgroundBox reports whether boxNode's background propagates
// to the canvas: the root element always, and the body only when the
// root declares no background of its own. Canvas backgrounds paint
// below negative z-index descendants (CSS painting order step 1), while
// an ordinary ancestor background paints above them (step 3).
func (e *engine) isCanvasBackgroundBox(boxNode *box) bool {
	if boxNode == nil || boxNode.node == nil {
		return false
	}

	switch {
	case strings.EqualFold(boxNode.node.Name, htmlRootName):
		return true
	case strings.EqualFold(boxNode.node.Name, "body"):
		for anc := boxNode.node.Parent; anc != nil; anc = anc.Parent {
			if anc.Type == html.ElementNode && strings.EqualFold(anc.Name, htmlRootName) {
				rootStyle := e.stylePtr(anc)

				return rootStyle.BGColor[3] == 0 && rootStyle.BackgroundImage == ""
			}
		}

		return true
	default:
		return false
	}
}

// setCanvasBackground marks op as a canvas-propagated background op.
func (op *Op) setCanvasBackground() {
	op.detachExtra().IsCanvasBackground = true
}

// isCanvasBackground reports whether op carries the canvas stamp.
func (op *Op) isCanvasBackground() bool {
	return op != nil && op.opExtra != nil && op.opExtra.IsCanvasBackground
}
