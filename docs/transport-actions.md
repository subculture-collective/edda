# Animals, vehicles and ships (#2075, #2078)

A game master (GM) declares owned animals, drawn vehicles and large vehicles.
The player loads and hitches the first two and repairs the third. Source: SRD
5.2.1 pp. 100–101 (Mounts and Vehicles; Large Vehicles), p. 92 (Armor) and
p. 180 (Damage Threshold). The table values are the
[#2074 records](item-source-batches.md#mounts-and-vehicles-2074-pp-100101).

None of these is an encounter participant or a mount. Nothing can be bought:
only a GM declaration brings one into a campaign. A name identifies each
instance, and no two open instances in a campaign share one, ignoring case.

## GM rulings

All routes sit behind the campaign ownership check and apply only to SRD 5.2.1
campaigns.

| Route | Body |
| --- | --- |
| `POST /campaigns/{id}/transport/animals` | `actor_id`, `name`, `row` (one of the eight Mounts and Other Animals rows) |
| `POST /campaigns/{id}/transport/drawn-vehicles` | `actor_id`, `name`, `row` (`carriage`, `cart`, `chariot`, `sled` or `wagon`) |
| `POST /campaigns/{id}/transport/vessels` | `name`, `row` (one of the seven large vehicles), and `actor_id` unless the party owns it |
| `POST /campaigns/{id}/transport/barding` | `actor_id`, `armor` (a Light, Medium or Heavy Armor table variant ID) |
| `POST /campaigns/{id}/transport/vessels/{vessel}/berth` | `berthed`, `abundant` |
| `POST /campaigns/{id}/transport/vessels/{vessel}/damage` | `event_id`, `amount`, `type`, and `ruling` for Poison or Psychic |
| `DELETE /campaigns/{id}/transport/records/{record}` | none |

`row` is a family slug, such as `mule`, or the full variant ID. Withdrawing is
refused while an instance carries, pulls or is hitched.

## Private vessel berth location

In Web GM rulings, open **Vessel berth location** and choose an individually
owned, already-berthed vessel. Select **Check berth binding**, then
**Review berth binding** to see the selected actor's current scene and the
vessel revision. **Confirm berth binding** records your attestation that the
vessel is already berthed in that scene; **Cancel berth binding** sends no
change. The actor's current scene alone is not evidence of where a vessel is.

The signed owner API uses
`/campaigns/{id}/transport/vessels/{vessel}/berth-location`.
`GET` requires the explicit `actor_id` query parameter. An eligible response
contains `vessel_id`, `vessel_name`, `actor_id`, `current_scene_id`,
`vessel_revision` and a nullable `binding`. An ineligible read can return
only `{"binding":null}`; an unrelated actor or vessel is not disclosed.
`PUT` takes the reviewed `actor_id`, `location_id` and `vessel_revision`.
The server checks the same actor, scene, ownership, existing berth and vessel
revision again. An exact replay does not add another binding. Reads and writes
are private and not cached.

The Web form checks again before sending. If confirmation cannot be verified,
it reads current status without retrying the write. A binding seen on readback
does not prove that an unacknowledged request saved it. Review the current
status before trying again.

This is a location record only. It does not dock, undock, board or move a
vessel, record occupancy or crew, or make it ready to sail. The ordinary berth,
damage and repair rules are unchanged.

## Loads and hitches

| Intent | `entry_id` | `intent.load` |
| --- | --- | --- |
| `animal-load` | an owned animal | `items`: the whole pack load |
| `vehicle-hitch` | an owned drawn vehicle | `animals`: the whole team; `items`: the cargo |

Each action replaces the whole arrangement. Naming nothing unloads the animal or
unhitches and empties the vehicle. The preview route takes `items=` and
`animals=` as comma-separated IDs; an empty value names none. The client never
sends a weight.

- A pack load may not exceed the row's table carrying capacity. The value is
  used as written: no Strength, size or Beast of Burden calculation, and no
  overload penalty.
- A team's pull limit is five times the sum of its capacities. The vehicle's own
  weight counts toward it.
- An animal either carries or pulls, in one arrangement.
- A record is loaded whole, on one carrier, and only when unequipped. A loaded
  record cannot be sold until it is unloaded.

Preview writes nothing. Confirmation saves the arrangement with each record's
weight and the totals, and appends the public history, in one transaction. A
change to the instance, an item or the team after the preview makes the request
stale. The same action ID and request returns the saved result.

### Weights

A record has a weight only from one of these:

- the catalogue row it names (`srd521_item`, or a creation build's
  `srd521_id`): weapons, armor, tools, adventuring gear, saddles, Feed and the
  basic Potion of Healing;
- barding, which weighs twice its armor;
- a carried Rowboat, 100 lb.

A weight is the row's unit weight times the record's quantity. A name or
description never supplies one. These have no weight: a row the table prints as
a dash, a container weighed full, a bundle row such as Arrows unless the record
was bought as that bundle, magic items other than the basic potion, and the coin
record.

### Barding

Barding costs four times its armor and weighs twice as much. The ruling gives
the character one barding record with `srd521_barding`. It states no purchase.
It can be loaded, and it cannot be worn, equipped, recorded as a valuable or
sold. No Armor Class, Strength, Stealth, training or don and doff entry applies
to a mount. Shield barding is not supported.

## Ship damage

The damage ruling applies one already resolved damage instance from one attack
or effect. It belongs to the event that declares it, so there is no separate
player activation. `event_id` makes it safe to retry: the same event and body
returns the saved result, and a different body is refused. No attacker is
recorded.

- With a damage threshold, a vessel takes the whole instance when it equals or
  exceeds the threshold, and nothing when it is lower. Instances are never added
  together.
- Without one, it takes every instance.
- Hit Points stop at 0. The source states no consequence there, so nothing
  sinks.
- A vehicle is not an object, so object immunities are not assumed. Poison or
  Psychic damage needs `ruling`: `affects` or `no-effect`.

## Ship repair

`ship-repair` is a [coin action](coin-actions.md). `entry_id` is the vessel,
`quantity` the whole Hit Points, and `intent.coins` the exact coins paid and any
change. The owning character may repair it; any character may repair a party
vessel, and pays from their own holding.

The GM must have said the vessel is berthed. Each Hit Point costs 20 GP and takes
one day. Where the GM marked supplies and skilled labor as abundant, each costs
10 GP and takes half a day. The half day is exact: 15 Hit Points take 7½ days.

One transaction takes the coins, restores the Hit Points, advances campaign time
once by the repair time and appends the history. The paying character's
concentration that ends during that time is removed.

## Player controls

- **Web.** The Character tab lists animals, drawn vehicles and vessels. The
  action menu loads, hitches and repairs.
- **TUI.** Commands act as the current character, or as the one
  [`/as`](tui-characters.md) names. `/mounts` numbers everything. `/load 1 2 3` loads gear 2 and 3 on
  animal 1. `/hitch 1 team 1 2 cargo 3` hitches vehicle 1. Confirm with
  `/confirm-load` or `/cancel-load`. `/repair 1 15 300gp` is confirmed with
  `/confirm-coins`.

## Not supported

Buying any of these, riding, mounting, falling, saddles, encounter use, travel
speed or pace, sailing, crew, passengers, vessel cargo, attacks against a
vessel's Armor Class, and any effect of 0 Hit Points. How a pack load combines
with pulling, team size limits, harness and terrain are not in the source.
Damage and repair do not check where a character is. Only the sale rule guards a
loaded record; if another action equips, uses or changes it, the sheet marks
that load out of date until it is committed again. No clock advance besides the
repair's own is triggered, and no lifestyle period opens or closes. Campaign
export does not carry these records.

This work includes material from the System Reference Document 5.2.1 (“SRD
5.2.1”) by Wizards of the Coast LLC, available at https://www.dndbeyond.com/srd.
The SRD 5.2.1 is licensed under the Creative Commons Attribution 4.0 International
License, available at https://creativecommons.org/licenses/by/4.0/legalcode.
The rules are adapted into Edda's own behavior and wording.
