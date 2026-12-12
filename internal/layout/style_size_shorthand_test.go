package layout

import "testing"

func TestPhysicalSizeShorthands(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"horizontal-tb", "vertical-rl"} {
		for _, testCase := range []struct{ decl, expected string }{
			{"size:20pt", "width:20pt;height:20pt"},
			{"size:20pt 12pt;width:42pt", "width:42pt;height:12pt"},
			{"width:42pt;size:20pt 12pt", "width:20pt;height:12pt"},
			{"size:20pt 12pt;size:30pt invalid", "width:20pt;height:12pt"},
			{"min-size:12pt 19pt", "min-width:12pt;min-height:19pt"},
			{"min-size:12pt;min-size:20pt -1pt", "min-width:12pt;min-height:12pt"},
			{"max-size:40pt 30pt;max-size:12pt 3pt 1pt", "max-width:40pt;max-height:30pt"},
			{"max-size:40pt;max-size:none", "max-width:none;max-height:none"},
		} {
			prefix := "writing-mode:" + mode + ";"
			got := styleForDecl(t, prefix+testCase.decl)
			want := styleForDecl(t, prefix+testCase.expected)

			if !styleInternEqual(got, want) {
				t.Errorf("%s: %s differs from %s", mode, testCase.decl, testCase.expected)
			}
		}
	}
}
