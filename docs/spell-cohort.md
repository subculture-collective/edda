# Isolated spell cohort fixture

Part of the Paladin and Cleric spell trackers (#2156, #2159). One explicitly
entitled test Cleric casts these spells: Sacred Flame, Spare the Dying, Aid,
Mass Healing Word, Detect Magic, Detect Evil and Good, Detect Poison and
Disease, Gentle Repose, Locate Object, Magic Weapon, Warding Bond, Guidance,
Mending, Resistance, Cure Wounds, Revivify, Aura of Life, Death Ward, Mass
Cure Wounds and Greater Restoration. It is a test fixture: it grants no
production class, level or spell eligibility. The older level 1 [Cure Wounds
fixture](spell-actions.md) is unchanged.

Source: SRD 5.2.1 PDF pp. 104-107, 111, 121-123, 135, 137-138, 145-148,
158-159, 163 and 173, CC-BY-4.0; see [the conformance notes](srd-5.2.1-conformance.md). The
trusted facts, restrictions and turn rules below are Edda adaptations.

## Entitlement

`stats.srd521.casting.spell_cohort` holds `profile`
(`cleric-spell-cohort-isolated-v1`), `isolated_entitlement`, the entitled
`spells` and nine `slots`. No public API writes it. The character's `level`
(1 to 20) is the total level: it sets Proficiency Bonus, Hit Points, the slot
maximums and cantrip scaling. Beside it only `verbal`, `somatic`, `focus` and
`concentration` may be set. A focus covers a Material component with no stated
cost. The fixture has no rest or recovery.

## Casting

The spell entry is the spell ID, or `ID:option`: `ritual` (Detect Magic, Detect
Poison and Disease, Gentle Repose), `sense` (Detect Evil and Good, Detect
Poison and Disease, Locate Object), `end` (Warding Bond), a skill (Guidance), a
damage type except Force and Psychic (Resistance), `specific` or
`nearest-<kind>` (Locate Object), and `charmed` or `hit-point-maximum`
(Greater Restoration). `sense` and `end` spend nothing.

A preview rolls and writes nothing and discloses no sensed or located fact. A
confirmation commits the slot, time, concentration, effects and history in one
transaction under the usual action receipt. Aid, Mass Healing Word and Mass
Cure Wounds take `target_ids`; other casts take `target_id`.

A Ritual spends no slot and advances 606 seconds (the action plus 10 minutes).
Mending advances 60 seconds. Both end current concentration and are confirmed
uninterrupted, like a rest. **Not modelled:** the per-turn Magic action of a
longer casting and its interruption (PDF p. 105), so #906 stays open.

In the two-actor encounter only Sacred Flame (against the other creature),
Mass Healing Word (self) and Cure Wounds (self, or the other creature within 5
feet of the encounter's current distance) can be cast. Effects cast earlier
still apply there.

## Trusted facts

The model can write no `srd521_*` property. Each record needs exactly its
listed fields; a missing, unknown, hidden or foreign-scene record is not used.

| Where | Key | Fields |
|---|---|---|
| Creature or other character | `srd521_spell_target` | `profile` (`spell-target-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `line_of_sight`, `cover`, `willing`; a creature adds `max_hp` and `dexterity_save_modifier` |
| The caster | `srd521_spell_point` | `profile` (`sphere-point-v1`), `location_id`, `hidden`, `distance_feet` (at most 60), `line_of_sight`, `creature_ids` (those within 30 feet of the point) |
| Dead creature or character | `srd521_death` | `profile` (`death-v1`), `died_at` (campaign second), `cause` (`damage`, `massive-damage`, `death-saves`, `instant-death` or `old-age`) |
| Dead creature | `srd521_remains` | `profile` (`remains-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `line_of_sight`, `cover` |
| NPC row | `srd521_sense` | `profile` (`sense-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `direction`, `barrier`, `sense` (`creature-type`, `hallow`, `poison`, `poisonous-creature`, `magical-contagion`), `kind` |
| NPC row for an object | `srd521_locate` | `profile` (`locate-object-v1`), `actor_ids`, `location_id` (the caster's), `kind`, `seen_within_30_feet`, `distance_feet`, `direction`, `moving`, `heading`, `lead_in_path` |
| Item | `srd521_magical: false` | Required for Magic Weapon; an unstated weapon is not offered |
| Item | `srd521_damage` | `profile` (`mending-v1`), `damage` (`break` or `tear`), `count` (1), `dimensions_inches` (three, each at most 12) |
| Item | `srd521_id: platinum-ring`, `value_gp` | At least 50, equipped, on both Warding Bond creatures |
| Item | `srd521_id: diamond`, `value_gp` | At least 300, carried by the caster; Revivify consumes one |
| Item | `srd521_id: diamond-dust`, `value_gp` | At least 100, carried by the caster; Greater Restoration consumes one |

Edda writes `srd521_death` itself when its SRD damage kills a creature or
character, or a character fails its third Death Saving Throw. A death from
anywhere else has no record, so Revivify can't target it. The consumed item is
the least valuable one that qualifies.

Detect Magic keeps its own [`srd521_magic`](../internal/rules/srd521/detect_magic.go)
records. Gentle Repose takes 2 Copper Pieces from the recorded coin holding.

## Restrictions

Aid, Guidance, Resistance, Death Ward and Greater Restoration affect only the
caster and the campaign owner's other characters, and an Aura of Life's allies
are those characters. Spare the Dying and Warding Bond affect only those other
characters. Only characters have the saved state these spells change. Sacred
Flame targets only creatures. Another creature's saving throw modifier is never
shown, and its Hit Points are not shown in a healing receipt.

Revivify needs the caster within touch: a character's `srd521_spell_target`
ruling or a creature's `srd521_remains` ruling, at most 5 feet. The death must
be recorded, not from old age, and at most 60 seconds old, not counting Gentle
Repose. Only creature remains can take Gentle Repose. Nothing restores a
missing body part, and Edda does not model which parts are missing.

Mass Cure Wounds uses the ruled point to decide who can be chosen. A
recipient's own distance, sight and cover from the caster are not checked, but
each one other than the caster still needs a `srd521_spell_target` ruling.

Greater Restoration offers two effects so far: the Charmed condition, ended
from every source through the trusted [condition-ending
adapter](source-bound-conditions.md), or one reduction to a Hit Point maximum.
Ending Exhaustion, Petrified, a curse or an ability score reduction is not
offered. Edda has no Exhaustion or Petrified state yet.

## Lasting effects

- **Aid** is saved as `stats.srd521_aid`, and the saved Hit Point maximum
  includes it. Both campaign clock writers call `db.ExpireAid`, which removes
  only its bonus. A repeat heals only an increase; a weaker one is not offered.
- **Guidance** adds 1d4 to ability checks that use its skill: sheet checks, the
  Athletics fixture, sight Perception and a fall's water-entry check.
- **Resistance** takes 1d4 from the first damage of its type each turn, before
  halving. Outside encounters one turn is one 6-second span of campaign time.
  It applies to player damage (`damagePlayer`).
- **Warding Bond** works while the caster has Hit Points, both are in the same
  location and the target's ruling is within 60 feet. It adds +1 AC and saving
  throws (including Death Saving Throws) and Resistance to all damage. The
  caster takes the same damage, which nothing reduces again. A drop to 0 Hit
  Points, a dismissal or a new bond on either creature ends it.
- **Magic Weapon** is saved on the weapon and adds to the Fighter longsword's
  attack and damage rolls. A recast removes the earlier one.
- **Gentle Repose** is appended to the remains' `srd521_gentle_repose`.
  `srd521.RevivalElapsed` counts revival time without any day twice, and
  Revivify uses it. Edda has no decay or Undead raising. A revived creature
  loses its remains ruling, death record and Gentle Repose.
- **Revivify** leaves the creature at 1 Hit Point. A character's Unconscious
  condition ends and Prone remains.
- **Death Ward** is saved as `stats.srd521_death_ward` for 8 hours. The first
  damage that would drop the character to 0 Hit Points, massive damage
  included, leaves it at 1 and ends the ward; the receipt's `zero_hp` event is
  `death-ward`. `engine.NegateInstantDeath` is the trusted adapter for an
  effect that kills without damage. No Edda effect does that yet.
- **Aura of Life** is the caster's concentration for up to 10 minutes.
  `game.ReadAuraOfLife` reads membership live: the caster, and allies in its
  location whose ruling is within 30 feet without Total Cover. Inside it,
  `damagePlayer` applies Resistance to Necrotic damage, except to Warding Bond's
  shared damage, and `engine.ReduceHitPointMaximum` changes nothing. An ally
  at 0 Hit Points regains 1 where Edda rolls its Death Saving Throw: when its
  encounter turn starts, or on the `death-save` action outside encounters. The
  caster gets no healing from its own aura.
- **Hit Point maximum reductions** are saved in
  `stats.srd521_hp_max_reductions`, and the saved maximum is lowered by them.
  `engine.ReduceHitPointMaximum` is the trusted adapter that adds one; no Edda
  effect calls it yet, and no rest removes one. A reduction to a maximum of 0
  is refused. Greater Restoration removes exactly one chosen reduction without
  restoring current Hit Points.

Resistance and Warding Bond appear on the damage receipt's `resistance` record
(`reduced` and `shared`).

## Clients and tests

The web action panel offers a spell option, slot level and targets. The TUI
uses `/spell <spell>[:<option>] [slot=<level>]`, then the same with target
numbers, then `/confirm-spell` or `/cancel-spell`.

Tests: `spell_cohort_test.go`, `life_spells_test.go`,
`spell_cohort_integration_test.go`, `spell_life_integration_test.go`,
`tui/spell_test.go` and `frontend/tests/browser/spell-cohort.spec.ts`.
