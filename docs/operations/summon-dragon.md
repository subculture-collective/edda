# Summon Dragon and the Draconic Spirit (#1437–#1443)

A Draconic Sorcerer (through Draconic Spells) or a Wizard casts Summon Dragon
before combat. Before level 18 the caster needs a spell slot of level 5 or
higher and a dragon-engraved object worth at least 500 GP
(`dragon-engraved-object`). The caster keeps the object. All casts require
verbal and somatic components.

## Dragon Companion (#1207, #1208)

Only a Draconic Sorcerer has this feature. At Sorcerer level 18 it can omit the object on every cast.
Once per Long Rest, the caster can also cast at level 5 without a slot.
Choose the duration when starting each cast. The one-minute option leaves
any existing Concentration in place. Neither choice requires Innate Sorcery.

| Example TUI command | Cost | Duration |
| --- | --- | --- |
| `/spell summon-dragon:cold-fire slot=6 1` | Level 6 slot | Concentration, up to one hour |
| `/spell summon-dragon:brief-cold-fire slot=6 1` | Level 6 slot | One minute |
| `/spell summon-dragon:free-cold-fire 1` | Dragon Companion use | Concentration, up to one hour |
| `/spell summon-dragon:free-brief-cold-fire 1` | Dragon Companion use | One minute |

The web spell picker offers the same choices. Each spirit needs its own
unoccupied space. The encounter supports one allied spirit. When spells
overlap, the highest spell level takes priority for the ally and the caster’s
resistance. Ties go to the latest cast, then the greatest cast UUID.

## Cast the spell

The authenticated campaign owner records the space with
`PUT /api/v1/campaigns/{id}/character/summon-dragon`. Send `actor_id` and
a `placement` object with `location_id`, `point_id`, `minimum_corner_feet`
(three scene coordinates), `cube_side_feet=10`, `distance_feet` from 0 to 60,
`visible=true`, `clear_path=true` and `unoccupied=true`. Check the whole
Large footprint. An overlapping spirit blocks the cast. A change of clock
or turn invalidates the ruling.

Choose the caster's resistance and the spirit's breath damage independently
from acid, cold, fire, lightning and poison. Use the web spell action or
`/spell summon-dragon:cold-fire slot=6 1` for cold resistance and fire breath
at level 6. Review the preview and use `/confirm-spell` or `/cancel-spell`.
Both choices last for the cast. Earlier saves without these choices can
expire or be dismissed. Recast to choose the types and command a new spirit.

Confirmation creates a Large Dragon with AC 14 plus the slot level, 50 HP
plus 10 per slot level above 5, and the caster's proficiency bonus. The
spirit resists all five damage types and is immune to Charmed, Frightened
and Poisoned. It has Blindsight out to 30 feet, Darkvision out to 60 feet
and Passive Perception 12. It speaks Draconic and understands the caster's
languages. Its senses grant the caster no additional visibility.

## Rule on the current turn

The spirit joins combat at the caster's location and acts immediately after
the caster on the same initiative. Use the `dragon_turn` details in the
encounter result to identify the current `actor_id`, `spirit_id`,
`encounter_id` and `round`. The campaign owner sends those fields to
`PUT /api/v1/campaigns/{id}/character/dragon-scene` before the command.

- For an attack, include `clear_path=true`, a living foe's `target_id`,
  `rend_feet` from 0 to 10, `complete_cone=true` and a nonempty `cone` array.
  Each member needs an `id` and its distance from the spirit in `feet` from
  0 to 30. Include everyone in the cone, even allies and the caster.
  Each NPC needs a current spell-target ruling for its Dexterity save.
- For a safe retreat, include `clear_path=true` and `safe_retreat_feet` up
  to the spirit's available walking movement. Omit attack fields when
  recording only a retreat. Without a ruled route the spirit stays in place.

## Give a command

Choose **Draconic Spirit** in the web action menu or use
`/dragon-command attack` or `/dragon-command dodge`. Check the targets before
using `/confirm-dragon-command`. Use `/cancel-dragon-command` to discard the
preview. After an uncertain response, repeat the confirmation to recover
the original result.

The caster can give one verbal command per turn without spending an action
or Bonus Action. End the caster's turn to resolve the spirit's turn. An
uncommanded spirit Dodges and follows any ruled safe retreat. An attack
uses half the slot level rounded down in Rends against one foe, followed by
a single Breath Weapon roll. Each creature in the cone makes its own
Dexterity save against the caster's spell save DC. A success halves the
shared 2d6 damage, rounded down.

At zero HP the spirit disappears. The caster keeps the chosen resistance
until the spell ends. The caster can end a concentrating cast without an
action unless Incapacitated. A brief cast expires after 60 seconds. Each
ending removes only that cast’s spirit and resistance.

Adapted from SRD 5.2.1 pp. 70 and 166 under CC BY 4.0. See the
[attribution and adaptation notice](../srd-5.2.1-conformance.md).
