# Failed save window (#743, #511, #812, #1125)

SRD 5.2.1 PDF pp. 31-32 and 48; adapted, see [SRD 5.2.1
conformance](srd-5.2.1-conformance.md).

Some features act on a saving throw the character has just failed. When an
action of the character makes it fail such a save, the action stops there, the
player chooses, and the action goes on.

## When it opens

The window opens on a failed saving throw when all of these hold:

- the save belongs to the character whose player confirmed the action: its own
  spell or move, or what the creatures do in the turns that follow the end of its
  turn;
- it failed with a d20 roll, not through a condition that fails it without one;
- the character has at least one feature that can still act on it (below).

That covers saves against a creature's attack, trait, spell or area, Concentration
saves, Death Saving Throws, Relentless Rage, Counterspell, ice, travel, deep water,
Contact Other Plane and the [declared saving throw](declared-saving-throw.md).

A declared save whose DC the player doesn't know has no outcome the player is told,
so no window opens for it. A save rolled in a story turn or by the owner's tools (such as the malnutrition
save) opens no window, and neither does a save of another character in the party.
Those failures stand.

## Choices

Action `failed-save-choice` with `entry_id`:

| Entry | What happens |
| --- | --- |
| `indomitable` | Rerolls the save with the Fighter level added; the new roll stands even if worse. Spends one use. |
| `disciplined-survivor` | A Monk of level 14 or more rerolls the save; the new roll stands even if worse. Spends 1 Focus Point. |
| `stroke-of-luck` | A level 20 Rogue's d20 becomes a 20. That isn't an automatic success: the new total must meet the DC. Spends the use until a finished rest. |
| `bardic-inspiration` | Rolls the held die and adds it. The die is expended when rolled, whatever the outcome. |
| `dark-ones-own-luck` | A Fiend Patron Warlock of level 6 or more rolls 1d10 and adds it. Spends one use ([Warlock](warlock-features.md#fiend-patron-dark-ones-own-luck-1499)). |
| `boon-of-fate` | Boon of Fate's Improve Fate rolls 2d4 and adds it. Spends its one use until Initiative or a finished rest ([Epic Boons](feat-selection.md#epic-boons-395-396-397-398-399-400)). |
| `heroic-inspiration` | Rerolls the d20; the new face counts even if lower. Offered only when the save rolled one d20. Spends [Heroic Inspiration](heroic-inspiration.md). |
| `ring-of-evasion` | For a failed Dexterity save: a worn, attuned [Ring of Evasion](item-activation.md#rings-that-act-by-themselves) turns it into a success. Takes a Reaction and spends one charge. |
| `accept` | The failure stands. Nothing is rolled or spent. |

- The server lists only what the character has and can still pay for.
- One choice closes the window of that save: a die that leaves the save failed does
  not then offer Indomitable. A later failed save in the same action opens its own
  window.
- A Death Saving Throw with a natural 1 fails twice whatever is added, so the
  features that add a die aren't offered for it. A reroll or a 20 replaces the 1.
- The player learns the DC only where the rules show it: for Concentration, a Death
  Saving Throw and a declared save with a known DC. Otherwise the window names the
  save, what it is against and the total.

## How an action waits

Confirming the action rolls its dice until the failed save. Then the whole
transaction is undone, and `stats.srd521_held_save` keeps the request, every die it
rolled and the answers so far. Nothing of the action has happened: no spell slot,
movement or damage. Clients get `failed_save` on the sheet (`ability`, `total`, `dc`
if known, `text` and `choices`) and never the dice or the request.

Until the player chooses, every other action and every story turn is refused with
the reason that the failed save waits. A reload shows the choice again.

The choice confirms the held action again. The kept dice come first and give the
same rolls, the answer applies to the save, and new dice follow. The use or die, the
action and the closed window are saved in one transaction, and a retry with the same
action ID returns the saved receipt. The receipt lists what the features did under
`answered_saves`, and the narrative says it.

If the held action can no longer be done, for example because the owner ended the
fight, it is dropped: nothing of it happens and nothing is spent.

The declared saving throw keeps its older window in `stats.srd521_failed_save`: the
damage dice are rolled and shown, and the damage waits. Its receipt is
`srd_save_damage`, with `indomitable`, `survivor`, `stroke_of_luck`,
`bardic_inspiration`, `dark_ones_own_luck`, `improve_fate`, `heroic` or `ring`
recording the change.

## Controls

- **Web.** In a fight the choice takes the place of the action menu, before any
  other choice that waits. Outside one it is the first group of the action menu.
- **TUI.** The terminal says that a save waits. `/answer` lists the answers,
  `/answer NUMBER` previews one and `/confirm-answer` takes it. `/saving-throw` also
  takes the entries above as words, with `/confirm-saving-throw`.

## Not covered

- A failed ability check or missed attack roll has its own
  [failed roll window](failed-roll-window.md).
- [Countercharm](countercharm.md) is a Reaction that comes after the failure stands.
- A creature decides by itself whether to use a held Bardic Inspiration die
  ([companions](bardic-inspiration.md#companions)).

## Verification

- `internal/rules/srd521/save_window_test.go`, `failed_save_test.go`.
- `internal/handlers/held_save_integration_test.go`,
  `monk_focus_features_integration_test.go`, `rogue_integration_test.go`,
  `rings_integration_test.go` (PostgreSQL).
- `frontend/tests/FailedSaveChoice.test.tsx`, `tui/save_damage_test.go`.
