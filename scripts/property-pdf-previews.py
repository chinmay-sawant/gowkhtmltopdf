"""Refresh the labeled PDF samples embedded in the CSS demo sheets.

Run from the repository root after make build. Requires PyMuPDF.
"""

import base64
import subprocess
import sys
import tempfile
from pathlib import Path

import fitz

HTML = Path("testdata/properties/html")
PAGE = """<!doctype html><style>
@page { size:108px 90px; margin:4px }
body { margin:0; font:12px/15px "Liberation Sans"; color:#12263f }
.note { float:footnote; color:#bd421c }
</style>"""
PAGE_161 = """<!doctype html><style>
@page { size:120pt 100pt; margin:0 }
body { margin:0; font:10pt/10pt "Liberation Sans"; color:#12263f }
</style>"""


def sample(row, value):
    if row == 307:
        return ('<div>Body text</div>'
                f'<div class="note" style="background:#e8eef8;footnote-display:{value}">1. Note</div>')
    if row == 308:
        return ('<div style="height:67px">Body</div>'
                f'<div class="note" style="footnote-policy:{value};footnote-display:inline">'
                'First<br>Second<br>Third</div>')
    if row == 375:
        return ('<div>Page one</div>'
                f'<div style="page-break-before:always;margin-top:32px;margin-break:{value};'
                'background:#dbeafe">Heading</div>')
    if row == 168:
        decl = "color-adjust:exact" if value == "exact" else "print-color-adjust:economy"
        return (f'<div style="width:48px;height:34px;background:#fde68a;'
                f'border:1px solid #1f4b99;{decl};padding:3px 4px;font-size:10px;line-height:14px;">{value}</div>')
    if row == 480:
        decl = "print-color-adjust:exact" if value == "exact" else "print-color-adjust:economy"
        return (f'<div style="width:48px;height:34px;background:#e4572e;'
                f'border:1px solid #1f4b99;{decl};padding:3px 4px;font-size:10px;line-height:14px;">{value}</div>')
    if row == 159:
        style = '' if value == 'auto' else f' style="break-after:{value}"'
        return f'<div{style}>One</div><div>Two</div>'
    if row == 160:
        style = '' if value == 'auto' else f' style="break-before:{value}"'
        return f'<div>One</div><div{style}>Two</div>'
    if row == 161:
        extra = '' if value == 'auto' else f'break-inside:{value};'
        return ('<div>Before</div><div style="height:45pt"></div>'
                f'<div style="border:1px solid #1f4b99;background:#dbeafe;{extra}">'
                'K1<br>K2<br>K3<br>K4<br>K5<br>K6</div>')
    if row == 207:
        return (f'<div style="width:82px;background:#fde68a;border:1px solid #1f4b99;'
                f'padding:2px 4px;copy-into:{value};">'
                '<p style="margin:0;font-size:12px;line-height:15px;">Copy me</p></div>'
                '<div style="height:12px;"></div>'
                '<div style="width:82px;height:28px;background:#a9c8f5;border:1px solid #1f4b99;'
                'flow-from:regions;"></div>')
    grid = value if row == 360 else "create"
    snap = value if row == 364 else "baseline"
    return (f'<div style="height:50px;line-height:52px;line-grid:{grid};font-size:10pt;'
            'background:linear-gradient(to bottom,#e8eef8 30px,#e4572e 30px,'
            '#e4572e 31px,#e8eef8 31px);">'
            f'<div style="line-height:15px;line-snap:{snap};text-align:center;">Baseline</div></div>')


def page_words(page):
    return page.get_text().split()


def page_has_fill(page, rgb):
    for op in page.get_drawings():
        fill = op.get("fill")
        if fill and all(abs(fill[i] - rgb[i]) < 0.03 for i in range(3)):
            return True
    return False


def render(folder, row, value):
    source = folder / "sample.html"
    pdf = folder / "sample.pdf"
    template = PAGE_161 if row == 161 else PAGE
    source.write_text(template + sample(row, value))
    args = ["bin/gowkhtmltopdf", "--allow-local-files", "--font-path",
            "testdata/fonts/implemented-audit", "-o", pdf]
    if row in (168, 480):
        args.append("--no-background")
    subprocess.run(args + [source], check=True)
    with fitz.open(pdf) as doc:
        if row in (168, 480):
            if len(doc) != 1:
                raise ValueError(f"Unexpected pagination for row {row} {value}")
            if row == 168:
                rgb, label, color_name = ((253/255, 230/255, 138/255),
                                          "color-adjust", "yellow")
            else:
                rgb, label, color_name = ((228/255, 87/255, 46/255),
                                          "print-color-adjust", "orange")
            fills = [op for op in doc[0].get_drawings()
                     if op.get("fill") and all(abs(op["fill"][i] - c) < 0.03
                                               for i, c in enumerate(rgb))]
            want = 1 if value == "exact" else 0
            if len(fills) != want:
                raise ValueError(f"{label}:{value} {color_name} fills = {len(fills)}, want {want}")
            pages = [1]
        elif row in (159, 160):
            if value == "auto":
                if len(doc) != 1 or page_words(doc[0]) != ["One", "Two"]:
                    raise ValueError(f"Unexpected auto pagination for row {row}")
                pages = [1]
            else:
                if len(doc) != 2 or page_words(doc[0]) != ["One"] or page_words(doc[1]) != ["Two"]:
                    raise ValueError(f"Unexpected page break for row {row}: {[page_words(p) for p in doc]}")
                pages = [1, 2]
        elif row == 161:
            if len(doc) != 2:
                raise ValueError(f"Unexpected pagination for row 161 {value}: {len(doc)} pages")
            p1, p2 = page_words(doc[0]), page_words(doc[1])
            if value == "auto":
                if "K1" not in p1 or "K4" not in p2 or "K6" not in p2:
                    raise ValueError(f"auto box did not split as expected: {p1} / {p2}")
            elif "K1" in p1 or "K1" not in p2 or "K6" not in p2:
                raise ValueError(f"avoid box did not move whole: {p1} / {p2}")
            pages = [1, 2]
        elif row == 207:
            if len(doc) != 1:
                raise ValueError(f"Unexpected pagination for row 207 {value}: {len(doc)} pages")
            copies = doc[0].get_text().count("Copy me")
            yellow = sum(1 for op in doc[0].get_drawings()
                         if op.get("fill") and all(abs(op["fill"][i] - c) < 0.03
                                                   for i, c in enumerate((253/255, 230/255, 138/255))))
            if value == "none" and (copies != 1 or yellow != 1):
                raise ValueError(f"copy-into:none painted {copies} copies / {yellow} yellow fills")
            if value != "none" and (copies != 2 or yellow != 2):
                raise ValueError(f"copy-into:{value} painted {copies} copies / {yellow} yellow fills")
            pages = [1]
        else:
            page = 2 if row in (308, 375) else 1
            if len(doc) != page:
                raise ValueError(f"Unexpected pagination for {row} {value}")
            target = doc[page - 1]
            if row == 308:
                words = [part.get_text().split() for part in doc]
                expected = ([["Body", "First"], ["Second", "Third"]] if value in ("line", "auto")
                            else [["Body"], ["First", "Second", "Third"]])
                if words != expected:
                    raise ValueError(f"Unexpected footnote split for {value}: {words}")
            if row == 307:
                rules = [op["rect"].y0 for op in target.get_drawings() if op["type"] == "s"]
                note = target.search_for("Note")[0]
                if (value == "inline" and rules) or (value == "block" and
                        (len(rules) != 1 or not target.search_for("Body")[0].y1 < rules[0] < note.y0)):
                    raise ValueError(f"Unexpected separator for {value}")
            pages = [1, 2] if row == 308 else [page]
            top = target.search_for({307: "Note", 308: "Third", 375: "Heading"}.get(row, "Baseline"))[0].y0
        if row in (159, 160, 161, 168, 207, 480):
            if row in (159, 160):
                needle = "One"
            elif row == 161:
                needle = "Before"
            elif row in (168, 480):
                needle = value
            else:
                needle = "Copy me"
            top = doc[0].search_for(needle)[0].y0
        if row == 161:
            clip = fitz.Rect(0, 0, 120, 100)
            image_height = 80
        else:
            height = 56 if row in (360, 364) else 90
            clip = fitz.Rect(0, 0, 81, height * 0.75)
            image_height = round(height * 96 / 108)
        parts = []
        for number in pages:
            pixels = doc[number - 1].get_pixmap(matrix=fitz.Matrix(8/3, 8/3), clip=clip)
            data = base64.b64encode(pixels.tobytes("png")).decode()
            label = f"{value} · p{number}" if len(pages) > 1 else value
            parts.append(f'<span class="cap">{label}</span>'
                         f'<img width="96" height="{image_height}" '
                         f'style="display:block;border:1px solid #94a3b8;margin-bottom:4px;" '
                         f'alt="{value}, PDF page {number}" src="data:image/png;base64,{data}">')
        return "<div>" + "".join(parts) + "</div>", top


def render_size(folder, value):
    """Row 529: the same page as A4 portrait and A4 landscape."""
    source, pdf = folder / "sample.html", folder / "sample.pdf"
    source.write_text(f'<!doctype html><style>@page {{ size:A4 {value}; margin:0 }}'
                      'body{margin:0;font:40px "Liberation Sans";color:#12263f}</style>'
                      '<div style="padding:20px">Page</div>')
    subprocess.run(["bin/gowkhtmltopdf", "--allow-local-files", "--font-path",
                    "testdata/fonts/implemented-audit", "-o", pdf, source], check=True)
    with fitz.open(pdf) as doc:
        rect = doc[0].rect
        if len(doc) != 1 or (rect.width > rect.height) != (value == "landscape"):
            raise ValueError(f"size: A4 {value} gave a {rect.width:.0f}x{rect.height:.0f}pt page")
        scale = 96 / max(rect.width, rect.height)
        pixels = doc[0].get_pixmap(matrix=fitz.Matrix(2 * scale, 2 * scale))
        data = base64.b64encode(pixels.tobytes("png")).decode()
        return (f'<div><span class="cap">{value} · {rect.width:.0f}x{rect.height:.0f}pt</span>'
                f'<img width="{pixels.width // 2}" height="{pixels.height // 2}" '
                'style="display:block;border:1px solid #94a3b8;margin-bottom:4px;" '
                f'alt="A4 {value} PDF page" src="data:image/png;base64,{data}"></div>')


def render_named_page(folder, value):
    """Row 625: the same box on the default page and on the named page cover."""
    source, pdf = folder / "sample.html", folder / "sample.pdf"
    source.write_text('<!doctype html><style>@page { size:108px 90px; margin:4px }'
                      '@page cover { margin:30px }'
                      'body{margin:0;font:14px "Liberation Sans";color:#12263f}</style>'
                      f'<div style="page:{value}">Named</div>')
    subprocess.run(["bin/gowkhtmltopdf", "--allow-local-files", "--font-path",
                    "testdata/fonts/implemented-audit", "-o", pdf, source], check=True)
    with fitz.open(pdf) as doc:
        left = doc[0].search_for("Named")[0].x0
        want_cover = value == "cover"
        if len(doc) != 1 or (left > 15) != want_cover:
            raise ValueError(f"page:{value} put the text at x={left:.1f}pt")
        pixels = doc[0].get_pixmap(matrix=fitz.Matrix(8 / 3, 8 / 3))
        data = base64.b64encode(pixels.tobytes("png")).decode()
        return (f'<div><span class="cap">page: {value} · x={left:.0f}pt</span>'
                f'<img width="{pixels.width // 2}" height="{pixels.height // 2}" '
                'style="display:block;border:1px solid #94a3b8;margin-bottom:4px;" '
                f'alt="page {value}, PDF page" src="data:image/png;base64,{data}"></div>')


def main():
    cases = [(13, 159, "auto", "page"), (13, 168, "exact", "economy"), (13, 160, "auto", "page"),
             (13, 161, "auto", "avoid"), (16, 207, "none", "regions element"),
             (24, 307, "inline", "block"), (24, 308, "line", "block"),
             (28, 360, "match-parent", "create"), (29, 364, "none", "baseline"),
             (30, 375, "discard", "keep"), (38, 480, "exact", "economy"),
             (42, 529, "portrait", "landscape"), (50, 625, "auto", "cover")]
    requested = {int(arg) for arg in sys.argv[1:]} if len(sys.argv) > 1 else None
    if requested:
        cases = [case for case in cases if case[1] in requested]
    with tempfile.TemporaryDirectory() as tmp:
        for sheet, row, left, right in cases:
            if row in (529, 625):
                make = render_size if row == 529 else render_named_page
                first, second, a, b = make(Path(tmp), left), make(Path(tmp), right), 0, 0
            else:
                first, a = render(Path(tmp), row, left)
                second, b = render(Path(tmp), row, right)
            minimum_shift = {307: 15, 308: 10, 360: 12, 364: 12, 375: 23.9}
            if row in minimum_shift:
                if b - a < minimum_shift[row]:
                    raise ValueError(f"Insufficient vertical shift for {row}: {b-a:.2f}pt")
                print(f"Row {row}: {b-a:.2f}pt")
            else:
                print(f"Row {row}: preview")
            path = HTML / f"prop-{sheet:03}.html"
            text = path.read_text()
            start = text.index('<td class="effect">', text.index(f'<td class="idx">{row}</td>'))
            end = text.index('</td>', start)
            pair = f'<td class="effect"><div class="pair">{first}{second}</div>'
            path.write_text(text[:start] + pair + text[end:])


if __name__ == "__main__":
    main()
