# Exhaustion (#2063, #2064)

SRD 5.2.1 Rules Glossary PDF pp. 180–181 and 185; adapted, see
[srd-5.2.1-conformance.md](srd-5.2.1-conformance.md).

## The ledger

A character's Exhaustion is saved under `stats.srd521_exhaustion` as a list of
levels, oldest first (`srd521.Exhaustion`). Each level records the ID of the
gain that gave it, its trusted `srd-5.2.1:` source, and `non_removable` when its
source keeps it until a fact of its own is met. A character without the key has
level 0, so stored characters load unchanged. The strict decoder refuses an
unknown field, a level without an ID or trusted source, a repeated ID and a
seventh level.

- `engine.GainExhaustion` adds one level inside the caller's transaction. A
  gain whose ID is already held is a replay and changes nothing. A dead
  character gets no level. No supported character is immune.
- Level 6 kills the character in the same transaction: 0 Hit Points, dead in
  `srd521_death_saves`, and a death record with cause `exhaustion`. The ledger
  keeps level 6.
- `engine.ReduceExhaustion` removes one removable level: the most recently
  gained one (an Edda ordering). At level 0, or with only non-removable levels,
  nothing changes. `srd521.RemoveExhaustionSource` removes every level of one
  source.

No production source gives Exhaustion yet; tests call the adapter.

## What removes a level

| Trigger | Where |
|---|---|
| A completed Long Rest | the rest's confirmation, after Temporary Hit Points end |
| A completed Short Rest, or a stopped Long Rest, for a Ranger with Tireless (#1001) | the same place |
| Greater Restoration, choice `exhaustion` (#623) | the spell cohort |
| Revivify on a character that died with levels | the spell cohort; a ledger with only non-removable levels refuses the cast |

The rest receipt reports the change in `exhaustion`, and the narrative says
"Exhaustion level N to M".

## Penalties

Each level takes 2 from every D20 Test as a term named `Exhaustion level N` in
the modifier, never as Disadvantage:

- ability checks and saving throws, through `CheckModifier`, so previews show
  the reduced modifier;
- attack rolls with weapons, Unarmed Strikes, spell attacks and Acid Arrow.
  A natural 20 still hits and a natural 1 still misses;
- Initiative, through the sheet's `initiative` defense.

Damage rolls, save DCs, AC and passive scores are unchanged.

In an encounter each level takes 5 feet from the actor's Speed
(`EncounterActor.Exhaustion`, read by `actorSpeed`), down to 0. A Speed that a
condition sets to 0 stays 0. The level is copied when the encounter starts and
whenever the ledger changes during one.

The reduced Speed is what Dash adds and what standing from Prone halves: at
level 3 a Speed of 30 is 15, Dash adds 15 and standing costs 7. At a Speed of 0
a creature can't stand. A Climb Speed equal to Speed uses the same movement, so
at level 2 a Climb Speed of 30 climbs 20 feet. A Fly Speed takes the same reduction, and at 0 the
[flying fall](declared-fall.md) starts.

The web sheet and the TUI sheet show the level and both penalties.

## Not covered

- Death Saving Throws take no reduction.
- Wild Shape and other borrowed stat-block attacks take no reduction.
- Contagion-length levels and "remove all levels" effects stay unavailable.
