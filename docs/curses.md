# Curses and ability score reductions

Items #625, #626, #937 and #938. Source: SRD 5.2.1 PDF pp. 137 (Greater
Restoration), 158 (Remove Curse) and 184 (Curses), adapted; see
[the conformance notes](srd-5.2.1-conformance.md).

## What counts as a curse

Edda ends a curse only when its record names the effect that placed it. A
narration, a client's claim or an ordinary spell is never a curse.

| On | Record | Ends with |
|---|---|---|
| A character | one entry in `stats.srd521_curses` | the entry |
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

## What ends one

- **Greater Restoration**, choice `curse`: one curse on the caster or on another
  of the owner's characters. Other curses stay.
- **Remove Curse**: every curse on the creature touched.

Neither returns what a curse already took. A Hit Point maximum that a curse
lowered is a reduction of its own, and Greater Restoration ends it with the choice
`hit-point-maximum`.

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
- Greater Restoration, choice `ability-score`, ends every reduction to one chosen
  score. A Hit Point maximum lost to Constitution returns. Current Hit Points do
  not change.
- A character whose Constitution is lowered can't gain a level until the score is
  restored, because the new level's Hit Points read it.

## Limits

- What Rotting Fist's curse does while it lasts is not played yet: it does not stop
  healing or lower the Hit Point maximum (#1709).
- A creature that a raised Mummy curses can't regain Hit Points until the fight ends. Its
  curse isn't saved.
- Nothing in play lowers an ability score yet, so only tests call
  `ReduceAbilityScore`.
- No rest ends a curse or a reduction.
- The web sheet and the terminal do not list a character's curses. The spell
  previews name them.
- Greater Restoration's curse choice covers the owner's characters. For a creature
  under a Geas use the choice `charmed`, or Remove Curse; for one under a
  [Befuddlement](befuddlement.md) the choice `befuddlement`.

Tests: `internal/rules/srd521/curses_test.go` and
`internal/handlers/curses_integration_test.go`.
