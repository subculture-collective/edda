# Damage Resistance (#2092)

Edda applies Resistance to a damage type in one place, `srd521.ApplyResistance`.
A feature that grants Resistance registers a named source and never halves
damage itself.

**Nothing grants Resistance yet**, so no production character or creature has
any. Species, class and spell tasks register their own sources.

## Rules

- The damage of a resisted type is halved and rounded down.
- It applies once to an instance of damage, however many sources grant it. The
  damage of each type is added up first. The first registered source of that
  type is the one the receipt records.
- It comes after bonuses, penalties and multipliers. A save for half, including
  [Evasion](class-features.md), is one of those. So is a fall's water check.
- An instance with several types halves only the resisted ones.
- Healing and Temporary Hit Points are never halved.

Vulnerability and Immunity are not applied. A stored source with any extra
field, such as a Vulnerability marker, makes the whole list unreadable: the
character has no sheet or actions, and the damage does not commit. A pinned stat
block that changes a damage type keeps its earlier "needs adjudication" refusal.

## The store

One list per creature under the key `srd521_resistances`: in
`player_characters.stats` for a character and `npcs.properties` for an NPC. The
model can write neither.

```json
[{"id": "a", "damage_type": "fire", "name": "Ember ward",
  "origin": "srd-5.2.1:content/…", "ends": "when the effect ends"}]
```

Every field is required. `engine.ApplyResistanceChange` is the only writer. A
feature calls it inside its own transaction to register a source, and again to
end it. Registering the same source twice and ending a missing one change
nothing; another source under a used ID is refused. Removing one of two sources
leaves the Resistance. Edda does not end a source on its own: `ends` records
what its owner must do.

## Where it applies

Every damage event in the SRD pipeline goes through `damagePlayer` or
`damageCreature`:

- longsword and opportunity attacks, and NPC attacks;
- Acid Arrow's immediate and delayed damage;
- [Spirit Guardians](spirit-guardians.md) saves;
- a [declared fall](declared-fall.md) and a
  [declared saving throw](declared-saving-throw.md).

A fall also needs the result for Prone: damage reduced to 0 leaves the faller
standing. The older free-form combat tools are outside this pipeline.

The halving commits and rolls back with the damage event. A replay returns the
saved receipt without halving again. Concentration saves and 0 HP rules use the
damage taken.

## Disclosure

A damage receipt that halved something carries `resistance`: the instance's
damage before and after, each halved type, and the one source used, with its
origin. The narrative says the same.

A character's own sheet lists its sources, on the web and in the TUI. An NPC's
sources appear nowhere before they apply: previews omit them, and the NPC routes
remove the key from `properties`.

## Verification

`internal/rules/srd521/resistance_test.go` covers the numbers, the sources and
the unreadable store. `internal/handlers/class_features_integration_test.go`
(PostgreSQL) covers saves, attacks, falls, Spirit Guardians, rollback, replay
and disclosure. Acid Arrow against a resisting creature has no separate
database fixture; it uses the same `damageCreature` call.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 5, 17 and 187; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). The stored
list and the choice of the first source are Edda adaptations. See [the source
pin, attribution and exclusions](srd-5.2.1-conformance.md).
