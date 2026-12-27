# Curses and ability score reductions

Items #625, #626, #937, #938 and #1709. Source: SRD 5.2.1 PDF pp. 137 (Greater
Restoration), 158 (Remove Curse), 184 (Curses), 185 (Long Rest) and 309 (Mummy),
adapted; see
[the conformance notes](srd-5.2.1-conformance.md).

## What counts as a curse

Edda ends a curse only when its record names the effect that placed it. A
narration, a client's claim or an ordinary spell is never a curse.

| On | Record | Ends with |
|---|---|---|
| A character | one entry in `stats.srd521_curses` | the entry |
| A creature | one entry in `properties.srd521_curses` | the entry |
| A creature | its live Geas (`srd521_geas`) | the Geas |
| A creature | a live Hex, read from the caster's Concentration | the Concentration |
| A creature in an encounter | a Bestow Curse turn effect | the effect, and its Concentration if it has one |

An entry in `srd521_curses` holds an `id`, the `source` and `started_at` in
campaign seconds. The source says what the curse does. `srd521.DecodeCurses`
refuses a source that places no curse, a repeated ID and an unknown field. A
second curse from the same source adds nothing. In play the Mummy's
[Rotting Fist](mummy-glare.md#rotting-fist) places one.

`engine.PlaceCurse` is the trusted adapter that adds an entry. It takes a curse
built by the source's own resolver, never client input. No public route writes
the key.

The web and terminal sheets list a character's curses with what each does. The
storyteller reads them too, and ends one with `end_magic` when somebody else in the
story casts Remove Curse or Greater Restoration on the character.

## What Rotting Fist's curse does (#1709)

While it lasts, on a character or on another creature:

- **No healing.** Its holder regains no Hit Points: not from spells, potions,
  features, Hit Dice, rests, Regenerate or a 20 on a Death Saving Throw, which counts
  as a success. A Stable character waits its 1d4 hours and stays at 0. An action that
  would only heal its user is refused with the reason, so it costs nothing. Temporary
  Hit Points are not healing.
- **A daily toll.** The Hit Point maximum drops by 3d6 for every full 24 hours since the
  curse began. Edda charges it in the same transaction as whatever moved the campaign
  clock: a confirmed action or a story tool. Several days at once are rolled one by one.
  The entry's `days` counts what is paid, so a replay charges nothing.
- **At a maximum of 0** its holder dies (cause `hit-point-maximum`). Only a creature that
  the Fist itself drops to 0 Hit Points turns to dust. No spell that returns the dead
  works on a death by a maximum of 0.
- **Rests.** A Long Rest doesn't restore the maximum.
- An [Aura of Life](spell-cohort.md) at the end of a day keeps the maximum for that day.
- While all that keeps the maximum above 1 is Aid or Heroes' Feast, the day waits until
  that ends.

What the curse took is one reduction with the curse's ID, which grows each day. The dead
lose nothing more.

A creature that isn't a character pays when no fight is on. Its toll is told only when a
character is at its location, and no figure is given. Edda knows a creature's maximum
only from its stat block, so one without a stat block owes its days until it has one.

## What ends one

- **Greater Restoration**, choice `curse`: one curse on the caster or on another
  of the owner's characters. Other curses stay.
- **Remove Curse**: every curse on the creature touched.

Neither returns what a curse already took. A Hit Point maximum that a curse
lowered is a reduction of its own. Greater Restoration ends it with the choice
`hit-point-maximum`, and once the curse is over the next Long Rest does.

## Cursed magic items

A magic item with `srd521_cursed` can't be unattuned with a Short Rest
([item actions](item-activation.md#item-state)). Both spells can end its owner's
Attunement: Greater Restoration with the choice `curse`, and Remove Curse by
touching the item. The item keeps its curse, so attuning to it again has the same
result. Other items and other Attunements do not change.

## Ability score reductions

`stats.srd521_ability_reductions` lists what lowers a character's scores. Each
entry has an `id`, a trusted `source`, the `ability` and the `amount`. The build's
own scores are never changed, so earned increases are safe.

The projected sheet subtracts the reductions and shows each as a term. It works
out the modifier, saving throw, skills, Passive Perception, Initiative, Focus save
DC, Armor Class and spellcasting modifier again. An Armor Class that a fixture
stores as one number does not change.

- `engine.ReduceAbilityScore` is the trusted adapter that adds one. A score of 0
  kills in the rules and is not supported, so the adapter refuses it.
- A lower Constitution modifier takes that much from the Hit Point maximum for
  each level, and the entry remembers how much.
- A completed Long Rest ends every reduction, also under a Rotting Fist's curse, and
  returns the Hit Point maximum lost to Constitution (`srd521.LongRestRestores`).
- Greater Restoration, choice `ability-score`, ends every reduction to one chosen
  score. A Hit Point maximum lost to Constitution returns. Current Hit Points do
  not change.
- A character whose Constitution is lowered can't gain a level until the score is
  restored, because the new level's Hit Points read it.

## Limits

- What a Rakshasa's Cursed Touch does while it lasts is not played.
- Nothing in play lowers an ability score yet, so only tests call
  `ReduceAbilityScore`.
- No rest ends a curse.
- Greater Restoration's curse choice covers the owner's characters. For a creature
  under a Geas use the choice `charmed`, or Remove Curse; for one under a
  [Befuddlement](befuddlement.md) the choice `befuddlement`.

Tests: `curses_test.go` and `rotting_fist_test.go` in `internal/rules/srd521`, and
`curses_integration_test.go` and `rotting_curse_integration_test.go` in
`internal/handlers`.
