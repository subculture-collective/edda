# Coin actions (#2083–#2088)

A character has one coin holding. Eight confirmed actions use it: paying a GM
charge, buying, selling, choosing a lifestyle, buying food, drink or lodging,
[repairing a ship](transport-actions.md#ship-repair),
[starting a crafting project](crafting-actions.md) and
[copying a scroll into a spellbook](item-activation.md#copying-a-scroll-into-a-spellbook).
Source: SRD 5.2.1 p. 77 (Expanding and Replacing a Spellbook), p. 89 (Coins,
Selling Equipment), pp. 101–102 (Lifestyle Expenses; Food, Drink, and Lodging;
Ship Repair) and pp. 205–206 (Magic Item Values by Rarity).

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
| `trade-buy` | a `sells` offer | the listed Equipment cost, or a magic item's GM price | `paid`, `change` |
| `trade-sell`, with a target item | a `buys` offer | half the listed cost, the recorded value, or a magic item's GM price | `received` |
| `ship-repair`, `quantity` 1–500 | a vessel | 20 GP a Hit Point, or 10 GP where labor is abundant | `paid`, `change` |
| `craft-start` | a [crafting product](crafting-actions.md#products) | the procedure's cost | `paid`, `change` |
| `spellbook-copy` | an owned Spell Scroll, or [a book and the spells to write](wizard-and-sorcerer.md#spellbooks-as-items-1767-1770-to-1772) | 50 GP a spell level; 10 GP for a Wizard's own spells | `paid`, `change`; none to use another spellbook |
| `lifestyle-choose` | a lifestyle | the daily price × the period's day count | `paid`, `change`; none for Wretched |
| `provision-buy`, `quantity` 1–100 | a table row | the row price × quantity, or nothing when marked included | `paid`, `change`; none when included |

Coins handed over minus change must equal the price, and the holding must
contain every coin handed over. No denomination is exchanged.

A preview may leave `intent.coins` out. The server then picks coins from the
holding and returns them in the preview's intent: the exact price when the coins
can make it, and otherwise the least change (`Coins.SuggestPayment`). For a sale
it picks the fewest Gold, Silver and Copper Pieces. A confirmation always names
its coins, so send the previewed intent back.

Preview writes nothing and reads only the actor's own holding. Web and TUI use
`game.PrepareStoredAction` and `engine.ConfirmAction`. One transaction writes
the counts, uses the GM records, records a lifestyle choice or moves an item,
saves the private operands in `srd521_coin_receipts`, and appends the public
history. The same action ID and request returns the saved result.

## Prices and shops in the story

The [storyteller](srd-5.2.1-story-turns.md#prices-shops-and-items) opens charges
and offers of its own, marked `story` in their facts and on the character sheet.
They work as the owner's do, with these differences:

- The next story turn withdraws an unpaid charge from the story, unless the
  storyteller asks again. The owner's own charge stays, and the storyteller can't
  ask for a payment while one is open.
- An offer from the story isn't used up by a trade. It stays at its location
  until the storyteller changes what is on offer there.
- The history entry of a paid price names the amount and what it was for, because
  the story has already told both.
- The storyteller can't offer magic items.

## GM rulings

All routes sit behind the campaign ownership check and apply only to SRD 5.2.1
campaigns. See [GM rulings](gm-rulings.md).

| Route | Body |
| --- | --- |
| `POST /campaigns/{id}/economy/charges` | `actor_id` and either `price_cp` plus `label` or a `service` object (one open charge per character) |
| `PUT /campaigns/{id}/economy/settlement` | `location_id` and `class` (village, town or city) |
| `POST /campaigns/{id}/economy/offers` | `location_id`, `direction` (`sells` or `buys`, as the other party), `identity`; for a magic item also `price_cp`, and `base` if it incorporates an item |
| `POST /campaigns/{id}/economy/magic-item-policy` | `{}`; deleting the record turns the policy off |
| `GET /campaigns/{id}/economy/magic-item-guide` | query `identity`, and `base` where needed; writes nothing |
| `POST /campaigns/{id}/economy/valuables` | `actor_id`, `item_id`, `class` (`trade-good`, `gem` or `art-object`), `value_cp` |
| `POST /campaigns/{id}/economy/lifestyle-periods` | `unit` (`week` or `month`), `days` (1–366) |
| `POST /campaigns/{id}/economy/inclusion-marks` | `actor_id`, `row` (an `inn-stay-…` or `meal-…` row) |
| `DELETE /campaigns/{id}/economy/records/{record}` | none |

An offer's `identity` is a catalogue variant ID such as
`srd-5.2.1:content/items/longsword/variant/standard`, or `valuable:<record id>`
for a recorded valuable. Each route returns the record, whose `id` is what a
player action or a withdrawal names. Deleting a lifestyle period closes it and
its unused marks. Deleting a valuable also withdraws its offers. A recorded
lifestyle choice cannot be deleted.

Public history never carries a holding, tendered coins, an owner's charge's price or
label, a valuable or its value, or a character's chosen lifestyle.

## Magic items

Buying and selling magic items is off until the GM turns the campaign policy on.
With it on, each magic-item offer carries the GM's own price in `price_cp`. There
is no default. A magic item sells for exactly that price, never for an automatic
half, and the listed gear cost of a Potion of Healing or Spell Scroll is not used
either. With the policy off, or an offer without a price, the trade is
unavailable and nothing is charged.

An item that incorporates Equipment names it in `base`, such as Plate Armor for
Armor, +1. The base must be one the catalogue record allows. The bought record is
named `Armor, +1 (Plate Armor)` and stores `srd521_item` and `srd521_base`. A
sale needs both to match. It then works like
[any magic item](item-activation.md#magic-items-you-wear-and-hold): the buyer wears
or holds it and attunes to it on the sheet. Items that page doesn't name have no
effect yet.

The guide is for the GM only: the guide route and the response to opening a magic
offer return it. No player sheet, preview, history or TUI command does. It lists
the p. 206 value for the rarity, halved for a consumable, plus the incorporated
item's cost. A Spell Scroll is worth double its scribing cost instead: 30 GP for
a cantrip, 50 GP for level 1. A consumable is a potion, a scroll, or a record
that is used up (`item.consume`). The guide also quotes the p. 205 text
on where magic items are sold. "Often", "usually" and "might" leave that to the
GM, so no location is checked. A seller who wants a service instead of coin is a
GM fact, not a transaction.

The guide gives no number for:

- an Artifact, which is priceless;
- magic ammunition. The source does not say whether it is a consumable, and
  prices ammunition by the bundle. The GM can still offer it at their own price.

The confirmed trade saves the policy record, offer and price in the private
operands. The public history names the item and says the GM set the price,
without the amount.

## Player controls

- **Web.** The Character tab shows the holding, charge, offers and lifestyle
  period. **Pay**, **Buy** and **Sell** there prepare the action with coins that
  fit, and you confirm it in the action menu. The menu also lists each action.
  Leave its coin boxes empty, or type the coins you want to use, and preview again.
- **TUI.** `/coins` lists the holding and what can be done. Then `/pay`,
  `/lifestyle`, `/provision`, `/buy`, `/sell` or `/copy-spell`, followed by
  `/confirm-coins` or `/cancel-coins`. The preview picks coins that fit. To choose them yourself,
  write them after the command as `2pp 5gp change 1sp`.

A mundane ammunition offer buys one source-listed bundle. The preview and
receipt show its piece count, and its inventory stack holds that many usable
pieces. Older purchase rows keep their original bundle unit. Loose pieces
don't sell at the bundle price, and a quiver or case isn't automatically
filled by a purchase.

## Service offers

For a willing hireling the GM opens a charge at the payer’s current location.
For example, three days of skilled work at 5 GP per day cost 15 GP.

```json
{
  "actor_id": "<payer UUID>",
  "service": {
    "location_id": "<scene UUID>",
    "kind": "skilled",
    "proficient": true,
    "units": 3,
    "rate_cp": 500
  }
}
```

The minimum daily rates are 200 CP for skilled work requiring a proficiency
and 20 CP for untrained work. A messenger costs at least 2 CP per mile.
Use whole days or miles. Use `proficient: false` with `untrained` or
`messenger`. The GM can withdraw the agreement through the records route.
The payer uses the GM charge on the character sheet or `/pay 15gp`, then
confirms or cancels. Only confirmation consumes the agreement. Hiring
creates no actor, combat ally or ability check.

For a Revivify quote the GM first records the settlement class. The latest
ruling for that campaign and location applies. Supply `location_id`,
`kind: "spellcasting"`, `caster_id` (a living local NPC), `spell: "revivify"`
and `component_cp` (at least 30000). The town or city quote adds the
diamond’s value once to 300 GP. A village has no level 3 price.
The existing resolver requires a player caster's qualified build and owned
diamond. The offered NPC cannot satisfy that contract. Both clients refuse
the cast before payment. Other spell levels have price calculations only.

### Qualification evidence

The [pinned English SRD](srd-5.2.1-conformance.md) supplies coin values and
weight (p. 89), lifestyle and provision rows (pp. 101–102), hirelings and
spell service rows (p. 102), component examples (pp. 142 and 159), and
rarity values (pp. 205–206).

- `TestIntegrationEconomyComposition` checks the private tender and change
  against each previous balance. The sword costs 2 PP less 5 GP change,
  the Modest week 7 GP, ale 4 CP and one skilled day 4 EP. The original
  2,556 CP becomes 152 CP after four receipts.
- `TestIntegrationEconomyCompositionCreation` uses the isolated Barbarian
  starting-equipment choice and follows its 75 GP pouch through payment.
- The equipment, lifestyle, magic trade and service tests exercise sales,
  exclusions, inclusion marks, independent GM pricing and caster refusal.
  The service test uses the refusal alternative in #2087 and #2088.

## Edda adaptations

- An owner's offer and a charge each cover one deal; the confirmed action uses it
  up. There is no stock or haggling, and the only standing shops are the
  storyteller's.
- A bought item is one unit of the listed row, including a row sold as a
  bundle. It is stored with `srd521_item` and an acquisition record naming the
  purchase. A magic item works as [any other](item-activation.md#magic-items-you-wear-and-hold).
  Magic ammunition is sold in tens. A Ring or Armor of Resistance and Ammunition of
  Slaying roll their type when they are bought.
- Selling takes one unit. The last unit's record stays in the campaign with no
  owner. An equipped item cannot be sold.
- A starting item saved with `srd521_id` counts as that family's standard
  variant. An item with no SRD identity cannot be sold except as a recorded
  valuable.
- An item whose `srd521_acquisition` names a `crafting_receipt` cannot be sold.
- A creation build's saved `potion-of-healing` counts as the basic variant.
- An item loaded on an animal or drawn vehicle cannot be sold until it is
  unloaded.
- A lifestyle the holding cannot cover is rejected, and nothing is recorded.
- Inclusion in a lifestyle exists only through a GM mark. While a mark is open
  for a row, the next purchase of that row is the included one and takes
  quantity 1. To charge for it, the GM withdraws the mark.

## Not supported

Default magic-item prices, scribing, hired spell execution,
mount and vehicle purchases, banking, debt, refunds, coin exchange and character
carrying capacity. Only a ship repair and copying a scroll advance campaign time.
No clock opens or closes a lifestyle period.
Campaign export lists items by name, quantity and equipped state only, so it
carries no coin counts, GM records or private payment operands.
