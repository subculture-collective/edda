# Levels in several classes

A character can take any level it has earned in another class, up to twelve
classes and level 20 in total. The rules are the multiclassing rules of the
[pinned SRD 5.2.1](srd-5.2.1-conformance.md), PDF pp. 24–26.

## Taking a level in another class

The character needs the Experience Points of its next *character* level, and a
score of 13 or higher in the primary ability of the new class and of every class
it has. A Fighter counts Strength or Dexterity; a Monk, Paladin and Ranger need
both of their two abilities.

- **Web**: once the level is earned, the action menu has **Next level in another
  class**, with fixed or rolled Hit Points. The form lists all other classes. One
  that isn't open says why. After the first extra class, the entry is called
  **Next level** and lists every class.
- **Terminal**: `/advance CLASS` lists what a level in that class asks for.
  `/advance CLASS fixed CHOICES…` or `/advance CLASS roll CHOICES…` previews it.

A new class gives its Hit Die, its level 1 features and the few proficiencies
that the rules name for a later class. It gives no saving throws, no starting
equipment and, for most classes, no skills.

## What follows the character and what follows the class

| Goes by the character's level | Goes by the class's level |
|---|---|
| Proficiency Bonus, Experience Points | Class features and their uses |
| Cantrip damage | Spells known and prepared |
| Species traits, and feats that count levels | Second Wind, Sneak Attack, Wild Shape and other class numbers |

Rules that need a decision when classes meet:

- **Armor Class** uses the one formula that gives the most. Extra Attack from two
  classes doesn't add up.
- **Hit Dice** are kept by size. A Short Rest chooses how many of each size to
  spend (`dice=2 dice-d6=1` in the terminal). Prayer of Healing and Lifedrinker
  spend the largest first.
- **Channel Divinity**: a Cleric's and a Paladin's uses are separate, because
  nothing in the rules joins them.
- **Fighting Style** feats can't repeat, whichever class gives them.
- **Expertise** asks for fewer skills when the character has no proficiency left
  to choose. The rules don't cover this.
- **Weapon Mastery**: a Long Rest replaces one mastered kind of weapon, in the
  class that masters it.

## Spells and spell slots

Each spell belongs to the class that prepares it and uses that class's
spellcasting ability. If two classes prepare the same spell, the cast uses the
better ability. A Spellcasting Focus serves only its own class's spells.

Levels of Bard, Cleric, Druid, Sorcerer and Wizard count in full towards the
shared spell slots, and half the levels of Paladin and Ranger, rounded up. With
only one of these classes, that class's own table counts. A slot can be of a
higher level than any spell the character can prepare; it still casts lower
spells at the higher level.

Pact Magic slots stay separate, as `pact-slot-N` on the sheet, and a Short Rest
gives them back. They cast every class's spells, and shared slots cast a
Warlock's. When both have a slot of the chosen level, the Pact Magic slot is
spent first. The player can't choose the other one yet. Arcane Recovery and
Natural Recovery give back shared slots only.

Features that speak of "a spell you cast" work with every class's spells:
Metamagic, Elemental Affinity, Potent Cantrip, Disciple of Life. Features that
name a class's own spells, such as Empowered Evocation or Agonizing Blast, work
only with those.

## Records and the API

One record holds the whole character. `srd521.classes` lists each class with its
level, unspent Hit Dice, Expertise and spells, and a later class with its subclass; the first entry is the
class the character began with. A character with one class has no such list, and
its record is unchanged.

The rules code of a class works on that class's **part** of the record, as if the
character had only that class:

| Function | Does |
|---|---|
| `Build.Part`, `Build.Merge`, `Build.Whole` | Take a class's part of the record and put it back |
| `CharacterSheet.As` | The sheet as one class reads it |
| `BindClassCasting`, `BindClass` | Point one cast, or one feature that two classes have, at its class |
| `LevelIn`, `CharacterLevel` | The level in a class, and in all of them |
| `ClassOptions`, `AdvanceIn` | What the next level can be, and taking it |

Anything that changes a part must save the whole record: `saveCaster` and
`classRecord` in `internal/engine` do. Every level, also of a character with one
class, saves the record as a whole.

The character sheet has three additions:

- `classes`: `class`, `label`, `level`, and for a caster `ability` and
  `modifier`. Absent with one class.
- `class_options`: once the next level is earned, each class with `level`,
  `hit_die`, `gives`, `reason` when it isn't open, and `choices`. A choice has
  `verb`, `label`, `count`, `options`, and `needs` when it depends on another
  choice.
- `spells[].class`: the class whose spell it is.

A level's `entry_id` names the class first:
`sorcerer:fixed+cantrip/light/mending/fire-bolt/message+prepared/shield/sleep`.
Without a class it is a level in the character's only class, as before.

## Verification

- `TestIntegrationLevelsInSeveralClasses`: twelve characters of three classes each
  go to level 11 through what the sheet offers, and win a fight.
- `TestIntegrationClassActionsStayWithAnotherClass`: each class at level 19 takes a
  level in another. Every class action, spell and resource stays as it was, and
  each class action that a fight allows is used.
- `TestIntegrationFirstLevelInAnotherClass`, `TestIntegrationSharedSpellSlots`,
  `TestIntegrationPactSlotsCastAcrossClasses`,
  `TestIntegrationMetamagicOnAnotherClassesSpell` and
  `TestIntegrationChannelDivinityOfTwoClasses`: the rules above, with refusals,
  a race, a replay and rollbacks.
- `multiclass_record_test.go` and `several_classes_test.go` in
  `internal/rules/srd521`: every pair of classes, and each rule by itself.
- `several-classes.spec.ts`: the web form at desktop and phone width.

An older test character, the
[multiclass fixture](character-advancement.md#multiclass-entry-431-509-555-636-822-1102-1219),
checks one entry at a time and isn't what players use.
