package pdf

// SetPaintAlpha selects separate constant alpha for filling (/ca) and
// stroking (/CA). Unlike SetGroupOpacity it also sets 0 and 1, so it replaces
// an alpha already in force. The caller brackets it with Save and Restore.
func (c *Content) SetPaintAlpha(fill, stroke float64) {
	fill, stroke = min(max(fill, 0), 1), min(max(stroke, 0), 1)

	if c.alphaUses == nil {
		c.alphaUses = map[string]float64{}
	}

	if c.strokeUses == nil {
		c.strokeUses = map[string]float64{}
	}

	resourceName := "opa" + alphaResourceSuffix(fill) + "s" + alphaResourceSuffix(stroke)
	c.alphaUses[resourceName] = fill
	c.strokeUses[resourceName] = stroke
	c.buf.WriteString("/")
	c.buf.WriteString(resourceName)
	c.buf.WriteString(" gs\n")
}
