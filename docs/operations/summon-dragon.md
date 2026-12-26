# Summon Dragon (#1437 to #1443)

A Wizard, or a Draconic Sorcerer from level 9, casts Summon Dragon in a fight or outside one.
The stat block, turns and orders of the spirit are in the
[summon notes](../summons.md#summon-dragon-1437-1443).

## Cast the spell

1. Pick the types. Each choice names two of acid, cold, fire, lightning and poison: the damage
   that the caster resists, then the damage of the spirit's breath. `cold-fire` is Resistance to
   cold and a breath of fire.
2. Say where the spirit appears. The preview asks for a free Large space within 60 feet that
   the caster sees. The storyteller answers, or the GM fills in the form. An answer serves one
   casting.
3. Confirm. The spell takes a slot of level 5 or higher and an object engraved with a dragon worth
   at least 500 GP (`dragon-engraved-object`), which the caster keeps.

In the terminal: `/spell summon-dragon:cold-fire slot=6 1`, then `/confirm-spell`. The web's action
list offers the same choices.

## Give an order

The spirit takes the Dodge action until it hears an order, which costs no action. The web's action
list has "Order your Draconic Spirit"; the terminal has `/fight summon-dragon attack` and
`/fight summon-dragon dodge`.

## Dragon Companion (#1207, #1208)

A Draconic Sorcerer has this feature from level 18. It never needs the object. Once per Long Rest
it casts the spell at level 5 without a slot. Any casting can last one minute without
Concentration, which leaves another spell's Concentration alone.

| Example in the terminal | Cost | Duration |
| --- | --- | --- |
| `/spell summon-dragon:cold-fire slot=6 1` | Level 6 slot | Concentration, up to one hour |
| `/spell summon-dragon:brief-cold-fire slot=6 1` | Level 6 slot | One minute |
| `/spell summon-dragon:free-cold-fire 1` | Dragon Companion use | Concentration, up to one hour |
| `/spell summon-dragon:free-brief-cold-fire 1` | Dragon Companion use | One minute |

A spirit that stays for a minute and one that needs Concentration can be there at the same time.
Each gives its caster its own Resistance, for as long as its own casting lasts.

Adapted from SRD 5.2.1 pp. 70 and 166 under CC BY 4.0. See the
[attribution and adaptation notice](../srd-5.2.1-conformance.md).
