# Barbarian Rage, rests and Indomitable Might (#427, #434, #459)

These run on the isolated [class feature fixtures](class-features.md): a level
2, 7 or 18 Barbarian and a level 7 Monk. No player can reach them, and nothing
here adds class creation, advancement or production eligibility.

## Short Rest (#427)

The player confirms one completed hour of downtime and chooses how many Hit Dice
to spend (entry `hit-dice-N`, or none). The character needs at least 1 HP, and
the rest is unavailable during an active encounter, because rolling Initiative
interrupts it.

Edda rolls the chosen dice one at a time. Each heals its roll plus the
Constitution modifier, at least 1, capped at maximum HP. Once HP is full the
remaining dice are kept, which stands in for the player deciding after each
roll. The Barbarian rolls d12s and the Monk d8s.

The completed rest emits exactly one recharge event, `short-rest-completed`,
with the confirming action ID and the completion time. It recovers no feature
use: Rage recovery (#437) will read that event. The fixtures have no Long Rest.

Edda does not model a rest interrupted partway: a confirmation records a
completed hour, and a rest that a spell or damage would have interrupted is not
confirmed. The Cleric and Fighter rests are unchanged.

## Rage (#434)

A Barbarian has 2, 4 or 6 Rage uses at levels 2, 7 and 18. The spent count is
saved as `stats.srd521.features.rage_spent`.

- **Entry.** On the player's encounter turn, `combat-rage` spends the Bonus
  Action and one Rage use. It is refused while Incapacitated, in Heavy armor
  (the fixture wears none), with no use left, or outside an active encounter.
- **Duration.** The Rage is saved on the player's encounter actor with the
  round it began. It lasts until the end of the player's next turn.
- **Extension.** On that next turn, `combat-rage` again spends only the Bonus
  Action and extends it to the end of the following turn. The fixture has no
  attack and forces no save, so the Bonus Action is its only way to extend.
- **Ending.** The Rage ends when a player turn ends without an extension, when
  the player gains the Incapacitated condition, or after 10 minutes (100
  rounds). The encounter records why it ended, and the turn's narrative says so.

Rage gives no damage resistance, Rage Damage or Strength Advantage yet (#435),
imposes no casting or Concentration limit (#436), and no rest recovers a use
(#437). Rage exists only inside an encounter: the fixtures have no turns
outside one.

## Indomitable Might (#459)

At level 18, when a Strength check or Strength saving throw totals less than
the Strength score, the score is used instead. The check receipt keeps the dice
and modifier and records the rolled total and the score under
`indomitable_might`. Edda always applies it, since it never lowers a total. It
applies to sheet checks and saves, the declared saving throw and grapple
escapes, which all roll through `srd521.ResolveCheck`.

## Controls

- **Web.** The action menu's "Class features" group offers Rage and the Short
  Rest with each Hit Die count. The encounter summary shows the active Rage and
  why the last one ended. Check receipts show Indomitable Might; rest receipts
  list the rolled Hit Dice.
- **TUI.** The Character tab lists Rage uses and both features. The TUI starts
  no encounter and has no rest command, so Rage and the Short Rest stay in the
  web client.

## Verification

- `internal/rules/srd521/rage_test.go` and `class_features_test.go`: uses,
  entry and extension limits, ten minutes, Hit Dice healing and its minimum, the
  recharge event, forged builds and Indomitable Might's cases.
- `internal/combat/rage_test.go`: ending after an unextended turn, on
  Incapacitated and after 10 minutes.
- `internal/handlers/barbarian_rage_integration_test.go` (PostgreSQL): inert
  previews, rollback after each write, racing and replayed confirmations, stale
  previews and the full Rage lifecycle.
- `tui/character/class_features_test.go` and
  `frontend/tests/browser/barbarian-monk-features.spec.ts` (1440 and 390 pixels,
  API doubles).

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 28-30 and 187; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). Rolling
Hit Dice until HP is full, Rage only inside encounters and automatic
Indomitable Might are Edda adaptations. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
