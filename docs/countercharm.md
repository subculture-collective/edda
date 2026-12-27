# Countercharm (#522)

A Bard of level 7 or higher can spend a Reaction after the Bard or another
creature within 30 feet fails a saving throw against an effect that applies
Charmed or Frightened. The creature rerolls with Advantage and keeps the
higher of two new d20s. The Bard keeps all Bardic Inspiration uses. These
rules are adapted from SRD 5.2.1 PDF p. 33. See [attribution](srd-5.2.1-conformance.md).

## In a fight

When a creature's effect asks the Bard for such a save and the save fails, the
effect waits before it takes hold, and the creature's turn waits with it. The
narrative says what waits. The Bard answers or declines; nothing else can be done
first.

- **Answer.** The Reaction is spent and the save is rolled again, with the same
  modifier and DC. The new result counts, whatever it is: a success does what a
  success against that effect does, and a failure applies the condition.
- **Decline.** Nothing is spent and no die is rolled. The first save stands.

Then the creature's turn goes on where it stopped.

Two effects wait for it: the Mummy's [Dreadful Glare](mummy-glare.md) and the
Quasit's Scare. The GM's own Quasit uses Scare only when its ruling gives it that
tactic, so in a story it is the Mummy that brings Countercharm up.

It is not offered when:

- the Bard's Reaction is spent, or the Bard is Incapacitated;
- the Bard is a cloud of mist, or a cloud under Wind Walk;
- the Bard is immune to the condition, so there is nothing to prevent;
- the save failed by itself, without a roll.

If something gives the save Disadvantage, it cancels Countercharm's Advantage and one
new d20 is rolled.

## Controls

- **Web.** The combat view shows the failed save with the buttons Preview
  Countercharm and Preview decline. The character action menu lists both too.
- **Terminal.** `/fight countercharm` or `/fight decline`, then `/confirm-fight` or
  `/cancel-fight`.

The receipt shows the condition, both new dice, the kept die, the total and the
outcome.

## Not covered

- Only the Bard's own saves wait. No foe asks an ally for such a save yet.
- Heart Sight and the Sprite's bow don't wait. Heart Sight charms nobody, and the
  bow charms without a save.
- Spells that foes cast charm or frighten nobody yet.

## Code and tests

`srd521.ResolveCountercharm` holds the rule. `internal/engine/countercharm.go` holds
an effect back and settles it, `combat.CharmTrigger` is what waits, and
`internal/game/countercharm.go` writes the preview. Tests:
`internal/rules/srd521/countercharm_test.go`,
`internal/handlers/countercharm_integration_test.go` and
`frontend/tests/browser/countercharm.spec.ts`.
