#!/usr/bin/env python3
"""Generate per-phase partial-property showcase HTML under testdata/partials/.

One card per partial ([~]) row in plans/0.2.7/blinkless/*-properties.md:
row id and property name, a plain expected-behavior description, the
recorded partial reason, and a live demo (control box beside the changed
box wherever that reads well). Render any file with the image CLI:

    bin/gowkhtmltoimage --allow-local-files --width 900 --format png \
        -o partial-97.png testdata/partials/partial-97.html

Regenerate after fixes to compare before and after renders.
"""

from __future__ import annotations

import html
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
PLAN_DIR = ROOT / "plans" / "0.2.7" / "blinkless"
OUT_DIR = ROOT / "testdata" / "partials"

CSS = """
body{font-family:sans-serif;margin:14px;color:#111;background:#fff}
h2{font-size:19px;margin:0 0 4px}
.intro{font-size:12.5px;color:#444;margin:0 0 14px}
.card{border:2px solid #444;border-radius:6px;padding:10px 14px;margin:0 0 14px}
.card h3{margin:0 0 4px;font-size:16px}
.exp{margin:2px 0;font-size:13px}
.today{margin:2px 0 8px;font-size:12px;color:#666}
.box{display:inline-block;vertical-align:top;width:44%;min-height:58px;border:2px solid #333;padding:6px 8px;margin:0 8px 6px 0;font-size:13px;background:#fdfdfd}
.box b{display:block;font-size:10.5px;letter-spacing:.05em;color:#777;margin-bottom:4px}
.red{background:#f3b8b8}.blue{background:#a9c8f5}.green{background:#b5dfae}.yellow{background:#f5e6a3}.grey{background:#e3e3e3}
.txt{width:44%;display:inline-block;vertical-align:top;margin:0 8px 6px 0;font-size:14px}
.txt b{display:block;font-size:10.5px;letter-spacing:.05em;color:#777}
.multi{columns:3;column-gap:26px;border:2px solid #333;padding:8px 10px;background:#fffbe6;font-size:12.5px;margin-bottom:6px}
.grid{display:grid;grid-template-columns:1fr 1fr 1fr;gap:20px;border:2px solid #333;padding:8px;background:#f4f8ff;font-size:12.5px;margin-bottom:6px}
svg{display:block;background:#fff;border:2px solid #999;margin:0 8px 6px 0}
.cap{font-size:11px;color:#666;margin:2px 0 6px}
""".strip()


def esc(text: str) -> str:
    return html.escape(text, quote=True)


def two(decl: str, inner: str, cls: str = "red") -> str:
    return (
        f'<div class="box {cls}"><b>control</b>{inner}</div>'
        f'<div class="box {cls}" style="{esc(decl)}"><b>{esc(decl)}</b>{inner}</div>'
    )


def two_text(decl: str, sample: str, width: str = "300px") -> str:
    return (
        f'<div class="txt" style="width:{width}"><b>control</b>{esc(sample)}</div>'
        f'<div class="txt" style="width:{width};{esc(decl)}"><b>{esc(decl)}</b>{esc(sample)}</div>'
    )


def svg_pair(control_body: str, changed_body: str, label_c: str, label_x: str) -> str:
    return (
        f'<div class="cap">{esc(label_c)}</div>{control_body}'
        f'<div class="cap">{esc(label_x)}</div>{changed_body}'
    )


def svg_el(inner: str, w: int = 240, h: int = 80) -> str:
    return (
        f'<svg width="{w}" height="{h}" viewBox="0 0 {w} {h}">{inner}</svg>'
    )


LOREM = (
    "Pack my box with five dozen liquor jugs. The quick brown fox jumps "
    "over the lazy dog. Sphinx of black quartz, judge my vow. "
    "How vexingly quick daft zebras jump."
)

# ---------------------------------------------------------------------------
# Demo builders per family. Each returns (expected, demo_html).
# ---------------------------------------------------------------------------


def corner_demo(prop: str) -> tuple[str, str]:
    shape = prop.endswith("-shape")
    value = "scoop" if shape else "18px bevel"
    where = prop.removeprefix("corner-").removesuffix("-shape")
    pretty = {
        "top-left": "the top-left corner",
        "top-right": "the top-right corner",
        "bottom-left": "the bottom-left corner",
        "bottom-right": "the bottom-right corner",
        "top": "both top corners",
        "bottom": "both bottom corners",
        "left": "both left corners",
        "right": "both right corners",
        "start-start": "the start-start corner (top-left here)",
        "start-end": "the start-end corner (top-right here)",
        "end-start": "the end-start corner (bottom-left here)",
        "end-end": "the end-end corner (bottom-right here)",
        "block-start": "both block-start corners (the top corners here)",
        "block-end": "both block-end corners (the bottom corners here)",
        "inline-start": "both inline-start corners (the left corners here)",
        "inline-end": "both inline-end corners (the right corners here)",
    }.get(where, where + " corner")
    expected = (
        f"Only {where} takes the declared {value} shape (scooped or beveled); "
        "the other corners stay round as in the last card of this file. "
        f"Today every corner row shares one partial: the shape paints through the shared chrome path, "
        "but no per-name PDF case proves this spelling reaches its own corner."
    )
    body = f'<div style="width:230px;height:120px;background:#7aa5e8;color:#123;padding:8px;{prop}:{value}">{prop}: {value}</div>'
    ctl = '<div style="width:230px;height:120px;background:#e8e8e8;border:2px solid #999;padding:8px;margin-bottom:6px">control: plain round corners</div>'
    return expected, (ctl if prop == "corner-shape" else "") + body


def mask_demo(prop: str, decl: str, inner_style: str = "") -> tuple[str, str]:
    base = "width:220px;height:86px;background:#d64545;border:3px solid #7a1f1f;padding:10px;color:#fff"
    grad = "linear-gradient(to right, black, white)"
    ctl = (
        f'<div style="{base};mask-image:{grad};-webkit-mask-image:{grad};{inner_style}">'
        "<b>control</b><br>mask gradient left to right</div>"
    )
    chg = (
        f'<div style="{base};mask-image:{grad};-webkit-mask-image:{grad};{decl}">'
        f"<b>{esc(decl)}</b><br>mask gradient left to right</div>"
    )
    expected = (
        f"The {prop} longhand moves, clips, sizes, repeats or types the mask layer "
        "in the changed box. Today it is parsed and validated but raster placement ignores it."
    )
    return expected, ctl + chg


def multicol_demo(decl: str, rule_width: str = "5px") -> str:
    txt = esc(LOREM)
    ctl = (
        f'<div class="multi" style="column-rule:{rule_width} solid #c22">{txt}</div>'
    )
    chg = (
        f'<div class="multi" style="column-rule:{rule_width} solid #c22;{esc(decl)}">{txt}</div>'
    )
    return (
        '<div class="cap">control columns with a plain rule</div>' + ctl
        + f'<div class="cap">{esc(decl)}</div>' + chg
    )


def grid_demo(decl: str) -> str:
    cells = "".join(
        f'<div style="background:#d7e6fb;padding:8px;border:1px solid #99b">{i + 1}</div>'
        for i in range(9)
    )
    ctl = f'<div class="grid">{cells}</div>'
    chg = f'<div class="grid" style="{esc(decl)}">{cells}</div>'
    return (
        '<div class="cap">control grid</div>' + ctl
        + f'<div class="cap">{esc(decl)}</div>' + chg
    )


def build_demos() -> dict[str, tuple[str, str]]:
    d: dict[str, tuple[str, str]] = {}

    # -- phase 97 ------------------------------------------------------------
    d["all"] = (
        "The all:initial span resets every property (even inherited ones like "
        "color and font size) back to its initial value, ignoring the red "
        "20px bold parent. Only direction and unicode-bidi survive a reset.",
        '<div style="color:#c22;font-weight:bold;font-size:21px">red parent '
        '<span>control inherits</span> '
        '<span style="all:initial">all:initial resets</span></div>',
    )
    d["frame-sizing"] = (
        "An iframe with frame-sizing:content-height should size its frame "
        "from the embedded document height instead of its own height "
        "attribute. This engine has no iframe document handling at all, so "
        "there is nothing honest to size from.",
        '<div style="width:260px;height:110px;border:3px dashed #333;padding:8px">'
        'iframe width:260px height:110px; frame-sizing:content-height<br>'
        "<b>expected:</b> frame height follows the embedded document</div>",
    )
    d["min-intrinsic-sizing"] = (
        "With zero-if-scroll, the scroll container inside the red flex item "
        "must not inflate the item minimum: the red item shrinks to the "
        "remaining space and the blue block starts earlier. The inline axis "
        "already does this; block axis and grid min-content tracks do not.",
        '<div style="display:flex;width:520px;border:2px solid #333;padding:6px">'
        '<div style="flex:1 1 auto;background:#f3b8b8">red'
        '<div style="overflow-x:scroll;min-intrinsic-sizing:zero-if-scroll">aaaaaaaaaaaaaaaaaaaa</div></div>'
        '<div style="flex:none;width:100px;background:#a9c8f5">blue fixed</div></div>'
        '<div class="cap">flex row, red item wraps a scroll container with a long token</div>',
    )
    d["z-index"] = (
        "Stacking order between the overlapping boxes. The blue box, pulled "
        "before the red one in source order, should paint behind the red box "
        "where they overlap only if its z-index says so; the negative z-index "
        "case is the part still recorded partial.",
        '<div style="position:relative;width:300px;height:120px;border:2px solid #333">'
        '<div style="position:absolute;left:30px;top:20px;width:150px;height:70px;background:#f3b8b8">red first</div>'
        '<div style="position:absolute;left:110px;top:45px;width:150px;height:70px;background:rgba(90,140,230,.75);z-index:-1">blue z-index:-1</div></div>',
    )

    # -- phase 98 ------------------------------------------------------------
    d["font-variant-east-asian"] = (
        "East Asian glyph variants change width and form: halfwidth kana "
        "become fullwidth (or ruby forms shrink) and advances follow. Tags "
        "reach the shaper today but features and advances do not reach the PDF.",
        two_text("font-variant-east-asian:full-width",
                 "kana halfwidth ｱｲｳｴｵ and fullwidth アイウエオ"),
    )
    d["font-variant-ligatures"] = (
        "With ligatures disabled, fi and fl split into separate glyphs and "
        "the line gets slightly wider. The writer emits reverse-cmap text "
        "today, so ligature glyphs never reach the page either way.",
        two_text("font-variant-ligatures:none",
                 "office fluff waffle shuffle"),
    )
    d["font-variant-numeric"] = (
        "tabular-nums makes every digit the same width so columns line up; "
        "slashed-zero draws a slash through 0. Shaped advances do not reach "
        "measure or the writer today.",
        two_text("font-variant-numeric:tabular-nums slashed-zero",
                 "digits 0123456789 line up 1111 0000"),
    )
    d["baseline-shift"] = (
        "The shifted word sits higher (or lower) than the baseline of the "
        "line. Stored and validated today; upstream only consumes it inside "
        "SVG, so HTML text never moves.",
        '<div style="font-size:26px">main <span style="baseline-shift:12px;color:#c22">shifted up</span> main '
        '<span style="baseline-shift:-8px;color:#25c">shifted down</span></div>',
    )
    d["line-break"] = (
        "With line-break:anywhere the long unbroken run may break between "
        "any two characters to fill the narrow box. strict, loose, normal "
        "and auto have no break-class consumer beyond the anywhere arm.",
        two_text("line-break:anywhere",
                 "あいうえおかきくけこさしすせそたちつてと", width="170px"),
    )
    d["text-overflow"] = (
        "The fade form should soften the clipped right edge into "
        "transparency instead of cutting hard or adding an ellipsis. Clip, "
        "ellipsis and quoted-string forms are verified; fade has no per-run "
        "gradient alpha carrier.",
        '<div class="txt" style="width:200px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis"><b>control ellipsis</b>fadeformfadeformfadeform</div>'
        '<div class="txt" style="width:200px;white-space:nowrap;overflow:hidden;text-overflow:fade"><b>text-overflow:fade</b>fadeformfadeformfadeform</div>',
    )
    d["text-wrap"] = (
        "text-wrap:balance should even out the line lengths of a short "
        "heading so no orphan word hangs alone. The mode is verified; the "
        "style tokens riding on the shorthand still store without a consumer.",
        '<div style="width:230px;font-size:19px;text-wrap:balance;border:2px solid #333;padding:8px">'
        "A short heading that balances nicely across two lines here</div>",
    )
    d["hanging-punctuation"] = (
        "allow-end lets trailing punctuation hang outside the right edge of "
        "the line box instead of pulling the line shorter. The allow-end "
        "versus force-end packing difference is not modeled today.",
        '<div style="width:190px;font-size:20px;border:2px solid #333;padding:4px">'
        '<span style="hanging-punctuation:allow-end">Words wrap here, then ends with punctuation. Next line follows on.</span></div>',
    )
    d["text-spacing-trim"] = (
        "trim-all removes the leading and trailing space around fullwidth "
        "punctuation at line edges. Trailing trim works today; leading "
        "trim-all is still excluded.",
        two_text("text-spacing-trim:trim-all",
                 "あ " "い " "う " "え " "お " "か " "き " "く " "け " "こ",
                 width="240px"),
    )
    for prop, val, exp in [
        ("block-step", "24px",
         "Blocks step down the page in fixed size increments, snapping each block start to the step grid."),
        ("block-step-align", "left",
         "Stepped blocks align their starts to the step grid edge chosen here."),
        ("block-step-insert", "12px",
         "Extra space is inserted before stepped blocks beyond the step size itself."),
        ("block-step-round", "down",
         "Block positions round down to the nearest step boundary."),
        ("block-step-size", "24px",
         "The step size itself: content every 24px of block progression."),
        ("line-grid", "20px",
         "Lines snap to a 20px grid so baselines line up across columns."),
        ("line-snap", "baseline",
         "Line boxes snap to the line grid baseline."),
    ]:
        d[prop] = (
            f"{exp} Draft family: stored and validated only, no layout "
            "consumer here or upstream, so the changed box matches the control.",
            two(f"{prop}:{val}", "Stepped text line one<br>line two<br>line three"),
        )
    d["text-rendering"] = (
        "optimizeLegibility may enable kerning and ligatures where the "
        "config allows. Upstream stores and serializes the keyword only "
        "and pins byte-identical output, so both boxes are expected to "
        "look the same today.",
        two_text("text-rendering:optimizeLegibility", "office fluff kerning pairs VA"),
    )
    d["-webkit-text-stroke"] = (
        "Same-element order case: the shorthand comes after the width "
        "longhand, so its 4px width should win and the red outline should "
        "be thick. Today the name-sorted cascade applies the longhand "
        "last, so the outline paints at 1px. The stroke itself (render "
        "mode 2) works; only this ordering is partial.",
        '<div style="font-size:34px;-webkit-text-stroke-width:1px;-webkit-text-stroke:4px red">stroke order</div>',
    )

    # -- phase 99 ------------------------------------------------------------
    d["marker-side"] = (
        "The list marker should sit above the item instead of beside it. "
        "Stored and validated today; the property is SVG-only upstream "
        "with no bake consumer here.",
        '<ul style="width:240px"><li style="marker-side:above">item with marker-side:above</li>'
        "<li>plain item</li></ul>",
    )
    d["footnote-display"] = (
        "The footnote text should collect at the foot of the page with "
        "its marker. Collector, display modes and in-flow placement work; "
        "there is no per-page footnote area or separator yet.",
        '<div style="width:420px;border:2px solid #333;padding:8px;height:170px">'
        'Body text with a note.<span style="float:footnote">The footnote text collects here.</span>'
        " More body text follows the call.</div>",
    )
    d["footnote-policy"] = (
        "A footnote group that cannot fit should move whole to the next "
        "page instead of splitting. Grouping and whole-group page moves "
        "work; the per-page footnote area they would move into does not exist.",
        '<div style="width:420px;border:2px solid #333;padding:8px;height:170px">'
        'Text one.<span style="float:footnote">First footnote.</span> Text two.'
        '<span style="float:footnote">Second footnote in the same group.</span></div>',
    )
    d["reading-flow"] = (
        "Visual order drives reading order: the box pulled to the front "
        "visually (right, here) is read first. flex-visual, flex-flow, "
        "grid-rows, grid-columns and source-order are verified; normal "
        "and grid-order semantics stay partial.",
        '<div style="display:flex;direction:rtl;width:430px;border:2px solid #333;padding:6px">'
        '<div style="flex:1;background:#f3b8b8;padding:8px">source first</div>'
        '<div style="flex:1;background:#a9c8f5;padding:8px">source second</div></div>'
        '<div class="cap">reading-flow:flex-visual makes the visual (right-most) box read first</div>',
    )

    # -- phase 100 -----------------------------------------------------------
    d["background-attachment"] = (
        "fixed pins the striped background to the page while content "
        "scrolls over it. Single-page proof works for scroll and local; "
        "in the paginated PDF fixed deliberately paints as scroll.",
        '<div style="width:300px;height:120px;padding:10px;color:#fff;'
        'background-image:repeating-linear-gradient(to right,#888 0 12px,#bbb 12px 24px);'
        'background-attachment:fixed">fixed stripes behind this text</div>',
    )

    # -- phase 101 -----------------------------------------------------------
    d["cy"] = (
        "The ellipse center moves down to cy 55 in the second picture; "
        "the whole ellipse follows. Inline CSS is verified; a per-property "
        "stylesheet case is still missing.",
        svg_pair(
            svg_el('<ellipse cx="70" cy="30" rx="55" ry="20" fill="#f3b8b8"/>'),
            svg_el('<ellipse cx="70" cy="30" rx="55" ry="20" fill="#f3b8b8"/><ellipse cx="70" cy="55" rx="55" ry="20" fill="none" stroke="#c22"/>'),
            "control ellipse at cy=30",
            "stylesheet ellipse cy=55 (outline)",
        ),
    )
    d["rx"] = (
        "The ellipse widens to rx 70 in the second picture. Inline CSS is "
        "verified; the stylesheet case still needs its own row proof.",
        svg_pair(
            svg_el('<ellipse cx="70" cy="35" rx="40" ry="22" fill="#a9c8f5"/>'),
            svg_el('<ellipse cx="70" cy="35" rx="40" ry="22" fill="#a9c8f5"/><ellipse cx="70" cy="35" rx="70" ry="22" fill="none" stroke="#25c"/>'),
            "control rx=40",
            "stylesheet rx=70 (outline)",
        ),
    )
    d["ry"] = (
        "The ellipse grows taller to ry 32 in the second picture. Inline "
        "CSS is verified; the stylesheet case still needs its own row proof.",
        svg_pair(
            svg_el('<ellipse cx="70" cy="35" rx="55" ry="16" fill="#b5dfae"/>'),
            svg_el('<ellipse cx="70" cy="35" rx="55" ry="16" fill="#b5dfae"/><ellipse cx="70" cy="35" rx="55" ry="32" fill="none" stroke="#282"/>'),
            "control ry=16",
            "stylesheet ry=32 (outline)",
        ),
    )
    d["x"] = (
        "The rect starts at x 90 instead of x 30 in the second picture. "
        "Inline CSS is verified; the stylesheet case still needs its own "
        "row proof.",
        svg_pair(
            svg_el('<rect x="30" y="20" width="70" height="36" fill="#f5e6a3"/>'),
            svg_el('<rect x="30" y="20" width="70" height="36" fill="#f5e6a3"/><rect x="90" y="20" width="70" height="36" fill="none" stroke="#a80"/>'),
            "control x=30",
            "stylesheet x=90 (outline)",
        ),
    )
    d["y"] = (
        "The rect drops to y 40 instead of y 14 in the second picture. "
        "Inline CSS is verified; the stylesheet case still needs its own "
        "row proof.",
        svg_pair(
            svg_el('<rect x="40" y="14" width="80" height="36" fill="#f5e6a3"/>'),
            svg_el('<rect x="40" y="14" width="80" height="36" fill="#f5e6a3"/><rect x="40" y="40" width="80" height="36" fill="none" stroke="#a80"/>'),
            "control y=14",
            "stylesheet y=40 (outline)",
        ),
    )
    marker_defs = (
        '<defs><marker id="m" markerWidth="8" markerHeight="8" refX="4" refY="4">'
        '<circle cx="4" cy="4" r="3" fill="#c22"/></marker></defs>'
    )
    for prop in ("marker", "marker-end", "marker-mid"):
        d[prop] = (
            f"The path carries the red dot marker from {prop}. Inline CSS "
            "is verified; the stylesheet seeding case still needs its own "
            "row proof.",
            svg_el(
                marker_defs
                + f'<path d="M15 55 L75 20 L140 55 L205 20" fill="none" stroke="#333" stroke-width="3" style="{prop}:url(#m)"/>',
                w=230, h=75,
            ),
        )
    d["stroke-break"] = (
        "On multi-line text, slice restarts the gradient stroke on every "
        "line fragment; clone repeats the full gradient per fragment. "
        "Shapes are a proven no-op like upstream; text placement needs an "
        "SVG text outline path this engine does not have.",
        svg_el(
            '<defs><linearGradient id="sg" x1="0" y1="0" x2="1" y2="0">'
            '<stop offset="0" stop-color="#f00"/><stop offset="1" stop-color="#00f"/></linearGradient></defs>'
            '<text x="10" y="30" font-size="24" fill="none" stroke="url(#sg)" stroke-width="1.5" '
            'style="stroke-break:slice"><tspan x="10">two line</tspan>'
            '<tspan x="10" dy="26">text here</tspan></text>',
            w=230, h=80,
        ),
    )
    d["color-interpolation-filters"] = (
        "Filter primitive interpolation follows the declared color space: "
        "the midpoint between the two flood colors shifts when "
        "linearRGB is picked. The midpoint expansion is verified on "
        "referencing shapes; filter-primitive scoping is not modeled.",
        svg_el(
            '<defs><linearGradient id="cg" x1="0" y1="0" x2="1" y2="0">'
            '<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/></linearGradient>'
            '<filter id="cf"><feColorMatrix type="matrix" values="1 0 0 0 0  0 1 0 0 0  0 0 1 0 0  0 0 0 1 0"/></filter></defs>'
            '<rect x="10" y="15" width="90" height="44" fill="url(#cg)" style="color-interpolation-filters:linearRGB"/>'
            '<rect x="120" y="15" width="90" height="44" fill="url(#cg)"/>',
            w=230, h=75,
        ),
    )
    d["fill-break"] = (
        "slice restarts the gradient fill on every text line. Single-shape "
        "placement math and the no-op pixel case are verified; multi-"
        "fragment text placement is open for the same missing text "
        "outline reason as stroke-break.",
        svg_el(
            '<defs><linearGradient id="fg" x1="0" y1="0" x2="0" y2="1">'
            '<stop offset="0" stop-color="#f90"/><stop offset="1" stop-color="#09f"/></linearGradient></defs>'
            '<text x="10" y="28" font-size="22" fill="url(#fg)" style="fill-break:slice">'
            '<tspan x="10">two line</tspan><tspan x="10" dy="24">fill here</tspan></text>',
            w=230, h=80,
        ),
    )
    d["fill-image"] = (
        "The gradient tiles inside the circle too, not only plain rects. "
        "Url tiling is verified for plain rects through the PDF; other "
        "shapes, stroked and rounded rects keep the authored tag today.",
        svg_el(
            '<defs><linearGradient id="ig" x1="0" y1="0" x2="1" y2="1">'
            '<stop offset="0" stop-color="#f00"/><stop offset="0.5" stop-color="#ff0"/>'
            '<stop offset="1" stop-color="#00f"/></linearGradient></defs>'
            '<circle cx="45" cy="38" r="30" fill="url(#ig)" style="fill-image:url(#ig)"/>'
            '<circle cx="125" cy="38" r="30" fill="#ddd"/>',
            w=190, h=76,
        ),
    )
    d["fill-origin"] = (
        "stroke-box starts the fill tiling at the outer stroke edge; "
        "fill-box at the fill edge. Both are verified; match-parent "
        "degrades to fill-box because no parent box exists at rewrite time.",
        svg_el(
            '<defs><linearGradient id="og" x1="0" y1="0" x2="1" y2="0">'
            '<stop offset="0" stop-color="#f00"/><stop offset="1" stop-color="#00f"/></linearGradient></defs>'
            '<rect x="60" y="18" width="110" height="42" fill="url(#og)" stroke="#000" stroke-width="10" style="fill-origin:stroke-box"/>',
            w=240, h=80,
        ),
    )
    d["lighting-color"] = (
        "The point light tints its highlight with the lighting color. "
        "Distant light is verified through the PDF; a point light paints "
        "one flat center-sampled rect today, falloff is helper math only.",
        svg_el(
            '<defs><filter id="lc"><feDiffuseLighting result="l">'
            '<fePointLight x="60" y="20" z="12" color="#ffcc66"/></feDiffuseLighting>'
            '<feComposite in="l" in2="SourceGraphic" operator="in"/></filter></defs>'
            '<rect x="15" y="12" width="100" height="52" fill="#888" filter="url(#lc)" style="lighting-color:#ffcc66"/>',
            w=140, h=76,
        ),
    )
    d["clip-path"] = (
        "The rect is cut by the referenced clipPath shape: only the "
        "circle area stays visible. Basic shapes work; a url(#id) "
        "reference has no resolver today.",
        svg_el(
            '<defs><clipPath id="cp"><circle cx="60" cy="38" r="26"/></clipPath></defs>'
            '<rect x="15" y="10" width="95" height="56" fill="#7aa5e8" style="clip-path:url(#cp)"/>'
            '<rect x="130" y="10" width="95" height="56" fill="#ddd"/>',
            w=240, h=76,
        ),
    )
    d["mask"] = mask_demo(
        "mask",
        "mask-image:linear-gradient(to right, black 60%, transparent)",
    )
    d["mask-clip"] = mask_demo(
        "mask-clip", "mask-clip:padding-box",
        "mask-image:linear-gradient(to right, black, white);",
    )
    d["mask-origin"] = mask_demo(
        "mask-origin", "mask-origin:content-box",
        "mask-image:linear-gradient(to right, black, white);",
    )
    d["mask-position"] = mask_demo(
        "mask-position", "mask-position:120px 0",
        "mask-size:120px 86px;mask-repeat:no-repeat;",
    )
    d["mask-repeat"] = mask_demo(
        "mask-repeat", "mask-repeat:no-repeat",
        "mask-size:70px 86px;",
    )
    d["mask-size"] = mask_demo(
        "mask-size", "mask-size:60px 40px",
        "mask-repeat:no-repeat;",
    )
    d["mask-type"] = (
        "luminance masks by brightness, alpha masks by opacity: the "
        "half-transparent white half should show at half strength under "
        "alpha and full strength under luminance. Sampling coincides on "
        "the white fixture today; the SVG mask element itself is open.",
        '<div style="width:230px;height:80px;background:#d64545;padding:8px;color:#fff;'
        'mask-image:linear-gradient(to right, rgba(255,255,255,1), rgba(255,255,255,.25));'
        'mask-mode:alpha">alpha gradient over red</div>',
    )
    for wp in ("-webkit-mask-clip", "-webkit-mask-origin", "-webkit-mask-position",
               "-webkit-mask-repeat", "-webkit-mask-size"):
        base = wp.replace("-webkit-", "")
        vals = {
            "clip": "padding-box", "origin": "content-box",
            "position": "120px 0", "repeat": "no-repeat", "size": "60px 40px",
        }
        key = base.split("-")[-1]
        d[wp] = mask_demo(wp, f"{wp}:{vals[key]}",
                          "mask-size:120px 86px;mask-repeat:no-repeat;"
                          if key == "position" else
                          ("mask-size:70px 86px;" if key == "repeat" else
                           ("mask-repeat:no-repeat;" if key == "size" else "")))

    # -- phase 102 -----------------------------------------------------------
    d["position-try-fallbacks"] = (
        "When the anchored box overflows with the first tactic, the "
        "fallback tactic flips it to the other side. Area and tactic "
        "entries are verified; dashed-ident entries need an @position-try "
        "rule store that does not exist.",
        '<div style="position:relative;width:380px;height:150px;border:2px solid #333">'
        '<div style="position:absolute;right:8px;top:60px;width:120px;height:44px;background:#f3b8b8;'
        'position-anchor:--a;position-area:top;margin:4px;position-try-fallbacks:flip-block">anchored box</div>'
        '<div style="position:absolute;right:8px;top:8px;width:60px;height:20px;background:#a9c8f5">anchor</div></div>',
    )
    d["position-visibility"] = (
        "anchor-visible hides the anchored box while its anchor is off "
        "screen. anchor-valid and no-overflow hiding are verified; "
        "anchor-visible needs page assignment at layout time.",
        '<div style="position:relative;width:380px;height:130px;border:2px solid #333">'
        '<div style="position:absolute;left:8px;top:40px;width:150px;height:44px;background:#b5dfae;'
        'position-anchor:--a;position-area:right;position-visibility:anchor-visible">anchored visitor</div>'
        '<div style="position:absolute;left:8px;top:8px;width:60px;height:20px;background:#a9c8f5">anchor</div></div>',
    )
    d["offset-position"] = (
        "The box starts its offset path at the resolved point instead of "
        "the path start. The resolver ray case is verified; no PDF case "
        "exists yet, which is exactly this picture.",
        svg_el(
            '<path d="M20 60 Q 120 0 220 60" fill="none" stroke="#999" stroke-dasharray="5 4"/>',
            w=240, h=80,
        )
        + '<div style="width:240px;height:74px;position:relative">'
        '<div style="position:absolute;left:104px;top:6px;width:52px;height:26px;background:#d64545;color:#fff;padding:2px">offset box</div></div>',
    )
    d["transform-style"] = (
        "preserve-3d keeps the child tilted in the same 3D space as the "
        "rotated parent; flat flattens it first. Stored and validated "
        "only today: preserve-3d chains are not composed.",
        '<div style="width:200px;height:110px;padding:30px">'
        '<div style="transform:rotateX(38deg);transform-style:preserve-3d">'
        '<div style="width:120px;height:54px;background:#7aa5e8;transform:rotateY(24deg)">tilted child</div></div></div>',
    )
    d["-webkit-transform-style"] = (
        "The prefixed alias should behave exactly like transform-style. "
        "It normalizes and validates today in the same flat-only model.",
        '<div style="width:200px;height:110px;padding:30px">'
        '<div style="transform:rotateX(38deg);-webkit-transform-style:preserve-3d">'
        '<div style="width:120px;height:54px;background:#7aa5e8;transform:rotateY(24deg)">tilted child</div></div></div>',
    )
    d["-webkit-perspective"] = (
        "The prefixed perspective should tilt the child exactly like the "
        "standard perspective property. The alias normalizes today and "
        "the PDF effect follows standard perspective, not separately asserted.",
        '<div style="perspective:210px;width:220px;height:110px;padding:24px">'
        '<div style="width:130px;height:58px;background:#b5dfae;transform:rotateY(32deg)">-webkit-perspective child</div></div>',
    )
    d["-webkit-perspective-origin"] = (
        "The prefixed origin should move the vanishing point exactly "
        "like the standard property. Alias normalized today; the PDF "
        "effect is not separately asserted.",
        '<div style="perspective:210px;-webkit-perspective-origin:85% 15%;width:220px;height:110px;padding:24px">'
        '<div style="width:130px;height:58px;background:#b5dfae;transform:rotateY(32deg)">origin shifted right</div></div>',
    )

    # corner family (102.3): one changed-only box per spelling.
    corner_props = [
        "corner", "corner-bottom", "corner-bottom-left", "corner-bottom-left-shape",
        "corner-bottom-right", "corner-bottom-right-shape", "corner-bottom-shape",
        "corner-left", "corner-left-shape", "corner-right", "corner-right-shape",
        "corner-top", "corner-top-left", "corner-top-left-shape", "corner-top-right",
        "corner-top-right-shape", "corner-top-shape", "corner-block-end",
        "corner-block-end-shape", "corner-block-start", "corner-block-start-shape",
        "corner-inline-end", "corner-inline-end-shape", "corner-inline-start",
        "corner-inline-start-shape", "corner-start-end", "corner-start-end-shape",
        "corner-start-start", "corner-start-start-shape", "corner-end-end",
        "corner-end-end-shape", "corner-end-start", "corner-end-start-shape",
    ]
    for prop in corner_props:
        d[prop] = corner_demo(prop)

    d["border-boundary"] = (
        "Only the named sides carry the border run. Validator, storage "
        "and boundary-run geometry are pinned; the parent-full form paints "
        "its run today but the per-side PDF case is the missing proof.",
        '<div style="width:300px;padding:12px;border:6px solid #c22;border-boundary:block-start">'
        "border-boundary:block-start box</div>",
    )
    d["border-shape"] = (
        "border-shape:ellipse(50% 50%) reshapes the border outline itself "
        "into an ellipse path. Validator and outline geometry are pinned; "
        "outline replacement painting is the missing half.",
        '<div style="width:280px;height:96px;background:#a9c8f5;border:6px solid #25c;'
        'border-shape:ellipse(50% 50%);padding:10px">ellipse border box</div>',
    )

    # rule family (102.5): multicol caps and grid junctions.
    d["column-rule-break"] = (
        "intersection lets the column rule continue across a spanner. "
        "Stored and validated; the spanner band carries no rule segment today.",
        '<div class="multi">'
        '<div style="column-span:all;font-weight:bold">spanner heading breaks the columns</div>'
        + esc(LOREM) + "</div>",
    )
    for prop, val in [
        ("column-rule-inset", "14pt"),
        ("column-rule-inset-end", "14pt"),
        ("column-rule-inset-start", "14pt"),
        ("column-rule-inset-cap", "8pt"),
        ("column-rule-inset-cap-end", "14pt"),
        ("column-rule-inset-cap-start", "14pt"),
        ("column-rule-inset-junction", "8pt"),
        ("column-rule-inset-junction-end", "8pt"),
        ("column-rule-inset-junction-start", "8pt"),
    ]:
        d[prop] = (
            f"The multicol rule segment ends {val} short of the cap or "
            "junction named by the property instead of running edge to "
            "edge. Cap geometry is verified in multicol; the junction "
            "half is inert without a crossing rule, shown by the spanner "
            "heading in this demo.",
            '<div class="multi" style="column-rule:5px solid #c22;'
            + f'{prop}:{val}">'
            '<div style="column-span:all;font-weight:bold;border-bottom:4px solid #25c">spanner</div>'
            + esc(LOREM) + "</div>",
        )
    rule_grid_base = (
        "row-rule:3px solid #25c;column-rule:3px solid #c22;gap:20px;"
    )
    for prop, val in [
        ("row-rule-break", "intersection"),
        ("row-rule-inset", "10pt"),
        ("row-rule-inset-cap", "10pt"),
        ("row-rule-inset-cap-end", "10pt"),
        ("row-rule-inset-cap-start", "10pt"),
        ("row-rule-inset-end", "10pt"),
        ("row-rule-inset-junction", "6pt"),
        ("row-rule-inset-junction-end", "6pt"),
        ("row-rule-inset-junction-start", "6pt"),
        ("row-rule-inset-start", "10pt"),
        ("row-rule-visibility-items", "between"),
        ("rule-break", "intersection"),
        ("rule-inset", "9pt"),
        ("rule-inset-cap", "9pt"),
        ("rule-inset-end", "9pt"),
        ("rule-inset-junction", "6pt"),
        ("rule-inset-start", "9pt"),
        ("rule-overlap", "column-over-row"),
        ("rule-visibility-items", "between"),
    ]:
        short = prop.removeprefix("row-").removeprefix("column-").removeprefix("rule-")
        d[prop] = (
            f"In the grid the {short} rule behavior changes at gaps and "
            "crossings of the blue row rules and red column rules. Segment "
            "geometry is proven at helper level and between-items paint "
            "works in gaps; content-edge and junction paint is the open half."
            if "visibility" in prop or prop.endswith("break") else
            f"The rules end {val} short of the named cap, junction or edge "
            "instead of running full length. Inset geometry is proven at "
            "segment-helper level; the shared grid paint path is the missing half.",
            grid_demo(f"{rule_grid_base}{prop}:{val}"),
        )

    # math family (102.6)
    math_inner = '<math><mfrac><mi>x</mi><mi>y</mi></mfrac><mo>+</mo><mn>2</mn></math>'
    for prop, val, exp in [
        ("math-depth", "2", "deeper math renders at script size, smaller and raised"),
        ("math-shift", "compact", "compact shift chooses the compact script variant"),
        ("math-style", "compact", "compact chooses the cramped display variant, smaller operators and limits"),
    ]:
        d[prop] = (
            f"The fraction should render {exp}. Parser, validator and "
            "depth helpers are verified; there is no <math> layout path yet.",
            f'<div style="font-size:24px;{prop}:{val}">{math_inner} styled math</div>',
        )

    # draft region/flow family (102.7): all storage-only upstream drafts.
    draft_expect = {
        "box-snap": "Boxes snap to the snippet box edges instead of flowing freely.",
        "continue": "The element continues in the named fragment container.",
        "copy-into": "The element copies itself into the named fragment container.",
        "flow-from": "Content flows from the named region container into this box.",
        "flow-into": "Content flows out of this box into the named region container.",
        "flow-tolerance": "Region flow tolerates this much overflow before breaking.",
        "region-fragment": "The box uses the named region fragment as its fragmentainer.",
        "wrap-after": "Text that does not fit wraps after this box instead of beside it.",
        "wrap-before": "Text wraps before this box, leaving the rest of the line clear.",
        "wrap-flow": "Text flows around the box on both sides.",
        "wrap-inside": "Text wraps inside the shape this box itself defines.",
        "wrap-through": "Text passes through the box area instead of wrapping around it.",
    }
    draft_vals = {
        "box-snap": "block-start", "continue": "regions", "copy-into": "regions",
        "flow-from": "regions", "flow-into": "regions", "flow-tolerance": "10%",
        "region-fragment": "regions", "wrap-after": "clear", "wrap-before": "clear",
        "wrap-flow": "both", "wrap-inside": "auto", "wrap-through": "wrap",
    }
    storage_only = {"box-snap", "copy-into"}
    for prop, exp in draft_expect.items():
        if prop in storage_only:
            tail = (
                "Draft property: stored and validated with fields and "
                "gate wired; upstream stores it only too, so the changed "
                "box matches the control."
            )
        else:
            tail = (
                "Upstream implements this consumer (batch 6 recheck); "
                "locally it is stored and validated with no consumer "
                "wired, so the changed box matches the control today."
            )
        d[prop] = (
            f"{exp} {tail}",
            two(f"{prop}:{draft_vals[prop]}",
                "Text beside the box wraps or flows as described at left."),
        )
    return d


def extract_partials(phase_file: pathlib.Path):
    rows = []
    for line in phase_file.read_text().splitlines():
        m = re.match(r"\s*- \[~\]\s*\*\*(\d+\.\d+\.\d+)\*\*\s*(.*)", line)
        if not m:
            continue
        rest = m.group(2)
        prop_m = re.search(r"\[`([^`]+)`\]", rest)
        prop = prop_m.group(1) if prop_m else "?"
        reason = ""
        pm = re.search(r"-\s*partial:\s*(.*)$", rest)
        if pm:
            reason = pm.group(1).strip()
        rows.append((m.group(1), prop, reason))
    return rows


def main() -> int:
    demos = build_demos()
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    missing: list[str] = []
    for phase_file in sorted(PLAN_DIR.glob("*-properties.md")):
        phase = phase_file.name.split("-")[0]
        rows = extract_partials(phase_file)
        if not rows:
            continue
        cards = []
        for row_id, prop, reason in rows:
            if prop not in demos:
                missing.append(f"{row_id} {prop}")
                exp = (
                    "The changed box should visibly differ from the control "
                    "box in the way the property name describes."
                )
                demo = two(f"{prop}:initial", "demo content")
            else:
                exp, demo = demos[prop]
            reason_html = (
                f'<p class="today">Today: {esc(reason)}</p>' if reason else ""
            )
            cards.append(
                '<section class="card">'
                f"<h3>{esc(row_id)} &middot; {esc(prop)}</h3>"
                f'<p class="exp">Expected: {esc(exp)}</p>'
                f"{reason_html}"
                f'<div class="row">{demo}</div>'
                "</section>"
            )
        # The image rasterizer caps height, so long phases split into
        # chunks of at most 20 cards (partial-102a.html, -102b.html, ...).
        chunks = [cards[i:i + 20] for i in range(0, len(cards), 20)] or [[]]
        suffixes = [""] if len(chunks) == 1 else [
            chr(c) for c in range(ord("a"), ord("a") + len(chunks))
        ]
        for suffix, chunk in zip(suffixes, chunks):
            part = f" part {suffix}" if suffix else ""
            page = (
                "<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\">"
                f"<title>Phase {phase} partials{part}</title><style>{CSS}</style></head>"
                f"<body><h2>Phase {phase} partial properties{part} ({len(rows)} total)</h2>"
                '<p class="intro">One card per partial row: expected behavior, '
                "the recorded reason it is only partial, then a live demo. "
                "Control boxes carry no declaration; changed boxes carry the "
                "declaration named in their label.</p>"
                + "\n".join(chunk)
                + "</body></html>\n"
            )
            out = OUT_DIR / f"partial-{phase}{suffix}.html"
            out.write_text(page)
            print(f"{out.relative_to(ROOT)}: {len(chunk)} cards")
    if missing:
        print("MISSING DEMOS:", ", ".join(missing), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
