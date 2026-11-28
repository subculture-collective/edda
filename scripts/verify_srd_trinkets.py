#!/usr/bin/env python3
"""Compare issue #2093's Trinkets rows with the pinned PDF (pp. 26-27).

Every row's printed number, page and description is read from the two-column
table, and the can's four sounds from row 47's own text. Line-end hyphenation
is undone. Row ids are hand-written here.

With --write the parsed table replaces the committed data.
"""
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
DATA = ROOT / "internal/rules/srd521/trinkets.json"
PIN = "8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87"
HALF_WIDTH = 306
# (page, left edge) of each table column, in reading order.
COLUMNS = ((26, HALF_WIDTH), (27, 0), (27, HALF_WIDTH))
HEADINGS = ("Trinkets", "1d100 Trinket")
ROW = re.compile(r"^\s*(\d\d)\s+(\S.*?)\s*$")
OFFER = ("When you make your character, you can roll once on the Trinkets table to gain a Tiny trinket, "
         "a simple item lightly touched by mystery.")
SOUNDS = "sounds as if it is filled with liquid, sand, spiders, or broken glass (your choice)"


def check(condition, message):
    if not condition:
        sys.exit(f"FAIL: {message}")


def text(pdf, page, x):
    args = ["pdftotext", "-f", str(page), "-l", str(page), "-x", str(x), "-y", "0",
            "-W", str(HALF_WIDTH), "-H", "800", "-layout", str(pdf), "-"]
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout


def join(first, second):
    if re.search(r"[a-z]-$", first) and re.match(r"[a-z]", second):
        return first[:-1] + second
    return f"{first} {second}"


def parse(pdf):
    check(hashlib.sha256(Path(pdf).read_bytes()).hexdigest() == PIN, "the PDF does not match the pinned artifact")
    offer = ""
    for line in text(pdf, 26, 0).splitlines():
        offer = join(offer, line.strip()) if line.strip() else offer
    check(OFFER in offer, "the optional roll sentence changed")
    rows = []
    for page, x in COLUMNS:
        for line in text(pdf, page, x).splitlines():
            stripped = line.strip()
            if not stripped or stripped in HEADINGS or "System Reference Document" in stripped:
                continue
            match = ROW.match(line)
            if match:
                rows.append([match[1], page, match[2]])
            else:
                check(rows, f"unread line before the first row: {stripped!r}")
                rows[-1][2] = join(rows[-1][2], stripped)
    check([r[0] for r in rows] == [f"{n % 100:02d}" for n in range(1, 101)], "the table must hold rows 01 to 00 in order")
    out = []
    for printed, page, description in rows:
        row = {"id": f"srd-5.2.1:content/trinkets/{printed}", "roll": int(printed) or 100, "printed": printed,
               "page": page, "description": re.sub(r"\s+", " ", description)}
        if printed == "47":
            check(row["description"].endswith(SOUNDS), "row 47's choice changed")
            row["choices"] = ["liquid", "sand", "spiders", "broken glass"]
        out.append(row)
    return out


def main():
    check(len(sys.argv) in (2, 3), "usage: verify_srd_trinkets.py /path/to/SRD_CC_v5.2.1.pdf [--write]")
    rows = parse(sys.argv[1])
    if sys.argv[2:] == ["--write"]:
        attribution = json.loads((ROOT / "internal/rules/srd521/coverage.json").read_text())["source"]["attribution"]
        head = {"catalogue_issue": 2093, "source": {"version": "5.2.1", "sha256": PIN, "pages": [26, 27], "license": "CC-BY-4.0",
                "attribution": attribution, "adaptation": "Line breaks and line-end hyphenation removed; row ids added."}}
        body = ",\n".join("    " + json.dumps(row, ensure_ascii=False) for row in rows)
        DATA.write_text(json.dumps(head, ensure_ascii=False, indent=2)[:-2] + ',\n  "rows": [\n' + body + "\n  ]\n}\n")
    data = json.loads(DATA.read_text())
    check(data["source"]["sha256"] == PIN and data["catalogue_issue"] == 2093, "the data's pin or issue changed")
    check(len(data["rows"]) == len(rows), "the data must hold 100 rows")
    for got, want in zip(data["rows"], rows):
        check(got == want, f"row {want['printed']} differs from the printed row:\n{json.dumps(want, ensure_ascii=False)}")
    print("ok: 100 Trinkets rows match pp. 26-27")


if __name__ == "__main__":
    main()
