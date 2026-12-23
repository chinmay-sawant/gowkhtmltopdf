package pdfpaint

import "strings"

// authoredEmptyBoxOps marks the ops of boxes that hold no text or bullet and
// are not table parts. The orphan-row pass must leave them alone: a row that a
// page break emptied once held text, these never did, so their background and
// borders are what the author asked for.
func authoredEmptyBoxOps(res *Result) []bool {
	owned := make([]bool, len(res.Ops))

	for _, boxNode := range res.boxes {
		if boxNode == nil || boxNode.style == nil || strings.HasPrefix(boxNode.style.Display, "table") {
			continue
		}

		start, end := max(boxNode.opStart, 0), min(boxNode.opEnd+1, len(res.Ops)) // opEnd is the last op
		if start >= end || holdsTextInk(res.Ops[start:end]) {
			continue
		}

		for index := start; index < end; index++ {
			owned[index] = true
		}
	}

	return owned
}

func holdsTextInk(ops []Op) bool {
	for i := range ops {
		if ops[i].Kind == OpText || ops[i].Kind == OpBullet {
			return true
		}
	}

	return false
}
