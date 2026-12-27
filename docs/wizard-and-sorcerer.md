# Wizard and Sorcerer fixtures (#1299, #1296, #1387, #1302, #1288, #1307, #1402, #1179, #1184, #1185, #1777, #1785, #1788, #1764, #1766, #1767, #1779, #1790, #1174, #1183, #1187, #1192, #1176, #1189, #1190, #1194, #1195, #1196, #1201, #1203, #1204, #1205, #1206, #1760, #1761, #1768, #1770, #1771, #1772, #1773, #1774, #1783, #1784, #1787, #1791, #1999, #2000, #2001, #2002, #2003, #1193, #1198, #1180, #1181, #1186, #1188, #1191, #1775, #1776, #1789, #1844, #1896, #1853)

Parts of #2153 (Wizard) and #2151 (Sorcerer). These run on the isolated
[class feature fixtures](class-features.md): an entitled Wizard or Sorcerer of
any level from 1 to 20, built the same way as the Fighter, Bard, Cleric and
Druid in [class resources](class-resources.md). Characters [made in play](class-creation.md) use the same rules.
[Character advancement](character-advancement.md) describes the isolated
entry and level choices. Casting requires the entitlement below.

## Entry

`stats.srd521` is a `wizard` or `sorcerer` build with the usual `features`
object (`profile: "class-features-isolated-v1"`, `isolated_entitlement: true`,
`armor_class`), `armor: "none"`, no `casting` and no older Fighter fields.
Hit Die is d6 with a fixed 4 per level after the first. Saves are Intelligence
and Wisdom (Wizard) or Constitution and Charisma (Sorcerer).

Extra `features` fields:

| Field | Class | Meaning |
|---|---|---|
| `spellbook` | Wizard, required | `cantrips`, `book`, `prepared`, optional `appearance` and `material` |
| `spellbook.item`, `spellbook.unwritten`, `spellbook.remembered` | Wizard | the item that is the current spellbook, spells learned while no book was at hand, and prepared spells the current book lacks (see "Spellbooks as items") |
| `sorcery_points_spent` | Sorcerer | spent Sorcery Points |
| `innate_sorcery_spent` | Sorcerer | spent Innate Sorcery uses |
| `innate_sorcery_until` | Sorcerer | campaign second the active Innate Sorcery ends |
| `subclass` | both | `evoker` (Wizard) or `draconic-sorcery` (Sorcerer), level 3 or later |
| `metamagic` | Sorcerer | the chosen Metamagic options: none, or exactly the table's count |
| `restoration_spent` | Sorcerer | 1 once Sorcerous Restoration was used since the last Long Rest |
| `elemental_affinity` | Draconic Sorcerer, level 6 | `acid`, `cold`, `fire`, `lightning` or `poison` |
| `dragon_wings_spent`, `dragon_wings_until` | Draconic Sorcerer, level 14 | the spent use, and the campaign second the wings end |
| `spellbook.signature`, `spellbook.savant`, `spellbook.mastery` | Wizard | Signature Spells (level 20), the Evoker's earned free spells and the level 18 Spell Mastery pair |

The Wizard's Scholar Expertise is the build's existing `expertise` list. A
Sorcerer may not have a spellbook, and a Wizard may not have Sorcerer fields.
Any value outside the tables below makes the build unreadable; nothing is
repaired.

## Wizard

**Spell list and membership (#1764).** The 217 printed Wizard entries (PDF pp.
79-82) are in `internal/rules/srd521/testdata/wizard_spell_list.json`, with
level, school and the Ritual, Concentration and Material flags. Fireball and Mind
Spike are members, Sorcerous Burst is not. Phantasmal Force is a member too: the list
leaves it out, but its own entry names the Wizard and the Sorcerer
([why](spell-cohort.md#phantasmal-force)). Membership grants no casting.

**Cantrips (#1766).** A Wizard knows exactly 3 cantrips, 4 from level 4 and 5
from level 10, all from the list at level 0. A finished Long Rest may replace one
cantrip (see "Long Rest spell changes" below).

**Spellbook identity (#1767).** The sheet shows a Tiny book, 3 lb, 100 pages,
with the owner's appearance and material text (60 characters or fewer, plain).
It holds spells of level 1 or higher from the list, at least one, with no
cantrips. `Prepared` may hold at most the table's count (4 at level 1, 25 at
level 20) from the book, at a slot level the Wizard has. The 100 pages give no
spell capacity. `srd521.ReadSpellbook` returns the book only to its owner or an
Identify reader; any other reader gets an error. The sheet is the owner's own.
Another Wizard's book is sealed until the character casts Identify on it (see
"Spellbooks as items").

**Scholar (#1779).** From Wizard level 2, `expertise` may hold one skill from
Arcana, History, Investigation, Medicine, Nature and Religion that the build is
also proficient in. The skill doubles the Proficiency Bonus. Two skills, a
repeat, an unproficient skill, Insight and level 1 are refused.

**Evoker identity (#1790).** `subclass: "evoker"` needs Wizard level 3. It lists
Evocation Savant and Potent Cantrip at 3, Sculpt Spells at 6, Empowered Evocation
at 10 and Overchannel at 14. The same choice is offered as a one-time
`choose-subclass` action on the level 3
[creation choice fixture](creation-choices.md).

**Evoker casts (#1795 to #1798).** Three features change a cast. The preview's
`evoker` field says what the Wizard may still add, and the entry names it:
`fireball+sculpt-spells=<creature id>[,…]+overchannel`. `evoker_features.go` holds
the rules.

- **Sculpt Spells** protects up to 1 plus the spell's level (the slot's level when
  upcast) of the other creatures the caster can see in the area of a Wizard
  Evocation spell. They succeed on their saves without a roll and take no damage.
  A Sunbeam spares the same creatures on its later beams, and a Gust of Wind on later
  turns. The roster is the one
  Careful Spell uses.
- **Empowered Evocation** adds the Intelligence modifier to the first damage roll
  of a Wizard Evocation spell that hits or lands: one ray, one dart, or the first
  damage type of an area. A Critical Hit doesn't double it.
- **Overchannel** makes every damage die of a Wizard spell cast with a slot of
  level 1 to 5 its highest face on the turn of the cast. The first use since a Long
  Rest is free (`overchannel` on the resource list). Each later one deals the
  Wizard 2d12 Necrotic damage for each slot level, plus 1d12 for each slot level
  every further time, after the spell resolves and past Resistance and Immunity. A
  Chromatic Orb still leaps on the dice it rolls. Free casts, level 6 and higher
  slots and spells that deal no damage as they are cast are refused.

The receipt's `power` records the protected creatures, the bonus, the use and the
Necrotic dice. A spell that Slow makes fail uses none of the three. Damage on later
turns (a Flaming Sphere, a Wall of Fire's burn) takes neither the bonus nor the
maximum. In the web app the options appear under the preview; in the TUI add
`sculpt=1,2` and `overchannel` to `/spell`.

## Sorcerer

**Source predicates (#1174).** `srd521.ExecuteRequirement` runs one family of
catalogue predicates: `srd-5.2.1:mechanic/<class>/<subclass>/class-level` with a
`minimum-level` parameter. It compares against the level in that class alone,
read from an admitted fixture (`StandingOf`). It errors on any other key,
operand or class, a minimum outside 1 to 20, a level outside 1 to 20, and a
sheet that is not the entitled fixture. `DraconicGrants` runs those predicates
over the embedded Draconic Sorcery catalogue, so the features follow the class
level, not the total level. Predicates about effects (scaling, preparation,
Elemental Affinity type and so on) are not executed.

**Sorcery Points (#1183).** No pool at level 1; from level 2 the pool equals
the Sorcerer level. A Long Rest restores all spent points once. A Short Rest
restores none. Metamagic spends points on a cast (below); Font of
Magic conversions are the Flexible Casting actions below.

**Innate Sorcery (#1187).** Two uses at every level. On the player's encounter
turn, or [outside a fight](class-actions.md#outside-a-fight),
`combat-innate-sorcery` spends the Bonus Action and one use and saves an
end second 60 seconds after the campaign clock. It is refused off the turn, with
the Bonus Action spent, with no use left, while already active, and for any other
class. It needs no concentration and starts
none. The sheet lists an active Innate Sorcery. A Long Rest restores both uses;
a Short Rest restores none. While it is active (see
[Sorcerer spells and Metamagic](#sorcerer-spells-and-metamagic-1180-1181-1186-1188-1191)) the spell
save DC is 1 higher and spell attacks have Advantage.

**Draconic subclass (#1192).** `subclass: "draconic-sorcery"` needs Sorcerer
level 3. It lists Draconic Resilience and Draconic Spells at 3, Elemental
Affinity at 6, Dragon Wings at 14 and [Dragon Companion](operations/summon-dragon.md) at 18.
Choose the subclass during [advancement](character-advancement.md) or with
the one-time `choose-subclass` action in the level 3 creation fixture.

**Spell slots.** Both classes project the full caster slot table, and a Long
Rest restores every slot.

For the level 6 spell’s targeting, repeat actions and condition endings,
see [Eyebite in an encounter](operations/eyebite.md).

## Proficiencies (#1176, #1760, #1761)

`srd521.PreviewCasterEntry` previews one first-character Sorcerer or Wizard
entry, like the Barbarian's (`PreviewBarbarianOrigin`): saving throws (Constitution
and Charisma, or Intelligence and Wisdom), simple weapons, no armor training,
and exactly two distinct class skills with their source. A Sorcerer chooses from
Arcana, Deception, Insight, Intimidation, Persuasion and Religion; a Wizard from
Arcana, History, Insight, Investigation, Medicine, Nature and Religion. A skill
the character already holds, a third skill and a later class entry (which gets
none of these grants) are refused. It stores nothing.

## Sorcerer features

- **Innate Sorcery recovery (#1189).** A Long Rest restores both uses; a Short
  Rest, a preview and a replayed event restore none. A ledger over two uses does
  not project. This was already the behavior; its negative cases are now tested.
- **Metamagic (#1190).** From level 2 the fixture may hold two of the ten printed
  options, four from level 10 and six from level 17. `ChooseMetamagic` adds the
  two a level gives; `ReplaceMetamagic` swaps a known option for an unknown printed
  one, for the caller to offer when the Sorcerer gains a level.
  `SpendMetamagic` pays the printed cost of one known option (1 point, or 2 for
  Heightened and Quickened Spell) for a casting that used the options in `used`.
  A casting takes one option, except Empowered and Seeking Spell, which add to
  another. Too few points, an unknown option or a second ordinary option is
  refused. It spends points only, for one option; the combination protocol below
  prices and pays a whole combination.
- **Sorcerous Restoration (#1194, #1195).** At Sorcerer level 5 a Short Rest entry may add
  `restore-N` (`hit-dice-2+restore-2`): when the rest finishes it regains N
  expended Sorcery Points, at most half the Sorcerer level rounded down, and the
  feature is spent until a Long Rest. N above the half, above the expended points
  or a second use refuses the whole rest. The Character tab's action list offers
  the amounts the sheet allows. Only a Long Rest that finishes gives the use back:
  a Short Rest, a rest stopped early, a refused rest and any other event do not,
  and the resource holds one use, never two.
- **Sorcery Incarnate (#1196).** At level 7, with no Innate Sorcery use left and 2
  Sorcery Points, `combat-innate-sorcery` costs the Bonus Action and 2 points
  instead of a use. With a use left it never takes points. The other Incarnate
  benefit is not played.
- **Draconic Resilience (#1201).** An unarmored Draconic Sorcerer's Armor Class is
  10 plus its Dexterity and Charisma modifiers, replacing the bound or derived
  value. Worn armor's own Armor Class applies instead.
- **Elemental Affinity (#1203, #1204).** `elemental_affinity` names one of the five
  types; the sheet gains a Resistance source for it (`draconic-elemental-affinity`).
  Other types, an unchosen affinity, level 5 and other subclasses give none.
  `ApplyElementalAffinity(damageType, rolls, index)` adds the Charisma modifier (at
  least 0) to the one damage roll of a spell that deals the chosen type, and to no
  other roll. A spell of another type, a weapon hit, an index outside the rolls and
  a Sorcerer without the affinity are refused. A cast adds it by itself to its first
  damage roll of that type, after Transmuted Spell, as Empowered Evocation does.
- **Dragon Wings (#1205, #1206).** One use, restored by a Long Rest or 3 Sorcery
  Points. The Character tab's action list and the encounter action
  `combat-dragon-wings` run it on the player's encounter turn or [outside a
  fight](class-actions.md#outside-a-fight):
  - the empty entry manifests the wings (Bonus Action and the use): a 60-foot Fly
    Speed for an hour from the campaign clock. In the encounter the player's Speed
    becomes 60 feet and the turn's remaining movement grows by the difference. An
    encounter that starts while the wings are out starts at 60 feet.
  - `dismiss` ends them with no action. The use stays spent and Speed returns to
    the walking Speed.
  - `restore` spends 3 Sorcery Points with no action to restore a spent use. It
    does not manifest the wings. Two points or an unspent use are refused.
  A Short Rest and free wings restore nothing; only a Long Rest or the 3 points do.
  The sheet lists active wings. Limits: wings that run out during a long encounter
  are not removed from the encounter's Speed, and only encounters read the Fly
  Speed.

## Sorcerer spells and Metamagic (#1180, #1181, #1186, #1188, #1191)

**Choosing spells (#1180, #1181).** The `sorcerer-choice` action changes the saved
prepared spells of a Sorcerer with the cast entitlement, through the same preview,
confirmation and receipt as the Bard's and Druid's (see
[creation choices](creation-choices.md)). The entry is one of:

| Entry | Effect |
|---|---|
| `learn-sorcerer-cantrip/<spell>` | know a Sorcerer cantrip while fewer than the table's count are held (4, 5 from level 4, 6 from level 10) |
| `learn-sorcerer-spell/<spell>` | prepare a Sorcerer spell of a level the Sorcerer has slots for while fewer than the table's Prepared Spells count are held (2 at level 1) |
| `swap-sorcerer-cantrip/<old>/<new>` | replace one cantrip, once for each Sorcerer level (`features.sorcerer_cantrip_replaced_at`) |
| `swap-sorcerer-spell/<old>/<new>` | replace one prepared spell, once for each Sorcerer level (`features.sorcerer_spell_replaced_at`) |
| `learn-metamagic/<option>/<option>` | choose the two Metamagic options a level gives (2 at level 2, 4 at 10, 6 at 17); replacing one has no action yet |

A spell must be on the printed Sorcerer list and in the spell cohort; the old
spell must be held and of the same kind. A Long Rest gives no replacement: only a
Sorcerer level gained does. A Sorcerer that already replaced at its level
waits for the next. A Draconic Sorcerer's Draconic Spells (Alter Self, Chromatic Orb,
Command and Dragon's Breath from level 3, Fear and Fly from 5, Arcane Eye and
Charm Monster from 7, Legend Lore and Summon Dragon from 9) are always prepared:
they count as Sorcerer spells (`CohortEntitledAt`) and never against the
Prepared Spells count. All ten have cast paths in the isolated fixture.
See [Draconic Spells](operations/draconic-spells.md) for choices and rulings.

**Created slots (#1186).** A slot Flexible Casting created is removed, spent or
not, by a completed Long Rest event and by nothing else (not a Short Rest, an
interrupted rest or a replayed event). The Long Rest restores the ordinary slots as
before and never restores a created one. This was already the behavior of
`RecoverClassResources`; `TestCreatedSlotsVanishOnACompletedLongRestOnly` now pins
the negative cases.

**Innate Sorcery's spell benefits (#1188).** While the sheet lists an active Innate
Sorcery (at the campaign clock), `srd521.SpellSaveDC` adds 1 to the Sorcerer's spell
save DC, so 14 becomes 15 for Charisma 16 at level 5, and a spell attack roll has
Advantage. The bonus is exactly 1 however often the sheet lists the effect. An
expired or unstarted Innate Sorcery, another class's DC and the Wizard's sheet get
nothing, and only the spell attack resolver adds the Advantage: a weapon attack
does not. Advantage and the Disadvantage of a ranged attack beside an acting foe
cancel as usual. The action confirmation applies the effect at the action's clock
before any spell reads the DC. A zone's later saving throws keep the DC stored when
it was cast.

**Metamagic combinations (#1191).** `PlanMetamagic` prices a combination of the
known options for a casting without changing anything, and `SpendMetamagicPlan`
pays it again against the current points, each option at its own printed cost from
the one Sorcery Points pool. A casting takes one option; Empowered Spell and
Seeking Spell may be added to it. While Innate Sorcery is active, a Sorcerer with
Sorcery Incarnate (level 7 or more) may take two ordinary options. A plan is
refused for an unknown or unchosen option, a repeat, too many options, too few
points (a second cost is never free), an option the spell cannot use (Careful and
Heightened need a saving throw; Empowered a damage roll; Seeking an attack roll;
Quickened an Action casting time and no level 1 or higher spell earlier this turn;
Distant a range of 5 feet or more; Extended a duration of a minute or more) and,
after Quickened Spell, any level 1 or higher spell the same turn. Transmuted and
Twinned Spell are refused as not played. `EmpowerRolls` rerolls up to the Charisma
modifier (at least 1) of the damage dice at the indices the Sorcerer names and keeps
the new rolls.

**Metamagic on a cast (#1191).** The isolated Sorcerer names its options after the
cohort cast entry, each behind a `+`: `fire-bolt+seeking-spell+empowered-spell`,
`burning-hands+careful-spell=<creature id>[,…]`, `burning-hands+heightened-spell=<creature id>`.
A misspelled, unknown or repeated option makes the entry invalid. The preview prices
the options with `PlanMetamagic`, adds a `sorcery-points` cost and writes nothing; the
confirmation spends the points in the cast's transaction. Each option does what the
SRD prints:

| Option | Played on | Effect |
|---|---|---|
| Careful Spell | the area spells the area resolver rolls (`metamagicAreaSpells`) | up to the Charisma modifier (at least 1) of the creatures in the area succeed on the save without a roll and take no damage |
| Distant Spell | any spell with a range of 5 feet or more | the range doubles; a Touch spell (5 feet) reaches 30 feet |
| Empowered Spell | those area spells and the spell attacks the attack resolver rolls (`metamagicAttackSpells`) | the lowest damage dice below the die's average, up to the Charisma modifier, are rolled again once per cast and the new rolls kept |
| Extended Spell | a supported cast lasting at least 1 minute | doubles its duration (24 hours at most); every save to maintain that cast’s Concentration has Advantage |
| Heightened Spell | those area spells | the named creature saves with Disadvantage |
| Quickened Spell | an Action spell, in an active encounter | it costs the Bonus Action; no level 1 or higher spell follows that turn (`budget.quickened`), and none may come before it |
| Seeking Spell | those spell attacks | a missed attack roll is rolled again, once, and the new roll used; its 1 point is spent only then |
| Subtle Spell | any spell | no Verbal, Somatic or Material component, except a costly Material one |

Extended Spell uses the same server preview in the web Metamagic selector and
the TUI (for example, `/spell fog-cloud+extended-spell slot=1 1`). Tested
Concentration support is Blur and Fog Cloud. Other supported writers are Mage
Armor, Darkvision, Water Breathing, Water Walk, Comprehend Languages, See
Invisibility, Tongues, True Seeing, Magic Weapon, Feather Fall, tracked
encounter Grease, and the hour-long Prestidigitation modes. Unverified spell
writers and shorter or instantaneous modes are rejected.

**Refused:** Transmuted and Twinned Spell (the cast path has no damage-type swap or
second target); Careful, Heightened, Empowered and Seeking Spell on spells other
than those listed (single-target save spells such as Disintegrate, Ice Knife's
attack and area); Quickened Spell outside an encounter, where turns are not tracked;
Metamagic on an option that casts nothing (a repeat, a follow-up). Tests:
`metamagic_cast_test.go` and `internal/handlers/sorcerer_metamagic_integration_test.go`
(PostgreSQL: inert preview, rollback, race, replay).

## Wizard book rules

Spell Mastery is chosen while advancing. Copying, backing up and replacing a
book are actions (see "Spellbooks as items").

- **Initial book (#1768).** `InitialSpellbook`: three cantrips and exactly six
  distinct level 1 Wizard spells. The six suggested spells are never required.
- **Copy own spell (#1771).** `CopyOwnSpellCost`: copying a spell of the own
  book into another book takes 1 hour and 10 GP per spell level.
- **Preparation (#1773).** `PrepareSpells` replaces the prepared list: distinct
  level 1 or higher book spells, within the table's count, of a level the Wizard's
  own slots reach.
- **Signature Spells (#1787).** `ChooseSignatureSpells` records two distinct level 3
  book spells for a level 20 Wizard, once. They are always prepared and never count
  against the prepared list; a spell in both lists is refused. Casting them and their
  recovery are not played. Spell Mastery (#1784) is a separate item and is not here.
- **Evocation Savant (#1791, #1792)** adds two free Wizard Evocation spells
  of level 1 or 2 at Wizard 3. At Wizard 5, 7, 9, 11, 13, 15 and 17, the rule
  adds one more spell of any level the Wizard's own slots allow. Each addition
  stays in the record. Preparing a spell uses a separate choice.

- **Copy a found spell (#1770).** `CopyFoundSpell` adds a level 1 or higher Wizard
  spell from found text, such as a spell scroll, to the own book at 2 hours and 50
  GP per spell level. A cantrip, a spell off the Wizard list, a spell the book
  holds and a level above the Wizard's slots are refused. The
  [scroll action](item-activation.md#copying-a-scroll-into-a-spellbook) adds the
  Arcana check and spends the scroll, the coins and the hours.
- **Lost spellbook (#1772).** The prepared spells (and the always prepared
  Signature and Mastery spells) can be written in a new book at 1 hour and 10 GP
  per spell level. Everything else is in the old book alone. The Savant record
  stays, so the free choice cannot be taken again.
- **Spell Mastery (#1784).** `ChooseSpellMastery` records, once at Wizard level 18,
  one level 1 and one level 2 book spell, each with an Action casting time (the
  Wizard list now carries `casting_time`). They are always prepared and outside the
  prepared count; a spell in the prepared list, a Bonus Action, Reaction or
  1-minute spell and a same-level pair are refused. Casting them is not played.
- **Spell Mastery replacement (#1786).** A level 18 Wizard with Spell Mastery may
  replace one of the two as a Long Rest finishes: `+mastery=old>new` after the
  usual entry (and after `+prepare=` and `+cantrip=`, in that order). The new
  spell is a different book spell of the same level, cast as an Action and not
  prepared (`ReplaceSpellMastery`). Only one is replaced per rest; a second
  `+mastery`, a level 2 spell for the level 1 one, a rest stopped early, a Short
  Rest and a Wizard without Spell Mastery are refused, and a refused swap refuses
  the whole rest. The web Long Rest option shows the two selects.

## Casting (#1179, #1777, #1785, #1788)

A Sorcerer or Wizard fixture casts when its build also holds
`casting.spell_cohort` with `profile: "arcane-cast-isolated-v1"`,
`isolated_entitlement: true`, no `slots` and no Warding Bond. Beside it
`casting` may hold only `verbal`, `somatic`, `focus` and `concentration`. The
cast runs through the [spell cohort](spell-cohort.md) preview and confirmation,
with the same components, slot-per-turn, Ritual, long-cast and effect-stacking
adapters (`arcane_casting.go`, `spell_cohort.go`).

- **Ability.** A Sorcerer casts with Charisma, a Wizard with Intelligence: spell
  save DC 8 + Proficiency Bonus + modifier, and the same for the attack bonus
  without the 8. An Arcane Focus replaces only a Material component with no
  price that isn't consumed.
- **Slots.** A cast spends a slot from the class feature ledger
  (`features.slots_spent`), so a Long Rest restores it. A created slot (below)
  is spent first.
- **Sorcerer spells.** `spell_cohort.spells` lists the prepared cohort spells.
  Each must be on the printed Sorcerer list (138 entries, PDF pp. 67-69,
  `testdata/sorcerer_spell_list.json`) or be Phantasmal Force, and of a level the Sorcerer has slots for,
  within the table's Cantrips and Prepared Spells counts. Detect Magic is
  castable as a Ritual because it is prepared.
- **Wizard spells.** The spellbook is the list: `spell_cohort.spells` must be
  empty. Known cantrips, prepared spells and the Spell Mastery and Signature
  spells cast normally. A book spell with the Ritual tag that isn't prepared
  casts only as a Ritual (Ritual Adept), while the spellbook is at hand.
- **Spell Mastery.** `ID:mastery` casts a Mastery spell at its own level with no
  slot, as often as wanted. A higher level is an ordinary cast with a slot.
- **Signature Spells.** `ID:signature` casts a Signature spell at level 3 with no
  slot. Each of the two spells has its own use (`signature_first_spent`,
  `signature_second_spent`), restored by a Short or Long Rest. A higher level is
  an ordinary cast with a slot.

Only cohort spells cast. A spell is castable by a class when the cohort has it
and the class list prints it. Today that is Fire Bolt, Acid Splash, Ray of
Frost, Shocking Grasp, Mending, Burning Hands, Detect Magic, Fog Cloud, Sleep,
Ray of Sickness, Blur, Hold Person, Web, Misty Step, Magic Weapon, Fireball,
Lightning Bolt, Sleet Storm, Stinking Cloud, Blight, Ice Storm and Cone of Cold
for both, plus Gentle Repose and Locate Object for the Wizard and Insect Plague
for the Sorcerer. The [first wave](spell-cohort.md#first-wave-of-sorcerer-and-wizard-spells)
adds Chill Touch, Charm Person, Chromatic Orb, Color Spray, Blindness/Deafness,
Charm Monster, Chain Lightning and Circle of Death for both, and Acid Arrow for
the Wizard. The [second wave](spell-cohort.md#second-wave-of-sorcerer-and-wizard-spells)
adds Disintegrate, Finger of Death, Freezing Sphere, Hold Monster, Magic Missile,
Power Word Stun, Scorching Ray, Shatter, Sunburst and Vitriolic Sphere for both,
Sorcerous Burst for the Sorcerer and Black Tentacles for the Wizard. The [buff spells](spell-cohort.md#buff-spells) add False Life, The
Mage Armor, Invisibility, Fly and Greater Invisibility for both. The [fifth wave](spell-cohort.md#fifth-wave-sorcerer-spell-items-2151) adds Detect Thoughts and [Enlarge/Reduce](spell-cohort.md#enlargereduce) for both. The fixture also supports [Knock](operations/knock.md). The [seventh wave](spell-cohort.md#seventh-wave-sorcerer-spell-items-2151) adds Dominate Person, Dominate Monster, [Prismatic Spray](operations/prismatic-spray.md) and Dragon's Breath for the Sorcerer; the Wizard's printed list names them too, but only the Sorcerer fixture is tested.
[third wave](spell-cohort.md#third-wave-of-sorcerer-and-wizard-spells) adds
Thunderwave, Sunbeam, Vampiric Touch, Flesh to Stone and Prestidigitation for
both, finishes Shatter, and adds Augury, Divination and Continual Flame for the
Wizard. The [sixth wave](spell-cohort.md#sixth-wave-wizard-spell-items-2153) adds
Irresistible Dance and Conjure Minor Elementals for the Wizard.

**Adding a spell.** Add its `CohortSpell` record (and its preview and
confirmation, as for any cohort spell). If the printed Sorcerer or Wizard list
names it, those fixtures can prepare and cast it with no other change.

## Flexible Casting (#1184, #1185)

From Sorcerer level 2, two confirmed actions convert slots and Sorcery Points.
Neither is a cast.

- `flexible-casting-points` with `slot_level` N expends one unexpended slot of
  level N (no action) and regains N Sorcery Points, never above the pool's
  maximum. A full pool refuses it.
- `flexible-casting-slot` with `slot_level` N spends the Creating Spell Slots
  cost and creates one slot of level N, with a Bonus Action on the player's own
  turn in an encounter. Level: cost / minimum Sorcerer level: 1: 2/2, 2: 3/3,
  3: 5/5, 4: 6/7, 5: 7/9. Created slots are saved apart from the class slots in
  `features.created_slots`, show as `created-slot-N` and are gone after a
  completed Long Rest.

Both clients list both as [class actions](class-actions.md).

## Sorcerer spell slots (#1182)

A Sorcerer's slots come from its own class level in all nine columns (Sorcerer 3
has four level 1 and two level 2 slots), never from the total character level,
and there is no tenth column. A multiclass character with one Spellcasting class
uses that class's table at its own level; two or more use the shared Multiclass
Spellcaster row. A completed Long Rest restores every expended slot once, with
the Sorcery Points as a separate source in the same recharge event; a Short Rest,
an interrupted rest and a repeated event restore nothing.
`sorcerer_slots_test.go` holds the positive row and the negatives.

## Wizard slots (#1775)

A Wizard's slots come from its own class level in all nine columns of the printed
table (Wizard 3 has four level 1 and two level 2 slots), never from the total
character level, and there is no tenth column. A completed Long Rest restores every
expended slot once; a Short Rest, an interrupted or previewed rest, a repeated
event and elapsed time restore none. A Wizard 1 in a level 5 multiclass character
has two level 1 slots and Proficiency Bonus 3 (the total level sets the bonus and
the XP row, the class level sets the slots); the total-level row (4 and 2) is
wrong. A level above 20, level 0, a negative level, a ledger with a level 10 slot
or more spent than the table has do not project. This was already the behavior of
`FullCasterSlots`, `projectMulticlassFixture` and `RecoverClassResources`;
`wizard_slots_test.go` pins the rows, the positive case and the negatives.

## Wizard casting and focus (#1765)

A confirmed Fighter/Wizard entry with the arcane casting entitlement uses
Intelligence and total character proficiency. The shared resolver checks
the spell list, preparation or ritual access, components, timing and slot
costs. A Wizard can hold an Arcane Focus Orb or their own equipped spellbook
for an unpriced, unconsumed material component. The server checks the
original owner recorded on the book and rechecks the held item at confirmation.
An item name alone gives no casting permission.

## Wizard multiclass slots (#1776)

In a multiclass character the Wizard's levels count in full in the combined
Spellcaster table. Each other class adds its own divisor with rounding up: a Paladin or
Ranger adds half its level (Wizard 3 and Paladin 3 is caster level 5, slots 4, 3 and 2;
Wizard 3 and Ranger 1 is caster level 4), a Warlock adds nothing and its Pact Magic
slots never join the pool (Wizard 5 and Warlock 5 has the Wizard's own level 5 row,
not the level 10 row, and no Pact resource on the sheet). With one Spellcasting class
the class's own table applies. Preparation stays on the Wizard's own class level
(`MulticlassPreparation`): a Wizard 2 in a level 6 character prepares as a
single-class Wizard 2 does, spells of level 1 only, although the combined slots reach
level 3. A Warlock, Fighter, Monk, Barbarian or Rogue has no preparation column, and a
Wizard level outside 1 to 20 has none. Levels that are a bool, a fraction, a string or
null, a class level above the total, a total above 20 and levels that do not add up to
the character level are refused. This was already the behavior; `TestMulticlassWizardSlotsUseTheCombinedTable`,
`TestMulticlassWizardPreparesFromItsOwnClassLevel` and `TestMulticlassWizardRejectsForgedLevels`
pin it.

## Signature Spells recovery (#1789)

Each of the two Signature Spells has its own free cast (`signature-first` and
`signature-second` resources, `signature_first_spent` and `signature_second_spent`).
A completed Short Rest or Long Rest restores each spent one, and only those: with the
first spent a rest restores the first and the second stays at 1 of 1. A Short Rest
restores no slot with them. The same event twice restores nothing, and elapsed time,
an interrupted or previewed rest, a missing or made-up event and a shared count do
not: a ledger of 2 uses or a negative use does not project, and uses without chosen
Signature Spells do not either. This was already the behavior of `RecoverClassResources`;
`TestWizardSignatureRecoveryIsPerSpellAndRestOnly` pins the negatives and the
PostgreSQL test in `arcane_casting_integration_test.go` already covers the rest.

## Long Rest spell changes (#1774, #1766, #1786)

A Wizard's `rest-long` entry may add `+prepare=a,b,c` (the new prepared list) and
`+cantrip=old>new` (one cantrip replaced) and, at level 18, `+mastery=old>new` after the usual entry, for example
`resumed-1+prepare=magic-missile,shield+cantrip=light>fire-bolt`. They apply as
the rest finishes. The prepared list follows the Preparation rule (distinct book
spells, within the table's count, of a slot level the Wizard has, so it can grow
when the table does). The cantrip must be known and replaced by a Wizard cantrip
not yet known. Any refused choice refuses the whole rest. A rest stopped early, a
Short Rest and any other class carry no such change. The web Long Rest option
shows the book's spells as checkboxes and a cantrip swap; the terminal takes
`/rest long prepare=SPELL,SPELL cantrip=OLD>NEW`.

## Spellbooks as items (#1767, #1770 to #1772)

A Wizard's current spellbook is an item. The sheet names it (`spellbook.item`)
and holds its spells (`spellbook.book`); any other book holds its own on the
item, private to the server. Each time the character is read,
`game.WithSpellbook` checks whether the current book is among its items. A
Wizard without `spellbook.item`, such as a test fixture, always has the book at
hand.

**While the book is away** the Wizard casts its prepared spells as usual. It
can't cast a Ritual it hasn't prepared, change prepared spells or a Spell Mastery
spell on a Long Rest, or use Memorize Spell, Arcane Recovery or a scroll copy.
The spells of a level gained meanwhile wait in `spellbook.unwritten`; new
prepared spells come from them. They are written for free in the first book at
hand.

`spellbook-copy` does the work with books. `ITEM=spell,spell` names a book and
the spells to write, and `ITEM=use` makes a book the current one. A Spell Scroll's
entry is the item alone. The inventory lists what each book offers
(`wizard_book`):

| Book | Work | Hours and price per spell level |
|---|---|---|
| a blank Book, while the spellbook is away | a new spellbook from prepared spells | 1 hour, 10 GP |
| a blank Book | a second spellbook, with any spells of the current one | 1 hour, 10 GP |
| a second spellbook of your own | more spells of the current one, or `use` | 1 hour, 10 GP; `use` is free |
| the current spellbook | prepared spells it lacks (`spellbook.remembered`) | 1 hour, 10 GP |
| notes, or another Wizard's identified spellbook | spells for the current one, of a level the Wizard can prepare | 2 hours, 50 GP |

- Only a Book (25 GP) is a blank book. Writing uses it up and makes the
  Spellbook item.
- Only a scroll asks for an Arcana check. Notes and books stay as they are.
- A prepared spell that the current book lacks stays prepared. It is forgotten
  once another spell is prepared in its place.
- The rules of every coin action hold: no work during a fight or while Blinded,
  and the clock, the coins, the book and the spells are saved together.
- Another Wizard's spellbook shows no spells until the character casts Identify
  on it. From then on the character can read it.

The storyteller's `give_item` hands over notes (a name, a description and
`spells`), another Wizard's spellbook (`Spellbook` with `spells`), or the
character's own book that it had given away (`Spellbook` alone).

## Memorize Spell (#1783)

At Wizard level 5 a Short Rest entry may add `+memorize=old>new`, for example
`hit-dice-1+memorize=shield>sleep` (or just `+memorize=shield>sleep`). As the rest
finishes the Wizard studies its book and replaces one prepared spell with another
spell of the book, in place. `srd521.MemorizeSpell` refuses a level below 5, a
cantrip on either side, an old spell that is not prepared, an always prepared
Signature or Mastery spell as either side, a new spell the book does not hold or that
is already prepared, the same spell twice and a level the Wizard's slots do not
reach. Only one swap is read: a list or a second `+memorize=` part is not the
canonical spelling. A rest without the part studies nothing and changes nothing. A
refused swap refuses the whole rest before any Hit Die is rolled. The Character
tab's Short Rest options show the choice to a Wizard who has the feature (the book
spells that are not prepared). The Long Rest preparation list is separate (above).

## Consumed forms (#1999, #2000, #2001, #2002, #2003)

`srd521.FormRecord` returns the pinned Riding Horse or Commoner statistics (PDF pp.
360 and 275) and a content revision, only when the catalogue record matches the
printed values exactly. The Riding Horse is a Large Beast, Unaligned, AC 11,
Initiative +1, 13 HP (2d10 + 2), Speed 60 ft., Strength 16, Dexterity 13,
Constitution 12, Intelligence 2, Wisdom 11, Charisma 7, passive Perception 10, no
language, CR 1/4, PB +2. The Commoner is a Medium or Small Humanoid, Neutral, AC 10,
Initiative +0, 4 HP (1d8), Speed 30 ft., every score 10, Club, Common, CR 0, PB +2.
A record that is a Celestial or other type, has a 100-foot speed (the Phantom Steed),
another Hit Point value, a proficiency, an extra action, bonus action or defense, or
another trait or size is refused.

- `NewFormSnapshot` pins one form at its revision and one size the source lists, with
  the printed average Hit Points (13 or 4): a stale revision, another form's revision
  and an unlisted size are refused.
- `ResolveFormAttack` rolls the form's one attack from injected dice against an actual
  target Armor Class. Hooves: +5, reach 5 ft., 1d8 + 3 Bludgeoning, so an injected 8 is
  11. Club: +2, reach 5 ft., 1d4 Bludgeoning with no Strength bonus, so an injected 4 is
  4. A critical hit doubles the die only. No target, no dice, a stale revision or another
  action rolls nothing.
- `ResolveCommonerTraining` records Training: the one skill the GM chose. The caller
  passes `gm` only from the campaign's authoritative GM actor. A player's choice, no
  choice (a default is never inferred), a second skill and an unknown skill are refused.
  `CommonerTraining.Check` adds the Proficiency Bonus and Advantage to that skill only.

Phantom Steed and mounted combat use the Riding Horse. A Commoner fights with its stat
block like [any other creature](foe-roster.md#every-other-stat-block), and Simulacrum
copies it.

In play the storyteller chooses the Training when it stages a Commoner
([Fights the story brings](srd-5.2.1-story-turns.md#fights-the-story-brings)). The
creature keeps the skill in `srd521_training`, which the API doesn't send to players. The
skill then counts for the ability checks that Edda rolls for a creature: Study actions
against an illusion, a phantasm or Detect Thoughts, Strength (Athletics) or Dexterity
(Acrobatics) to get free, and the search for the thorns of a Spike Growth. A Simulacrum of
the Commoner has the same Training. A Commoner that the owner adds to a fight has none.

## Feat offers (#1193, #1198)

The [feat selection](feat-selection.md) fixture offers a Sorcerer its Ability
Score Improvement grants at class levels 4, 8, 12 and 16, each taken on its own,
and an Epic Boon or another qualified feat at 19, with nothing chosen for the
character. The Sorcerer has Spellcasting, so it may take Boon of Spell Recall
([Free Casting](feat-selection.md#epic-boons-395-396-398-399-400)); Boon of
Dimensional Travel is only a recommendation. Rules and isolated PostgreSQL
tests pin those grants for the Sorcerer.

## Controls

- **Web.** The Character tab lists the resources, capabilities and, for a
  Wizard, the spellbook. Class features offers Innate Sorcery.
- **TUI.** The sheet shows the same resources, capabilities and spellbook.
  `/feature` uses Innate Sorcery.

## Not covered

- Casting a spell the cohort doesn't have and Arcane Recovery.
- Casting from mixed spellcasting classes. The isolated Fighter/Wizard
  uses the Wizard as its sole spellcasting class.

## Verification

- `internal/rules/srd521/arcane_fixtures_test.go`: the list, counts, spellbook,
  Scholar, subclasses, Sorcery Points, Innate Sorcery and predicates, with the
  negative cases.
- `internal/handlers/arcane_fixtures_integration_test.go` (PostgreSQL): inert
  preview, rollback at each write, racing and replayed confirmations, rests,
  and the level 3 subclass choices in `creation_choice_integration_test.go`. The
  same file covers Dragon Wings (preview, rollback, race, replay, movement) and the
  Wizard's Long Rest spell changes.
- `internal/rules/srd521/wave3_arcane_test.go`: Restoration reset, Elemental
  Affinity damage, Metamagic spending, Dragon Wings recovery, found spells,
  Spell Mastery and Long Rest spell changes.
- `internal/rules/srd521/spell_books_test.go` and
  `internal/handlers/spellbooks_integration_test.go` (PostgreSQL): spellbooks as
  items.
- `internal/rules/srd521/consumed_forms_test.go`: the pinned forms, snapshots,
  attacks and Training with their negative cases. Memorize Spell is in
  `wizard_features_test.go` and its PostgreSQL test (preview, rollback, race, replay) in
  `arcane_fixtures_integration_test.go`.
- `internal/rules/srd521/arcane_casting_test.go` and
  `internal/handlers/arcane_casting_integration_test.go` (PostgreSQL): casting,
  Rituals, Spell Mastery, Signature Spells and Flexible Casting, with inert
  previews, rollback, races and replays.
- `internal/rules/srd521/{sorcerer_features,wizard_features,caster_proficiencies}_test.go`:
  the items above with their negative cases. The handler integration tests also
  cover Sorcery Incarnate and Sorcerous Restoration (preview, rollback, race,
  replay).
- `internal/rules/srd521/sorcerer_wave_test.go`, `sorcerer_wave2_test.go` and
  `internal/handlers/sorcerer_spells_integration_test.go` (PostgreSQL): the Sorcerer
  choice action (preview, rollback, race, replay, stale preview), Draconic Spells,
  Innate Sorcery's DC and Advantage in a real cast, the Metamagic protocol and the
  created-slot Long Rest negatives.
- `internal/rules/srd521/evoker_features_test.go`,
  `internal/handlers/evoker_features_integration_test.go` (PostgreSQL),
  `frontend/tests/browser/evoker-options.spec.ts` and `tui/spell_test.go`: Sculpt
  Spells, Empowered Evocation, Overchannel and Elemental Affinity on casts.
- `internal/handlers/wizard_levels_integration_test.go` (PostgreSQL): a created
  Wizard takes levels 6 to 20 with each row of the Wizard Features table, its
  refusals, rollback, race and replay.
- `tui/character/class_features_test.go` and
  `frontend/tests/{ActionPreview,RulesSheet}.test.tsx`.

Apart from the Evoker options, no browser journey was run for these items, and no
device journey was run for any.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 64-70 and 77-82; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). The
isolated entitlement, the saved spellbook and the campaign-clock minute are
Edda adaptations. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).

### Evoker Potent Cantrip: missed attack

On the isolated Evoker's qualified damaging cantrip attack, a miss against
a creature deals half of the ordinary damage, rounded down; from level 10 that
damage includes Empowered Evocation. A miss does not become a hit: Ray of Frost
does not slow the target, and no hit rider or object effect is applied. A hit
still uses the ordinary damage and rider. The damage dice use the cantrip's total-level scaling and go through
the same typed damage owner and receipt.

A creature that succeeds on its saving throw against an Evoker's damaging
cantrip takes half of the damage, rounded down, with no other effect. This
covers every cantrip with a save, also one learned outside the Wizard list, such
as Sacred Flame or Vicious Mockery. Against another caster's cantrip a
successful save still means no damage.
