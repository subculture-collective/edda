# Crafting projects (#2114, #2115, #2116)

One durable record covers a crafting project: one start, a fixed number of
workdays, one payment and one completion that creates one item. Two procedures
use it: Crafting Nonmagical Items and Brewing Potions of Healing. Source: SRD
5.2.1 pp. 91–94, 99 and 103, with p. 207 for the 8-hour working day. The project
record, the payment point and the bounds under [Edda
adaptations](#edda-adaptations) are not SRD text.

**No supported character build records a Smith's Tools, Woodcarver's Tools or
Herbalism Kit proficiency.** Human Soldier Fighter records Dice Set and Human
Acolyte Cleric records Calligrapher's Supplies, so a character made by either
build cannot start a project. The tests seed the proficiency on an isolated
character.

## Products

| Product | Procedure | Tool and proficiency | Cost | Workdays alone |
| --- | --- | --- | --- | --- |
| Light Hammer | `nonmagical-crafting` | Smith's Tools | 1 GP | 1 |
| Longbow | `nonmagical-crafting` | Woodcarver's Tools | 25 GP | 5 |
| Plate Armor | `nonmagical-crafting` | Smith's Tools | 750 GP | 150 |
| Potion of Healing (basic) | `potion-brewing` | Herbalism Kit | 25 GP | 1 |

Nothing else can be made. A catalogue record or a tool's Craft entry makes no
other item craftable; every other Craft entry belongs to the Craft roster spike
(#2121). A procedure is code in `internal/rules/srd521/crafting_procedures.go`.
It only describes a project for the ledger.

- **Tool.** The crafter must carry the tool, matched by its catalogue identity,
  and every participant must be proficient with it. A helper needs no second
  tool. The proficiency is the `tool` of the character's saved creation record.
- **Nonmagical items.** The required tool is read from the catalogue's printed
  Craft entries. The raw materials cost half the listed price. The time is the
  listed price in GP divided by 10, rounded up to a day, then divided by the
  number of characters working. The GM must record that the raw materials are
  available. One other character can help; more need a GM allowance. A shared
  time that is not a whole day needs a GM day count.
- **Brewing.** The specific clause replaces the general formula: 25 GP, one
  day, no assistant, no availability ruling and no check.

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
  potion actions read it. No other crafted item enables a property, mastery or
  effect.

The tool and every proficiency are checked again at each workday.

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
| `POST /campaigns/{id}/crafting/rulings` | `actor_id`, `product`, `kind`, `value`, optional `disclosed` |
| `POST /campaigns/{id}/crafting/rulings/{ruling}/disclose` | `{}` |
| `DELETE /campaigns/{id}/crafting/rulings/{ruling}` | none; an open ruling only |

| `kind` | `value` | Taken by |
| --- | --- | --- |
| `raw-material-availability` | `true` or `false` | nonmagical crafting; required |
| `day-count` | workdays | nonmagical crafting, when the shared time is not whole |
| `raw-material-amount` | Copper Pieces | nonmagical crafting, when half the price is not whole (no listed product) |
| `extra-assistants` | helpers beyond one | nonmagical crafting |
| `assigned-tool` | a tool variant ID | none yet |
| `workday-without-components` | `true` or `false` | none yet |

A ruling names one character and one product, and records the GM user who made
it. It stays open until a start relies on it; that start attaches it to its
project, and it covers no later project. A start leaves an open ruling it does
not need. The ledger infers no ruling.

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
  `/make N COINS [with H …]` or `/workday P [DAY]` (the current day if left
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
  the same reason no listed product takes an `assigned-tool` ruling.
- A day-count ruling applies to whichever shared time of that product is not
  whole. Adding a second helper still needs its own GM allowance.

## Not supported

Other products and Craft entries, scroll scribing, magic-item crafting, greater
Potions of Healing, selling a crafted item, abandoning or refunding a project,
rulings on a project that has already started, and character creation or
advancement that records these tool proficiencies. Campaign export carries no
project, workday or ruling. Migration `00055` adds three tables and runs at API
startup.
