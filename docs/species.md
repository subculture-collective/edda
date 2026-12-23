# Species

A character is one of the nine species of the SRD 5.2.1 (PDF pp. 83–86;
attribution is in [SRD 5.2.1 conformance](srd-5.2.1-conformance.md)). The player
picks it, and what it chooses, when [creating the character](class-creation.md).

| Species | Speed | Darkvision | Resistance | The player picks |
|---|---|---|---|---|
| Dragonborn | 30 feet | 60 feet | the ancestry's damage type | Draconic Ancestry |
| Dwarf | 30 feet | 120 feet | Poison | nothing |
| Elf | 30 feet; Wood Elf 35 | 60 feet; Drow 120 | none | Elven Lineage, a skill, a spellcasting ability |
| Gnome | 30 feet | 60 feet | none | Gnomish Lineage, a spellcasting ability |
| Goliath | 35 feet | none | none | Giant Ancestry |
| Halfling | 30 feet | none | none | nothing |
| Human | 30 feet | none | none | size |
| Orc | 30 feet | 120 feet | none | nothing |
| Tiefling | 30 feet | 60 feet | the legacy's damage type | Fiendish Legacy, a spellcasting ability, size |

## How it is saved and derived

`srd521.species` in the character's `stats` holds the species' `id`, its
`lineage` (or ancestry or legacy), the `ability` of its spells, the `cantrip` a
High Elf has changed to, and `used`, the spent uses of each limited trait. The
sheet derives everything else from the table in
[species.go](../internal/rules/srd521/species.go) each time. A character made
before species were open has no such record and is a Human.

- Each trait is a capability on the sheet. A limited one is also a resource,
  with the trait's ID.
- `resistances` on the sheet, whether from the species, the class or a spell,
  are applied to every damage roll the character takes.
- Advantage on saving throws from Dwarven Resilience, Fey Ancestry, Brave and
  Gnomish Cunning applies wherever the server rolls such a save.
- A Human gains Heroic Inspiration when a Long Rest finishes, unless they
  already hold it.
- In a [Wild Shape form](class-resources.md) a Druid keeps none of the species'
  Resistances, save Advantages or active traits, because the Beast's statistics
  replace them. They return when the form ends. The added Hit Points and the
  species spells are not taken away, and an Elf's Long Rest still takes 4 hours,
  because the Druid can leave the form before it rests. Edda still lets the Druid
  see with the species' Darkvision, not with the Beast's.

## Species spells

Lineage and legacy spells are always prepared, for every class. The level 3 and
level 5 spells arrive at those character levels. Each can be cast once without a
spell slot, and again after a Long Rest; a character with spell slots can also
spend one. The spell list shows both ways. A cast without a slot is named
`<spell>:species` in requests, and its resource is `species-spell-<spell>`.

Hellish Rebuke is a Reaction, so an Infernal Tiefling is asked after a hit that
damages them. In the terminal app that is `/fight rebuke`.

## Active traits

- [Dragonborn and Orc](species-traits-dragonborn-orc.md): Breath Weapon,
  Draconic Flight, Adrenaline Rush and Relentless Endurance.
- [Dwarf, Elf and Gnome](species-traits-dwarf-elf-gnome.md): Stonecunning,
  Trance, the High Elf's changing cantrip and the Rock Gnome's clockwork devices.
- [Goliath](species-traits-goliath.md): the six Giant Ancestry benefits and Large
  Form.
- [Halfling](species-traits-halfling.md): Luck, Naturally Stealthy and Halfling
  Nimbleness.
