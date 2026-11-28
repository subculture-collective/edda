#!/usr/bin/env python3
"""Compare issue #2074's mount, tack, drawn-vehicle and large-vehicle records
with the pinned PDF (pp. 100-101).

Every row, weight, carrying capacity, vehicle statistic and price is read from
the printed tables, and the two passenger prices, the Rowboat's carried weight
and the saddle's contents from their sentences. Family slugs, saddle part keys,
stat-block source keys and mechanic keys are hand-written here.
"""
from fractions import Fraction
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
DATA = ROOT / "internal/rules/srd521/testdata/mounts-vehicles.json"
PIN = "8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87"
HALF_WIDTH = 306

MOUNT_ROW = re.compile(r"^(?P<name>[A-Z][A-Za-z, ]+?)\s{2,}(?P<capacity>[\d,]+) lb\.\s+(?P<cost>[\d,]+) (?P<coin>CP|SP|GP)$")
TACK_ROW = re.compile(r"^(?P<name>[A-Z][A-Za-z ]+?)\s{2,}(?P<weight>—|[\d,]+ lb\.)\s+(?P<cost>[\d,]+) (?P<coin>CP|SP|GP)$")
SHIP_ROW = re.compile(
    r"^(?P<name>[A-Z][A-Za-z ]+?)\s{2,}(?P<speed>[\d½]+) mph\s+(?P<crew>\d+)\s+(?P<passengers>\d+|—)\s+(?P<cargo>[\d/]+|—)"
    r"\s+(?P<ac>\d+)\s+(?P<hp>\d+)\s+(?P<threshold>\d+|—)\s+(?P<cost>[\d,]+) (?P<coin>GP)$")
ANIMALS = {"Camel": "camel", "Elephant": "elephant", "Horse, Draft": "draft-horse", "Horse, Riding": "riding-horse",
           "Mastiff": "mastiff", "Mule": "mule", "Pony": "pony", "Warhorse": "warhorse"}
DRAWN = ("Carriage", "Cart", "Chariot", "Sled", "Wagon")
SADDLE_SENTENCE = "A saddle comes with a bit, a bridle, reins, and any other equipment needed to use the saddle."
SADDLE_PARTS = ["bit", "bridle", "reins", "other-equipment-needed-to-use-the-saddle"]
SADDLE_KEYS = {"Exotic": ["saddle.exotic-mount-requirement"], "Military": ["saddle.military-remain-mounted-benefit"], "Riding": []}
SADDLE_BENEFITS = ("A Military Saddle gives Advantage on any ability check you make to remain mounted.",
                   "An Exotic Saddle is required for riding an aquatic or a flying mount.")


def check(condition, message):
    if not condition:
        sys.exit(f"FAIL: {message}")


def text(pdf, page, x=0, width=2 * HALF_WIDTH):
    args = ["pdftotext", "-f", str(page), "-l", str(page), "-x", str(x), "-y", "0", "-W", str(width), "-H", "800", "-layout", str(pdf), "-"]
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout


def prose(*columns):
    """Column text as running prose, with line-end hyphenation undone."""
    joined = "\n".join(line.strip() for column in columns for line in column.splitlines() if line.strip())
    return re.sub(r"(?<=[a-z])-\n(?=[a-z])", "", joined).replace("\n", " ")


def section(column, start, end):
    lines = [line.strip() for line in column.splitlines() if line.strip()]
    return lines[lines.index(start) + 1:lines.index(end) if end else len(lines)]


def number(value):
    return int(value.replace(",", ""))


def quantity(value, unit):
    if value is None:
        return {"listed": False, "numerator": 0, "denominator": 1, "unit": unit}
    value = Fraction(value)
    return {"listed": True, "numerator": value.numerator, "denominator": value.denominator, "unit": unit}


def cell(value, unit):
    if value == "—":
        return quantity(None, unit)
    if value.endswith("½"):
        return quantity(Fraction(int(value[:-1] or 0)) + Fraction(1, 2), unit)
    return quantity(Fraction(value.replace(",", "")), unit)


def slugify(name):
    return re.sub(r"[^a-z0-9]+", "-", name.lower()).strip("-")


def family(category, listing, name, page, variants):
    slug = slugify(name)
    ident = f"srd-5.2.1:content/items/{slug}"
    out = []
    for variant_slug, variant_name, cost, coin, keys, payload in variants:
        out.append({
            "id": f"{ident}/variant/{variant_slug}", "name": variant_name, "rarity": "none",
            "attunement": {"mode": "none", "restrictions": []},
            "charges": {"mode": "none", "maximum": 0, "per_use": 0, "recharge": "none"},
            "equip": {"mode": "none", "restrictions": []}, "use": {"mode": "none", "restrictions": []},
            "cost": {"kind": "listed", "amount": cost, "currency": coin.lower(), "source_pages": [page, page]},
            "required_mechanic_keys": keys, "details": payload})
    return {"id": ident, "name": name, "kind": "mundane", "category": category, "base": {"options": [], "excluded": []},
            "presentations": [{"id": f"srd-5.2.1:content/{listing}/{slug}", "pages": [page, page]}], "variants": out}


def mounts(right):
    rows = []
    for line in section(right, "Mounts and Other Animals", "Tack, Harness, and Drawn Vehicles"):
        match = MOUNT_ROW.match(line)
        if line.startswith("Item"):
            continue
        check(match, f"unread mount row {line!r}")
        rows.append(match)
    check([r["name"] for r in rows] == list(ANIMALS), "the mount table rows changed")
    keys = ["animal.table-carrying-capacity", "vehicle.drawn-pull", "barding.armor-derivation"]
    return [family("mount", "mounts-and-other-animals", r["name"], 100, [(
        "standard", r["name"], number(r["cost"]), r["coin"], keys,
        {"mount": {"carrying_capacity": cell(r["capacity"], "pound"),
                   "stat_block_source_key": f"srd-5.2.1:content/animals/{ANIMALS[r['name']]}", "source_pages": [100, 100]}})]) for r in rows]


def tack(right):
    families, saddles = [], []
    for line in section(right, "Tack, Harness, and Drawn Vehicles", "Large Vehicles"):
        if line.startswith("Item") or line == "Saddle":
            continue
        match = TACK_ROW.match(line)
        check(match, f"unread tack row {line!r}")
        name = match["name"]
        weight = cell(match["weight"].removesuffix(" lb."), "pound")
        if name in SADDLE_KEYS:
            saddles.append((slugify(name), f"Saddle, {name}", number(match["cost"]), match["coin"], SADDLE_KEYS[name],
                            {"tack": {"weight": weight, "includes": SADDLE_PARTS, "source_pages": [100, 100]}}))
            if name == "Riding":
                families.append(family("tack-harness-drawn-vehicle", "tack-harness-and-drawn-vehicles", "Saddle", 100, saddles))
            continue
        families.append(family("tack-harness-drawn-vehicle", "tack-harness-and-drawn-vehicles", name, 100, [(
            "standard", name, number(match["cost"]), match["coin"], ["vehicle.drawn-pull"] if name in DRAWN else [],
            {"tack": {"weight": weight, "includes": [], "source_pages": [100, 100]}})]))
    check(len(families) == 8 and len(saddles) == 3, "the tack table must hold 8 families and 3 saddles")
    return families


def vehicles(page, carried):
    rows = []
    for line in page.splitlines():
        match = SHIP_ROW.match(line.strip())
        if match:
            rows.append(match)
    check(len(rows) == 7, "the large-vehicle table must hold 7 rows")
    families = []
    for r in rows:
        carry = carried if r["name"] == "Rowboat" else None
        payload = {"speed": cell(r["speed"], "mile-per-hour"), "crew": cell(r["crew"], "crew-member"),
                   "passengers": cell(r["passengers"], "passenger"), "cargo": cell(r["cargo"], "ton"),
                   "armor_class": int(r["ac"]), "hit_points": int(r["hp"]), "damage_threshold": cell(r["threshold"], "damage"),
                   "carried_weight": quantity(carry, "pound"), "source_pages": [100, 101] if carry else [101, 101]}
        keys = ["vessel.speed", "vessel.crew"]
        keys += [key for column, key in (("passengers", "vessel.passengers"), ("cargo", "vessel.cargo"), ("damage_threshold", "vessel.damage-threshold")) if payload[column]["listed"]]
        families.append(family("large-vehicle", "airborne-and-waterborne-vehicles", r["name"], 101, [(
            "standard", r["name"], number(r["cost"]), r["coin"], keys + ["vessel.ship-repair"], {"large_vehicle": payload})]))
    return families


def build(pdf):
    check(hashlib.sha256(Path(pdf).read_bytes()).hexdigest() == PIN, "the PDF does not match the pinned artifact")
    right = text(pdf, 100, HALF_WIDTH, HALF_WIDTH)
    left_101 = text(pdf, 101, 0, HALF_WIDTH)
    sentences = prose(text(pdf, 100, 0, HALF_WIDTH), right)
    rowboat = re.search(r"A Rowboat can be carried and weighs (\d+) pounds\.", sentences)
    check(rowboat, "the Rowboat's carried weight sentence changed")
    for sentence in (SADDLE_SENTENCE, *SADDLE_BENEFITS):
        check(sentence in sentences, f"saddle sentence changed: {sentence}")
    fares = prose(left_101)
    hammock = re.search(r"A passenger usually pays (\d+) (CP|SP|GP) per day for a hammock, but prices can vary from ship to ship\.", fares)
    cabin = re.search(r"A small private cabin usually costs (\d+) (CP|SP|GP) per day\.", fares)
    check(hammock and cabin, "the passenger price sentences changed")
    notes = [{"id": f"srd-5.2.1:content/large-vehicle-notes/passenger-{kind}", "accommodation": kind, "usual_amount": int(m[1]),
              "currency": m[2].lower(), "per": "day", "qualifier": "usual-and-variable", "source_pages": [101, 101]}
             for kind, m in (("hammock", hammock), ("small-private-cabin", cabin))]
    families = mounts(right) + tack(right) + vehicles(text(pdf, 101), int(rowboat[1]))
    return families, notes


def main():
    check(len(sys.argv) == 2, "usage: verify_srd_mounts_vehicles.py /path/to/SRD_CC_v5.2.1.pdf")
    families, notes = build(sys.argv[1])
    data = json.loads(DATA.read_text())
    check(data["source"]["sha256"] == PIN and data["catalogue_issue"] == 2074, "the data's pin or issue changed")
    check([f["name"] for f in data["families"]] == [f["name"] for f in families], "family names or order differ")
    for got, want in zip(data["families"], families):
        check(got == want, f"{want['name']} differs from the printed row:\n{json.dumps(want)}")
    check(data["passenger_fare_notes"] == notes, "passenger price notes differ")
    print("ok: 8 mount rows, 10 tack and vehicle rows in 8 families, 7 large vehicles and 2 passenger notes match pp. 100-101")


if __name__ == "__main__":
    main()
