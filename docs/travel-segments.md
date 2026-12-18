# One-hour travel segments (#144)

A character can travel one segment of at most one hour along a known
connected route at an explicit Fast, Normal or Slow pace. Confirmation moves
the character and advances the campaign clock once, in the same transaction
as the receipt and the session log. Source: SRD 5.2.1 p. 12 (Travel Pace) and
p. 192 (Travel Pace, Travel Terrain).

## Intent

| Intent | Target | Effect |
| --- | --- | --- |
| `travel-hour`, `entry_id: fast \| normal \| slow` | one offered destination location | Moves the actor, marks the destination visited, advances the clock by the exact travel time and records `srd_travel`. |

The preview lists each connection from the actor's location to a location the
player knows or has visited. Unknown destinations are never listed. Each
target shows distance, terrain, road, maximum pace and travel time, or the
reason it is unavailable. The preview revision binds the pace and the route
facts, so a changed pace, a changed route or an earlier move returns
`ErrActionRefresh` without changing anything. The web API and the TUI share
`game.PrepareStoredAction` and `engine.ConfirmAction`.

## Player controls

The character sheet carries `sheet.travel_paces` when at least one known
connected route has declared facts. It carries no destination and no route
fact: those come from the preview. A client sends a pace and one offered
destination, never a distance or terrain.

- **Web.** The action menu offers one hour of travel at each pace. The preview
  lists every known destination with its facts and, where it applies, the
  reason it is unavailable, also when no destination can be reached. Choose a
  destination, then confirm. The `srd_travel` receipt shows the route, travel
  time, campaign time, travel today, the pace effect and any ended
  concentration, in the action panel and the narrative feed.
- **TUI.** `/travel slow`, `/travel normal` or `/travel fast` lists the
  destinations by number, and `/travel <pace> <number>` previews one.
  `/confirm-travel` commits and retries with the same action ID;
  `/cancel-travel` drops the preview. The commands act for the campaign
  owner's first active character, and the confirmation narrative is the
  receipt.

## Route facts

Route facts live in `location_connections.srd521_route` (migration 00045). No
model tool writes this column. The legacy `travel_time` text is never read as a
distance. Every key is required:

```json
{"profile":"travel-route-v1","distance_feet":15840,"terrain":"forest","good_road":false}
```

The campaign owner declares them as a GM ruling with
`PUT /campaigns/{id}/locations/{from}/routes/{to}` and that object as the body
(see [GM rulings](gm-rulings.md)). The server checks the facts with the same
parser the travel preview uses and refuses what the preview would call
undeclared, unknown or malformed. A route longer than one hour of travel is
still accepted; the preview lists it as unavailable.

- `terrain` is one Travel Terrain entry: `arctic`, `coastal`, `desert`,
  `forest`, `grassland`, `hill`, `mountain`, `swamp`, `underdark` or `urban`.
  `waterborne` needs a vehicle and is unavailable.
- Unknown keys, a missing key, unknown terrain or a distance of zero or less
  make the route unavailable.
- Two connections to the same destination make it ambiguous and unavailable.
- A bidirectional connection uses the same facts in both directions.

## Forest checks (#2414 T07 and T08)

The owner can add one public check to an existing forest route in GM
rulings. The optional `forest_check` field takes one of these values.

- `navigation` uses Wisdom (Survival) against the forest Navigation DC of 15.
- `search-known-trail` uses Wisdom (Perception) against the forest Search DC of 15.
- `track-known-trail` requires a separate owner ruling with an integer
  `tracking_dc` from 1 to 30. It uses Wisdom (Survival). Search supplies no
  default for tracking.

The skill assignments and timing are explicit Edda fixture choices. The
owner declares a public task on a known route. For example, use
`/gm route 1 5280 forest no-road track-known-trail 13` and review it before
`/confirm-gm`. Replacing a route without a check clears its declaration.

The player selects a destination and pace. Confirmation rolls once at
departure, using that pace and the actor's current check modifiers. Both
outcomes complete the segment. The saved result is available for GM
adjudication. It never reveals new destinations, redirects the party or
creates a trail. The check and travel share one transaction and receipt.

## Rules

- One hour covers 4 miles at Fast, 3 at Normal and 2 at Slow. A route longer
  than that at the chosen pace is unavailable; travel time is the distance at
  that rate, rounded up to whole seconds.
- Terrain sets the maximum pace. A good road raises it one step. A Fast pace
  in arctic terrain needs equipment such as skis, which is not modelled, so it
  is unavailable.
- The pace effect is shown in the preview and receipt: Fast gives
  Disadvantage on Wisdom (Perception or Survival) and Dexterity (Stealth)
  checks, Normal on Dexterity (Stealth) checks, and Slow gives Advantage on
  Wisdom (Perception or Survival) checks. Routes without a declared check roll nothing.
- `stats.srd521_travel = {"day": N, "seconds": S}` counts travel on the
  current campaign day. A segment that would pass 8 hours is unavailable,
  because Extended Travel saving throws are not modelled. A malformed record
  makes travel unavailable.
- Travel is unavailable during an active encounter, while the actor has a
  saved Prone condition (#147), or while a declared fall is unresolved.

## Durable effects

Travel advances the clock through the same `campaign_time` write as waits and
rests. Light and concentration keep their absolute `expires_at`. A
concentration effect that has ended by the arrival second is removed and named
in the receipt, as a wait or rest does.

## Not supported

Forced march and Extended Travel, mounts, vehicles, flying or special
movement, slower travelers in a group, getting lost, foraging, weather, food and
water, and random encounters. The legacy `move_player` tool is unchanged.

### Forest foraging (T09, SRD 5.2.1 pp. 89, 99, 178, 192)

The GM may declare `"forest_check":"foraging","forage_rations":2` on an
ordinary known forest route. The terrain provides DC 10, not a yield amount.
The quantity is the GM's explicit authorization of travel-ready Rations, each
weighed from the pinned two-pound equipment row. No other food/water,
malnutrition ledger or arbitrary object weight is inferred.

Preparation uses the actor's actual Strength and trusted size at arrival,
including the existing live Enlarge source. Capacity uses the p.178 creature
table, not animal pack capacity. The qualified Human Fighter/Cleric origin
must have reconciled worn armor and every carried row's canonical weight.
Coins use 50 pieces per pound; stale, multiply assigned or foreign cargo,
unknown item identity/contents or unavailable size fails closed. A verified
cargo assignment is excluded from the actor's load, not otherwise credited
as extra actor capacity. General inventory pickup rules are unchanged.

The server assigns a private declaration id; the operation consumes the
one opportunity on either roll outcome, clearing only the forage fields and
retaining the route. On success it grants precisely the declared quantity
once in the same transaction as route, location, clock and receipt.
Web and terminal select the ordinary Travel action and inspect the declared
DC and yield; the client sends neither a quantity nor a die.
