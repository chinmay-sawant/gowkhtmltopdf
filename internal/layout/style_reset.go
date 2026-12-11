package layout

import "strings"

const (
	allProperty  = "all"
	resetInitial = "initial"
	resetUnset   = "unset"
)

func resetValue(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case resetInitial:
		return resetInitial
	case resetUnset:
		return resetUnset
	default:
		return ""
	}
}

func (candidate cascadeWin) beats(current cascadeWin) bool {
	if candidate.important != current.important {
		return candidate.important
	}

	if candidate.layer != current.layer {
		return layerBeats(candidate.layer, current.layer)
	}

	return specificityBeats([4]int{current.ids, current.classes, current.types, 0},
		candidate.ids, candidate.classes, candidate.types, candidate.order, current.order)
}

func resetsProperty(prop string) bool {
	return prop != "direction" && prop != "unicode-bidi" && !strings.HasPrefix(prop, "--")
}

// Remove earlier declarations now so a later declaration in the same rule
// can win a tie. Keep the reset itself to guard against later weaker rules.
func applyReset(wins map[string]cascadeWin, reset cascadeWin) {
	reset.value = resetValue(reset.value)
	if reset.value == "" {
		return
	}

	if previous, ok := wins[allProperty]; ok && !reset.beats(previous) {
		return
	}

	for name, current := range wins {
		if resetsProperty(name) && reset.beats(current) {
			delete(wins, name)
		}
	}

	wins[allProperty] = reset
}
