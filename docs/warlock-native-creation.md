# First-level Warlock

A Warlock is made like every other class: see
[Creating a level 1 character](class-creation.md). This page covers what is
particular to it.

API clients can still send the older request, `rules_choices.warlock` with
`alignment`, two class skills, one invocation, two cantrips and two prepared
spells. It makes a Human Soldier Warlock and nothing else. New clients should
send `rules_choices.choices`, which also takes the other backgrounds.

The Warlock uses the fixed standard array, two standard languages and a d8 Hit
Die. It has no Pact Magic and no inventory until one package is confirmed.

Confirming the package turns on Charisma Pact Magic and saves the class and
spell choices. Package A gives 15 GP and its listed items, with the Scholar's
Pack unpacked, including the second Book and ten Oil. Package B gives 100 GP and
nothing else. No item is equipped, burning or held. Level 2 follows at 300 XP
with [its own choices](character-advancement.md#warlock-levels-2-through-20-15591577).

The shared Warlock engine decides which spells can be cast, and handles Pact
Magic recovery on a Short Rest, the chosen invocation and each spell effect.
Effects it doesn't support stay unavailable. Source: SRD 5.2.1 pp. 70–71 and 99,
adapted; see [SRD 5.2.1 conformance](srd-5.2.1-conformance.md) for CC-BY-4.0
attribution.
