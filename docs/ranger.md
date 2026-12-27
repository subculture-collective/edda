# Ranger fixture (#980, #981, #985, #987, #991, #992, #993, #994, #995, #997, #1002, #1003, #1005, #1009, #1010, #1012)

Part of #2155. These run on the isolated [class feature fixtures](class-features.md):
an entitled Ranger of any level from 1 to 20, built the same way as the Fighter,
Bard, Cleric, Druid, Wizard and Sorcerer in [class resources](class-resources.md).
Characters [made in play](class-creation.md) use the same rules. A Ranger
with the cast entitlement also casts, prepares and gains levels (see [Casting
Ranger](#casting-ranger-984-990-998-1015-to-1034)).

## Entry

`stats.srd521` is a `ranger` build with the usual `features` object
(`profile: "class-features-isolated-v1"`, `isolated_entitlement: true`,
optional `armor_class`; see [armor and
Shields](action-previews.md#armor-and-shields)), no `casting` unless it is the
casting Ranger below, and none of the Fighter's, Bard's, Sorcerer's or Wizard's fields. Hit Die is d10 with a fixed 6 per level after the
first. Saves are Strength and Dexterity.

| Field | Meaning |
|---|---|
| `slots_spent` | spent spell slots of levels 1 to 5 |
| `subclass` | `hunter`, from Ranger level 3 |
| `defensive_tactics` | the Hunter's one chosen option, `escape-the-horde` or `multiattack-defense`, from Ranger level 7 |
| `deft_languages` | the two languages Deft Explorer gave, from Ranger level 2 |
| `natures_veil_spent` | spent Nature's Veil uses |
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
encounter starts with the count, for weapon attacks and Unarmed Strikes alike.

## Roving (#992)

From Ranger level 6 the sheet's Speed is 40 feet (30 plus 10) with its own
derivation term, and `climb_speed` and `swim_speed` equal it. A Ranger at 0 Hit
Points is Unconscious, so all three are 0. The encounter's turn movement reads
the sheet Speed, so a level 6 Ranger starts with 40 feet. Heavy armor
withholds the 10 feet; the other two Speeds still equal the Speed. A
[ruled step](gm-rulings.md) that climbs or swims costs a Ranger with the Speed no
extra movement, and the Swim Speed counts in a [fight under
water](underwater-combat.md).

## Expertise and languages (#993, #987)

`ChooseDeftExplorerExpertise` records the one skill Deft Explorer doubles from
level 2. `ChooseRangerExpertise` records the two the Expertise feature doubles
from level 9. Each skill must be one the Ranger is proficient in and has no
Expertise in, the two must differ, and neither choice can be taken twice. The
build holds 0 or 1 Expertise skill from level 2 and 0, 1 or 3 from level 9. The
player takes Deft Explorer's skill and languages with one `ranger-deft-choice`, and
the two skills of level 9 with the [level up](#casting-ranger-984-990-998-1015-to-1034).

`ChooseDeftExplorerLanguages` records the two languages Deft Explorer gives from
level 2, once. They come from the standard and rare creation tables (the table
the Rogue's language uses), differ from each other, from Common and from every
language the character already knows, and each keeps its own provenance
(`LanguageProvenance`, source `languages/character-creation-tables`). A refused
choice changes nothing. `deft_languages` holds them; a level 1 Ranger, another
class, one language, three, a repeat and a name outside the tables make the build
unreadable.

## Hunter (#1005)

`subclass: "hunter"` needs Ranger level 3 in that class alone. `HunterIdentity`
runs the catalogue's `ranger/hunter/class-level` predicate on the class standing,
so the total character level and an unchosen subclass grant nothing, and a
Fighter, Wizard or other subclass is refused. The sheet then lists Hunter's Lore
and Hunter's Prey at 3, Defensive Tactics at 7, Superior Hunter's Prey at 11 and
Superior Hunter's Defense at 15. Hunter's Prey, Hunter's Lore, Precise Hunter
and Foe Slayer are played (#989, #996, #999, #1006 to #1008); the Defensive
Tactics options and both Superior features are played below.

## Superior Hunter's Prey (#1011)

A Hunter of Ranger level 11 or more may name a second creature on a weapon
attack (`<item>+superior-<creature>`). When the attack damages the creature its
own Hunter's Mark is on, the second creature takes one more Hunter's Mark die
(a d10 with Foe Slayer) as Force damage, with no attack roll or action. It
happens once on each of the Ranger's turns; a miss keeps the use.

The second creature must be a different living foe the Ranger can see, ruled
within 30 feet of the marked one: the creature's `within_30_feet` list in its
declared space, or `within_5_feet`. Nothing is inferred from each creature's
distance to the Ranger. If it is not met, the attack resolves and the result
says why the second creature was unharmed.

An Unarmed Strike's damage option (`damage+superior-<creature>`) and the
casting Ranger's own spell that damages the marked creature
(`<spell>+superior-<creature>`) trigger it the same way, once on each turn
between all three. A spell that needs other Concentration would end the Mark, so
it is not offered the choice.

The web action preview offers the choice while a living foe is marked. In the
terminal it is the `/weapon-attack` option `superior-TARGET-ID`.

## Defensive Tactics (#1009, #1010)

`defensive_tactics` records the one option a Hunter of Ranger level 7 or more
chose; the sheet lists that option only, never the other, and an unchosen
Hunter, another subclass, another class and a Hunter below level 7 have none.
Both apply to a foe's attack roll against the Ranger in the encounter
(`rollFoeAttack`) and add a labelled Disadvantage with its source:

- **Escape the Horde**: an Opportunity Attack against the Ranger has
  Disadvantage. The foe's attack on its own turn is unaffected, and the foe's
  spent Reaction is not refunded.
- **Multiattack Defense**: a creature that hit the Ranger with an attack roll
  has Disadvantage on its other attack rolls against the Ranger that turn.
  `Encounter.HitYou` lists the creatures that hit this turn (a hit the Ranger
  turned into a miss with Shield or Deflect Attacks does not count, and neither
  does one a Mirror Image duplicate took) and the next turn clears it. The first
  hit and another creature's rolls are unaffected.

The Ranger swaps the option on a Short or Long Rest (below).

## Choosing and swapping Hunter options (#1013, #1014)

`hunter-choice` records a first Hunter's Prey or Defensive Tactics option. After
that the option changes only with a completed Short or Long Rest that names the
other one (`+hunter=<option>`), one option for each rest. The receipt keeps the
option before and after with its source. The web character page and the terminal
sheet offer both. A casting Ranger's level up at 3 and 7 makes the first choice.

## Superior Hunter's Defense (#1012)

A Hunter of Ranger level 15 or more may answer a foe's hit that damaged it with
its Reaction: it gains Resistance to that damage type until the end of the
current turn, so the trigger damage is halved (rounded down) and the Hit Points
the halving saves are given back, up to what the hit took. It uses the
[damage reaction window](damage-reactions.md): `combat-hunters-defense`, no
slot, no entry. The window opens only for a hit of one damage type that dealt
damage the Ranger had no Resistance to. `Encounter.Defense` holds the Resistance
(damage type, round and turn); every later damage of that type the same turn
meets it, and the turn ending clears it. Temporary Hit Points the hit spent stay
spent. The web reaction panel offers it, and the terminal takes
`/fight hunters-defense`.

## Favored Enemy (#985)

The spell cohort Ranger (see [Ranger spells](spell-cohort.md#ranger-spells))
that holds Hunter's Mark may cast it with `hunters-mark:favored-enemy` at level
1 with no spell slot, spending one Favored Enemy use. The sheet lists a
`favored-enemy` resource of 2, 3, 4, 5 and 6 uses at Ranger levels 1, 5, 9, 13
and 17 (`FavoredEnemyUses`), and the spell's choice shows the uses left. The cast
lasts the base hour; it is never upcast, and a cast with a slot spends the slot
and no use. `favored_enemy_spent` on the cohort fixture counts spent uses.
`RecoverFavoredEnemy` restores them all on a completed Long Rest and none on a
Short Rest. The cohort fixture has no Long Rest action, so only the rule
function and its test reach that recovery; the Ranger's spell list must name
Hunter's Mark (the fixture does not add it as an always prepared spell).

## Relentless Hunter (#994)

From Ranger level 13 damage cannot break the Ranger's own live Hunter's Mark
Concentration: `ResolveConcentrationEvents` rolls no Constitution save for it and
the receipt says why. Another spell's Concentration, a Hex, an expired mark,
dropping to 0 Hit Points, Incapacitated, Unconscious and a new Concentration spell
are unchanged.

## Nature's Veil (#995)

From Ranger level 14 the class feature Ranger has a `natures-veil` resource of
uses equal to the Wisdom modifier, at least 1, and the `combat-natures-veil`
action: a Bonus Action on its own encounter turn that gives it the Invisible
condition until the end of its next turn. `Encounter` keeps it on the Ranger's
actor (`Veil`, started round and end round), read as a condition each time and
never saved as one. It hides nothing else: it makes no Hide check, keeps no
location secret, and a creature that perceives the Ranger another way (Blindsight,
Truesight) still sees it. A Long Rest restores every use; the `natures_veil_spent`
counter is in the features object. It is not played outside an encounter, which
has no turns. Both clients list it as a [class action](class-actions.md).

## Feral Senses (#997)

From Ranger level 18 the sheet lists Blindsight 30 feet. The encounter's scene
light (`SceneLight.Blindsight`) lets the Ranger perceive a creature within that
range without sight: an Invisible creature, a creature in Darkness, and a Blinded
Ranger within range. Total Cover still blocks it, because the declared line of
sight is checked first, and nothing beyond the range is seen. It discloses no
creature the Ranger could not otherwise be told about.

## Casting Ranger (#984, #990, #998, #1015 to #1034)

A class feature Ranger with `casting.spell_cohort` profile
`ranger-cast-isolated-v1` casts on the same sheet as its class features. Slots
are spent from the feature object's `slots_spent`. The casting ability is
Wisdom, and a Druidic Focus replaces only an unpriced Material component. It
casts the cohort spells in [Ranger spells](spell-cohort.md#ranger-spells).

**Preparation.** `spells` holds the prepared level 1 to 5 spells and the
Druidic Warrior cantrips. A Ranger of levels 1 to 20 prepares 2, 3, 4, 5, 6, 6,
7, 7, 9, 9, 10, 10, 11, 11, 12, 12, 14, 14, 15 and 15 spells. Hunter's Mark is
always prepared, so it is never stored or counted. A spell must be on the Ranger
list, castable in Edda and of a level the Ranger has slots for.

**Replacing a spell.** Once after each completed Long Rest,
`ranger-choice` `swap-spell/<old>/<new>` replaces one prepared spell. The same
Long Rest restores Favored Enemy and spell slots. The sheet offers the
replacement while it is open: the web action menu asks for the old and new
spell, and the terminal sheet lists both for `/choose`.

**Level 1.** A Ranger admission (`creation_choices.ranger_admission`) names the
origin and three class skills, two level 1 spells and two Weapon Mastery kinds.
Confirming the starting equipment saves them with a d10 Hit Die, Wisdom
Spellcasting and Favored Enemy.

**Levels 2 to 20.** `advance-level` takes one level at the next level's XP,
with a d10 roll or 6, plus Constitution. The level up asks for the new prepared
spells, the Hunter and its Hunter's Prey at 3, Defensive Tactics at 7 and two
Expertise skills at 9. It is offered only when the current level's choices are
complete, so a level 2 Ranger first takes its Fighting Style and Deft Explorer
choices. The Hunter is the only subclass. The Ability Score Improvements at 4,
8, 12 and 16 and the Epic Boon at 19 are taken through the [feat
selection](feat-selection.md). Like the other isolated fixtures, one fixture
advances once. A later-class Ranger is entered and raised through the
[multiclass fixture](character-advancement.md), which lists Favored Enemy at the
Ranger's level and plays no spells.

## Fighting Style and Druidic Warrior (#988, #1004)

The isolated cohort caster ([Ranger spells](spell-cohort.md#ranger-spells)) takes
one Fighting Style choice from Ranger level 2 through the shared preview and
confirmation path (`ranger-style-choice`, the action menu on the web and
`/choose` in the terminal):

| Entry | Effect |
|---|---|
| `ranger-style/<feat>` | Saves Archery, Defense, Great Weapon Fighting or Two-Weapon Fighting. |
| `ranger-style/druidic-warrior/<a>/<b>` | Learns exactly two different Druid cantrips. Guidance and Starry Wisp are the offered recommendation. |
| `ranger-style/swap-cantrip/<old>/<new>` | Replaces one of them, once for each Ranger level. |

The cantrips count as Ranger spells and use Wisdom. Their damage scales with the
total character level. Replacing Produce Flame ends a flame the Ranger holds.
A fixture saved with `druidic_warrior` and no `fighting_style` keeps its cantrips
and has no open choice. The cohort caster wears no armor, so Defense adds
nothing to it.

## Tireless (#1000)

From Ranger level 10 the sheet lists Tireless and a `tireless` resource of
uses equal to the Wisdom modifier, at least 1. The `ranger-tireless` action is
a Magic action (in an encounter, on the Ranger's own turn and with its action;
Action Surge's extra action can't pay for it). It rolls 1d8, adds the Wisdom
modifier (at least 1 in total) and grants that many
[Temporary Hit Points](spell-cohort.md#temporary-hit-points). The features
object saves `tireless_spent`. A Long Rest restores every use; a Short Rest
restores none. Both clients list it as a [class
action](class-actions.md). Finishing a Short Rest also removes one
Exhaustion level.

## Verification

- `internal/rules/srd521/ranger_test.go`: projection at all 20 levels, the slot
  table and rest recovery, Extra Attack, Roving, Expertise, Hunter, forged
  builds, the spell list against the catalogue, the multiclass slots and the
  first-character proficiencies.
- `internal/rules/srd521/ranger_features_test.go`: Favored Enemy uses, casts and
  recovery, Deft Explorer's languages, Relentless Hunter, Feral Senses, Nature's
  Veil, Defensive Tactics and Superior Hunter's Defense.
- `internal/combat/ranger_test.go`: Blindsight, the Veil's end and Multiattack
  Defense's one-turn list.
- `internal/handlers/ranger_features_integration_test.go` (PostgreSQL): the
  attack count in an encounter and Roving's movement.
- `internal/handlers/ranger_hunter_features_integration_test.go` (PostgreSQL):
  every item above through the confirmation handler, with replay, rollback and a
  two-confirmation race.
- `internal/rules/srd521/superior_prey_test.go` and
  `internal/handlers/superior_prey_1011_integration_test.go` (PostgreSQL):
  Superior Hunter's Prey and its refusals.
- `internal/rules/srd521/ranger_casting_test.go` and
  `ranger_multiclass_levels_test.go`: preparation counts and refusals, and every
  later-class level row.
- `internal/handlers/ranger_admission_integration_test.go` and
  `ranger_progression_integration_test.go` (PostgreSQL): admission, every level,
  spell replacement, the Hunter's swaps on a rest, and Superior Hunter's Prey
  from Unarmed Strikes and spells.
- `internal/handlers/hunter_choices_integration_test.go` (PostgreSQL): the first
  choice and the swap on a rest, with replay, rollback and a race.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 24-26 and 57-61; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). The isolated
entitlement is an Edda adaptation. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
