# Acid Arrow fixture (#354)

A stored, explicitly entitled level 3 Wizard casts Acid Arrow with a level 2
slot on the one foe of the two-actor encounter. A hit schedules one durable
damage event for the end of the target's next turn. This is an isolated
implementation fixture. **Production discovery is unavailable**: no creation,
advancement or catalogue record produces this Wizard. That waits for the Wizard
advancement work from #332.

## Caster fixture

`internal/rules/srd521/testdata/wizard3_acid_arrow.json` is the stored shape.
`stats.srd521` has `class: "wizard"` and a `wizard` object:

| Field | Meaning |
|---|---|
| `profile` | `wizard-3-acid-arrow-isolated-v1` |
| `isolated_entitlement` | must be true; imported spell data grants nothing |
| `acid_arrow_prepared`, `level_2_slots` | preparation and 0 through 2 remaining slots |
| `verbal`, `somatic`, `material` | trusted component rulings |

The projection requires level 3, at least 900 XP, no armor or Shield, no other
class's fields, and maximum HP of 6 + Constitution plus 4 + Constitution for
each of the two later levels. It has one spell. Cure Wounds and the other
Cleric spells, Light, Detect Magic, rests, quiet waiting, ending Concentration
and advancement are unavailable to it. No schema change or conversion is
needed.

## Casting

- **Turn ownership.** The caster's turn in an active encounter. Outside one the
  target's next turn is unknown, so the cast is unavailable with that reason.
- **Target.** The encounter's foe, with the encounter's exact distance (90 feet
  or less), clear line of sight and cover other than total. Unknown facts keep
  the cast unavailable. A declared light ruling must also let the caster see.
- **Costs.** The Magic action, one level 2 slot and V, S and M availability,
  under the one-slotted-spell-per-turn limit. Other slot levels are refused.
- **Attack.** d20 + Intelligence + proficiency against the target's Armor Class,
  Shield of Faith and cover. A Prone caster, or a foe within 5 feet that can see
  the caster and is not Incapacitated, gives Disadvantage. A live
  [Bless](bless-recipients.md) adds its d4.
- **Damage.** A hit deals 4d4 Acid damage and a Critical Hit 8d4. A miss,
  including a natural 1, deals half of one 4d4 roll, rounded down, and schedules
  nothing.

## Delayed damage

A hit saves one event in the encounter's `delayed` list: the cast's action ID,
caster, target, phase `target-turn-end`, and the due round and turn index. It is
due later in the same round when the target acts after the caster, and in the
next round otherwise.

Only the turn change that ends that exact turn marks it due. The same
confirmation then rolls 2d4, damages the target and marks the event resolved,
after that turn's attacks and before the next turn starts. The caster's own
turn, previews, replays, reloads and elapsed wall time never trigger it. A
preview of ending the turn says that the damage is pending, without rolling.

If the encounter ends first, including when the immediate damage defeats the
target, the event is closed as `unavailable` with a reason and no damage. Edda
supports no timing after an encounter and adds no rule for ending one.

As an Edda adaptation, a Critical Hit doubles only the 4d4 dealt by the attack,
not the delayed 2d4.

The cast, slot, immediate damage and event commit in one transaction, as do the
turn end, tick, damage and history. A retry with the same action ID returns the
saved receipt. Public receipts and previews omit the target's Hit Points and
Armor Class.

## Controls

- **Web.** The fixture's sheet offers Acid Arrow under Spells with slot level 2.
  Preview, choose the target and confirm. The encounter summary lists pending
  damage, and a lost response keeps the same request across a reload.
- **TUI.** `/acid-arrow` previews for your current character, or for the one
  [`/as` names](tui-characters.md). `/confirm-acid-arrow` commits and retries
  with the same action ID, and `/cancel-acid-arrow` drops the preview. The TUI
  has no command to start an encounter or end its turn.

## Verification

- `internal/rules/srd521/acid_arrow_test.go`: the exact projection and its
  refusals, hit, miss, natural 1, Critical Hit, Disadvantage, Bless, slot and
  component refusals, and that only a due event rolls.
- `internal/combat/delayed_test.go`: due round for both turn orders, no trigger
  at the caster's turn end or in a preview, one trigger, and closing after the
  encounter.
- `internal/handlers/acid_arrow_integration_test.go` (PostgreSQL): path and
  target refusals, disclosure, rollback of the cast and of the tick, racing and
  replayed confirmations, reload, the tick after an NPC attack, and a lethal
  cast.
- `tui/acid_arrow_test.go` and `frontend/tests/browser/acid-arrow.spec.ts`
  (1440 and 390 pixels, API doubles).

The browser fixtures do not establish database atomicity, and the phone width is
not a physical phone.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 105 and 107; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). The
fixture's fixed Hit Points and the encounter requirement are Edda adaptations.
See [the source pin, attribution and exclusions](srd-5.2.1-conformance.md).
