# Failed save window (#743, #511)

SRD 5.2.1 PDF pp. 31-32 and 48; adapted, see [SRD 5.2.1
conformance](srd-5.2.1-conformance.md).

Some features act on a saving throw the character has just failed, once it
knows it failed. Edda opens a window for them on the
[declared saving throw](declared-saving-throw.md), the only saving throw whose
DC and outcome the player is told.

## When it opens

Confirming the declared save rolls the damage dice and the save as before. The
window opens when all of these hold:

- the save failed with a d20 roll (not a condition's automatic failure);
- the DC is known;
- no standing choice (Disciplined Survivor, Stroke of Luck) was made;
- the character has at least one feature that acts on it: Indomitable with a
  use left (isolated Fighter of level 9 or more), or a live Bardic Inspiration
  die it holds ([#511](bardic-inspiration.md)).

Then the declaration is consumed, the damage dice are kept, and **no damage
applies yet**. `stats.srd521_failed_save` holds the window: the action ID, the
declaration's ID and the receipt so far. The receipt's `waiting` lists the
choices, and the sheet shows `failed_save` (ability, total, DC). Until the
player chooses, every other action of that character is unavailable with the
reason that the failed save waits.

Otherwise the damage applies at once, as before.

## Choices

Action `failed-save-choice` with `entry_id`:

| Entry | What happens |
| --- | --- |
| `indomitable` | Rerolls the save with the Fighter level added; the new roll stands even if worse. Spends one use. |
| `bardic-inspiration` | Rolls the held die and adds it to the failed total; the save succeeds if the new total meets the DC. The die is removed from the character when rolled, whatever the outcome. |
| `dark-ones-own-luck` | A Fiend Patron Warlock of level 6 or more rolls 1d10 and adds it; the save succeeds if the new total meets the DC. Spends one use ([Warlock](warlock-features.md#fiend-patron-dark-ones-own-luck-1499)). |
| `boon-of-fate` | Boon of Fate's Improve Fate rolls 2d4 and adds it; the save succeeds if the new total meets the DC. Spends its one use until Initiative or a finished rest ([Epic Boons](feat-selection.md#epic-boons-395-396-397-398-399-400)). |
| `accept` | The failure stands. Nothing is rolled or spent. Always available, even after the die expired. |

One choice closes the window: a die that still leaves the save failed does
not then offer Indomitable. The receipt is the declared save's own
(`srd_save_damage`), with `indomitable`, `bardic_inspiration` or
`dark_ones_own_luck` recording the change. The spent use or die, the closed window and the damage save in one
transaction, and a retry with the same action ID returns the saved receipt.

## Controls

- **Web.** While a failed save waits, the action menu shows a group with the
  choices the character has; the preview says which are unavailable.
- **TUI.** `/saving-throw indomitable`, `/saving-throw bardic-inspiration`,
  `/saving-throw dark-ones-own-luck`, `/saving-throw boon-of-fate` or `/saving-throw accept` previews a choice; `/confirm-saving-throw` commits it.

## Not covered

- **Tactical Mind (#738)** and **Peerless Skill (#525)** act on a failed ability
  check (Peerless Skill also on an attack roll). The only ability check with a
  known outcome is the Fighter 2 Easy Athletics fixture, which keeps its own
  Tactical Mind window; Edda's attack resolves in one step. Neither uses this
  window yet.
- A Bardic Inspiration die on an ability check or attack roll, for the same
  reason.
- Disciplined Survivor and Stroke of Luck stay standing choices made before the
  roll.
