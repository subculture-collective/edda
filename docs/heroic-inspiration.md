# Heroic Inspiration (#774)

SRD 5.2.1 PDF pp. 47–49 and Rules Glossary p. 183; adapted, see [SRD 5.2.1
conformance](srd-5.2.1-conformance.md).

A character holds Heroic Inspiration or does not: one durable flag, never more
than one. Immediately after rolling a die it owns, the character may spend the
flag to reroll that single die and must keep the new face, even a worse one.

## State

| Key in `player_characters.stats` | Meaning |
| --- | --- |
| `srd521_heroic_inspiration` | `true` while held; absent or `false` otherwise. Any other value is refused. |
| `srd521_heroic_window` | the one open chance: the roll's action ID, its die role, its history turn and its public receipt |

**Nothing grants it.** No creation, advancement, import or rule writes the flag.
Champion's grant and Human Resourceful are separate producers (#751, #333).
`srd521.GainHeroicInspiration` is the gain rule they must call: a character who
lacks it holds it; one who already holds it loses the new gain unless it is
explicitly given to another owned character who lacks it. Nothing stockpiles and
the held one never moves.

## The window

A confirmed ability check or saving throw that rolls one d20 opens a window when
the owner holds the flag. The window stores only what the player saw: the die,
the modifier and the total. A check's DC and outcome stay undisclosed, and the
reroll reveals neither.

The window belongs to that roll's own history turn. Any later confirmed action
adds a turn and ends it, so there is no reroll of an older die and none after an
intervening roll or action. A new preview after that is unavailable, and an old
preview is refused with no roll.

The action `heroic-inspiration` takes `entry_id` `use` or `decline`:

- **use** rolls one d20, swaps it for the old face, and keeps the new total
  (`old total − old face + new face`, so a modifier or Bless die stays). It
  spends the flag and closes the window. The receipt holds the original and the
  final roll.
- **decline** rolls nothing, spends nothing and closes the window.

Preview rolls and writes nothing. Confirmation writes the flag, the window, the
receipt and the history in one transaction; a replay returns the saved receipt
without rolling.

## Qualified die roles

Only two roles have an adapter: the single d20 of an ordinary ability check and
of an ordinary saving throw. A roll with Advantage or Disadvantage (two dice), a
roll made without a die, and a total that a feature replaced (Indomitable Might)
open no window. These roles stay unavailable until their resolver is qualified:
weapon attack d20, weapon damage dice, healing dice, Fighter advancement d10 and
feat or resource dice.

A missed attack or failed check in a fight and a failed saving throw offer Heroic
Inspiration in the [failed roll window](failed-roll-window.md) and the [failed save
window](failed-save-window.md), when they rolled one d20.

## Controls

- **Web.** A character who holds the flag has a "Heroic Inspiration" group in the
  action menu: reroll or keep the roll just made.
- **TUI.** The terminal offers the reroll after the roll; `/answer 1` takes it and
  `/answer 2` keeps the roll.

## Not covered

- The other die roles above, and a window in an active encounter (ordinary
  checks do not run there).
- A browser journey for the reconnect case.
- Any source of the flag.
