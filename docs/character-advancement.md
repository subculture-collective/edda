# Supported level advancement

Issue #73 adds one transition: the supported SRD 5.2.1 Fighter from level 1 to
level 2 at 300 earned XP. The sheet offers fixed HP (6 + Constitution, minimum
1) or a d10 roll + Constitution (minimum 1). Preview is inert; confirmation
saves the choice and result, level, maximum HP, additional d10 Hit Die and
history together. A replay after reload reads the saved result without another
roll or increase. If the transaction fails, no result is committed or shown; a
retry can roll again. Current HP and spent Second Wind uses do not reset.

The original #73 transition keeps Defense and the three recorded weapon
mastery choices. The isolated Fighter fixtures below add other choices. Proficiency
stays +2; the next XP threshold is 900. Action Surge has one use and supports explicit preview and confirmation on the
Fighter’s owned active ordinary encounter turn; it grants one extra Action
except Magic. Tactical Mind remains read only. Other level-one feature effects
retain their existing boundaries. This progression fixture does not qualify
full Fighter support.

XP must already have been earned and recorded by a trusted source. The end of an
encounter is that source (below); there is no XP award button, and narrative
never grants XP. Legacy XP, skill points, abilities and tools are not
converted; the legacy mutation guard still applies to versioned campaigns.
There is no migration or production data mutation.

Sources: the [pinned SRD 5.2.1](srd-5.2.1-conformance.md), level advancement and
fixed HP p. 23, Fighter table and retain/replace fighting style p. 47, mastery,
Action Surge and Tactical Mind p. 48. This is an adaptation under the attribution
and license linked there.

Rules tests exercise fixed/rolled HP, threshold and choice rejection and
unsupported further advancement. Isolated PostgreSQL tests exercise rollback
on history failure, idempotent receipt replay, reload, stale requests and
unchanged unrelated stats/skill points. Browser fixtures exercise desktop and
phone choice, preview, confirmation and refreshed level/HP. These tests do not
qualify live providers, real device keyboards or deployment.

## Feats from the background and from levels

A character's background gives its Origin feat at level 1. The levels that give
an Ability Score Improvement or an Epic Boon each add one more feat. All of them
are chosen on the character sheet, in that order, and saved on the class record;
see [feats on a class record](feat-selection.md#feats-on-a-class-record). Gaining
a level doesn't wait for an open feat. After each new level the player can also
change one Magic Initiate spell.

The first-release Fighter and Cleric keep their background feat when they reach
level 3 and level 2 and join the class records: Savage Attacker for the Soldier
Fighter, and Magic Initiate for the Acolyte Cleric with its spells and its free
cast as it was.

## XP for defeated foes

When the last foe of an encounter falls, the player's character earns the XP
printed in each defeated foe's pinned stat block (SRD 5.2.1 PDF p. 255: "XP is
awarded for defeating the monster in combat or otherwise neutralizing it").
The award commits with the action that ended the encounter: the result carries
`experience_award` with the XP earned and the totals before and after, and the
narrative says "You earn 25 XP." A replay awards nothing again.

- An encounter that ends with a foe standing, such as one the character dies
  in, awards nothing.
- Allies, and practice targets without a pinned stat block, are worth nothing.
- Each creature is worth its XP once. One that recovers and is defeated again
  earns nothing more.
- Talking a foe down, driving it off or removing it by magic also neutralizes
  it under the SRD, but Edda has no record of those outcomes, so they award
  nothing yet.

## Shared transaction and the isolated Barbarian (#429)

The same `advance-level` transaction also takes the isolated level 4 Barbarian
Fast Movement fixture ([class fixtures](class-fixtures.md)) to level 5 at 6,500
earned XP (PDF p. 23). Each supported transition names its class, the level it
leaves, its Hit Die and fixed HP; nothing else advances, and no level is
skipped. The Barbarian gains one d12 Hit Die and either 7 + Constitution or a
d12 roll + Constitution (minimum 1). Preview never rolls or writes; confirm
revalidates the revision and saves the level, maximum HP, Hit Die, the saved
choice and history together, and a replay returns the saved receipt.

The saved choice keeps the d12 value, not the gain: the projection adds
Constitution again each time, so a later Constitution change moves maximum HP
by the modifier change once per level. Proficiency Bonus (+3), Fast Movement and
the next XP threshold (14,000) are derived from the new level. Current HP does
not change. No feature effect, class eligibility or production creation is
granted. The web and terminal offer both choices on this Barbarian fixture.

Rules tests cover both choices, the Constitution change, missing XP and
choices, forged levels and invalid saved choices. Isolated PostgreSQL tests
cover rollback at every write, replay, reload, stale and concurrent
confirmations.

## Barbarian admission and levels 1 through 20 (#461, #467–#486, #497)

These isolated fixtures exercise one decision at a time. They grant no
production class access. The source is SRD 5.2.1 pp. 23–30, adapted under
[the project attribution](srd-5.2.1-conformance.md).

**First class.** A level 1 creation fixture with `barbarian_admission` needs
a completed origin, matching ability scores and skills, two different
eligible melee masteries, one d12 Hit Die, full HP and zero XP. Review the
starting equipment in the character menu or use `/choices` and `/choose a`
or `/choose b`. Confirming the package saves the origin and masteries, adds
the items and coins, and starts the Barbarian with 12 + Constitution modifier
HP, Rage, Unarmored Defense and Weapon Mastery. A package on its own still
only supplies equipment.

**Advancing one level.** A feature fixture with `features.barbarian_choices`
can take one adjacent step at the next XP threshold. Choose fixed or rolled
HP in the character menu or use `/advance fixed` or `/advance roll`. Review
the new grants and costs before `/confirm-advance`. Use `/cancel-advance` to
discard the preview without rolling. Each fixture keeps current HP, spent
Hit Dice and spent Rage uses. A level 5 Barbarian with one of three Rages
spent has three of four left on reaching level 6.

The fixture supplies its choices before the preview. At level 3 the player
confirms Path of the Berserker and one new Primal Knowledge skill together
with the HP decision. The subclass grants Frenzy at 3, Mindless Rage at 6,
Retaliation at 10 and Intimidating Presence at 14. Levels 4 and 10 need one
additional melee mastery each. The level 4, 8, 12 and 16 feat grants and
level 19 Epic Boon grant appear on the sheet. Selecting those feats still
uses the [feat selection fixture](feat-selection.md).

**Primal Champion.** At level 20, Strength and Constitution each rise by 4
to a maximum of 25. The sheet derives the increase from the saved base
scores. For Constitution 14 the modifier rises from +2 to +4. Fixed HP adds
11 for level 20 and 38 for the previous 19 levels. Reloading leaves that
49 HP gain unchanged.

**Later class.** Entering Barbarian uses the existing multiclass transaction.
The player needs Strength 13, the other classes' prerequisites and two valid
melee weapon choices in `multiclass.enter.masteries`. The sheet lists Rage,
Unarmored Defense and Weapon Mastery at Barbarian level 1. The only new
training is Martial weapons and Shields. The first class supplies the saving
throws. The character gets no new starting package.

## Fighter and Champion levels 1 through 20 (#732, #733, #749, #750, #754–#773)

Each isolated fixture supports one adjacent level increase. Together they
cover the Fighter table in SRD 5.2.1 pp. 47–49, with advancement and
multiclassing on pp. 22–25. See [attribution and adaptations](srd-5.2.1-conformance.md).
Production admission and end-to-end qualification remain separate under #728.

**Starting as a Fighter.** A level 1 creation fixture with `fighter_admission`
requires a completed Human origin, matching scores and skills, one
Fighting Style, three distinct weapon masteries, a d10 Hit Die, full HP and
zero XP. Review the choices in the character menu or use `/choices` and
`/choose a`, `/choose b` or `/choose c`. Confirming the package adds the
items and coins once and saves the original choices in
`srd521_fighter_admission`. Equipment starts unequipped. The active
`features.fighter_choices` record holds the style and masteries. The Fighter
starts with two Second Wind uses. Equipment alone grants no class features.

**Gaining a Fighter level.** After earning the required XP, choose fixed HP
(6) or a d10 roll. Add the Constitution modifier, with a minimum gain of 1.
Current HP and the number of spent Hit Dice, Second Wind, Action Surge and
Indomitable uses stay unchanged. The preview shows the new capacities.
Keep the base Fighting Style or replace it with Archery, Defense, Great
Weapon Fighting or Two-Weapon Fighting. Defense adds 1 to AC while wearing
armor. Replacing the base style leaves the Champion's additional style intact.

| Level gained | Choice in the character menu | Example terminal preview |
| --- | --- | --- |
| 2 and other levels without an extra choice | Keep or replace the base style | `/advance fixed archery` |
| 3 | Choose Champion | `/advance fixed keep champion` |
| 4, 10, 16 | Choose one more eligible weapon kind | `/advance roll keep light_crossbow` |
| 7 | Choose a distinct additional style | `/advance roll archery two-weapon-fighting` |

Use underscores for spaces in weapon names. With choices already supplied
by a fixture, `/advance fixed` or `/advance roll` previews them together.
Review the choices, then use `/confirm-advance` or `/cancel-advance`. A
cancelled preview rolls no dice. The sheet lists the feat grants at 4, 6,
8, 12, 14 and 16 and the Epic Boon grant at 19. Select feats in the
[feat selection fixture](feat-selection.md).

**Champion.** The sheet adds Improved Critical and Remarkable Athlete at
3, Additional Fighting Style at 7, Heroic Warrior at 10, Superior Critical
at 15 and Survivor at 18. After a Critical Hit in an active encounter,
choose Remarkable Athlete movement or decline. For example, preview
`/champion-critical-move away 10` or `/champion-critical-move decline`.
The move allows up to half Speed in 5-foot steps, subject to terrain,
without spending regular movement or provoking Opportunity Attacks. A
different action on your turn closes that opportunity. If you scored the
critical on an Opportunity Attack, the foe resumes withdrawing after your
decision. Each critical has its own saved action ID.

**Entering Fighter as a later class.** The multiclass fixture checks every
current class prerequisite and requires Strength or Dexterity of at least 13
for Fighter. The entry adds one d10 Hit Die, Martial weapons, Light and
Medium armor, Shields and the level 1 features. The first class keeps its
saving throws and skills. Entry grants no Heavy armor, starting equipment
or background choices. Review the style and three masteries supplied in
`multiclass.enter.fighter_choices` with the HP preview. Character level
determines XP and Proficiency Bonus. This entry does not raise an existing
Fighter level or add together multiple Extra Attack features.

## Fighter, Bard, Cleric, Druid and Monk fixtures (#731, #507, #552, #633, #783)

The same transaction takes an isolated Fighter, Bard, Cleric or Druid [class
feature fixture](class-resources.md), or the isolated [Monk
fixture](monk-and-unarmed-strike.md), up one level once, from any level 1 to 19. It needs
the next level's XP (PDF p. 23). The Fighter gains one d10 Hit Die and either
6 + Constitution or a d10 roll + Constitution; the others gain one d8 Hit Die
and either 5 + Constitution or a d8 roll + Constitution (minimum 1; PDF pp. 31,
36, 41, 47 and 49). Each class uses its own die; none uses the Barbarian's d12.

As for the Barbarian, the saved choice keeps the die value and the level it
gave, and the projection adds the current Constitution modifier once per level.
Proficiency Bonus, Hit Dice, class resources, capacities and the level's
features are derived from the new level. Current HP and spent feature uses do
not change. The Fighter, Bard and Cleric sections describe their level choices.
The Cleric fixture without casting still tests HP and resources separately.
These fixtures grant no production class eligibility. Older Barbarian
fixtures without level choices and the Evasion Monk on the shared feature
fixture cannot advance.

These fixtures advance their first class. The web lists both HP choices once
the character has earned enough XP. The terminal also supports the isolated
Monk through `/advance fixed` and `/advance roll`. Review the preview, then use
`/confirm-advance` or `/cancel-advance` for that choice.

Rules tests cover each class, both choices, the Constitution change, missing XP
and choices, level 20, forged levels and invalid saved choices. Isolated
PostgreSQL tests cover each class with rollback at every write, two racing
confirmations, replay and refusal to advance again.

## Bard levels 1 through 20 (#508, #529–#549)

The isolated Bard admission records three class skills, three musical
instrument proficiencies, two cantrips and four level 1 spells. The player
confirms starting equipment before gaining the d8 Hit Die, Spellcasting and
Bardic Inspiration. Higher-level fixtures each exercise one transition. A
saved advancement cannot be spent again. The older feature-only fixtures
without casting still support the HP and resource checks in #507.

An entitled caster needs the complete prior row and enough XP for the next
one. Choose fixed HP or a d8 roll in the character menu. Select each required
skill and spell before previewing the change. A replacement is optional and
must remove a spell from the previous level. The preview lists changes to
spell slots, class features and the selected spells. Confirmation records
the HP calculation and choices together. Current HP, concentration, spent
slots and spent Bardic Inspiration carry over.

The terminal takes the same choices after `/advance fixed` or `/advance roll`.
For example, a Bard who knows Arcana and History can preview level 2 with
`/advance fixed expertise/arcana/history learn-bard-spell/heroism` if Heroism
is new. Use `/cancel-advance` to discard the preview or `/confirm-advance` to
save it.

| When | Required selections |
| --- | --- |
| 2 and 9 | `expertise/skill/skill` for two proficient skills without Expertise |
| 3 | `college-of-lore/skill/skill/skill` for three new skills |
| 4 and 10 | `learn-bard-cantrip/id` for a new Bard cantrip |
| 6 | Two `learn-discovery/id` choices from the Cleric, Druid or Wizard lists |
| Whenever the prepared count increases | One `learn-bard-spell/id` per open place. Magical Secrets expands the eligible lists at level 10. |
| 20 | Power Word Heal and Power Word Kill become always prepared. Fill any places they vacate in addition to the new place. |

Use the [Bard spell choices](bard-features.md) to replace at most one
cantrip, one prepared spell and one previously selected discovery per level.
The separate [feat selection fixture](feat-selection.md) handles Ability
Score Improvement and Epic Boon choices. [Countercharm](countercharm.md)
requires its own saved failed save.

Entering Bard as a later class requires one new skill, one instrument and
the Bard level 1 spell selections. The character gains Light armor training
and Bard level 1 features. Starting equipment and saving throw proficiencies
stay with the first class. The multiclass sheet lists the six selected spells
without enabling casting. Combined slots never increase the level or count
of the Bard selections.

The level and class rules are adapted from SRD 5.2.1 PDF pp. 23–26 and
31–35. See [attribution](srd-5.2.1-conformance.md). The entitlement, choice
syntax and one-step fixtures are Edda conventions. These checks do not
qualify a production Bard or enable higher-level character creation.

Entering Ranger as a later class (#983) requires one new Ranger skill, two
Weapon Mastery kinds (`masteries`) and two prepared level 1 Ranger spells
(`ranger_spells`) that have a cast contract. Hunter's Mark is always prepared
and is not one of the two. The sheet lists the choices and Favored Enemy's two
uses; the multiclass fixture plays none of them. The preview and receipt name
them.

Entering Druid as a later class (#721) requires a Primal Order
(`primal_order`: `magician` or `warden`) and the level 1 spells
(`druid_spells`): two cantrips, three for a Magician, and four prepared level 1
Druid spells with a cast contract. Druidic keeps Speak with Animals always
prepared, so it is not one of the four. The sheet lists Druidic, the order and
the spells, and a Magician's bonus applies to Arcana and Nature. A Warden's
Medium armor training lets it wear Medium armor; its Martial weapon training is
recorded, not played.

## Cleric levels 2 through 19 (#594–#611)

Each isolated Cleric can advance once from the preceding level with enough
earned XP. The character needs the class feature and Cleric casting
entitlements, a Divine Order and a complete set of spells and prior choices.
The level 20 transition still depends on Greater Divine Intervention and
Wish (#577).

Choose fixed HP (5) or roll a d8 on confirmation. Add Constitution with a
minimum gain of 1. The character gains one Hit Die and keeps current HP,
concentration and spent resources. New spell slots and Channel Divinity
uses follow the Cleric table.

For example, a level 1 Cleric with 300 XP and four prepared spells can
add Healing Word if it is new. Choose it in the character menu or enter
`/advance fixed learn-spell/healing-word`. Review the preview and use
`/confirm-advance` to save it or `/cancel-advance` to discard it.

| When | What to choose |
| --- | --- |
| New spell preparation places | One `learn-spell/id` per place |
| Levels 4 and 10 | One `learn-cantrip/id` |
| Level 3 | `subclass/life-domain` |
| Level 7 | `blessed-strikes/divine-strike` or `blessed-strikes/potent-spellcasting` |
| Any supported transition | Optionally replace one prior cantrip with `swap-cantrip/old/new` |

Life Domain spells become always prepared at levels 3, 5, 7 and 9.
If the Cleric already prepared one, choose another spell for the place
it frees. A Thaumaturge keeps the extra cantrip outside the table count.
Changing the ordinary prepared list still requires a completed Long Rest.
The [feat selection fixture](feat-selection.md) handles Ability Score
Improvement and Epic Boon choices separately.

Adapted from [SRD 5.2.1](srd-5.2.1-conformance.md), pp. 23 and 36–40.
Edda limits these choices to its isolated fixtures and implemented spell
contracts. Advancement grants no production access.

## Warlock levels 2 through 20 (#1559–#1577)

An isolated [Warlock fixture](warlock-features.md) with the cast entitlement,
a complete current row and enough XP takes the next level. Choose fixed HP
(5) or a d8 roll, then every new invocation, cantrip, prepared spell and
Mystic Arcanum the level's row adds. The terminal takes them after the HP
choice, for example `/advance fixed subclass/fiend-patron spell/hold-person`.

| Choice | When |
| --- | --- |
| `subclass/fiend-patron` | level 3 |
| `invocation/id` | whenever the Eldritch Invocations column increases |
| `cantrip/id` | levels 4 and 10 |
| `spell/id` | whenever the Prepared Spells column increases |
| `arcanum/id` | levels 11, 13, 15 and 17 |
| `replace-invocation/old/new`, `replace-cantrip/old/new`, `replace-spell/old/new`, `replace-arcanum/old/new` | optional, one of each per level |

Only spells the [spell cohort](spell-cohort.md) casts are offered. Choices
apply in the order submitted, so a new cantrip can carry a new Agonizing
Blast. The level's row also sets the Pact Magic slots and slot level; spent
slots, HP and concentration carry over. The feats of levels 4, 8, 12, 16 and
19 are chosen on the separate [feat fixture](feat-selection.md), and Pact of
the Tome from the sheet's menu after advancing. A later-class Warlock and the
Warlock fixture without the cast entitlement gain Hit Points and features
only. A fixture takes one advancement, so each transition is tested on its
own fixture.

A level 1 Warlock from [native creation](warlock-native-creation.md) is
stored in the same shape and takes level 2 the same way once
[defeated foes](#xp-for-defeated-foes) have earned it 300 XP. Like the
fixtures, it takes one advancement.

## Sorcerer admission and advancement (#1175, #1178, #1200, #1220–#1239)

A [first-class Sorcerer](creation-choices.md) confirms starting equipment
after the origin, class skills, four cantrips and two level 1 spells have
been selected. An isolated Sorcerer can preview a single transition to
levels 2–20. Each test character starts at the preceding level
with its own choices and enough earned XP.

The server checks the current spells and Metamagic before offering choices.
Choose fixed HP (4) or roll a d6 on confirmation. Both add Constitution
with a minimum gain of 1. Current HP, concentration, spent slots, Innate
Sorcery uses and spent Sorcery Points carry over.

For a level 1 Sorcerer who knows Burning Hands and Detect Magic, use
`/advance fixed learn-sorcerer-spell/magic-missile learn-sorcerer-spell/shield learn-metamagic/careful-spell/extended-spell`
to preview level 2. Use `/cancel-advance` to discard the proposal or
`/confirm-advance` to save it. The web character menu uses the same choices.

| When | Selections |
| --- | --- |
| Prepared spells increase | One `learn-sorcerer-spell/id` for each open place, including places freed by always-prepared spells |
| Level 3 | Choose `subclass/draconic-sorcery` once |
| Levels 4 and 10 | One `learn-sorcerer-cantrip/id` |
| Levels 2, 10 and 17 | Two distinct new options together as `learn-metamagic/first/second` |
| Level 6 | One `affinity/type` from acid, cold, fire, lightning or poison |

At each eligible level, optionally replace one prior cantrip, one prior
prepared spell and one prior Metamagic option using
`swap-sorcerer-cantrip/old/new`, `swap-sorcerer-spell/old/new` and
`swap-metamagic/old/new`. The separate [feat fixture](feat-selection.md)
handles Ability Score Improvement and Epic Boon choices.

For the level 2 progression fixture, preview level 3 with
`/advance fixed subclass/draconic-sorcery learn-sorcerer-spell/blur learn-sorcerer-spell/fog-cloud`.
Draconic Resilience adds 3 maximum HP on this transition and 1 per later
Sorcerer level. Older fixtures without that recorded grant retain their original
HP. [Draconic Spells](operations/draconic-spells.md) become available on the
same confirmation. If the character had already prepared Chromatic Orb, choose
one more ordinary spell to fill the place it frees.

A single-class Sorcerer reaches level 18 at 265,000 earned XP and keeps
Proficiency Bonus +6. The new level gives 18 maximum Sorcery Points, a third
level 5 slot and one more ordinary prepared spell, for a total of 20. The
same confirmation grants Dragon Companion to a Draconic Sorcerer. Choose
HP and the new spell as usual. For example, use
`/advance fixed learn-sorcerer-spell/misty-step` if Misty Step is new to you.

A Fighter 4 entering Sorcerer 1 needs 6,500 XP. Raising Sorcerer to 2
requires 14,000 XP. Both use proficiency +3 and the later-level d6 or
fixed 4 HP. The trusted multiclass entry lists the Sorcerer cantrips and
prepared spells in order, with the two original spells first, plus the two
Metamagic options at Sorcerer 2. Confirming the level reveals the new
choices on the sheet. These fixtures grant no additional starting equipment,
saving throws or general multiclass casting.

Adapted from [SRD 5.2.1](srd-5.2.1-conformance.md), pp. 23–26 and 64–70.
The single-transition fixtures and command syntax are Edda conventions.

## Druid levels 2 through 20 (#702–#720)

An isolated [Druid fixture](druid-features.md) with the cast entitlement, a
complete current row and enough XP takes the next level. Choose fixed HP (5)
or a d8 roll, then what the level adds. The web offers each choice as a
control. The terminal takes them after the HP choice, for example
`/advance fixed subclass/circle-of-the-land form/wolf form/riding-horse
spell/goodberry`.

| Choice | When |
| --- | --- |
| `subclass/circle-of-the-land` | level 3 |
| `fury/potent-spellcasting` or `fury/primal-strike` | level 7 |
| `cantrip/id` | whenever the Cantrips column increases (levels 4 and 10) |
| `spell/id` | whenever the Prepared Spells column increases |
| `form/id` | whenever the Druid may still learn a Wild Shape form Edda runs |
| `replace-cantrip/old/new` | optional, one per level |

A complete row means the level's cantrips and prepared spells, the Circle of
the Land from level 3 and Elemental Fury from level 7. Only spells the [spell
cohort](spell-cohort.md) casts are offered. Edda runs three Wild Shape forms
(wolf, riding horse and brown bear from level 8), so a Druid knows fewer than
the table allows. The Circle's land is chosen on a Long Rest. Level 9 has no
castable spell in the cohort, so it gives a slot and no new spell to prepare
with it. The feats of levels 4, 8, 12, 16 and 19 are chosen on the separate
[feat fixture](feat-selection.md). A fixture takes one advancement, so each
transition is tested on its own fixture.

A later-class Druid raises its class through [the multiclass
path](#raising-a-class-the-multiclass-fixture-has-1150-1151-11521168) at the
total level's XP. It gains Hit Points, slots, Wild Shape uses and the level's
rows. It records no spell, subclass, Fury or form choice.

## Wizard levels 1 through 5 (#2153)

A first-class Wizard confirms a [starting package](creation-choices.md) with
three cantrips, six level 1 spells in the book and four prepared spells. A
later Wizard level grants a d6 Hit Die and either 4 or a d6 roll plus the
Constitution modifier, with a minimum gain of 1 HP. Current HP and spent
slots stay unchanged. Each isolated fixture can advance once.

Choose two new book spells with `learn-wizard-spell/id` and one
`prepare-wizard-spell/id` per new preparation. A spell learned in this
step can be prepared immediately. Its level must be available on the Wizard
table even if another class gives the character higher slots.

| Wizard level | Total XP as a single class | New preparations | Additional choices |
| --- | ---: | ---: | --- |
| 2 | 300 | 1 | `scholar/arcana` or another proficient Scholar skill |
| 3 | 900 | 1 | `subclass/evoker` and two distinct `learn-savant/id` Evocation spells of level 1 or 2 |
| 4 | 2,700 | 1 | `learn-wizard-cantrip/id` and a grant for the [separate feat fixture](feat-selection.md) |
| 5 | 6,500 | 2 | One `learn-savant/id` Evocation spell of level 1, 2 or 3 |

On the web, select fixed or rolled HP and fill in the level choices.
In the terminal, a Wizard proficient in Arcana who has neither Identify
nor Grease in the book can preview level 2 with
`/advance fixed learn-wizard-spell/identify learn-wizard-spell/grease prepare-wizard-spell/grease scholar/arcana`.
Check the preview before confirming. Each new slot level earned by the
Wizard after level 3 gives one additional free Savant spell. The supported
advancement sequence stops at 5 while Sculpt Spells remains unavailable.

A Fighter 4 entering Wizard 1 needs 6,500 XP. Intelligence 16 gives a +3
modifier, and character level 5 gives proficiency +3. Spell attacks use +6
and the save DC is 14. Wizard 1 supplies two level 1 slots. At 14,000 XP,
Wizard 2 supplies three level 1 slots, five preparations and Scholar.
At 23,000 XP, Wizard 3 grants the Evoker features. Each mixed fixture
records the previous book and preparations first, followed by the regular
additions and then the Savant pair. The isolated Fighter/Wizard can cast
after confirmation when it has the [arcane entitlement](wizard-and-sorcerer.md).
The first class still supplies saving throws, equipment and weapon training.

Adapted from [SRD 5.2.1](srd-5.2.1-conformance.md), pp. 23–26, 77–82
and 104–106. The command syntax and isolated fixtures are Edda conventions.

## Monk levels 3 through 20 (#825–#842)

Each fixture can advance once. The preview shows the next Monk row's Martial
Arts die, Focus capacity, Unarmored Movement bonus and new grants. The receipt
identifies the same row. The character keeps current HP and spent uses. For
example, a Monk who spent two Focus Points at level 8 has seven left after
advancing to level 9. Armor or a Shield still withholds the movement bonus.

The level 3 subclass choice, level 4, 8, 12 and 16 feat choices and level 19
Epic Boon choice appear separately on the sheet. Advancing never selects one
for the player. After reaching Monk 3, use the web character menu or
`/choose warrior-of-the-open-hand` followed by `/confirm-choice`. The choice
grants Open Hand Technique once and keeps the saved HP decision and spent
Focus. An isolated Monk who already chose Warrior of the Open Hand gains
Wholeness of Body at 6, Fleet Step at 11 and Quivering Palm at 17. Feat
selection remains a [separate fixture](feat-selection.md).
Multiclass fixtures list class features without enabling their actions.

A Fighter 4 / Monk 8 needs 120,000 XP to reach character level 13 and gains
Proficiency Bonus +5. The Monk 9 row supplies a d8 Martial Arts die, nine
Focus Points, +15 feet of Unarmored Movement and Acrobatic Movement. A Monk
reaching level 9 as a single class needs 48,000 XP and has Proficiency Bonus
+4. The rules tests compare all 171 single-class and Fighter/Monk transitions
to the pinned class and character tables. Each starts from a fresh fixture.

## Multiclass entry (#431, #509, #555, #636, #822, #1102, #1219)

An isolated multiclass fixture (`srd521.multiclass`, profile
`multiclass-isolated-v1`) lists its class levels, first class first, and names
one new class it may enter. Entering it is the same `advance-level`
transaction: the later class's level 1, at the next character level's XP. The
supported classes are the Fighter, Barbarian, Bard, Cleric, Druid, Monk,
Paladin, Ranger, Rogue, Sorcerer, Warlock and Wizard (#1485). The
Wizard entry requires a complete book and its own prepared spells. See
[Wizard levels 1 through 5](#wizard-levels-1-through-5-2153) for the casting limits.

- **Prerequisites** (PDF p. 24): a score of 13 in the primary ability of every
  current class and of the new one: Strength for the Barbarian, Strength and Charisma together for the Paladin, Charisma for the
  Bard and Sorcerer, Wisdom for the Cleric and Druid, Strength or Dexterity for
  the Fighter, Dexterity for the Rogue, Dexterity and Wisdom for the Monk, Intelligence for the Wizard, Charisma for the Warlock. The values come from the #320
  catalogue. The preview names the failed prerequisite. A single-class
  character has no prerequisite.
- **Level and Hit Points**: XP, Proficiency Bonus and the next threshold follow
  the total character level; features follow each class's own level. The new
  class adds its own Hit Die and either its fixed value or a roll, plus
  Constitution (d12 or 7 Barbarian, d10 or 6 Fighter, Paladin and Ranger, d8 or 5 Bard, Cleric,
  Druid, Monk, Rogue and Warlock, d6 or 4 Sorcerer and Wizard). Hit Dice are listed by die.
- **Reduced traits** (PDF p. 25): no saving throws, skills, Simple weapons, tools
  or starting equipment from the later class. It gains only its multiclass
  proficiencies: Barbarian Martial weapons and Shields; Bard Light armor, one
  skill and one Musical Instrument, both named by the fixture; Cleric Light and
  Medium armor and Shields; Druid Light armor and Shields; Fighter Light and
  Medium armor, Shields and Martial weapons; Paladin Martial weapons, Light and
  Medium armor and Shields (never Heavy armor or Simple weapons); Ranger one named
  class skill, Light and Medium armor, Shields and Martial weapons; Rogue one named
  class skill (never a repeat, never Survival or another skill off its list),
  Thieves' Tools and Light armor; Warlock Light armor and its level 1 features
  (listed, not played); Monk, Sorcerer and Wizard none.
- **Nonstacking features**: Extra Attack and Unarmored Defense are listed once.
  A Barbarian and Monk fixture must choose one Unarmored Defense formula, which
  the derived Armor Class uses.
- **Spell slots** (PDF pp. 25-26): Spellcasting from one class uses that class's
  own table. From two or more, the Bard, Cleric, Druid, Sorcerer and Wizard
  levels and half the Paladin and Ranger levels (rounded up) give the caster
  level on the Multiclass Spellcaster table. Warlock levels add nothing. Each
  class prepares from its own table at its own level, never from the combined
  slots; Edda has the Bard, Sorcerer, Ranger, Paladin, Wizard and Cleric Prepared Spells columns.
  `srd521.MulticlassSlotCast` is the rule for Pact Magic with Spellcasting
  (#1482): a Pact Magic slot casts a spell prepared through a Spellcasting class,
  and a Spellcasting slot casts a prepared Warlock spell, each with a slot of at
  least the spell's level and the spell's own class ability (Wizard 1 / Warlock
  1: Magic Missile with the Pact slot uses Intelligence, Hex with a Wizard slot
  uses Charisma). Both features must be real class features: a Magic Initiate
  spell, a Mystic Arcanum spell, an unprepared spell, a cantrip and any other
  resource are refused. These cross-pool casts remain unavailable in play.

A Cleric entered as a later class (#613) applies only its level 1: its
Spellcasting, three cantrips and four prepared spells from the Cleric's own
table, the Divine Order row (the entry stores no choice of order, so none is
played) and slots from the multiclass table, with the reduced traits above. The
first class's level 1 (#593) is row 1 of the Cleric table: Proficiency Bonus +2,
two level 1 slots, three cantrips and four prepared spells, and no Channel
Divinity or Life Domain feature, which come at levels 2 and 3.

The fixture lists features, proficiencies, slots and preparation. Confirmed
Fighter styles and masteries feed the shared weapon rules. The fixture
remains unarmored and cannot spend slots or Short Rest Hit Dice. No entry
grants production class admission. The web and trusted terminal use the
shared advancement preview and confirmation. Rules tests cover
each entry, both HP choices, ineligible scores, forged levels and unsupported
classes. Isolated PostgreSQL tests cover rollback at every write, racing
confirmations, replay and refusal to enter twice.

## Raising a class the multiclass fixture has (#1150, #1151, #1152–#1168)

The fixture's `enter` may name a class it already has. The same
`advance-level` transaction then raises that class by one level instead of
entering a new one, at the next character level's XP: Fighter 4 / Rogue 1 to
Rogue 2 needs 14,000 XP and Fighter 4 / Rogue 2 to Rogue 3 needs 23,000. The
raise names no skill or instrument. It gains that class's own Hit Die and
either its fixed value or a roll, plus Constitution; features, Hit Dice and
slots follow each class's new level, and Proficiency Bonus the total level.
The saved advancement records `raised` with the class, and the receipt reads
"Rogue level 2 (character level 6)". Every class's prerequisite still applies
while the fixture has more than one class. The fixture still advances once.

The Rogue rows from level 3 to 4 through 19 to 20 (#1152–#1168) follow the
same rules. As a first class each needs its own level's XP (2,700 for Rogue 4,
355,000 for Rogue 20). After Fighter levels each needs the total level's XP:
Fighter 4 / Rogue 3 to Rogue 4 needs 34,000 and has Proficiency Bonus +3, and
Fighter 1 / Rogue 18 to Rogue 19 needs 355,000. No other class can join Rogue
20, since that passes level 20. The Ability Score Improvement and Epic Boon
those levels give are taken through the [feat selection](feat-selection.md).

## Paladin (#851)

The same `advance-level` transaction takes an isolated Paladin [class feature
fixture](paladin-features.md) from any level 1 to 19 up one level once, at the
next level's XP (PDF pp. 23 and 53). The Paladin gains one d10 Hit Die and either
6 + Constitution or a d10 roll + Constitution, at least 1; it uses the Fighter's
die, never the Barbarian's d12. The saved choice keeps the die and the level it
gave, so a later Constitution change moves maximum HP once per level. Current HP
and the spent Lay On Hands points do not change, and the pool, Proficiency Bonus
and features follow the new level. Total-level XP and Proficiency Bonus come from
the shared level table, not from the Fighter's eligibility. A d12, a fixed 7 or 5,
a d8, a saved die that does not match the level and missing XP are refused. The
first-level 10 HP is not applied on a later-class entry: the [multiclass
entry](paladin-features.md#multiclass-entry-854) gives 6 or a d10 roll plus
Constitution.

## Ranger (#1015–#1034)

The same transaction takes an isolated [casting Ranger](ranger.md#casting-ranger-984-990-998-1015-to-1034)
up one level, at the next level's XP, with a d10 Hit Die (fixed 6). After
Fighter levels the total character level sets XP and Proficiency Bonus: Fighter 4
enters Ranger at 6,500 XP, and Fighter 4 / Ranger 1 reaches Ranger 2 at 14,000
XP. Ranger 20 is reachable only as a single class.

## Rogue (#1098)

The same `advance-level` transaction takes an isolated [Rogue](rogue.md) from
any level 1 to 19 up one level once, at the next level's XP (PDF pp. 23 and 61).
The first level took a d8 plus Constitution; each later level adds either a
fixed 5 or a rolled d8, plus Constitution, never less than 1. A Constitution
modifier change counts for every level without healing. Fixed 6 and a d10 are
refused on the saved record. The isolated multiclass entry admits the Rogue (see
above).

For an entitled Rogue, choose fixed or rolled HP on the web sheet or use
`/advance fixed` or `/advance roll` in the terminal. Review the preview,
then use `/confirm-advance` or `/cancel-advance`. Retrying confirmation
uses the same action ID.

The level checks for #1095 cover all 20 single-class rows, entry into Rogue
after Fighter 4, and every legal later Rogue raise through character level 20.
Each row starts from a fresh fixture. The checks do not grant Rogue creation
or allow repeated advances on a single fixture.

## Warlock

The same `advance-level` transaction takes an isolated Warlock [class feature
fixture](warlock-features.md) from any level 1 to 19 up one level once, with a d8
or a fixed 5 plus Constitution. Spent Pact Magic slots stay spent: the ledger
counts slots, so the new level's slot level and count follow without a
recovery. The isolated multiclass entry still refuses the Warlock.
