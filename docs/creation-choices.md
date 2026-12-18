# Starting equipment and subclass choices

Class starting equipment (#433, #554, #635, #730, #785, #982, #1762, #1177) and the level 3
subclass (#442, #517, #567, #651), from SRD 5.2.1 PDF pp. 28–43, 57, 64 and 77.
CC-BY-4.0 attribution and Edda's adaptations are in
[SRD 5.2.1 conformance](srd-5.2.1-conformance.md).

## Who can make which choice

| Choice | Who |
| --- | --- |
| Cleric package `a` or `b` | Every player, in SRD 5.2.1 creation of the Human Acolyte Cleric (web and API) |
| Barbarian, Druid, Fighter, Ranger, Sorcerer or Wizard package | Entitled level 1 test characters only |
| Path of the Berserker, College of Lore, Life Domain, Circle of the Land, Warrior of the Open Hand, Oath of Devotion, Draconic Sorcery, Evoker, Hunter, Thief, Fiend Patron | Entitled level 3 test characters only |

Creation admits only the Human Soldier Fighter and the Human Acolyte Cleric. Each
other class waits for its qualification gate (for example #498 for the
Barbarian and #551 for the Cleric's levels), so no creation or advancement path
writes the test fixtures.

The TUI's campaign setup creates characters without SRD 5.2.1 rules. It says
there that it offers no Cleric package.

## Cleric creation

`character_profile.rules_choices.equipment` on
`POST /api/v1/campaigns/start/world` takes `a` or `b`. Leaving it out takes `b`,
which is what the Cleric started with before this choice. The web confirmation
step offers both. Any other value, or a package on the Fighter, creates nothing.
The character interview can't pick a package.

Both keep Acolyte's equipment and 8 GP.

- `a`: Chain Shirt, Shield, Mace, Holy Symbol, Priest's Pack and 7 GP, for 15 GP
  in one coin record. The shirt and Shield start worn (Armor Class 16); the Mace
  does not, so one hand stays free for spell components. The Shield can be taken
  off and put on with the equipment action. The shirt can't.
- `b`: 110 GP, for 118 GP in one coin record (Armor Class 11).

The grant is part of the creation transaction. Edda grants no mastery or item
effect for any package item.

## The test fixtures

A build with `srd521.creation_choices` (profile `creation-choices-isolated-v1`,
`isolated_entitlement: true`) is projected only as this fixture. It derives
abilities, saves, skills, Hit Points, Initiative and Hit Dice. It derives no
Armor Class, because some of these classes replace the unarmored formula, and it
has no attack, spell, rest, advancement or class feature.

Its sheet lists the open options in `creation_choices`. Each one uses the
ordinary action preview and confirmation, with `kind` `starting-equipment` or
`choose-subclass` and the option's `entry_id`. The preview writes nothing.
Confirmation saves the choice, any items and the receipt in one transaction, and
the choice can't be changed.

- **Starting equipment** adds the package's items, unequipped, and one coin
  record. A character that already has a coin record is refused.
- **Subclass** records the catalogue features at or below the character's level
  in that class, as read-only capabilities. Their effects are separate work. The
  Circle of the Land's four land spell lists are not granted: they depend on a
  later land choice.

[Feat selection](feat-selection.md) uses the same preview, confirmation and
receipt on its own isolated fixture.

In the web app the options are in the sheet's action menu. In the TUI:
`/choices`, `/choose <name>`, then `/confirm-choice` or `/cancel-choice`.

The Wild Shape equipment options that #635 also lists (wear, merge or fall) need
Wild Shape, which Edda doesn't have. They are not implemented.

## Barbarian skill provenance (#430)

`srd521.PreviewBarbarianOrigin` validates one Barbarian creation combination
and returns each skill proficiency with its single source: the background's
two skills, the Human Skillful skill, the three skills of a Skilled origin feat
(optional), and the two Barbarian class skills from Animal Handling, Athletics,
Intimidation, Nature, Perception and Survival (PDF pp. 19–23, 28, 83 and
86–87). It also keeps the background's tool and origin feat apart from class
grants.

The source has no rule that swaps a proficiency you already have, so every
duplicate choice is rejected rather than replaced or counted twice; each skill
appears once and its Proficiency Bonus is added once. Other species, unknown
backgrounds, unknown skills, Skilled tool choices and the wrong number of class
skills are rejected. The function is a pure preview: it stores nothing,
creates no Barbarian, applies no species or feat effect and is not yet reached
by any web or terminal path. Barbarian creation (#467) remains unavailable.

## Primal Knowledge skill (#443)

`srd521.PreviewPrimalKnowledgeSkill` adds the one extra skill a Barbarian of
level 3 or more gets from Primal Knowledge (PDF p. 29) to a previewed Barbarian
combination. It must be one of the six Barbarian class skills the combination
does not already hold. An owned skill, a skill off the list, level 2, a second
Primal Knowledge skill and a combination of another class are refused. The new
skill's source is `barbarian/primal-knowledge`, and the earlier skills keep
theirs. It is a pure preview like the one above: it stores nothing, and the
Strength substitution is a separate rule.

## Monk starting equipment (#785)

The Monk's package A (PDF p. 49) is a Spear, 5 Daggers, one tool the Monk is
proficient in, an Explorer's Pack and 11 GP; package B is 50 GP. The tool is one
of the Monk's Artisan's Tools or Musical Instrument options. The fixture's
`creation_choices.tool` records the proficient tool. The sheet offers package A
only when it is set, with that one tool. `StartingEquipmentFor(class, id, tool)`
refuses a tool that is not an option, a tool in package B and a tool for any
other class. A Monk with no recorded tool is offered package B alone, and a Monk
that took package B keeps the proficiency. Items start unequipped, and the
one-package, one-coin-record and atomic confirmation rules above apply.

## Bard first-class admission (#508, #529)

The level 1 Bard fixture checks each skill against its source. A Human
retains the two background skills and the Human Skillful choice, then
selects three distinct class skills from all 18 skills. A duplicate
proficiency blocks admission. The fixture also records three distinct
musical instrument proficiencies, two cantrips and four level 1 spells
from the Bard list. Each spell needs an implemented casting contract.

Package A grants Leather Armor, two Daggers, one chosen Musical Instrument,
an Entertainer's Pack and 19 GP. The instrument can differ from all three
proficiencies. Package B grants 90 GP and requires no equipment instrument.
Neither package equips an item automatically.

Confirmation checks the entire selection again, grants exactly one package
and activates the isolated Bard feature and casting records. The
`srd521_bard_admission` record retains the origin, skills, instruments and
initial spells. Cancelling leaves the fixture unchanged. A retry returns
the saved receipt without granting another package.

## Sorcerer first-class admission (#1175, #1220)

The level 1 Sorcerer fixture retains the Human origin's background skills and
Skillful choice, then selects two distinct class skills. It records four
distinct Sorcerer cantrips and two distinct level 1 Sorcerer spells. Every
spell must be on the printed Sorcerer list and have an implemented casting
contract.

Package A grants a Spear, two Daggers, an Arcane Focus (crystal), a
Dungeoneer's Pack and 28 GP. Package B grants 50 GP. Neither package equips
an item automatically. Confirmation rechecks the saved origin and spell
selection, grants one package and activates the isolated Sorcerer feature and
casting records. The `srd521_sorcerer_admission` record retains the origin,
skills and initial spells. Cancelling changes nothing and a retry returns the
saved receipt without adding another package.

## Paladin starting equipment (#853)

The Paladin's package A (PDF p. 53) is Chain Mail, a Shield, a Longsword, 6
Javelins, a Holy Symbol, a Priest's Pack and 9 GP; package B is 150 GP. The level
1 creation fixture offers each once and takes no tool. `StartingEquipmentFor`
returns exact copies of those two packages and nothing else: a mixed bundle, a
third package, a tool and a changed quantity or amount are never offered. The
package grants inventory and gold only. A test compares both packages with the
pinned Paladin catalogue. At level 3 the fixture offers the Paladin its one subclass,
the Oath of Devotion (#866): its five features at or below level 3 are recorded and
not yet played, and the choice cannot be changed. The one-package and atomic
confirmation rules above apply.

## Fighter starting equipment (#730)

The Fighter has three packages (PDF p. 47). A is Chain Mail, a Greatsword, a
Flail, 8 Javelins, a Dungeoneer's Pack and 4 GP; B is Studded Leather Armor, a
Scimitar, a Shortsword, a Longbow, 20 Arrows, a Quiver, a Dungeoneer's Pack and
11 GP; C is 155 GP. The level 1 creation fixture offers `a`, `b` and `c`, and
the player takes exactly one; the others close with it. A pack is one inventory
record, as for every class; its contents are not split out. The packages grant
inventory and gold only: nothing is equipped and no item effect applies. A test
compares all three with the pinned Fighter catalogue. The supported Human
Soldier Fighter creation is unchanged and takes no package; this is the test
fixture only. The Fighter has no subclass choice here, so the fixture exists at
level 1 only.

## First-class traits and orders (#432, #553, #559, #634, #641, #729, #784)

`srd521.PreviewClassOrigin` extends the Barbarian preview to the Fighter,
Cleric, Druid and Monk, in the same shape. For one first-class combination it
returns the Hit Die and each skill, saving throw, weapon, armor and tool
proficiency with its single source: the background, the Human species, a
Skilled feat, the class's core traits, or the chosen order.

| Class | Saves | Weapons | Armor | Tools | Choose 2 skills from |
| --- | --- | --- | --- | --- | --- |
| Barbarian (d12) | Str, Con | Simple, Martial | Light, Medium, Shields | — | Animal Handling, Athletics, Intimidation, Nature, Perception, Survival |
| Fighter (d10) | Str, Con | Simple, Martial | Light, Medium, Heavy, Shields | — | Acrobatics, Animal Handling, Athletics, History, Insight, Intimidation, Persuasion, Perception, Survival |
| Cleric (d8) | Wis, Cha | Simple | Light, Medium, Shields | — | History, Insight, Medicine, Persuasion, Religion |
| Druid (d8) | Int, Wis | Simple | Light, Shields | Herbalism Kit | Animal Handling, Arcana, Insight, Medicine, Nature, Perception, Religion, Survival |
| Monk (d8) | Str, Dex | Simple, Martial with the Light property | none | one Artisan's Tools type or Musical Instrument | Acrobatics, Athletics, History, Insight, Religion, Stealth |
| Paladin (d10) | Wis, Cha | Simple, Martial | Light, Medium, Heavy, Shields | — | Athletics, Insight, Intimidation, Medicine, Persuasion, Religion (#852) |

Sources: PDF pp. 28, 36, 41, 47, 49 and 53; the tool lists are pp. 93–94.

A Cleric chooses exactly one Divine Order (p. 37) and a Druid exactly one
Primal Order (p. 42). Protector adds Martial weapons and Heavy armor; Warden
adds Martial weapons and Medium armor. Neither adds Weapon Mastery or armor.
Thaumaturge and Magician add no proficiency: the preview records one extra
cantrip and the skills (Arcana and Religion, or Arcana and Nature) whose
Intelligence checks add the Wisdom modifier, minimum +1. Edda applies neither
the cantrip nor the bonus yet. Other classes may not name an order, and only
the Monk names a tool.

A duplicate skill or tool, a third or missing class skill, a skill or tool off
the class list, another class's order and an unknown class, species or
background are rejected. A test checks the skill, tool and order options against
the pinned class catalogues. The preview stores nothing and is not reached by
any web or terminal path. It covers a first class only; the narrower grants of
a later class (multiclassing) are not modelled, and class creation stays behind
each class's qualification gate.

## Ability scores and the public creation boundary

Public creation keeps the fixed Standard Array for the Human Soldier Fighter and
Human Acolyte Cleric. A profile cannot grant a score policy. Issue #2095
requires isolated qualification, and #337 has no completed admission decision.
Promoting these options needs a separate decision about who can set the
campaign policy before creation and how clients discover it.

For isolated verification, trusted world setup supplies a score policy. The
character action menu and TUI `/choices` show the allowed methods. Confirming
Random Generation commits six groups of four server dice. The owner can read
the dice and the highest-three totals from the character sheet or `/choices`
after reconnecting. Each assignment consumes one matching total. Confirming
the background adjustment saves the assignment with its original dice and
removes the pending choice. A retry cannot generate a second set.
