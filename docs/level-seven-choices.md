# Level 7 power choices and two Bard and Druid rules (#569, #655, #522, #664)

SRD 5.2.1 PDF pp. 33, 38 and 43; adapted, see [SRD 5.2.1
conformance](srd-5.2.1-conformance.md).

## Blessed Strikes and Elemental Fury (#569, #655)

The isolated creation choice fixture (`creation-choices-isolated-v1`: one starting equipment or
subclass choice, taken once, with no effect) now also has a Cleric or Druid of level 7:

| Class | Kind | Options |
| --- | --- | --- |
| Cleric | `choose-blessed-strikes` | `divine-strike`, `potent-spellcasting` |
| Druid | `choose-elemental-fury` | `potent-spellcasting`, `primal-strike` |

The player confirms one option once. The build saves only that option
(`blessed_strikes` or `elemental_fury` on `creation_choices`), the other is never
offered again, and the choice cannot change. A Cleric's older-book subclass
Divine Strike does not stack: nothing grants a second option, and the receipt
says only the chosen one is active. A saved value outside the class's own two
options, another class's field, or both fields together is refused.

A Druid fixture also has level 15, but only with the level 7 choice already
saved. It shows the chosen option and an "Improved Elemental Fury" entry that
names only that option; no second option appears.

Neither option has an effect yet. The sheet lists the choice as a capability that
is not playable, as for a subclass.

## Countercharm (#522)

`srd521.ResolveCountercharm` rerolls a failed save against an effect that applies
Charmed or Frightened, with Advantage (two fresh d20, the higher counts), for a
level 7 Bard of the Bard fixture. It needs the Bard's Reaction and a creature that
is the Bard or within 30 feet, refuses another condition, a save that succeeded
and a second reroll, spends no Bardic Inspiration and states no DC. The caller
applies the outcome.

No effect in Edda asks a creature to save against Charmed or Frightened and
offers the Bard a trigger, so the Reaction is on the sheet as a capability that is
not playable. Only unit tests cover it.

## Archdruid aging (#664)

`srd521.AdvanceBodyAge` ages a body one year per ten elapsed years for a Druid of
class level 20 and one per year otherwise. It keeps the actual years apart, and
carries the remainder so that splitting a span changes nothing. It reverses no
death and sets no clock. Edda records no character age, so nothing calls it yet.
