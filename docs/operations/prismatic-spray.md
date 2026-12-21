# Prismatic Spray (#1387–#1390)

In the isolated encounter fixture, choose Prismatic Spray, a level 7 or
higher slot and the ruled Cone. In the TUI use
`/spell prismatic-spray slot=7 1`. Review the area before confirming.
Cancel with `/cancel-spell` or commit with `/confirm-spell`. The preview
shows no roll and lets nobody pick a color. The server saves the original
result so a reconnect or retry does not cast again.

## Prepare the scene

The GM supplies the caster’s `srd521_spell_areas.prismatic-spray` Cone
with a size of 60 feet and distance 0. Each NPC in the area needs its
spell target and defense rulings, including the modifiers for Dexterity,
Constitution and Wisdom. The actor’s next turn determines when Violet
resolves, so use an active encounter.

Set `srd521_prismatic_destination` in the caster’s private stats to the
UUID of the GM’s destination location in the same campaign. Give the
origin and destination distinct, nonempty `srd521_plane` strings in their
location properties. The server checks the ruling before offering a cast
and checks the selected location again before transport. The destination
does not appear in the preview or public encounter.

## Resolve each creature separately

An 8 on the d8 means two rays. Reroll every further 8 until two colors
are known. The same color may occur twice. Each damaging ray rolls its
own dice, and one Dexterity save applies to both rays. A higher slot adds
no dice. Careful Spell and Heightened Spell use the area spell rules.
Empowered Spell is unavailable.

| d8 | Effect |
| --- | --- |
| 1–5 | Red deals Fire, Orange Acid, Yellow Lightning, Green Poison and Blue Cold. Each deals 12d6 on a failed save or half on a success. |
| 6 | A failed save imposes Restrained. At the end of each of the creature’s turns it makes a Constitution save. Three successes end the restraint. Three failures petrify the creature until a qualifying effect ends Petrified. Neither count resets on an opposite result. |
| 7 | A failed save imposes Blinded. At the start of the caster’s next turn, the target makes a Wisdom save. Either outcome ends this ray’s blindness. A failure also transports the target to the GM’s other plane. |
| 8 | Resolve two colors in the order rolled using the same initial save. |

Indigo records a separate save count for each ray. For a creature outside
initiative the server keeps the pending ray until the creature enters an
encounter. An NPC’s Petrified condition carries over to later encounters.
A trusted Greater Restoration effect clears it from both records. The
player-facing Greater Restoration fixture still targets owned characters.

Adapted from SRD 5.2.1 pp. 154–155 under CC BY 4.0. See the
[attribution and adaptation notice](../srd-5.2.1-conformance.md).
