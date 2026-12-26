# Draconic Spells in the isolated Sorcerer fixture

Confirm Draconic Sorcery when [advancing to level 3](../character-advancement.md).
The sheet adds the spells below as you reach each Sorcerer level. They stay
prepared outside the ordinary preparation limit. Casting still requires the
spell's components, slot, targets and any applicable GM rulings.

| Sorcerer level | New grants (#1202) |
| --- | --- |
| 3 | Alter Self, Chromatic Orb, Command, Dragon's Breath |
| 5 | Fear, [Fly](../declared-fall.md#record-height-during-fly-1336) |
| 7 | Arcane Eye, Charm Monster |
| 9 | Legend Lore, [Summon Dragon](summon-dragon.md) |

In the web character menu choose the spell, option, slot if needed and a
target. In the terminal use `/spell` with the entry below, then add the listed
target number to review the selection. Use `/confirm-spell` to commit or
`/cancel-spell` to discard it. If delivery fails, retry the pending confirmation
to recover the original receipt. The private receipt holds Arcane Eye findings.

## Alter Self (#1240–#1242)

Cast on yourself with `/spell alter-self:aquatic slot=2`. Choose exactly one
form. Use a Magic action to change the active form, for example
`/spell alter-self:change-claws`. Changing spends no slot and keeps the
original concentration deadline of up to one hour.

- `aquatic` grants underwater breathing and a Swim Speed equal to your Speed.
  The GM still adjudicates the environment and the duration of any swim.
- `claws`, `fangs`, `horns` and `hooves` change Unarmed Strike damage to a d6
  plus the spellcasting modifier. The attack also uses that modifier.
  Claws slash, fangs and horns pierce, and hooves bludgeon. Grapples and
  shoves gain no damage die.
- `appearance` asks what the caster looks and sounds like each time, including
  `change-appearance`. The storyteller says whether size and basic shape stay
  the same, and is told of the new look while it lasts. The campaign owner can
  also send `actor_id` and a `ruling` to
  `PUT /campaigns/{id}/character/alter-self` under the API prefix.
  Supply a `description` of up to 300 characters and confirm both `same_size`
  and `same_basic_shape`. The description can change perceived height, weight,
  voice, features or species. It grants no statistics or ancestry abilities.

## Arcane Eye (#1247–#1248)

Use `/spell arcane-eye slot=4` on yourself. The invisible, invulnerable sensor
hovers for up to one hour of concentration. It transmits sight in every
direction. It cannot hear. Moving the sensor takes a Bonus Action with
`/spell arcane-eye:move-eye`. Looking through it with
`/spell arcane-eye:perceive` costs no action. Both follow-ups use no slot.

The owner supplies each observation or move through
`PUT /campaigns/{id}/character/arcane-eye` with `actor_id` and a `ruling`.
The ruling applies to the current campaign turn and clock. The confirmed
action consumes it. Supply the following facts.

| Operation | Required facts |
| --- | --- |
| Place | Current `location_id`, `visible` true and `distance_feet` from 0 to 30 |
| Move | The receipt's `cast_id`, a fresh `route_id`, destination `location_id`, `distance_feet` up to 30, `solid_barrier` and `opening_inches`. A solid barrier requires an opening of at least one inch. Movement may be in any direction and has no cumulative range from the caster. |
| Perceive | The receipt's `cast_id`, the sensor's current `location_id` and `distance_feet` of zero |

For a visible finding, include only what the sensor can see in
`visual_observation` and supply `visible` true, `sight_feet` from the sensor,
`light` (`bright`, `dim` or `dark`) and `obscurement` (`none` or `light`).
Darkvision reaches 30 feet. Heavy obscurement prevents disclosure.

## Dragon's Breath (#1303)

Use `/spell dragons-breath:fire slot=3` and choose yourself or a willing
owned character within touch range. Acid, cold, fire, lightning and poison
are available. The caster maintains concentration for up to one minute.
The recipient uses `/spell dragons-breath:repeat` and selects the ruled
15-foot Cone. This takes the recipient's Magic action and no slot. The GM
records the Cone on the recipient using the [area ruling](../spell-cohort.md).
Every creature in it makes a Dexterity save against the caster's DC.
The original type and slot determine damage on each use, 3d6 at level 2
plus 1d6 per higher level, halved on a successful save.

These are isolated SRD 5.2.1 adaptations. See the [pinned source and
attribution](../srd-5.2.1-conformance.md). Production admission is unchanged.
