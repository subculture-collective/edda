# Empowered Spell: optional post-damage choice

Adapted from SRD 5.2.1, pp. 66–67; attribution and adaptation terms are in
[SRD conformance](srd-5.2.1-conformance.md).

The isolated actual Sorcerer can choose whether to Empower **after** seeing
the original damage dice of a supported one-target, instantaneous spell
attack (Fire Bolt, Ray of Frost, Shocking Grasp, Poison Spray, Ray of Sickness).
Only the originating caster's active own encounter turn against one known foe
qualifies. An ordinary cast, or a cast with the already-paid Subtle or Distant
Spell option, can open this window. The original action and slot are already
paid; no damage or source rider has applied. Choose distinct printed damage
die ordinals up to max(1, Charisma modifier) or explicitly accept the original
damage. One Sorcery Point pays the reroll, and every new face stands even when
worse. Critical-hit dice remain part of the original set. The decision closes
the window and applies damage and the original source's rider exactly once.

The trusted TUI uses `/empowered-reroll 1,2` or `/empowered-decline`, followed
by `/confirm-spell`. The web exposes the typed original dice and limits
selection to actual ordinals. Both use the existing durable prepared-action
receipt and same-ID retry. A changed or no longer known target requires a
fresh valid preview before either settlement; it is never replaced silently.

Area saves, multiple targets/rays, transmuted, delayed and variable damage,
additional damage riders (such as Hex and the necrotic Bestow Curse), and
outside-encounter casts do not open this optional window. The older explicit
preselection compatibility path is **not** this qualification: it still
automatically chooses low dice and must not be cited as proof of the
post-dice choice. No broad spell admission, other casting options, or class
entitlement is added.
