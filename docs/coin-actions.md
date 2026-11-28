# Coin actions (#2083, #2084, #2086)

A character has one coin holding. Five confirmed actions use it: paying a GM
charge, buying Equipment, selling, choosing a lifestyle, and buying food, drink
or lodging. Source: SRD 5.2.1 p. 89 (Coins, Selling Equipment) and pp. 101–102
(Lifestyle Expenses; Food, Drink, and Lodging).

## The holding

The holding lives on the inventory record that already stores the character's
Gold Pieces, `items.properties.srd521_gold`. That value is the GP count. The
other counts are `srd521_cp`, `srd521_sp`, `srd521_ep` and `srd521_pp` beside
it; an absent one is zero. No other balance exists, every other member of the
record is preserved, and a first write shortens the creation name
`Coin Pouch (29 GP)` to `Coin Pouch`. No creation code changes.

The holding is unavailable when the character has no such record, more than
one, or a count that is not a whole number from 0 to 1,000,000,000.

Amounts are whole Copper Pieces: CP 1, SP 10, EP 50, GP 100, PP 1,000. Fifty
coins weigh one pound, reported as an exact fraction.

## Intents

The client never sends a price. `intent.coins` names exact coins as
`{"paid": {...}, "change": {...}, "received": {...}}`. The preview route takes
the same three parts as `paid=2pp`, `change=5gp` and `received=7gp,5sp`, plus
`quantity` for food and lodging.

| Intent | `entry_id` | Price | Coins named |
| --- | --- | --- | --- |
| `coin-payment` | the open charge | the GM's charge | `paid`, `change` |
| `trade-buy` | a `sells` offer | the listed Equipment cost | `paid`, `change` |
| `trade-sell`, with a target item | a `buys` offer | half the listed cost, or the recorded value | `received` |
| `lifestyle-choose` | a lifestyle | the daily price × the period's day count | `paid`, `change`; none for Wretched |
| `provision-buy`, `quantity` 1–100 | a table row | the row price × quantity, or nothing when marked included | `paid`, `change`; none when included |

Coins handed over minus change must equal the price, and the holding must
contain every coin handed over. No denomination is exchanged.

Preview writes nothing and reads only the actor's own holding. Web and TUI use
`game.PrepareStoredAction` and `engine.ConfirmAction`. One transaction writes
the counts, uses the GM records, records a lifestyle choice or moves an item,
saves the private operands in `srd521_coin_receipts`, and appends the public
history. The same action ID and request returns the saved result.

## GM rulings

All routes sit behind `RequireOwnership` and apply only to SRD 5.2.1
campaigns. See [GM rulings](gm-rulings.md).

| Route | Body |
| --- | --- |
| `POST /campaigns/{id}/economy/charges` | `actor_id`, `price_cp`, `label` (one open charge per character) |
| `POST /campaigns/{id}/economy/offers` | `location_id`, `direction` (`sells` or `buys`, as the other party), `identity` |
| `POST /campaigns/{id}/economy/valuables` | `actor_id`, `item_id`, `class` (`trade-good`, `gem` or `art-object`), `value_cp` |
| `POST /campaigns/{id}/economy/lifestyle-periods` | `unit` (`week` or `month`), `days` (1–366) |
| `POST /campaigns/{id}/economy/inclusion-marks` | `actor_id`, `row` (an `inn-stay-…` or `meal-…` row) |
| `DELETE /campaigns/{id}/economy/records/{record}` | none |

An offer's `identity` is an Equipment variant ID such as
`srd-5.2.1:content/items/longsword/variant/standard`, or `valuable:<record id>`
for a recorded valuable. Each route returns the record, whose `id` is what a
player action or a withdrawal names. Deleting a lifestyle period closes it and
its unused marks. Deleting a valuable also withdraws its offers. A recorded
lifestyle choice cannot be deleted.

Public history never carries a holding, tendered coins, a charge's price or
label, a valuable or its value, or a character's chosen lifestyle.

## Player controls

- **Web.** The Character tab shows the holding, charge, offers and lifestyle
  period. The action menu lists each action. Type the coins, preview, then
  confirm; empty boxes preview the price.
- **TUI.** `/coins` lists the holding and what can be done. Then `/pay`,
  `/lifestyle`, `/provision`, `/buy` or `/sell`, followed by `/confirm-coins`
  or `/cancel-coins`. Write coins as `2pp 5gp change 1sp`.

## Edda adaptations

- An offer and a charge each cover one deal; the confirmed action uses it up.
  There is no stock, haggling or standing shop.
- A bought item is one unit of the listed row, including a row sold as a
  bundle. It is stored with `srd521_item` and an acquisition record naming the
  purchase. No resolver reads that identity, so it enables no property,
  mastery or effect.
- Selling takes one unit. The last unit's record stays in the campaign with no
  owner. An equipped item cannot be sold.
- A starting item saved with `srd521_id` counts as that family's standard
  variant. An item with no SRD identity cannot be sold except as a recorded
  valuable.
- An item whose `srd521_acquisition` names a `crafting_receipt` cannot be sold.
- A lifestyle the holding cannot cover is rejected, and nothing is recorded.
- Inclusion in a lifestyle exists only through a GM mark. While a mark is open
  for a row, the next purchase of that row is the included one and takes
  quantity 1. To charge for it, the GM withdraws the mark.

## Not supported

Magic-item prices (including the Potion of Healing's), services, mount and
vehicle purchases, banking, debt, refunds, coin exchange, carrying capacity and
campaign-time advancement. No clock opens or closes a lifestyle period.
Campaign export lists items by name, quantity and equipped state only, so it
carries no coin counts, GM records or private payment operands.
