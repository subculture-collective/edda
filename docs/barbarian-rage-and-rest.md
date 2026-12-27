# Barbarian Rage, rests and Indomitable Might (#427, #428, #434, #435, #437, #441, #444, #449, #450, #451, #452, #453, #454, #457, #459, #462)

The original [class feature fixtures](class-features.md) cover Barbarians
at levels 2, 7 and 18 and a level 7 Monk. The isolated [Barbarian level
fixtures](character-advancement.md) use the same features as they become
available. Neither path grants production eligibility.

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

A completed Long Rest also restores a lowered Hit Point maximum and lowered
[ability scores](curses.md#ability-score-reductions), and removes one
[Exhaustion](exhaustion.md) level.

## Rage (#434)

A Barbarian starts with two Rage uses. The maximum rises to three at level 3,
four at 6, five at 12 and six at 17. The spent count is
saved as `stats.srd521.features.rage_spent`.

- **Entry.** On the player's encounter turn, `combat-rage` spends the Bonus
  Action and one Rage use. It is refused while Incapacitated, in Heavy armor
  (which a Barbarian can't put on), with no use left, or outside an active
  encounter.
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
  Strength, adds 2 from level 1, 3 from level 9 and 4 from level 16. The attack receipt
  records it as `rage_damage`.
- **Advantage** on Strength checks and saving throws. In an encounter the only
  such roll is the Athletics check to escape a grapple.

**Recovery (#437).** A completed rest's event restores uses:
`short-rest-completed` one spent use, `long-rest-completed` all of them. The
rest receipt records the change under `rage`. The Fighter, Bard, Cleric and Druid fixtures read the same event for their
own uses and spell slots, listed under `recovered` ([class
resources](class-resources.md)).

## Relentless Rage (#453)

From level 11 (the level 18 fixture), when damage drops the raging player to
0 HP and does not kill it outright, Edda rolls a Constitution saving throw.
The DC is 10, plus 5 for each earlier save since the last Short or Long Rest,
whether that save succeeded or failed. On a success HP becomes twice the
Barbarian level (36 at level 18): the player is not Unconscious and keeps
raging. On a failure the drop to 0 HP stands. Edda always makes the save, since
failing it changes nothing else. Massive damage, a Death Ward that already
replaced the drop, and damage taken at 0 HP offer no save.

The count is saved as `stats.srd521.features.relentless_uses`, and either rest
resets it; the rest receipt records the DC change under `relentless_rage_dc`.
The 0 HP receipt records the save under `relentless_rage`, and a success has
the event `relentless-rage`. The save, the count and the HP save in the same
transaction as the damage.

## Persistent Rage (#457)

From level 15 (the level 18 fixture):

- **Duration.** A Rage lasts 10 minutes (100 rounds) without being extended,
  and `combat-rage` refuses to extend it. It ends early only on the
  Unconscious condition. Heavy armor would also end it, but nobody
  puts armor on during an encounter.
- **Initiative.** Starting an encounter with the entry `persistent-rage`
  regains every spent Rage use as Initiative is rolled. It needs at least one
  spent use and works once per Long Rest; `stats.srd521.features.persistent_rage_used`
  records the use and a Long Rest clears it (`persistent_rage_restored` on the
  rest receipt). The encounter start receipt records the change under `rage`.
  Without the entry the start regains nothing.

A Rage allows no spellcasting and no Concentration (#436). Every cast, whatever
its route (a class, a feat's Magic Initiate, a ritual, a scroll or an item's
spell), passes `StoredAction.SpendCast`, so the preview and the confirmation of
a cast, including a forged direct one, are refused with "You can't cast spells
or maintain Concentration while Raging." The Shield, Hellish Rebuke and
Counterspell Reactions are refused the same way, and non-spell item actions keep
their own rules. Entering a Rage ends the saved Concentration through the shared
Concentration events (`concentration.end.rage`): no save is rolled, and a
Barbarian that holds none changes nothing. No fixture holds both a Rage and
spellcasting yet, so the tests give a spellcaster a Rage through a trusted
encounter write. Rage exists only inside an encounter: the fixtures have no turns
outside one.

## Reckless Attack (#441)

The weapon attack option `+reckless` and the Unarmed Strike entry
`damage-reckless` make the first attack roll of the player's turn a Reckless
Attack. Until the player's next turn starts, its attack rolls that use Strength
have Advantage, and attack rolls against it have Advantage. A spell attack and a
Finesse weapon used with Dexterity (`+finesse-dexterity`) get none. The state is
saved on the encounter actor as `reckless`. The option is refused after an attack
roll this turn and outside the player's own turn.

## Instinctive Pounce (#449)

From level 7, `combat-rage` with entry `pounce-N` enters the Rage and moves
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
player may make one Strength attack roll a Brutal Strike, once per turn, with a
weapon or an Unarmed Strike. The entry adds `+brutal-forceful-blow` or
`+brutal-hamstring-blow`, as in `ITEM-ID+reckless+brutal-hamstring-blow` or
`damage-reckless+brutal-hamstring-blow`. The roll spends the turn's Brutal Strike
whether it hits or misses (`brutal_used` in the turn budget), forgoes every
Advantage and is refused if it would have Disadvantage. A hit deals an extra 1d10 of the
strike's damage type (2d10 on a Critical Hit) and applies the chosen effect. A
miss deals nothing and applies nothing. The attack receipt records the dice and
effect under `brutal_strike`. A weapon's mastery property applies before the
effect.

- **Forceful Blow (#451).** The target is pushed 15 feet straight away. The
  entry may end with `+follow-N`: the player then moves N feet straight toward
  the target, up to half its Speed, without provoking Opportunity Attacks and
  without spending the turn's movement. The push and the follow need a clear
  declared path (line of sight and no cover); otherwise the preview refuses the
  entry. Each moves all the way or not at all.
- **Hamstring Blow (#452).** The target's Speed drops by 15 feet until the
  start of the player's next turn, saved on its encounter actor as
  `hamstrung_by`. A second Hamstring Blow replaces the first, so the reduction
  never exceeds 15 feet. A Ray of Frost's slow is a separate effect and still
  applies.
- **Staggering Blow and Sundering Blow (#454).** From level 13 (the level 18
  fixture) these two join the choice; a strike still chooses one effect.
- **Staggering Blow (#455).** The target has Disadvantage on the next saving
  throw it makes, and it can't make Opportunity Attacks until the start of the
  player's next turn. The two are separate: `staggered_save` on the encounter
  actor is spent by the target's next saving throw of any kind (a spell, a
  Grapple or Shove, a Stunning Strike, a Cunning Strike effect, a repeated save
  at the end of its turn) and has no end otherwise; `staggered_by` ends when the
  player's next turn starts. Every foe save reads its conditions through
  `EncounterActor.SaveConditions`, and every spell save is built in `saverFor`,
  so a new save path takes the Disadvantage by using one of them. A second
  Staggering Blow renews both.
- **Sundering Blow (#456).** See [multi-creature encounters](multi-creature-encounters.md).

## Weapon Mastery choices (#439)

A Barbarian masters 2 kinds of Simple or Martial melee weapon, 3 from level 4 and
4 from level 10 (`srd521.BarbarianMasteryKinds`). `ValidateBarbarianMastery`
checks the choices against that row: the count must be exact, every weapon must
be on the Weapons table as a Simple or Martial melee weapon whose mastery
property Edda plays, and none may repeat; a ranged-only weapon is refused.
A Barbarian may [replace one](class-actions.md#mastered-weapons) when a Long Rest
has finished. The choices are kept in `features.barbarian_choices.masteries`, and
weapon attacks read them there; the property each weapon gives comes from the
table.

## Improved Brutal Strike at level 17 (#458)

From level 17 (the level 18 fixture, capability `improved-brutal-strike-17`)
Brutal Strike's extra damage is 2d10 instead of 1d10, 4d10 on a Critical Hit,
whether the strike names one effect or two; the die count is replaced, never
added to. An entry may name a second, different effect with another
`+brutal-<effect>` part (`damage-reckless+brutal-hamstring-blow+brutal-staggering-blow`;
Forceful Blow's `+follow-N` may follow either). The effects are the same four,
a repeated or third effect and a second effect below level 17 are refused, and
the preview names both. One attack receipt records the dice once (`brutal_strike`
holds `effect`, the first, and `effects`, both) and both effects apply in the
same write as the hit, so a failure rolls both back. A miss deals and applies
nothing.

## Mindless Rage (#463)

A Berserker of level 6 or more (`mindless-rage`, on the level 7 and 18
fixtures) is immune to the Charmed and Frightened conditions while it rages.
Entering a Rage ends every Charmed and Frightened instance it holds through
the shared condition-ending adapter, so ending the Rage does not bring them
back: the Rage state records `mindless`, the new instance is refused by the
shared condition adapter while it lasts, and the Rage receipt lists
`conditions_ended`. Other conditions are not affected. A plain Barbarian has
none of this.

## Intimidating Presence (#465, #466)

A Berserker of level 14 or more (the level 18 fixture, `intimidating-presence`,
resource `intimidating-presence`, saved as `intimidating_presence_spent`) may use
`combat-intimidating-presence` as a Bonus Action. The preview offers each living
creature the encounter rules within 30 feet, friend or foe, with its own reason
when it is out of reach; the player chooses among them with `target_ids`, and
nothing is filtered for it. Each chosen creature makes a Wisdom saving throw
against 8 + Strength modifier + Proficiency Bonus (19 for the level 18
fixture). A failure gives it the Frightened condition for 1 minute (10 rounds),
and at the end of each of its turns it saves again, a success ending the effect.
That is the shared affliction record, so a successful repeat, the minute and a
condition immunity (Mindless Rage's included) are the ordinary ones. One use
returns on a Long Rest, or by expending a Rage use with no action
(`combat-intimidating-presence:restore`, refused at full capacity or with no
Rage use left). The receipt lists each creature's save and outcome, never its
Hit Points, and the use, the conditions and the encounter's records are saved in
one transaction.

Restoring the use (#466) is its own confirmation, never part of the next use. The
preview prices one Rage use and no action and writes nothing; the confirmation
expends exactly one Rage use and regains the one use, saved with the receipt in
one transaction (`RestorePresence`). A restore with no Rage use left, with the use
already available and with any entry but `restore` is refused with nothing spent;
two racing confirmations and a replayed one spend once. A completed Long Rest
restores the use as well (it is a `recoversAll` resource); a Short Rest, an
interrupted rest and a replayed Long Rest do not. This was already built with
Intimidating Presence (#465); `intimidating_presence_restore_test.go` and
`TestIntegrationIntimidatingPresenceRestoreIsOneConfirmedRageSpend` pin the
negative cases and the receipt.

## Frenzy (#462)

A level 3 or higher Barbarian fixture can carry `features.subclass: "berserker"`. Its first
hit on its own turn with a Strength attack, while it rages and attacks
recklessly, deals extra damage of the strike's type: as many d6s as its Rage
Damage (2d6 at level 7, 4d6 at 18), doubled on a Critical Hit. A miss, a later
hit that turn and a hit on another creature's turn add nothing. The encounter
budget records `frenzy_dealt`; the attack receipt records the dice under
`frenzy`.

## Retaliation (#464)

From level 10, so on the level 18 fixture, a Berserker answers a foe's hit
that damaged it from within 5 feet with one melee weapon attack or Unarmed
Strike, as its Reaction. See [reactions to a damaging hit](damage-reactions.md).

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
  Strike, and a weapon attack has a "Class feature on this attack" menu, both
  with each Brutal Strike choice (with Forceful Blow follows) and the
  Primal Knowledge escape; the class features group offers the Persistent Rage
  encounter start. The
  encounter summary shows the active Rage, why the last one ended
  and a Reckless Attack. Check receipts show Indomitable Might; rest receipts
  list the rolled Hit Dice and recovered Rage uses; attack receipts show Rage
  Damage.
- **TUI.** The Character tab lists Rage uses and the features. `/feature` uses
  Rage, Instinctive Pounce and Persistent Rage ([class
  actions](class-actions.md)), and `/rest short dice=N` spends Hit Dice.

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
- `internal/rules/srd521/barbarian_wave4_test.go`, `internal/combat/barbarian_wave4_test.go`
  and `internal/handlers/barbarian_fighter_wave4_integration_test.go`
  (PostgreSQL): Relentless Rage's DC and both outcomes, rest resets, Persistent
  Rage's duration, ending and Initiative recovery, the Brutal Strike effects,
  their entries and blocked paths, with rollback, races and replay.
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
interruptions, Reckless Attack as an option of the attack itself, automatic
Indomitable Might and Relentless Rage, and choosing Persistent Rage's recovery
when starting the encounter are Edda adaptations. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
