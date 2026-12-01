# Isolated spell cohort fixture

Part of the Paladin and Cleric spell trackers (#2156, #2159). One explicitly
entitled test Cleric casts these spells: Sacred Flame, Spare the Dying, Aid,
Mass Healing Word, Detect Magic, Detect Evil and Good, Detect Poison and
Disease, Gentle Repose, Locate Object, Magic Weapon, Warding Bond, Guidance,
Mending and Resistance. It is a test fixture: it grants no production class,
level or spell eligibility.

Source: SRD 5.2.1 PDF pp. 104-107, 123, 135, 138, 145-148, 158-159, 163 and
173, CC-BY-4.0; see [the conformance notes](srd-5.2.1-conformance.md). The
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
damage type except Force and Psychic (Resistance), and `specific` or
`nearest-<kind>` (Locate Object). `sense` and `end` spend nothing.

A preview rolls and writes nothing and discloses no sensed or located fact. A
confirmation commits the slot, time, concentration, effects and history in one
transaction under the usual action receipt. Aid and Mass Healing Word take
`target_ids`; other casts take `target_id`.

A Ritual spends no slot and advances 606 seconds (the action plus 10 minutes).
Mending advances 60 seconds. Both end current concentration and are confirmed
uninterrupted, like a rest. **Not modelled:** the per-turn Magic action of a
longer casting and its interruption (PDF p. 105), so #906 stays open.

In the two-actor encounter only Sacred Flame (against the other creature) and
Mass Healing Word (self) can be cast. Effects cast earlier still apply there.

## Trusted facts

The model can write no `srd521_*` property. Each record needs exactly its
listed fields; a missing, unknown, hidden or foreign-scene record is not used.

| Where | Key | Fields |
|---|---|---|
| Creature or other character | `srd521_spell_target` | `profile` (`spell-target-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `line_of_sight`, `cover`, `willing`; a creature adds `max_hp` and `dexterity_save_modifier` |
| Dead creature | `srd521_remains` | `profile` (`remains-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `line_of_sight`, `cover` |
| NPC row | `srd521_sense` | `profile` (`sense-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `direction`, `barrier`, `sense` (`creature-type`, `hallow`, `poison`, `poisonous-creature`, `magical-contagion`), `kind` |
| NPC row for an object | `srd521_locate` | `profile` (`locate-object-v1`), `actor_ids`, `location_id` (the caster's), `kind`, `seen_within_30_feet`, `distance_feet`, `direction`, `moving`, `heading`, `lead_in_path` |
| Item | `srd521_magical: false` | Required for Magic Weapon; an unstated weapon is not offered |
| Item | `srd521_damage` | `profile` (`mending-v1`), `damage` (`break` or `tear`), `count` (1), `dimensions_inches` (three, each at most 12) |
| Item | `srd521_id: platinum-ring`, `value_gp` | At least 50, equipped, on both Warding Bond creatures |

Detect Magic keeps its own [`srd521_magic`](../internal/rules/srd521/detect_magic.go)
records. Gentle Repose takes 2 Copper Pieces from the recorded coin holding.

## Restrictions

Aid, Guidance and Resistance affect only the caster and the campaign owner's
other characters. Spare the Dying and Warding Bond affect only those other
characters. Only characters have the saved state these spells change. Sacred
Flame targets only creatures. Another creature's saving throw modifier is never
shown, and its Hit Points are not shown in Mass Healing Word's receipt.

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
  `srd521.RevivalElapsed` counts revival time without any day twice. Edda has
  no decay, Undead raising or revival spell yet.

Resistance and Warding Bond appear on the damage receipt's `resistance` record
(`reduced` and `shared`).

## Clients and tests

The web action panel offers a spell option, slot level and targets. The TUI
uses `/spell <spell>[:<option>] [slot=<level>]`, then the same with target
numbers, then `/confirm-spell` or `/cancel-spell`.

Tests: `spell_cohort_test.go`, `spell_cohort_integration_test.go`,
`tui/spell_test.go` and `frontend/tests/browser/spell-cohort.spec.ts`.
