"""Refresh the labeled PDF samples embedded in the CSS demo sheets.

Run from the repository root after make build. Requires PyMuPDF.
"""

import base64
import subprocess
import tempfile
from pathlib import Path

import fitz

HTML = Path("testdata/properties/html")
PAGE = """<!doctype html><style>
@page { size:108px 90px; margin:4px }
body { margin:0; font:12px/15px "Liberation Sans"; color:#12263f }
.note { float:footnote; color:#bd421c }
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
    grid = value if row == 360 else "create"
    snap = value if row == 364 else "baseline"
    return (f'<div style="height:50px;line-height:52px;line-grid:{grid};font-size:10pt;'
            'background:linear-gradient(to bottom,#e8eef8 30px,#e4572e 30px,'
            '#e4572e 31px,#e8eef8 31px);">'
            f'<div style="line-height:15px;line-snap:{snap};text-align:center;">Baseline</div></div>')


def render(folder, row, value):
    source = folder / "sample.html"
    pdf = folder / "sample.pdf"
    source.write_text(PAGE + sample(row, value))
    subprocess.run(["bin/gowkhtmltopdf", "--allow-local-files", "--font-path",
                    "testdata/fonts/implemented-audit", "-o", pdf, source], check=True)
    with fitz.open(pdf) as doc:
        page = 2 if row in (308, 375) else 1
        if len(doc) != page:
            raise ValueError(f"Unexpected pagination for {row} {value}")
        target = doc[page - 1]
        if row == 308:
            words = [part.get_text().split() for part in doc]
            expected = ([["Body", "First"], ["Second", "Third"]] if value == "line"
                        else [["Body"], ["First", "Second", "Third"]])
            if words != expected:
                raise ValueError(f"Unexpected footnote split for {value}: {words}")
        if row == 307:
            rules = [op["rect"].y0 for op in target.get_drawings() if op["type"] == "s"]
            note = target.search_for("Note")[0]
            if (value == "inline" and rules) or (value == "block" and
                    (len(rules) != 1 or not target.search_for("Body")[0].y1 < rules[0] < note.y0)):
                raise ValueError(f"Unexpected separator for {value}")
        needle = {307: "Note", 308: "Third", 375: "Heading"}.get(row, "Baseline")
        top = target.search_for(needle)[0].y0
        pages = [1, 2] if row == 308 else [page]
        height = 56 if row in (360, 364) else 90
        clip = fitz.Rect(0, 0, 81, height * 0.75)
        parts = []
        for number in pages:
            pixels = doc[number - 1].get_pixmap(matrix=fitz.Matrix(8/3, 8/3), clip=clip)
            data = base64.b64encode(pixels.tobytes("png")).decode()
            label = f"{value} · p{number}" if row == 308 else value
            parts.append(f'<span class="cap">{label}</span>'
                         f'<img width="96" height="{round(height * 96 / 108)}" '
                         f'style="display:block;border:1px solid #94a3b8;margin-bottom:4px;" '
                         f'alt="{value}, PDF page {number}" src="data:image/png;base64,{data}">')
        return "<div>" + "".join(parts) + "</div>", top


def main():
    cases = [(24, 307, "inline", "block"), (24, 308, "line", "block"),
             (28, 360, "match-parent", "create"), (29, 364, "none", "baseline"),
             (30, 375, "discard", "keep")]
    updates = {}
    with tempfile.TemporaryDirectory() as tmp:
        for sheet, row, left, right in cases:
            first, a = render(Path(tmp), row, left)
            second, b = render(Path(tmp), row, right)
            minimum_shift = {307: 15, 308: 10, 360: 12, 364: 12, 375: 23.9}
            if b - a < minimum_shift[row]:
                raise ValueError(f"Insufficient vertical shift for {row}: {b-a:.2f}pt")
            print(f"Row {row}: {b-a:.2f}pt")
            path = HTML / f"prop-{sheet:03}.html"
            text = updates.get(path, path.read_text())
            start = text.index('<td class="effect">', text.index(f'<td class="idx">{row}</td>'))
            end = text.index('</td>', start)
            pair = f'<td class="effect"><div class="pair">{first}{second}</div>'
            updates[path] = text[:start] + pair + text[end:]
    for path, text in updates.items():
        path.write_text(text)


if __name__ == "__main__":
    main()
