package layout

import "strings"

const (
	allProperty      = "all"
	resetInitial     = "initial"
	resetUnset       = "unset"
	resetInherit     = "inherit"
	resetRevert      = "revert"
	resetRevertLayer = "revert-layer"
	cascadeUAOrder   = -1 // order stamp uaRules declarations carry in cascadeRaw
)

func resetValue(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case resetInitial:
		return resetInitial
	case resetUnset:
		return resetUnset
	case resetInherit:
		return resetInherit
	case resetRevert:
		return resetRevert
	case resetRevertLayer:
		return resetRevertLayer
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
//
// initial and unset delete every weaker winner. inherit does the same; the
// used-value copy from the parent happens in applyRawToUsed through
// applyAllInherit. revert keeps UA winners (order cascadeUAOrder): the
// cascade has no separate user origin, so the UA sheet is the rollback
// target, and properties with no UA declaration fall back to unset
// behavior in applyRawToUsed (inherit when the property inherits, initial
// otherwise, because their author winners are gone). revert-layer keeps
// UA winners and winners from other layers: a winner from a lower layer
// is the rollback target and stays in the map. The one case this cannot
// do is a same-layer winner hiding a lower-layer value for the same
// property: the winner map stores only the top declaration per property,
// so the lower-layer loser is already gone. Exact revert-layer there
// needs the cascade to retain per-layer losers (see the phase 97 report).
func applyReset(wins map[string]cascadeWin, reset cascadeWin) {
	reset.value = resetValue(reset.value)
	if reset.value == "" {
		return
	}

	if previous, ok := wins[allProperty]; ok && !reset.beats(previous) {
		return
	}

	keepUA := reset.value == resetRevert || reset.value == resetRevertLayer

	for name, current := range wins {
		if !resetsProperty(name) || !reset.beats(current) {
			continue
		}

		if keepUA && current.order == cascadeUAOrder {
			continue
		}

		if reset.value == resetRevertLayer && current.layer != reset.layer {
			continue
		}

		delete(wins, name)
	}

	wins[allProperty] = reset
}

// applyAllInherit makes sty start from the parent's used style, which is
// what all:inherit asks for every property the shorthand resets. The
// caller (applyRawToUsed, shared patch) invokes it in place of the
// inheritProps step when raw[all] is inherit, before custom properties
// merge and before the surviving stronger declarations apply, so those
// later steps still win per property. unicode-bidi is excluded from the
// all shorthand by spec (see resetsProperty), so its pre-copy value on
// sty (the initial value) is restored after the copy. Direction copies
// with the parent, which matches its normal inheritance. Slice and map
// fields share the parent's storage, exactly as inheritProps already
// shares FontFamily; resolved styles are treated as immutable after
// this point except for the border-width zeroing that follows, and
// borders are value fields, so the parent record is not mutated.
func applyAllInherit(sty, parent *ResolvedStyle) {
	if sty == nil || parent == nil {
		return
	}

	unicodeBidi := sty.UnicodeBidi
	*sty = *parent
	sty.UnicodeBidi = unicodeBidi
}
