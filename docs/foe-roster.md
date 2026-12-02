# Foe roster

Besides the Bandit, the Wolf and the Brown Bear, an encounter can field a foe
from a small curated set of pinned SRD 5.2.1 stat blocks. Each gives the
creature-type rules something real to act on: an Undead, a Fiend and a
spellcasting Humanoid.

| Slug | Creature | Type | What it plays |
|---|---|---|---|
| `skeleton` | Skeleton (PDF pp. 325-326) | Undead | Shortsword within 5 feet, Shortbow beyond 5 and within 80 feet |
| `lemure` | Lemure (PDF p. 304) | Fiend | Vile Slime within 5 feet |
| `priest-acolyte` | Priest Acolyte (PDF p. 316) | Humanoid | Radiant Flame beyond 5 and within 60 feet; Divine Aid's Healing Word on itself |

Each record is checked against its printed numbers before any roll
(`internal/rules/srd521/foe_roster.go`); a drifted record fails closed.

## Ruling

A living, already encountered NPC in the player's location carries an
`srd521_target` ruling with the profile `stat-block-v1`:

```json
{"profile": "stat-block-v1", "actor_id": "<player>", "distance_feet": 30,
 "line_of_sight": true, "cover": "none",
 "foe": {"slug": "priest-acolyte", "version": "<content revision>"}}
```

`version` is the revision `srd521.FoeRecord` returns. A ruling with an unknown
slug or a stale revision is not offered as a target. The other target facts
(`tactic`, `encounter_group`, `side`) work as for the Bandit.

## In the encounter

- Initiative, Speed and Armor Class come from the stat block. A foe that
  joins wounded keeps the stat block's average Hit Points as its maximum, so
  healing can restore it.
- On its turn the foe walks toward the player until one of its attacks
  reaches, then makes the first attack it can make without Disadvantage. A
  ranged attack within 5 feet, an unseen target and Total Cover need rulings
  Edda does not make, so it does not attack then.
- Its stat block's damage Immunities, Vulnerabilities and Resistances apply to
  every damage it takes, alongside any ruled Resistances. Its Condition
  Immunities apply to conditions the encounter gives it.
- Its creature type answers every rule that reads one: Divine Smite's extra
  die, Turn Undead and Sear Undead, Divine Sense, Protection from Evil and Good
  and Dispel Evil and Good, and Hold Person. Its Armor Class, saving throws,
  creature type and Exhaustion immunity replace the values of its spell
  defense ruling.
- It makes Opportunity Attacks and attacks allies with its first melee attack.
  The Priest Acolyte plays none, so it makes neither.

## The Priest Acolyte's Healing Word and Counterspell

At the start of its turn, a Priest Acolyte that is missing Hit Points and has
not used Divine Aid in this encounter casts Healing Word on itself with its
Bonus Action. It regains 2d4 + 2 Hit Points, up to its maximum.

When the player could answer with Counterspell, the spell waits for that
decision (#1277). The player qualifies when it has Counterspell, a level 3 or
higher slot, its Reaction, and is not Incapacitated or at 0 Hit Points, and
sees the Acolyte within 60 feet. Nothing heals or is spent while the spell
waits, and every other action is refused until the decision.

| Decision | Player cost | Acolyte |
|---|---|---|
| Decline | none | Healing Word takes effect |
| Counterspell, save fails | Reaction and the chosen slot | no healing; its Bonus Action is wasted |
| Counterspell, save succeeds | Reaction and the chosen slot | Healing Word takes effect once |

The Acolyte's Constitution save (+1) is against the player's spell save DC.
Divine Aid's use is spent whatever the outcome: Counterspell spares only a
spell slot, and Divine Aid uses none (#1278). After the decision the
Acolyte's turn goes on with its movement and attack.

In the web client the reaction window offers **Preview Counterspell** and
**Preview decline**. The TUI has no reaction-window commands; decide there in
the web client.

## Not covered

- The Zombie (Undead Fortitude), the Ghoul (Bite and Claw each add a second
  damage type or a save), the Imp (Magic Resistance) and the Cultist Fanatic
  (Hold Person on the player) are not on the roster yet.
- The Priest Acolyte's Mace, Light, Thaumaturgy, Bless and Sanctuary, and the
  Lemure's Hellish Restoration, are retained and never run.
- Divine Aid is tracked per encounter, not per day.
- No roster foe forces a saving throw, so Holy Nimbus's Advantage on saves
  forced by Fiends and Undead (#882) still has nothing to act on.
- No roster foe casts Magic Missile, so Shield's protection against it is not
  played. No roster foe is a Construct, so Shatter's Construct branch has no
  real target.

## Verification

- `internal/rules/srd521/foe_roster_test.go`: pinned records, drift, attacks,
  defenses and Healing Word.
- `internal/handlers/foe_roster_integration_test.go` (PostgreSQL): the
  Counterspell window, its preview, each outcome, replay and the spent use;
  Healing Word without a reactor; Protection from Evil and Good, Fire Immunity
  and creature types; Hold Person; Divine Smite on a Lemure; Turn Undead on a
  Skeleton.
- `frontend/tests/browser/reactions.spec.ts` (1366 and 360 pixels, API
  doubles).

## Source

Adapted from the pinned SRD 5.2.1 (Counterspell PDF p. 120, Healing Word
and the stat blocks listed above; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). See [the
source pin, attribution and exclusions](srd-5.2.1-conformance.md).
