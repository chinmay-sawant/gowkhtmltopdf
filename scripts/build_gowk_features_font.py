#!/usr/bin/env python3
"""Build testdata/fonts/implemented-audit/GowkFeatures-Regular.ttf.

The 625 property demos need a font whose OpenType features visibly change the
glyphs, because the stock Liberation faces ship no liga, salt, zero, fwid or
language-specific locl rules. This script derives a small ASCII font from
Liberation Sans Regular (SIL OFL 1.1, renamed to "Gowk Features") and adds:

  liga   f+i and f+l become fused glyphs (the i loses its dot)
  salt   a and g become upside-down alternates
  zero   0 gets a diagonal slash
  fwid   1 2 3 A B C become em-wide forms
  locl   under the TRK (Turkish) language tag a becomes the upside-down alternate

Needs fontTools (pip install fonttools). Run from the repo root:

  python3 scripts/build_gowk_features_font.py
"""
import sys
from pathlib import Path

from fontTools import subset
from fontTools.feaLib.builder import addOpenTypeFeaturesFromString
from fontTools.pens.transformPen import TransformPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont
from fontTools.ttLib.tables._g_l_y_f import Glyph, GlyphComponent

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "testdata/fonts/implemented-audit/LiberationSans-Regular.ttf"
OUT = ROOT / "testdata/fonts/implemented-audit/GowkFeatures-Regular.ttf"

FEATURES = """
languagesystem DFLT dflt;
languagesystem latn dflt;
languagesystem latn TRK;

feature liga {
    sub f i by f_i;
    sub f l by f_l;
} liga;

feature salt {
    sub a by a.alt;
    sub g by g.alt;
} salt;

feature zero {
    sub zero by zero.slash;
} zero;

feature fwid {
    sub one by one.fw;
    sub two by two.fw;
    sub three by three.fw;
    sub A by A.fw;
    sub B by B.fw;
    sub C by C.fw;
} fwid;

feature locl {
    script latn;
    language TRK exclude_dflt;
    sub a by a.alt;
} locl;
"""


def composite(font, name, parts, advance):
    """Add a composite glyph made of (glyphName, dx, dy) parts."""
    glyf, hmtx = font["glyf"], font["hmtx"]
    glyph = Glyph()
    glyph.numberOfContours = -1
    glyph.components = []
    for part, dx, dy in parts:
        comp = GlyphComponent()
        comp.glyphName, comp.x, comp.y, comp.flags = part, dx, dy, 0x0004 | 0x0002
        glyph.components.append(comp)
    glyf.glyphs[name] = glyph
    hmtx.metrics[name] = (advance, 0)
    if name not in font.getGlyphOrder():
        order = font.getGlyphOrder() + [name]
        font.setGlyphOrder(order)
        glyf.glyphOrder = order


def flipped(font, base, name, top):
    """Copy glyph base upside down inside a 0..top band."""
    glyf, hmtx = font["glyf"], font["hmtx"]
    gs = font.getGlyphSet()
    pen = TTGlyphPen(gs)
    gs[base].draw(TransformPen(pen, (1, 0, 0, -1, 0, top)))
    glyf.glyphs[name] = pen.glyph()
    hmtx.metrics[name] = hmtx.metrics[base]
    order = font.getGlyphOrder() + [name]
    font.setGlyphOrder(order)
    glyf.glyphOrder = order


def slash_bar(font, name):
    glyf, hmtx = font["glyf"], font["hmtx"]
    pen = TTGlyphPen(None)
    pen.moveTo((120, 0))
    pen.lineTo((260, 0))
    pen.lineTo((1010, 1409))
    pen.lineTo((870, 1409))
    pen.closePath()
    glyf.glyphs[name] = pen.glyph()
    hmtx.metrics[name] = (0, 0)
    order = font.getGlyphOrder() + [name]
    font.setGlyphOrder(order)
    glyf.glyphOrder = order


def main():
    opts = subset.Options()
    opts.layout_features = []
    opts.name_IDs = [1, 2, 3, 4, 5, 6]
    opts.glyph_names = True
    opts.notdef_outline = True
    opts.drop_tables += ["DSIG", "kern", "GPOS", "GSUB", "GDEF"]
    font = TTFont(SRC)
    sub = subset.Subsetter(opts)
    sub.populate(unicodes=list(range(0x20, 0x7F)) + [0x131])
    sub.subset(font)

    adv = {n: font["hmtx"].metrics[n][0] for n in font.getGlyphOrder()}
    cmap = font.getBestCmap() or {}
    dotlessi = cmap[0x131]
    composite(font, "f_i", [("f", 0, 0), (dotlessi, adv["f"] - 30, 0)], adv["f"] + adv[dotlessi] - 30)
    composite(font, "f_l", [("f", 0, 0), ("l", adv["f"] - 30, 0)], adv["f"] + adv["l"] - 30)
    flipped(font, "a", "a.alt", 1100)
    flipped(font, "g", "g.alt", 1100)
    slash_bar(font, "slash.bar")
    composite(font, "zero.slash", [("zero", 0, 0), ("slash.bar", 0, 0)], adv["zero"])
    for base in ("one", "two", "three", "A", "B", "C"):
        wide = 2048
        composite(font, base + ".fw", [(base, (wide - adv[base]) // 2, 0)], wide)

    # The engine paints a shaped glyph only when it maps back to a rune through
    # the cmap, so give every substitute glyph a Private Use Area code point.
    pua = ["f_i", "f_l", "a.alt", "g.alt", "zero.slash", "one.fw", "two.fw",
           "three.fw", "A.fw", "B.fw", "C.fw"]
    for table in font["cmap"].tables:
        if table.isUnicode():
            for idx, name in enumerate(pua):
                table.cmap[0xE000 + idx] = name

    addOpenTypeFeaturesFromString(font, FEATURES)

    names = font["name"]
    for rec in list(names.names):
        if rec.nameID in (1, 4, 6, 16, 17, 21, 22):
            names.removeNames(nameID=rec.nameID)
    for plat, enc, lang in ((3, 1, 0x409), (1, 0, 0)):
        names.setName("Gowk Features", 1, plat, enc, lang)
        names.setName("Regular", 2, plat, enc, lang)
        names.setName("Gowk Features Regular", 4, plat, enc, lang)
        names.setName("GowkFeatures-Regular", 6, plat, enc, lang)

    OUT.parent.mkdir(parents=True, exist_ok=True)
    font.save(OUT)
    print("wrote", OUT.relative_to(ROOT))


if __name__ == "__main__":
    sys.exit(main())
