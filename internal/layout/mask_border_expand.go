package layout

// expandMaskBorderDeclaration expands the mask-border shorthand (and its
// -webkit-mask-box-image alias, canonicalized to mask-border before the
// cascade reaches here) into its six longhands, so each component competes
// per property at the shorthand's own specificity and source order. Without
// the expansion the shorthand applied as one raw key in the alphabetical
// longhand pass, and weaker longhands from another origin (for example a
// class mask-border-slice) overwrote the shorthand's slice, width, and
// repeat regardless of origin, losing the fill flag.
func expandMaskBorderDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != maskBorderShorthandProperty {
		return nil, false
	}

	values, ok := parseMaskBorderShorthandValues(value)
	if !ok {
		return nil, false
	}

	return []logicalPropDecl{
		{prop: maskBorderSourceProperty, val: values.source},
		{prop: maskBorderSliceProperty, val: values.slice},
		{prop: maskBorderWidthProperty, val: values.width},
		{prop: maskBorderOutsetProperty, val: values.outset},
		{prop: maskBorderRepeatProperty, val: values.repeat},
		{prop: maskBorderModeProperty, val: values.mode},
	}, true
}
