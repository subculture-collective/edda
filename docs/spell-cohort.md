# Isolated spell cohort fixture

Part of the Paladin, Cleric and Druid spell trackers (#2156, #2159, #2157). One explicitly
entitled test Cleric casts these spells: Sacred Flame, Spare the Dying, Aid,
Mass Healing Word, Detect Magic, Detect Evil and Good, Detect Poison and
Disease, Gentle Repose, Locate Object, Magic Weapon, Warding Bond, Guidance,
Mending, Resistance, Cure Wounds, Revivify, Aura of Life, Death Ward, Mass
Cure Wounds and Greater Restoration. It also casts the Circle of the Land
spells: Acid Splash, Blight, Blur, Burning Hands, Cone of Cold, Fire Bolt,
Fireball, Fog Cloud, Ice Storm, Insect Plague, Lesser Restoration, Lightning
Bolt, Misty Step, Ray of Frost, Shocking Grasp, Sleep and Sleet Storm. It is a
test fixture: it grants no production class, level or spell eligibility. The
older level 1 [Cure Wounds fixture](spell-actions.md) is unchanged.

Source: SRD 5.2.1 PDF pp. 104-107, 111, 121-123, 135, 137-138, 145-148,
158-159, 163 and 173, and the Circle spell entries on pp. 107-175, CC-BY-4.0; see [the conformance notes](srd-5.2.1-conformance.md). The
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
`nearest-<kind>` (Locate Object), `charmed` or `hit-point-maximum` (Greater
Restoration), `blinded`, `deafened`, `paralyzed` or `poisoned` (Lesser
Restoration, required), `plant` (Blight), `disperse` (Fog Cloud) and `shake`
(Sleep). `sense`, `end` and `disperse` spend nothing; `shake` spends an
action and no slot.

A preview rolls and writes nothing and discloses no sensed or located fact. A
confirmation commits the slot, time, concentration, effects and history in one
transaction under the usual action receipt. Aid, Mass Healing Word, Mass
Cure Wounds and Sleep take `target_ids`; other casts take `target_id`. An area
spell offers one target, the caster, labelled with what its ruled area holds.

A Ritual spends no slot and advances 606 seconds (the action plus 10 minutes).
Mending advances 60 seconds. Both end current concentration and are confirmed
uninterrupted, like a rest. **Not modelled:** the per-turn Magic action of a
longer casting and its interruption (PDF p. 105), so #906 stays open.

In the two-actor encounter only Sacred Flame (against the other creature),
Mass Healing Word (self), Cure Wounds (self, or the other creature within 5
feet of the encounter's current distance) and the Circle spells below, except
Fog Cloud, can be cast. Effects cast earlier still apply there.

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
| The caster | `srd521_spell_areas` | One ruling per area spell, keyed by spell ID: `profile` (`spell-area-v1`), `location_id`, `hidden`, `distance_feet`, `clear_path`, `size_feet`, `creature_ids`, `half_cover_ids`, `three_quarters_cover_ids` (both subsets of the creatures), `object_ids` |
| Creature | `srd521_spell_defense` | `profile` (`spell-defense-v1`), `armor_class`, `constitution_save_modifier`, `wisdom_save_modifier`, `plant`, `sleeps`, `exhaustion_immune` |
| NPC row for an object | `srd521_object` | `profile` (`object-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `line_of_sight`, `cover`, `armor_class`, `flammable`, `attended` (worn or carried) |
| NPC row for a plant | `srd521_plant` | `profile` (`plant-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `line_of_sight`, `cover`, `magical` |
| NPC row | `srd521_senses` | `profile` (`attacker-senses-v1`), `actor_id`, `location_id`, `blindsight_feet`, `truesight_feet`; added to the senses of its pinned stat block |
| The caster | `srd521_teleport` | `profile` (`teleport-v1`), `location_id`, `hidden`, `distance_feet` (at most 30), `seen`, `occupied`, `foe_distance_feet` (the destination's distance from the encounter's other creature, or `null`) |
| The caster | `srd521_strong_wind` | `profile` (`strong-wind-v1`), `location_id`, `cast_id` (the Fog Cloud it reaches) |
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

## Circle of the Land spells

Edda has no map, so the geometry is a ruling, as it is for Mass Cure Wounds. An
area spell reads the caster's `srd521_spell_areas` entry for that spell. It must
be at the caster's location, not hidden, with a clear path, within the spell's
range (a Cone or Line starts at the caster, so its distance is 0) and exactly
the size the slot gives (Fog Cloud: 20 feet of radius and 20 more for each slot
level above 1). Every creature and object the ruling names must be known and in
the scene; a dead creature is skipped, and a creature that is missing, hidden
or lacks the ruling the spell reads makes the cast unavailable with one generic
reason, so nothing is spared by guesswork and nothing hidden is named. A Cone
or Line can't name the caster. Cover lists give the cover from the area's
origin; it adds to Dexterity saves only.

| Spell | Resolves as |
|---|---|
| Acid Splash, Burning Hands, Fireball, Lightning Bolt, Cone of Cold, Ice Storm | One damage roll for every creature named; each makes its save at the caster's DC. Failure takes it all, success half (rounded down, per damage type), except Acid Splash, which takes nothing. Burning Hands and Fireball set unworn, uncarried flammable objects named burning (`srd521_burning`); the others ignite nothing. A creature Cone of Cold kills is marked `srd521_frozen_statue`; nothing that survives is. Ice Storm's Bludgeoning dice grow with the slot, its Cold dice don't. |
| Blight | One visible creature within 30 feet makes a Constitution save; a Plant (`plant` in its defense) fails without rolling. With `blight:plant` it withers a known nonmagical plant that is not a creature, with no save; a magical plant is not offered. |
| Fire Bolt, Ray of Frost, Shocking Grasp | A spell attack (Wisdom and proficiency) against Armor Class from the creature's defense, pinned stat block or object ruling, plus Shield of Faith and cover. A ranged attack within 5 feet of a foe that can act has Disadvantage in an encounter. Fire Bolt can hit an object: it takes no damage (objects have no Hit Points here) and ignites if flammable and unattended. |
| Blur | The caster's live concentration. In an encounter, every NPC attack roll against the caster has Disadvantage unless the NPC perceives it with Blindsight (within its range, no Total Cover) or Truesight (within range and line of sight), from its pinned stat block or an `srd521_senses` ruling that names it. |
| Misty Step | A Bonus Action to a ruled space that is seen, unoccupied and within 30 feet. Every refusal reads the same. The ruling is spent. In an encounter it sets the distance to the other creature to `foe_distance_feet`, and provokes nothing. |
| Lesser Restoration | A Bonus Action: each instance of the chosen condition on the caster or a character within touch is its own target, and exactly that instance ends. Other instances and conditions stay. |
| Fog Cloud | Concentration up to 1 hour; it records the radius and who is ruled in. A Heavily Obscured area is not yet read by any sight rule, so it is cast outside encounters only. `fog-cloud:disperse` ends it only for a `srd521_strong_wind` ruling that names this cast. |
| Sleep | Encounter only. The chosen creatures save (Wisdom); one that doesn't sleep or is immune to Exhaustion succeeds without rolling. A failure is Incapacitated until the end of its next turn, then it saves again; a second failure makes it Unconscious (and Prone) for the duration. Damage ends it on that creature, as does `sleep:shake` within 5 feet. Only Sleep's own condition instances end. |
| Insect Plague | The appearance save and damage, then a save where each creature ruled inside enters first on a turn or ends its turn, once per turn. |
| Sleet Storm | No appearance save. A creature ruled inside that enters first on a turn or starts its turn there saves (Dexterity) or falls Prone and, if it is the caster, loses Concentration. Named flames are doused. |

Sleep's states are `source-bound` Incapacitated and Unconscious instances
(see [source-bound conditions](source-bound-conditions.md)), so ending Sleep
leaves any other source of either condition.

In an encounter these are saved on the encounter: Insect Plague and Sleet
Storm as its `zone`, Ice Storm's Difficult Terrain as `hail`, Sleep as `sleep`,
Ray of Frost's slow (`slowed_feet`, `slowed_by`) and Shocking Grasp's rider
(`no_opportunity`) on the actor. The caster's saved Concentration owns each
cast: when it ends, so does the zone or Sleep, and an encounter that starts
under a live zone holds it. Membership is the ruling, narrowed to the
encounter's actors, and is read again at each confirmed action. A creature the
ruling now names that it did not name before has entered, and saves once for
that turn however often it is ruled in and out. Creatures ruled inside pay 5
extra feet for each 5 feet they move.

- Ray of Frost takes 10 feet of Speed until the start of the caster's next
  turn, not the target's.
- Shocking Grasp's rider ends at the start of the target's next turn. Edda's
  NPC never makes an Opportunity Attack, so for an NPC target it is saved
  state and a receipt line; the player's own Opportunity Attack honours it.
- Ice Storm's Difficult Terrain ends at the end of the caster's next turn.
- An Incapacitated NPC takes its turn without acting, and a Prone one stands
  up first when it can.

**Not modelled.** No sight rule reads a Heavily or Lightly Obscured area
(Fog Cloud, Sleet Storm, Insect Plague record it), so Fog Cloud can't be cast in
an encounter. Outside encounters no turn order exists, so Ray of Frost's slow,
Shocking Grasp's rider, Ice Storm's terrain, Sleep and every zone's later saves
are not tracked there; Sleep is refused. A ranged spell attack outside an
encounter has no close-combat Disadvantage, since no foe is known. The damage
areas reach creatures, the caster and the caster's own characters, except Ice
Storm, whose two damage types need one damage instance and so reach creatures
only. Blight, Sleep and the attack cantrips target creatures only. A
creature's movement into an area is a ruling change, not a step: Edda has no
coordinates. An attack on an unseen creature is not offered.

## Clients and tests

The web action panel offers a spell option, slot level and targets. The TUI
uses `/spell <spell>[:<option>] [slot=<level>]`, then the same with target
numbers, then `/confirm-spell` or `/cancel-spell`.

Tests: `spell_cohort_test.go`, `life_spells_test.go`, `area_spells_test.go`,
`combat/spell_effects_test.go`, `spell_cohort_integration_test.go`,
`spell_life_integration_test.go`, `circle_spells_integration_test.go`,
`tui/spell_test.go` and `frontend/tests/browser/spell-cohort.spec.ts`.
