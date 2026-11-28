# Creation trinket (#2093)

A player creating an SRD 5.2.1 character may roll once on the Trinkets table to
gain one Tiny trinket (SRD 5.2.1 PDF pp. 26–27). The trinket is an inventory
item with the row's description. No row has a mechanic, proficiency, light,
sense, magic property, price or weight. The GM's use of the table for rooms and
pockets is not handled.

## The table

[`trinkets.json`](../internal/rules/srd521/trinkets.json) holds rows `01` to
`00` (`00` is a roll of 100), each with a stable ID, its page and its
description. CC-BY-4.0 attribution travels with the file. The loader refuses any
other field, so a row cannot carry a price, weight or effect.
[`verify_srd_trinkets.py`](../scripts/verify_srd_trinkets.py) compares every row
with the pinned PDF; it needs `pdftotext` and does not run in CI. A Go test pins
the file's SHA-256, so a change fails until someone compares it again.

## Two confirmations

Row 47 asks the player what the can sounds like it holds (liquid, sand, spiders
or broken glass), so the die has to exist before the choice. Splitting the roll
from the grant is an Edda adaptation.

1. **Roll.** `GET /api/v1/campaigns/start/trinket` is an inert preview.
   `POST` to the same path with `request_id` and `expected_revision` rolls the
   d100 on the server and saves it. The same request returns the saved die
   without rolling. A request ID reused with another payload or by another user
   is refused. The body accepts no die or row.
2. **Take it.** `POST /api/v1/campaigns/start/world` accepts
   `trinket: {roll_id, expected_revision, choice}`. Creation checks the roll
   before any model request and again, locked, in the creation transaction. That
   transaction adds the item, marks the roll granted to the new campaign with
   its choice, and puts the receipt on the opening history entry. Any failure
   rolls back the whole creation and leaves the roll saved.

A user has at most one roll that no character has taken, enforced by a unique
index (migration `00054`). Declining grants nothing and keeps the die, so
abandoning or declining never gives a reroll. After a grant, the next creation
may roll once. A granted roll stays granted if its campaign is deleted. Nothing
grants a trinket to a campaign that already exists.

Replaying a creation request does not return the first response: it is refused
with `409` and creates nothing, because world creation has no request ID of its
own.

## Where it is offered

The web offers the roll on the confirmation step of Crunch (SRD 5.2.1) setup.
The terminal's setup creates characters without SRD 5.2.1 rules, so its
confirmation screen says the roll is unavailable there. The granted item shows
in both inventories.
