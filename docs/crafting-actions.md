# Crafting projects (#2114, #2115, #2116, #2117, #2119)

One durable record covers a crafting project: one start, a fixed number of
workdays, one payment and one completion that creates one item. The ledger serves nonmagical crafting, Potion of Healing brewing, magic-item
crafting and scroll scribing. Source: SRD 5.2.1 pp. 91–94, 99 and 103, with p. 207 for the 8-hour working day. The project
record, the payment point and the bounds under [Edda
adaptations](#edda-adaptations) are not SRD text.

**Few characters record a tool proficiency.** A Monk made with [class
choices](class-creation.md) records the one tool it chose, which can be Smith's
Tools or Woodcarver's Tools. The fixed Human Soldier Fighter records Dice Set and
the fixed Human Acolyte Cleric records Calligrapher's Supplies, so that Cleric
can craft Ink as described below. No created character records a Herbalism Kit;
that project is tested with an isolated proficiency.

## Products

| Product | Procedure | Tool and proficiency | Cost | Workdays alone |
| --- | --- | --- | --- | --- |
| Light Hammer | `nonmagical-crafting` | Smith's Tools | 1 GP | 1 |
| Longbow | `nonmagical-crafting` | Woodcarver's Tools | 25 GP | 5 |
| Plate Armor | `nonmagical-crafting` | Smith's Tools | 750 GP | 150 |
| Ink (one bottle) | `nonmagical-crafting` | Calligrapher's Supplies | 5 GP | 1 |
| Potion of Healing (basic) | `potion-brewing` | Herbalism Kit | 25 GP | 1 |
| Armor, +1 (Plate Armor) | `magic-item-crafting` | Smith's Tools | 3500 GP, or 2000 GP plus the crafted base | 50 |
| Potion of Resistance | `magic-item-crafting` | Herbalism Kit or Alchemist's Supplies | 100 GP | 5 |
| Wand of Magic Detection | `magic-item-crafting` | Woodcarver's Tools | 200 GP | 10 |
| Spell Scroll (Sacred Flame) | `scroll-scribing` | Arcana, or Calligrapher's Supplies | 15 GP | 1 |
| Spell Scroll (Sanctuary) | `scroll-scribing` | Arcana, or Calligrapher's Supplies | 25 GP | 1 |
| Spell Scroll (Revivify) | `scroll-scribing` | Arcana, or Calligrapher's Supplies | 150 GP | 5 |
| Spell Scroll (Eldritch Blast) | `eldritch-blast-scribing` | Arcana | 15 GP | 1 |

Nothing else can be made. A catalogue record or a tool's Craft entry makes no
other item craftable; every other Craft entry belongs to the Craft roster spike
(#2121). A procedure is code in `internal/rules/srd521/crafting_procedures.go`.
It only describes a project for the ledger.

- **Tool.** The crafter must carry the tool, matched by its catalogue identity,
  and every participant must be proficient with it. Unpack the tool or
  unload it from cargo before starting or recording work. A helper needs no
  second tool. The proficiency is the `tool` of the character's saved creation record.
- **Nonmagical items.** The required tool is read from the catalogue's printed
  Craft entries. The raw materials cost half the listed price. The time is the
  listed price in GP divided by 10, rounded up to a day, then divided by the
  number of characters working. The GM must record that the raw materials are
  available. One other character can help; more need a GM allowance. A shared
  time that is not a whole day needs a GM day count.
- **Brewing.** The specific clause replaces the general formula: 25 GP, one
  day, no assistant, no availability ruling and no check.

## Craft one bottle of Ink

An admitted Human Acolyte Cleric has Calligrapher's Supplies proficiency.
The name-only background item doesn't satisfy the exact tool requirement.
Buy a catalogue-identified set for **10 GP** through an active local GM sale
offer, then have the GM record that raw materials are available for this
character and Ink. The project itself costs **5 GP** and takes one **eight-hour
workday** when working alone (SRD 5.2.1 pp. 93, 98 and 103).

- **Web:** The campaign owner opens **GM rulings → Ink crafting materials**
  on the character sheet. Review and confirm the private availability ruling.
  It records materials only: it does not verify tool ownership, proficiency,
  or readiness to craft. The crafting action checks eligibility separately.
  Then choose **Start a crafting project → Make Ink**, enter `5gp`, and
  preview and confirm. Choose **Work on Ink** in **Crafting workdays**,
  enter the current campaign day, then preview and confirm.
- **Trusted TUI:** Run `/craft` to find the Ink recipe number, then
  `/make N 5gp` and `/confirm-craft`. Run `/craft` again to find the project,
  then `/workday P` and `/confirm-craft`; the omitted day means the current
  campaign day. Before confirmation, `/cancel-craft` discards the preview.

The material ruling covers one project. One completed project produces one
owned catalogue Ink bottle; replay does not debit or create another.
This doesn't enable other Calligrapher's Supplies recipes.

## Scribe an Eldritch Blast scroll

Start as an admitted level-1 Human Soldier Warlock. Choose **Arcana**
proficiency and **Eldritch Blast** during creation, and confirm your starting
equipment. The project uses your own known cantrip; being on the Warlock spell
list isn't enough. It takes **15 GP** from your actual coin holding at the
start and **one eight-hour workday on the current campaign day**. Work alone.
Eldritch Blast has Verbal and Somatic components but no Material component;
this project requires no tool, helper, or separate component.

- **Web:** In the character's action menu, choose **Start a crafting project
  → Spell Scroll (Eldritch Blast)**. Enter `15gp` as the paid coins, preview,
  then confirm. In **Crafting workdays**, select **Work on Spell Scroll
  (Eldritch Blast)**, enter the current campaign day, and preview and confirm
  the eight-hour workday.
- **Trusted TUI:** Run `/craft` to get the recipe number, then `/make N 15gp`.
  Review and use `/confirm-craft` or `/cancel-craft`. Run `/craft` again to
  get the project number, then `/workday P DAY` using the current campaign
  day. Review before confirming. `N` and `P` are the numbers shown in
  `/craft`. If delivery is uncertain and that action is still pending,
  `/confirm-craft` retries the same action instead of starting a new one.

Completion creates one cantrip scroll and records the scribe's class, level,
spell save DC, and spell attack bonus. A Warlock can
[cast from it](item-activation.md#casting-from-a-spell-scroll). Scribing spends
no spell slot, doesn't advance the campaign clock, and does not support other
cantrips or scroll levels.

## Scribe a Cleric scroll

A single-class Cleric can scribe Sacred Flame, Sanctuary or Revivify, each at
the spell's own level (SRD 5.2.1 p. 103). An admitted Human Acolyte can scribe
Sacred Flame once it owns Calligrapher's Supplies; [the Ink
section](#craft-one-bottle-of-ink) says how to buy a set. Sanctuary and Revivify
need the entitled test Cleric. The product is the Spell Scroll variant followed by
`/spell/` and the spell, such as
`srd-5.2.1:content/items/spell-scroll/variant/level-1/spell/sanctuary`.

On every workday, the Cleric must:

- have the spell prepared as a Cleric spell. Sacred Flame must be one of its own
  Cleric cantrips; a cantrip from a feat doesn't count;
- be proficient in Arcana, which needs no tool, or be proficient with
  Calligrapher's Supplies and carry them;
- have the spell's Material component at hand, neither packed nor loaded on a
  carrier.

| Spell | Component | On completion |
| --- | --- | --- |
| Sacred Flame | none | |
| Sanctuary | `mirror-shard`, a shard of glass from a mirror | kept |
| Revivify | `diamond` worth 300 GP or more | the least valuable one that qualifies is used up |

A Component Pouch or a Spellcasting Focus never stands in for a component. The
last workday always needs the component. An earlier day without it needs a
`workday-without-components` ruling.

- **Workdays.** Record each one on the current campaign day, because the sheet
  can't prove what was prepared earlier. They need not be consecutive. A day on
  which the spell isn't prepared can't be recorded, and the days already recorded
  stay.
- **No other cost.** Scribing takes no assistant and needs no raw-material
  ruling. It uses no spell slot, check, ink or parchment.
- **The scroll.** Completion creates one Spell Scroll of the spell's level. It
  saves the scribe's class, level, spell save DC and spell attack bonus in
  `srd521_scroll_scribe`. Nothing changes them later, even when the scribe levels
  up. [Reading a scribed scroll](item-activation.md#scribed-spell-scrolls) uses
  them.

The web app and the TUI use the same steps as for Eldritch Blast: **Start a
crafting project → Spell Scroll (Sacred Flame)**, or `/craft`, `/make N 15gp` and
`/workday P`.

Other spells, spell levels, classes and multiclass scribes are refused, and the
refusal names the scribing coverage spike (#2122). The ten rows of the Spell
Scroll Costs table are recorded, and the GM's [guide
value](coin-actions.md) for a Spell Scroll reads them.

## The project

A start saves the procedure, the product, the participants, the day count, the
cost and the tool. They never change afterwards.

- **Payment.** The cost is paid once, in the transaction that starts the
  project, through the [coin payment](coin-actions.md) every coin action uses.
  If the coins cannot cover it, no project opens. There is no refund,
  abandonment, partial product, progress percentage, check or failure.
- **Workday.** The player names a campaign day and 8 hours. Every participant
  records 8 hours on that day. The days need not be consecutive. The campaign
  clock is read, never advanced.
- **Completion.** The last required workday creates one item, unequipped and
  unused, with the catalogue identity in `srd521_item` and
  `srd521_acquisition.crafting_receipt`. The sale rule refuses such an item.
  The brewed potion also gets `srd521_id: potion-of-healing`, so the existing
  potion actions read it. Crafting Ink creates only the ordinary item identity, with no extra mastery,
  spell or special effect.

The tool and every proficiency are checked again at each workday.

**Magic items (SRD 5.2.1 pp. 206–207):** Every participant needs actual projected
Arcana proficiency and the required category-tool proficiency. The crafter
carries the tool. The GM availability ruling is required. The assistant count
and non-whole shared days use the same explicit rulings as nonmagical crafting.
The Wand's crafter needs Detect Magic prepared through the actual Cleric
preparation owner on every workday. Record Wand workdays on the current campaign day only; the sheet cannot prove earlier preparation. This conservative Edda bound does not affect nonspell products. Potion of Resistance halves the Uncommon
time and cost; Armor +1 consumes the full Rare cost. The armor start preview
names both prices. Exact tender netting 3500 GP pays for the Plate Armor;
tender netting 2000 GP instead consumes exactly one unambiguous owned,
unequipped Plate Armor created by the nonmagical crafting ledger. The latter
records the exact incorporated item ID in the private coin receipt. A name
or a purchased ordinary armor does not establish crafted provenance. If more than one
eligible crafted armor is present, incorporation is refused. The completion
stores the magic catalogue identity, rarity, and base identity (for Plate
Armor); no activation, attunement, charge or other effect is conferred.

## Intents

Web and TUI use `game.PrepareStoredAction` and `engine.ConfirmAction`. Preview
writes nothing. The same action ID and request returns the saved result.

| Intent | `entry_id` | `craft` | Coins |
| --- | --- | --- | --- |
| `craft-start` (a coin action) | the product's catalogue variant ID | `assistants`, character IDs | `paid`, `change` |
| `craft-workday` | the project ID | `day`, `hours` (8) | none |

The preview route takes `assistants`, `day` and `hours` as query parameters.
Only the character who started a project records its workdays. One transaction
writes the workday rows, the item when the project completes, the project and
the public history.

## GM rulings

All routes sit behind the campaign ownership check and apply only to SRD 5.2.1
campaigns. The campaign owner is the GM.

| Route | Body |
| --- | --- |
| `GET /campaigns/{id}/crafting/rulings` | none; every ruling that is not withdrawn, disclosed or not |
| `POST /campaigns/{id}/crafting/rulings` | `actor_id`, `product`, `kind`, `value`, optional `disclosed`; for a rolled magic-item check omit `value`, use `roll: true` and a stable `action_id` UUID |
| `POST /campaigns/{id}/crafting/rulings/{ruling}/disclose` | `{}` |
| `DELETE /campaigns/{id}/crafting/rulings/{ruling}` | none; an open ruling only |

| `kind` | `value` | Taken by |
| --- | --- | --- |
| `raw-material-availability` | `true` or `false` | nonmagical and magic-item crafting; required |
| `day-count` | workdays | nonmagical crafting, when the shared time is not whole |
| `raw-material-amount` | Copper Pieces | nonmagical crafting, when half the price is not whole (no listed product) |
| `extra-assistants` | helpers beyond one | nonmagical crafting |
| `assigned-tool` | a tool variant ID | scroll scribing. Calligrapher's Supplies means the scribe need not carry them; it must still be proficient |
| `workday-without-components` | `true` or `false` | scroll scribing. It covers every workday of the project except the last |

A ruling names one character and one product, and records the GM user who made
it. It stays open until a start relies on it; that start attaches it to its
project, and it covers no later project. A start leaves an open ruling it does
not need. The ledger infers no ruling. A `workday-without-components` ruling can
also be recorded after the start: the first workday that needs it attaches it.

From the trusted TUI, the campaign owner can run
`/as NAME /gm ink-material status` to check the exact character's private Ink
material ruling, or `/as NAME /gm ink-material review` to review a new positive
ruling. Use `/confirm-gm` or `/cancel-gm`. This does not replace an open ruling,
verify tool possession or proficiency, start a project, or spend coins. If
delivery is uncertain, check the saved status rather than retrying the write.
This command does not author rulings for other recipes.

Until a ruling is disclosed, the public history says only that a crafting ruling
was recorded. A day count set by an undisclosed ruling is also left out of the
player's preview, sheet and `/craft` list until the project completes. Disclosing
adds the ruling's value to the history and never changes the ruling. The price
is always shown to the paying player.

Public history names the character, the product, the day worked and whether the
item was created. It never carries inventory, coins, the cost, the day count or
an undisclosed ruling. The descriptor, rulings and coins of a start are saved
apart, in `srd521_coin_receipts`.

## Player controls

- **Web.** The Character tab shows a Crafting section when the character has a
  project, or a crafting tool or tool proficiency. The action menu starts a
  project and records a workday.
- **TUI.** `/craft` lists products, helpers and open projects by number. Then
  `/make N [COINS] [with H …]` or `/workday P [DAY]` (the current day if left
  out), followed by `/confirm-craft` or `/cancel-craft`. `/as` works with all
  three.

## Edda adaptations

- The project record and its single payment at the start.
- A participant records at most one 8-hour workday per campaign day, across all
  projects.
- A workday cannot fall before the project's start day, so a new project cannot
  be filled from days that passed before it existed.
- Crafting is unavailable during an encounter, and every participant must be an
  active, conscious character. Participants need not share a location.
- No Shield project exists. No Craft entry lists the Shield, and a GM tool
  assignment would make a fourth product, which this slice does not qualify. For
  the same reason no product with a Craft entry takes an `assigned-tool` ruling.
- The source names only proficiency for scribing. Edda also asks a scribe without
  Arcana to carry Calligrapher's Supplies, and any scribe to have the component at
  hand on every workday, unless the GM rules otherwise.
- A day-count ruling applies to whichever shared time of that product is not
  whole. Adding a second helper still needs its own GM allowance.

## Not supported

Other products and Craft entries, scribing other spells, other magic-item
crafting, brewing the stronger Potions of Healing, selling a crafted item, abandoning or
refunding a project, rulings on a project that has already started (except
`workday-without-components`), and character creation or
advancement that records these tool proficiencies. Campaign export carries no
project, workday or ruling. Migration `00055` adds three tables and runs at API
startup.


### GM magic-item raw-material check (SRD p.207)

The existing authenticated GM settlement endpoint
(`PUT /campaigns/{id}/economy/settlement`, body `location_id`, `class`) records
the settlement class for a real campaign location. A rolled material check on
`POST /campaigns/{id}/crafting/rulings` takes the craft product, active crafter,
kind `raw-material-availability`, `roll: true`, and a fresh UUID `action_id`.
No client percentile, location, day or availability value is accepted. The
server reads the crafter's current location and authoritative campaign day in
the GM ruling transaction. City rolls 1–75 succeed, town/village rolls 1–25
succeed; an unknown settlement cannot roll.

The saved percentile and private receipt belong only to the GM. Other clients
receive the existing shared ability to start the project (or unavailable
reason), never the roll, hidden settlement facts, or undisclosed ruling.
An ordinary direct boolean ruling remains available without dice, including
where no settlement is known. The GM can explicitly withdraw an unused
ruling and record a direct decision to replace it. A failed check cannot be
rerolled until 7 campaign days have elapsed for that crafter/product, even if
withdrawn. A successful unused check cannot be rerolled to replace it.
Retrying the same action UUID returns the saved immutable percentile receipt;
conflicting terms are rejected. A successful ruling attaches only to the
matching next project. No percentage or retry delay applies to ordinary
crafting, brewing Potion of Healing, or Spell Scrolls.
