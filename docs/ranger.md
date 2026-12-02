# Ranger fixture (#980, #981, #991, #992, #993, #1002, #1003, #1005)

Part of #2155. These run on the isolated [class feature fixtures](class-features.md):
an entitled Ranger of any level from 1 to 20, built the same way as the Fighter,
Bard, Cleric, Druid, Wizard and Sorcerer in [class resources](class-resources.md).
No player can reach one. Nothing here adds class creation, advancement, spell
casting or production eligibility.

## Entry

`stats.srd521` is a `ranger` build with the usual `features` object
(`profile: "class-features-isolated-v1"`, `isolated_entitlement: true`,
`armor_class`), `armor: "none"`, no `casting`, and none of the Fighter's, Bard's,
Sorcerer's or Wizard's fields. Hit Die is d10 with a fixed 6 per level after the
first. Saves are Strength and Dexterity.

| Field | Meaning |
|---|---|
| `slots_spent` | spent spell slots of levels 1 to 5 |
| `subclass` | `hunter`, from Ranger level 3 |
| `expertise` (on the build) | the skills Deft Explorer and Expertise doubled |

Any value outside the tables below makes the build unreadable; nothing is
repaired.

## First-character proficiencies and skills (#980, #981)

`srd521.PreviewClassOrigin` with `Class: "ranger"` previews one first-character
Ranger like the other martial classes: Strength and Dexterity saving throws,
Simple and Martial weapons, Light and Medium armor and Shields, and **three**
distinct class skills from Animal Handling, Athletics, Insight, Investigation,
Nature, Perception, Stealth and Survival. Each skill has one source, so a skill a
background, the Human species or Skilled already gave is refused instead of
counted twice. It grants no tool. Two or four skills, a skill off the list, a
tool and an order are refused. Every other class still chooses two skills. It
stores nothing.

## Spell slots (#1002)

The sheet lists slot levels 1 to 5 at the Ranger table's counts (2 first-level
slots at levels 1 and 2, up to 4/3/3/3/2 at levels 19 and 20). They are the full
caster table at half the Ranger level, rounded up (`srd521.RangerSlots`). A
Long Rest restores every spent slot; a Short Rest restores none. A slot above the
level's table, or a level 6 to 9 slot, makes the build unreadable.

`srd521.MulticlassSpellSlots` already combines classes: one Spellcasting class
uses its own table, two or more add the full caster levels and half the Paladin's
and Ranger's levels (each rounded up) and read the Multiclass Spellcaster table,
and a Warlock adds nothing. The Ranger is now one of the classes the isolated
[multiclass fixture](character-advancement.md) admits (Hit Die d10, fixed 6), so a Fighter 4
who enters the Ranger projects through that table. The entry names one new Ranger class skill (the Bard's entry names a skill and an instrument), and a skill already held, one off the Ranger list, none, or an instrument is refused. Preparation counts come from
the Ranger's own level (`MulticlassPreparation`), never the combined slots.

## Spell list (#1003)

`internal/rules/srd521/testdata/ranger_spell_list.json` holds the 48 Ranger
spells the pinned catalogue's class lists name (13, 15, 12, 5 and 3 of levels 1
to 5), each with level, school, casting time and the Ritual, Concentration and
Material flags, and the 11 Druid cantrips a Druidic Warrior Ranger may prepare.
`RangerListSpell` answers membership, `DruidicWarriorCantrips` lists the
cantrips and `RangerSpellAccess(id, druidicWarrior)` accepts a Ranger spell, or a
Druid cantrip only with the Druidic Warrior style. Fireball, a Wizard-only spell,
a Cleric cantrip and the empty ID are refused. A test compares every catalogue
spell with the list. Membership grants no casting, and it is separate from the
four-class list record. Limit: the list was built from the catalogue records'
printed class lists, not read again from the PDF.

## Extra Attack (#991)

From Ranger level 5 the Attack action on the Ranger's own turn makes two attacks
(`RangerAttacks`). `CharacterSheet.AttacksPerAction` takes the largest of the
Ranger's, Fighter's and Monk's counts, so Extra Attack never stacks. An
Opportunity Attack, a Reaction and a Bonus Action attack stay single attacks. The
encounter starts with the count; the Ranger's only attack today is the Unarmed
Strike.

## Roving (#992)

From Ranger level 6 the sheet's Speed is 40 feet (30 plus 10) with its own
derivation term, and `climb_speed` and `swim_speed` equal it. A Ranger at 0 Hit
Points is Unconscious, so all three are 0. The encounter's turn movement reads
the sheet Speed, so a level 6 Ranger starts with 40 feet. The fixture allows no
armor; the Heavy armor exception is not exercised. Climb and Swim Speeds are
shown on the sheet but no encounter reads them.

## Expertise (#993; #987 in part)

`ChooseDeftExplorerExpertise` records the one skill Deft Explorer doubles from
level 2. `ChooseRangerExpertise` records the two the Expertise feature doubles
from level 9. Each skill must be one the Ranger is proficient in and has no
Expertise in, the two must differ, and neither choice can be taken twice. The
build holds 0 or 1 Expertise skill from level 2 and 0, 1 or 3 from level 9. These
are rule functions; no action offers them yet. **Deft Explorer's two languages
are not played**, because Edda has no character language table, so #987 is not
complete.

## Hunter (#1005)

`subclass: "hunter"` needs Ranger level 3 in that class alone. `HunterIdentity`
runs the catalogue's `ranger/hunter/class-level` predicate on the class standing,
so the total character level and an unchosen subclass grant nothing, and a
Fighter, Wizard or other subclass is refused. The sheet then lists Hunter's Lore
and Hunter's Prey at 3, Defensive Tactics at 7, Superior Hunter's Prey at 11 and
Superior Hunter's Defense at 15. Their effects are not played.

## Spell casting

Casting is a separate isolated caster, not this fixture: see [Ranger
spells](spell-cohort.md#ranger-spells) (#1035, #1036, #1039, #1046, #1054, #1057,
#1058, #1059, #1062, #1066, #1072, #1075, #1083, #1086). This fixture still has
no `casting`.

## Tireless (#1000)

From Ranger level 10 the sheet lists Tireless and a `tireless` resource of
uses equal to the Wisdom modifier, at least 1. The `ranger-tireless` action is
a Magic action (in an encounter, on the Ranger's own turn and with its action;
Action Surge's extra action can't pay for it). It rolls 1d8, adds the Wisdom
modifier (at least 1 in total) and grants that many
[Temporary Hit Points](spell-cohort.md#temporary-hit-points). The features
object saves `tireless_spent`. A Long Rest restores every use; a Short Rest
restores none. The web action panel offers it under Class features; the TUI
has no class feature actions. Edda has no Exhaustion, so the Short Rest
Exhaustion reduction is not played.

## Not played

Favored Enemy and the Favored Enemy form of Hunter's Mark, Weapon Mastery, the Fighting Style, Druidic
Warrior's cantrip choice, the ability score increases, Tireless's Exhaustion reduction, Nature's
Veil, Feral Senses, Relentless Hunter, Precise Hunter, Foe Slayer, the Epic Boon
and the Hunter's feature effects are not played.

## Verification

- `internal/rules/srd521/ranger_test.go`: projection at all 20 levels, the slot
  table and rest recovery, Extra Attack, Roving, Expertise, Hunter, forged
  builds, the spell list against the catalogue, the multiclass slots and the
  first-character proficiencies.
- `internal/handlers/ranger_features_integration_test.go` (PostgreSQL): the
  attack count in an encounter and Roving's movement.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 24-26 and 57-61; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). The isolated
entitlement is an Edda adaptation. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
