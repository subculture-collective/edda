# Declared saving throw (#440, #804)

The server declares one effect that the character saves against for half
damage. It exists so that Edda has a confirmed Dexterity save for half, which
[Danger Sense and Evasion](class-features.md) need.

**No player can reach it in production.** Unlike a [declared fall](declared-fall.md),
it has no GM ruling or other API. Only stored test data writes it, and the model
cannot: the player-stat tool only changes existing integer stats.

## Declaration

`player_characters.stats.srd521_save_damage`:

```json
{"id": "s1", "ability": "dexterity", "dc": 14, "dc_known": true,
 "on_success": "half", "damage_type": "fire", "dice_count": 2, "die_sides": 6}
```

Every field is required. `ability` is any of the six, `dc` is 1 through 30,
`on_success` must be `half`, `dice_count` is 1 through 40 and `die_sides` is 4,
6, 8, 10 or 12. One effect has one damage type and no modifier. An unknown field
or a failed check keeps the action unavailable with a reason and no roll.

When `dc_known` is `false`, the DC stays out of the sheet, the preview, the
receipt, the narrative and the character response, which omits the raw
declaration in every case.

## Preview and confirmation

The intent is `save-damage-resolve` with `entry_id` set to the declaration's
`id`. It takes no skill, target or other choice. The preview states the dice and
which of the character's own features and Resistances apply. It rolls nothing.
Its revision covers the declaration, the character snapshot, the saved
conditions and a live Bless.

A saving throw is not an action, so an Incapacitated character can make it. An
Unconscious, Paralyzed or Stunned character fails a Strength or Dexterity save
without a d20, and a Restrained one has Disadvantage on a Dexterity save. It is
unavailable during an encounter and at 0 HP. A Strength or Dexterity save is
also unavailable in untrained Heavy armor, as on the isolated Fast Movement
Barbarian.

Confirmation rolls the damage dice, then the save. In one transaction it removes
the declaration, applies [Evasion and then Resistance](damage-resistance.md),
saves HP, makes a caster's Concentration save, applies what dropping to 0 HP
does, and records the `srd_save_damage` receipt and the session log. A retry
with the same action ID returns the saved receipt without rolling. A failure
with a known DC, for a character with Indomitable or a held Bardic Inspiration
die, applies no damage yet: it opens the [failed save
window](failed-save-window.md).

## Controls

- **Web.** The Character tab shows the waiting effect, and the action menu
  offers to make the save. The receipt shows in the action panel and the
  narrative feed.
- **TUI.** `/saving-throw` previews it, `/confirm-saving-throw` commits and
  retries with the same action ID, and `/cancel-saving-throw` drops the preview
  and leaves the effect declared. The commands take no arguments;
  [`/as`](tui-characters.md) chooses another character.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 7, 16-17 and 191). The stored
declaration, the single damage type, the encounter and 0 HP limits and the
optional hidden DC are Edda adaptations. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
