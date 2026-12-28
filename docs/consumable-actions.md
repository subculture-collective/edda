# Potion of Healing use and administration

A character drinks one of its Potions of Healing, or gives one to a creature within 5
feet, with a Bonus Action (SRD 5.2.1 pp. 99, 204 and 236). This works in and out of a
fight, for any class, and for potions that came with the character or were bought,
brewed or given by the story.

| Potion of Healing | Heals |
|---|---|
| basic | 2d4 + 2 |
| Greater | 4d4 + 4 |
| Superior | 8d4 + 8 |
| Supreme | 10d4 + 20 |

- **Who can be given one.** In a fight, every living creature within 5 feet, foes
  included; the list names which ones they are. Outside a fight, the people the GM or the
  storyteller has said are with you and within 5 feet, and an ally with the ruling
  below. The creature needn't be willing or awake. A creature at 0 Hit Points that
  regains any wakes up.
- **What it costs.** A Bonus Action and the potion. The preview shows the healing and
  how many you have. A character with all its Hit Points can still drink one, which uses
  it up.
- **Where it must be.** At hand: a potion in a Backpack, on an animal or in a vehicle
  has to be taken out first.
- **Is it one?** A [Potion of Poison](item-activation.md#potion-of-poison) passes for a
  Potion of Healing until somebody drinks it or casts Identify on it.

On the web, choose the potion in the character sheet's action menu and pick who drinks
it. In the terminal, use `/drink POTION-ID`, or `/drink POTION-ID TARGET-ID` to give it
to somebody, then `/confirm-drink` or `/cancel-drink`.

Confirming rolls the dice, caps the healing at the Hit Point maximum, uses up one potion
and records the receipt and history in one transaction. The potion is
`properties.srd521_id = "potion-of-healing"` or a magic item record of the family.
Free-form items aren't converted by name.

The revision includes actor, campaign, item properties, timestamp and quantity.
A stale preview, empty inventory, foreign item, unqualified target or unsupported
build cannot consume or heal. The selected item, actor and eligible allies are locked during
confirmation. Reusing the same action ID reads the committed receipt before
revalidating inventory, so a retry after the last item is consumed cannot consume
again. The sheet and inventory refresh after confirmation; transcript receipts
retain individual dice, rolled/applied healing, HP and quantity before/after.

An ally outside a fight can also have the separate trusted `srd521_ally` profile
`potion-healing-ally-v1`; the Cure Wounds profile remains spell-specific.
The shared eligibility validator requires exactly these non-null keys:
`profile`, `actor_id`, `location_id`, `allied`, `willing`, `conscious`, `hidden`,
`conditions`, `max_hp`, `distance_feet`, `line_of_sight`, `cover`. The actor and
adjudicated location must match the current scene; the living NPC must have
positive current HP, a valid maximum and known campaign history. Allied,
willing and conscious must be true, hidden false, conditions ordinary, cover
none, sight true and explicit touch distance at most 5 feet. Missing, extra or
case-alias fields fail closed. The revision includes target HP, timestamp and
facts; confirmation queries these facts again under row locks. Moving both
participants to another scene requires a fresh trusted location/touch ruling.
Model NPC creation rejects the entire reserved namespace; update/dialogue tools
cannot author it. Disposition and narrative prose never provide consent.

A trusted ally can give an Unconscious player one of the player's potions; see
[Dropping to 0 HP](zero-hp.md#help-from-an-ally).

The pinned [SRD 5.2.1](https://media.dndbeyond.com/compendium-images/srd/5.2/SRD_CC_v5.2.1.pdf)
specifies this item's Bonus Action, five-foot administration and healing
(p. 99); p. 236 distinguishes the basic 2d4 + 2 potion from stronger variants.
Bonus Action restrictions are on p. 10 and HP-capped healing on p. 17. These are adapted mechanical fixtures; see
[the source pin and required attribution](srd-5.2.1-conformance.md).

## Verification

`internal/rules/srd521/consumable_test.go` checks ordinary/capped/full-HP healing
and invalid inputs. `internal/handlers/consumable_action_integration_test.go`
checks stale quantity, self targeting, zero inventory, durable replay and an
injected history failure that must roll back both HP and item consumption.
Frontend unit and desktop/phone browser checks cover preview, explicit
confirmation, refreshed inventory and transcript agreement.

`internal/handlers/ally_potion_integration_test.go` adds strict fact/profile and
scene negatives, current-target revalidation at the locking query, inventory
ownership/identity/quantity changes, HP/quantity/receipt/history/clock rollback,
HTTP projection and slot independence. Channel-gated dice hold a real transaction
while a second engine confirms the same ID or contends with a distinct ID for
the last potion. The contender retries after the first commit; only one heal,
cost, history row and receipt commit. Recreated engines replay and reload the
same receipt without rolling. These tests run on disposable PostgreSQL.

The browser journeys at 1440 and 390 pixels use API doubles to check explicit
ally/self selection, costs, lost responses, retry, reload reconciliation,
inventory refresh and transcript receipts. They prove UI behavior separately
from database durability; 390 pixels is a viewport, not a physical phone.
In the terminal, `/drink` takes the ally's ID.

`internal/handlers/healing_potions_integration_test.go` drinks and gives bought potions
of every strength, in a fight and to companions outside one.
