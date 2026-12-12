package layout

import (
	"bytes"
	"strings"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/svg"
)

// Link parameters (CSS Link Parameters) pass named values into a linked
// resource. The resource reads one with env(--name, fallback). The SVG
// rasterizer does not evaluate env(), so the values are written into the
// SVG text before the raster call. Port of upstream
// internal/svg/link_params.go (ApplyLinkParams) and
// internal/layout/style_link_params.go (parseLinkParameters), plus the
// resolveImageWith body from upstream internal/layout/layout_flow.go.
//
// Locally ResolvedStyle.LinkParameters holds the raw declaration text
// (style_nav_props.go stores it trimmed), so parsing to the canonical
// "name<TAB>value" per line form happens here at resolve time. One string
// is built per affected SVG image; data without a parameter list or an
// env() call is returned unchanged.
//
// Hookup still pending in files outside this change: image call sites
// call resolveImage(src), which keys the cache by src alone. Switching
// them to resolveImageWith(src, style.LinkParameters) is the integrator
// patch (layout_images.go buildImage, layout_measure.go
// measureImageWidth, background_image.go paint layer, inline.go and
// inline_collect.go pseudo-image items).

// canonicalLinkParameters parses a raw link-parameters declaration into
// the canonical list ApplyLinkParams reads. An empty result means no
// substitution: none, empty, and a list with no valid param() all land
// here, so a malformed list rasterizes the stored file as-is.
func canonicalLinkParameters(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "none") {
		return ""
	}

	canon, _ := parseLinkParameters(trimmed)

	return canon
}

// parseLinkParameters turns a comma list of param() into the canonical
// form. A param() that fails the grammar is skipped; the list is valid
// only when at least one param() survives.
func parseLinkParameters(value string) (string, bool) {
	var lines []string

	for _, item := range splitCommaLayers(value) {
		name, val, ok := parseOneLinkParam(item)
		if ok {
			lines = append(lines, name+"\t"+val)
		}
	}

	return strings.Join(lines, "\n"), len(lines) > 0
}

// parseOneLinkParam parses one param(--name: value) or
// param(--name, value) item.
func parseOneLinkParam(item string) (string, string, bool) {
	item = strings.TrimSpace(item)
	if len(item) < len("param()") || !strings.EqualFold(item[:len("param(")], "param(") ||
		!strings.HasSuffix(item, ")") {
		return "", "", false
	}

	inner := item[len("param(") : len(item)-1]

	cut := strings.IndexAny(inner, ":,")
	if cut < 0 {
		return "", "", false
	}

	name := strings.TrimSpace(inner[:cut])
	val := strings.Join(strings.Fields(inner[cut+1:]), " ")

	if len(name) < len("--x") || !strings.HasPrefix(name, "--") || val == "" || strings.ContainsAny(name, " \t\n()") {
		return "", "", false
	}

	return name, val, true
}

// applyLinkParamsToSVG replaces each env(--name[, fallback]) in data
// whose name is in the canonical parameter list with that parameter's
// value. An env() whose name is not listed is left as written. Data
// without "env(" or without an <svg> tag is returned unchanged.
//
//nolint:cyclop // applyLinkParamsToSVG keeps its decision branches together
func applyLinkParamsToSVG(data []byte, canonical string) []byte {
	if canonical == "" || !bytes.Contains(data, []byte("<svg")) || !bytes.Contains(data, []byte("env(")) {
		return data
	}

	values := map[string]string{}

	for _, line := range strings.Split(canonical, "\n") {
		name, value, ok := strings.Cut(line, "\t")
		if ok && name != "" {
			values[name] = value
		}
	}

	if len(values) == 0 {
		return data
	}

	src := string(data)

	var out strings.Builder

	out.Grow(len(src))

	for {
		start := strings.Index(src, "env(")
		if start < 0 {
			out.WriteString(src)

			break
		}

		end := linkParamCloseParen(src, start+len("env"))
		if end < 0 {
			out.WriteString(src)

			break
		}

		name := linkParamEnvName(src[start+len("env(") : end])
		if value, ok := values[name]; ok {
			out.WriteString(src[:start])
			out.WriteString(value)
		} else {
			out.WriteString(src[:end+1])
		}

		src = src[end+1:]
	}

	return []byte(out.String())
}

// linkParamEnvName returns the --name at the start of an env() argument
// list.
func linkParamEnvName(args string) string {
	args = strings.TrimSpace(args)
	if idx := strings.IndexByte(args, ','); idx >= 0 {
		args = args[:idx]
	}

	return strings.TrimSpace(args)
}

// linkParamCloseParen returns the index of the ")" that closes the "("
// at open, or -1 when it is unbalanced.
func linkParamCloseParen(s string, open int) int {
	depth := 0

	for pos := open; pos < len(s); pos++ {
		switch s[pos] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return pos
			}
		}
	}

	return -1
}

// resolveImageWith is resolveImage for an element with link-parameters.
// The list rewrites env() in SVG bytes before the raster call, and it
// joins the cache key so the same file with different parameters is kept
// apart. An empty canonical list keys and behaves exactly like
// resolveImage.
//
//nolint:cyclop // resolveImageWith keeps its decision branches together
func (e *engine) resolveImageWith(src, rawLinkParams string) *imageRef {
	canonical := canonicalLinkParameters(rawLinkParams)

	key := src
	if canonical != "" {
		key = src + "\x00" + canonical
	}

	if src == "" || e.checkContext() || !e.hasImageResolver() {
		return nil
	}

	if e.imgCache == nil {
		e.imgCache = map[string]*imageRef{}
	}

	if ref, ok := e.imgCache[key]; ok {
		return ref
	}

	data, err := e.resolveImageData(src)

	if e.checkContext() {
		return nil
	}

	if err != nil {
		// Cache nil-miss? Store a sentinel empty ref so we do not re-fetch.
		e.imgCache[key] = nil

		return nil
	}

	data = applyLinkParamsToSVG(data, canonical)

	ref := &imageRef{src: src, data: data} //nolint:exhaustruct // intentional zero fields
	if png, pw, ph, err := svg.Rasterize(data, svgRasterMaxDim); err == nil {
		ref.data, ref.w, ref.h = png, pw, ph
	} else if w, h, jpeg, ok := imageDims(data); ok {
		ref.w, ref.h, ref.isJPEG = w, h, jpeg
	}

	e.imgCache[key] = ref

	return ref
}
