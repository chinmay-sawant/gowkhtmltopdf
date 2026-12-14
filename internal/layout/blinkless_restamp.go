package layout

// boxTreeCarriesTransform reports whether any box in the tree has a style
// the stamp walk could turn into a transform matrix. Boxes rebuilt from a
// Blinkless Display (rebuildBlinklessBoxTree) carry pagination metadata only:
// their transforms were already baked onto the ops by Blinkless. A restamp
// over such a tree would wipe those matrices and stamp nothing back.
func boxTreeCarriesTransform(boxNode *box) bool {
	if boxNode == nil {
		return false
	}

	if sty := boxNode.style; sty != nil &&
		(sty.HasTransform || sty.HasTransform3D || sty.HasPerspective || boxHasMotionTransform(sty)) {
		return true
	}

	for _, child := range boxNode.children {
		if boxTreeCarriesTransform(child) {
			return true
		}
	}

	return false
}
