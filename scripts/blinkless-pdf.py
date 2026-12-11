"""Run from the repository root after updating the Blinkless pin."""

import json
import re
import subprocess
from collections import Counter
from pathlib import Path

module = json.loads(subprocess.check_output(
    ["go", "list", "-m", "-json", "github.com/chinmay-sawant/blinkless"]
))
rev = module["Version"].split("-")[-1]
source = Path(module["Dir"]) / "documentation/compatibility-matrix.md"
matrix = source.read_text().split("## 2.", 1)[1].split("## 3.", 1)[0].rstrip()
names = re.findall(r"^\| `([-a-z0-9]+)` \|", matrix, re.M)
catalog = json.loads((Path(module["Dir"]) / "testdata/css/catalog/properties.json").read_text())
status = {p["name"]: p["status"] for p in catalog["properties"]}
if len(names) != len(status) or set(names) != status.keys():
    raise ValueError("Blinkless matrix and catalog disagree")

pdf = json.loads(Path("plans/0.2.6/catalog/mapping.json").read_text())
local = {p["property"]: p["engine_status"] for p in pdf["properties"]}
# These spellings have PDF controls outside the frozen WebRef inventory.
extensions = {"size", "min-size", "max-size", "box-shadow-inset"}
if extensions & local.keys() or not extensions <= status.keys():
    raise ValueError("Review the PDF extensions against the new catalogs")
local.update(dict.fromkeys(extensions, "implemented (extension)"))
groups = {
    "Motion and timing": "animation transition timeline trigger view-timeline view-transition event-trigger image-animation interpolate-size",
    "Scrolling": "scroll scrollbar overscroll overflow-anchor",
    "Speech and audio": "cue pause rest speak voice",
    "Interactive controls and navigation": "caret cursor pointer resize touch-action user-select nav spatial-navigation interest-delay interactivity window-drag input-security slider-orientation appearance accent-color",
    "Screen and browser controls": "dynamic-range-limit forced-color-adjust overlay text-size-adjust will-change",
    "Placeholder": "background-tbd",
}


def classify(name):
    base = name.removeprefix("-webkit-")
    for reason, families in groups.items():
        if any(base == f or base.startswith(f + "-") for f in families.split()):
            return reason
    return "Candidate"


rows = [(n, classify(n), status[n], local.get(n, "absent")) for n in names]
eligible = [r for r in rows if r[1] == "Candidate"]
counts = Counter(r[3] for r in eligible)
out = Path("documentation")
support = f"""The [PDF catalog](../plans/0.2.6/catalog/mapping.json) lists {counts['implemented']} as implemented,
{counts['partial']} as partial and {counts['unsupported']} as unsupported. The [PDF engine](compatibility-matrix.md#21-box-model)
also implements {counts['implemented (extension)']} names outside that catalog."""
if counts["absent"]:
    support += f" Another {counts['absent']} names have no exact match."
(out / "blinkless-matrix.md").write_text(f"""# Blinkless CSS compatibility matrix

Copied from [Blinkless master at {rev}](https://github.com/chinmay-sawant/blinkless/blob/{rev}/documentation/compatibility-matrix.md).
Source paths and tests refer to Blinkless. See [PDF eligibility](blinkless-pdf.md) for this engine.

## 2.{matrix}
""")
report = f"""# Blinkless properties for static PDFs

**{len(eligible)} of {len(rows)} names ({len(eligible)/len(rows):.1%})** are candidates for static PDF output.
Of those, {sum(r[2] == 'implemented' for r in eligible)} are marked implemented in the [Blinkless matrix](blinkless-matrix.md).
{support}

Count each upstream spelling once, including aliases and shorthands. Include properties
that could change printed layout, ink, SVG, page breaks or document structure.
Keep draft features for review. Exclude browser controls, live interaction,
audio and motion. Assume static templates without native form widgets or scrollbars.
For example, `transform` can rotate a printed label, while `transition-duration`
needs time to pass. Blinkless ignores `page`, but the PDF engine uses it for
[named page breaks](../internal/layout/page_named.go#L7).

This is a scope estimate. An exact name match says nothing about which values
work. A missing name may have an alias. The PDF column records catalog status
without retesting each property. Run `python3 scripts/blinkless-pdf.py` after
updating the module to refresh these tables and the [eligible properties](eligible-matrix.md).

| Excluded from static output | Names |
|---|---:|
"""
for group in groups:
    report += f"| {group} | {sum(r[1] == group for r in rows)} |\n"
report += f"""| **Total excluded** | **{len(rows)-len(eligible)}** |

| Property | PDF scope | Blinkless | PDF catalog |
|---|---|---|---|
"""
report += "".join(f"| `{n}` | {scope} | {up} | {here} |\n" for n, scope, up, here in rows)
(out / "blinkless-pdf.md").write_text(report)

summary = f"""# CSS properties eligible for static PDF rendering

These **{len(eligible)} properties** meet the [PDF eligibility criteria](blinkless-pdf.md).
{support}
The [Blinkless matrix](blinkless-matrix.md) tracks support separately.

| Property | PDF catalog | Blinkless |
|---|---|---|
"""
summary += "".join(f"| `{n}` | {here} | {up} |\n" for n, _, up, here in eligible)
(out / "eligible-matrix.md").write_text(summary)
