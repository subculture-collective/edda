# Failed save window (#743, #511, #738, #812, #1125, #1499)

SRD 5.2.1 PDF pp. 31-32 and 48; adapted, see [SRD 5.2.1
conformance](srd-5.2.1-conformance.md).

Some features act on a saving throw the character has just failed. When an
action of the character makes it fail such a save, the action stops there, the
player chooses, and the action goes on. [Three more kinds of roll](#other-rolls-that-wait)
stop an action in the same way.

## When it opens

The window opens on a failed saving throw when all of these hold:

- the save belongs to the character whose player confirmed the action: its own
  spell or move, or what the creatures do in the turns that follow the end of its
  turn;
- it failed with a d20 roll, not through a condition that fails it without one;
- the character has at least one feature that can still act on it (below).

That covers saves against a creature's attack, trait, spell or area, Concentration
saves, Death Saving Throws, Relentless Rage, Counterspell, ice, travel, deep water,
Contact Other Plane, a [save the story asks
for](srd-5.2.1-story-turns.md#checks-the-story-asks-for) and the [declared saving
throw](declared-saving-throw.md).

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
| `scarab-of-protection` | For a failed save against a Necromancy spell or a harmful effect of an Undead: an attuned [Scarab of Protection](item-activation.md#items-against-attacks-and-magic) turns it into a success. Takes a Reaction and spends one charge. |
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

## Other rolls that wait

**A failed ability check of the character**, when the player is told that it failed: a
check the story asks for, first aid, reading a scroll, copying a spell, Dispel Magic,
tools, a lock outside a fight, a swim, a fall into water, a journey, a search of an
illusion, an escape from a zone. The choices are those of the [failed roll
window](failed-roll-window.md#choices) with what they spend there: `bardic-inspiration`,
`peerless-skill`, `tactical-mind`, `dark-ones-own-luck`, `boon-of-fate`,
`stroke-of-luck`, `heroic-inspiration` and `accept`. A sheet roll that nobody asked for
has no outcome, so it doesn't wait. The player reads the DC only where the rules show
it, so never for a check the story asks for.

**A missed attack roll of the character** that the [failed roll
window](failed-roll-window.md) doesn't reach: an Unarmed Strike, a spell attack, an
attack in another shape, Cleave's second attack, a weapon attack made as a Reaction or
outside a fight. The choices are that window's own, with what they spend there:
`bardic-inspiration`, `peerless-skill`, `boon-of-fate`, `stroke-of-luck`,
`heroic-inspiration`, `boon-of-combat-prowess` and `accept`. An action with several
attack rolls, such as a Flurry of Blows or Eldritch Blast, asks after each miss.

**A D20 Test of another creature**, for a character with Boon of Fate's Improve Fate
unspent, or a College of Lore Bard with [Cutting
Words](bardic-inspiration.md#cutting-words-519), a use of Bardic Inspiration and its
Reaction, when all of these hold:

- the creature is in the fight, within 60 feet of the character, and not one the
  character only hears. Cutting Words needs a creature the character sees;
- it is an ally that failed or a foe that succeeded. Cutting Words answers only foes,
  and no saving throw;
- 2d4, or the Bardic Inspiration die, could change the outcome. A natural 1 or a
  Critical Hit on an attack roll can't change. Cutting Words can always lower the
  damage of a foe's hit.

It covers attack rolls of creatures against each other, their saving throws, and their
checks against a DC of the character, such as a search for a hidden character or an
escape from an effect. A foe's attack that hits the character has [its own
window](feat-selection.md#epic-boons-395-396-397-398-399-400).

| Entry | What happens |
| --- | --- |
| `boon-of-fate` | Rolls 2d4 and adds it to an ally's roll or subtracts it from a foe's. Spends the use. |
| `cutting-words` | Rolls the Bardic Inspiration die and subtracts it from a foe's roll. Spends the Reaction and a use. |
| `cutting-words-damage` | The hit stands, and the die comes off its damage, to a minimum of 0. Spends the same. |
| `accept` | The roll stays as it is. |
| `accept-all` | It stays, and nothing more is asked about other creatures' rolls in this action. |

The player reads that the creature succeeded, failed or hit whom, never its total. The
question about a hit comes before its damage is rolled.

## How an action waits

Confirming the action rolls its dice until the roll that waits. Then the whole
transaction is undone, and `stats.srd521_held_save` keeps the request, every die it
rolled and the answers so far. Nothing of the action has happened: no spell slot,
movement or damage. Clients get `failed_save` on the sheet (`ability`, `total`, `dc`
if known, `text` and `choices`) and never the dice or the request. `ability` is empty
for a check, an attack and another creature's roll, whose `total` is also 0.

Until the player chooses, every other action and every story turn is refused with
the reason that a roll waits. A reload shows the choice again.

The choice confirms the held action again. The kept dice come first and give the
same rolls, the answer applies to the roll, and new dice follow. The use or die, the
action and the closed window are saved in one transaction, and a retry with the same
action ID returns the saved receipt. The receipt lists what the features did to
saves and other creatures' rolls under `answered_saves`; an attack's own receipt has
`answered` and a check's `roll_choice`. The narrative says it.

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
- **TUI.** The terminal says that a roll waits. `/answer` lists the answers,
  `/answer NUMBER` previews one and `/confirm-answer` takes it. `/saving-throw` also
  takes the entries above as words, with `/confirm-saving-throw`.

## Not covered

- The character's own failed Hide and Escape checks and its missed weapon attack on
  its own turn have the [failed roll window](failed-roll-window.md).
- The checks to influence an animal under Speak with Animals and to spot a message in
  Druidic, a Dispel Magic that a glyph casts, and a Charisma check under Glibness, whose
  15 is a choice of its own.
- The Scarab of Protection on a save against a declared effect.
- Improve Fate on Initiative, on a roll outside a fight, and on what a creature rolls
  long after the action (a glyph's save, a repeated save days later).
- [Countercharm](countercharm.md) is a Reaction that comes after the failure stands.
- A creature decides by itself whether to use a held Bardic Inspiration die
  ([companions](bardic-inspiration.md#companions)).

## Verification

- `internal/rules/srd521/save_window_test.go`, `failed_save_test.go`,
  `held_rolls_test.go`,
  `failed_check_test.go`.
- `internal/handlers/held_save_integration_test.go`, `held_rolls_integration_test.go`,
  `failed_check_integration_test.go`,
  `monk_focus_features_integration_test.go`, `rogue_integration_test.go`,
  `rings_integration_test.go` (PostgreSQL).
- `frontend/tests/FailedSaveChoice.test.tsx`, `tui/save_damage_test.go`.
