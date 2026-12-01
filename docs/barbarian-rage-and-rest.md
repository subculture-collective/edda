# Barbarian Rage, rests and Indomitable Might (#427, #428, #434, #435, #437, #441, #444, #449, #450, #459, #462)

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
with the confirming action ID and the completion time. Rage reads it (#437).

Edda does not model a Short Rest interrupted partway: a confirmation records a
completed hour, and a rest that a spell or damage would have interrupted is not
confirmed. The Cleric and Fighter rests are unchanged.

## Long Rest (#428)

The player confirms a Long Rest with one of these entries:

| Entry | Meaning | Result |
|---|---|---|
| none | eight uninterrupted hours, at least six asleep | all HP and Hit Dice; event `long-rest-completed` |
| `resumed-N` (1–8) | interrupted N times and resumed each time | the same, after 8 + N hours |
| `stopped-after-N` (1–7) | abandoned after N whole hours | a Short Rest's benefits without spending Hit Dice; event `short-rest-completed` |

The character needs at least 1 HP. A Long Rest can start only 16 hours after
the last completed one finished; the finish time is saved as
`stats.srd521.features.last_long_rest`. A stopped rest does not start that
wait. An active encounter blocks the rest, because rolling Initiative
interrupts it. The player declares the interruptions: Edda does not detect
damage, spellcasting or exertion during downtime.

Edda models no Exhaustion and no reduced maximum HP or ability scores, so a Long
Rest has none to restore.

## Rage (#434)

A Barbarian has 2, 4 or 6 Rage uses at levels 2, 7 and 18. The spent count is
saved as `stats.srd521.features.rage_spent`.

- **Entry.** On the player's encounter turn, `combat-rage` spends the Bonus
  Action and one Rage use. It is refused while Incapacitated, in Heavy armor
  (the fixture wears none), with no use left, or outside an active encounter.
- **Duration.** The Rage is saved on the player's encounter actor with the
  round it began. It lasts until the end of the player's next turn.
- **Extension.** An Unarmed Strike extends it to the end of the player's next
  turn: the damage option makes an attack roll, and a Grapple or Shove forces
  a saving throw. On that next turn, `combat-rage` also extends it, spending
  only the Bonus Action.
- **Ending.** The Rage ends when a player turn ends without an extension, when
  the player gains the Incapacitated condition, or after 10 minutes (100
  rounds). The encounter records why it ended, and the turn's narrative says so.

While the Rage lasts (#435):

- **Resistance.** Bludgeoning, Piercing and Slashing damage the player takes
  is halved once, through the shared Resistance rule in `applyPlayerDamage`.
  Another source of the same Resistance does not halve it twice.
- **Rage Damage.** A hit with the Unarmed Strike's damage option, which uses
  Strength, adds 2 at levels 2 and 7 and 4 at level 18. The attack receipt
  records it as `rage_damage`.
- **Advantage** on Strength checks and saving throws. In an encounter the only
  such roll is the Athletics check to escape a grapple.

**Recovery (#437).** A completed rest's event restores uses:
`short-rest-completed` one spent use, `long-rest-completed` all of them. The
rest receipt records the change under `rage`. The Fighter, Bard, Cleric and Druid fixtures read the same event for their
own uses and spell slots, listed under `recovered` ([class
resources](class-resources.md)).

Relentless Rage (#453) and Persistent Rage (#457) are not implemented: a
Rage still ends on Incapacitated and needs extending each turn at level 18.

Rage imposes no casting or Concentration limit (#436): no fixture that can Rage
can cast. Rage exists only inside an encounter: the fixtures have no turns
outside one.

## Reckless Attack (#441)

The Unarmed Strike option `damage-reckless` makes the first attack roll of the
player's turn a Reckless Attack. Until the player's next turn starts, its
attack rolls have Advantage (every attack the fixture can make uses Strength),
and attack rolls against it have Advantage. The state is saved on the
encounter actor as `reckless`. The option is refused after an attack roll this
turn and outside the player's own turn.

## Instinctive Pounce (#449)

At level 7 and 18, `combat-rage` with entry `pounce-N` enters the Rage and moves
N feet toward the foe as part of the same Bonus Action. N is a multiple of 5 up
to half the player's Speed, counting a Prone crawl at double cost. The move
spends none of the turn's movement and needs a clear declared path. It is
refused when extending a Rage, toward a creature the player is Frightened of,
while dragging a grappled foe, and past 5 feet from the foe. The move is all or
nothing.

## Primal Knowledge (#444)

From level 3 (the level 7 and 18 fixtures), a raging Barbarian may use
Strength in place of the usual ability for an Acrobatics, Intimidation,
Perception, Stealth or Survival check. The player chooses it for each check;
the skill's proficiency stays, and the check is a Strength check, so Rage gives
it Advantage. `srd521.CheckModifier` allows the pairing only with an active
Rage. Rage exists only inside an encounter, where the one such check is the
escape from a grapple: `combat-escape` with skill `acrobatics` and ability
`strength`.

## Brutal Strike (#450)

From level 9 (the level 18 fixture), after a Reckless Attack this turn, the
player may make one Strength attack roll a Brutal Strike. The Unarmed Strike
entry adds `+brutal-forceful-blow` or `+brutal-hamstring-blow`, as in
`damage-reckless+brutal-hamstring-blow`. The roll forgoes every Advantage and is
refused if it would have Disadvantage. A hit deals an extra 1d10 of the
strike's damage type (2d10 on a Critical Hit) and records the chosen effect. A
miss deals nothing. Edda does not yet apply either effect: Forceful Blow (#451)
and Hamstring Blow (#452) are later items. The attack receipt records the dice
under `brutal_strike`.

## Frenzy (#462)

A level 7 or 18 fixture can carry `features.subclass: "berserker"`. Its first
hit on its own turn with a Strength attack, while it rages and attacks
recklessly, deals extra damage of the strike's type: as many d6s as its Rage
Damage (2d6 at level 7, 4d6 at 18), doubled on a Critical Hit. A miss, a later
hit that turn and a hit on another creature's turn add nothing. The encounter
budget records `frenzy_dealt`; the attack receipt records the dice under
`frenzy`.

## Indomitable Might (#459)

At level 18, when a Strength check or Strength saving throw totals less than
the Strength score, the score is used instead. The check receipt keeps the dice
and modifier and records the rolled total and the score under
`indomitable_might`. Edda always applies it, since it never lowers a total. It
applies to sheet checks and saves, the declared saving throw and grapple
escapes, which all roll through `srd521.ResolveCheck`.

## Controls

- **Web.** The action menu's "Class features" group offers Rage, Rage with each
  Instinctive Pounce distance, the Short Rest with each Hit Die count and the
  Long Rest entries. The encounter turns group offers the reckless Unarmed
  Strike, each Brutal Strike choice and the Primal Knowledge escape. The
  encounter summary shows the active Rage, why the last one ended
  and a Reckless Attack. Check receipts show Indomitable Might; rest receipts
  list the rolled Hit Dice and recovered Rage uses; attack receipts show Rage
  Damage.
- **TUI.** The Character tab lists Rage uses and the features. The TUI starts
  no encounter and has no rest command, so these stay in the web client.

## Verification

- `internal/rules/srd521/rage_test.go` and `class_features_test.go`: uses,
  entry and extension limits, ten minutes, Hit Dice healing and its minimum, the
  recharge event, forged builds and Indomitable Might's cases.
- `internal/rules/srd521/rage_wave2_test.go`: Long Rest recovery, the 16-hour
  wait, interruptions, Rage recovery events, Resistance, Rage Damage and
  Advantage, and the Reckless and Pounce entries.
- `internal/combat/rage_test.go` and `reckless_test.go`: ending after an
  unextended turn, on Incapacitated and after 10 minutes; extension by an
  attack roll; Reckless Attack timing; Pounce limits.
- `internal/handlers/barbarian_wave2_integration_test.go` (PostgreSQL): the
  Long Rest with rollback, races and replay; a reckless, raging Unarmed Strike
  and a wolf's halved bite; Instinctive Pounce.
- `internal/rules/srd521/barbarian_strikes_test.go`: Primal Knowledge
  pairings, Brutal Strike timing, dice and effects, and Frenzy's conditions and
  dice; `barbarian_monk_wave3_integration_test.go` (PostgreSQL): a raging,
  reckless Berserker's Brutal Strike with Frenzy, and the Primal Knowledge
  escape, with rollback, races and replay.
- `internal/handlers/barbarian_rage_integration_test.go` (PostgreSQL): inert
  previews, rollback after each write, racing and replayed confirmations, stale
  previews and the full Rage lifecycle.
- `tui/character/class_features_test.go` and
  `frontend/tests/browser/barbarian-monk-features.spec.ts` (1440 and 390 pixels,
  API doubles).

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 28-30, 185 and 187; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). Rolling
Hit Dice until HP is full, Rage only inside encounters, declared Long Rest
interruptions, Reckless Attack as an Unarmed Strike option and automatic
Indomitable Might are Edda adaptations. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
