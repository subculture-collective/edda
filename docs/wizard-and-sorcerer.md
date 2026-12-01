# Wizard and Sorcerer fixtures (#1764, #1766, #1767, #1779, #1790, #1174, #1183, #1187, #1192, #1176, #1189, #1190, #1194, #1196, #1201, #1203, #1205, #1760, #1761, #1768, #1771, #1773, #1787, #1791)

Parts of #2153 (Wizard) and #2151 (Sorcerer). These run on the isolated
[class feature fixtures](class-features.md): an entitled Wizard or Sorcerer of
any level from 1 to 20, built the same way as the Fighter, Bard, Cleric and
Druid in [class resources](class-resources.md). No player can reach them.
Nothing here adds class creation, advancement, spell casting or production
eligibility.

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
| `sorcery_points_spent` | Sorcerer | spent Sorcery Points |
| `innate_sorcery_spent` | Sorcerer | spent Innate Sorcery uses |
| `innate_sorcery_until` | Sorcerer | campaign second the active Innate Sorcery ends |
| `subclass` | both | `evoker` (Wizard) or `draconic-sorcery` (Sorcerer), level 3 or later |
| `metamagic` | Sorcerer | the chosen Metamagic options: none, or exactly the table's count |
| `restoration_spent` | Sorcerer | 1 once Sorcerous Restoration was used since the last Long Rest |
| `elemental_affinity` | Draconic Sorcerer, level 6 | `acid`, `cold`, `fire`, `lightning` or `poison` |
| `dragon_wings_spent`, `dragon_wings_until` | Draconic Sorcerer, level 14 | the spent use, and the campaign second the wings end |
| `spellbook.signature`, `spellbook.savant` | Wizard | Signature Spells (level 20) and the Evoker's two free spells |

The Wizard's Scholar Expertise is the build's existing `expertise` list. A
Sorcerer may not have a spellbook, and a Wizard may not have Sorcerer fields.
Any value outside the tables below makes the build unreadable; nothing is
repaired.

## Wizard

**Spell list and membership (#1764).** The 217 printed Wizard entries (PDF pp.
79-82) are in `internal/rules/srd521/testdata/wizard_spell_list.json`, with
level, school and the Ritual, Concentration and Material flags. A spell is a
member only if the printed list names it. Fireball and Mind Spike are members.
Phantasmal Force (its header names the Wizard, the list does not) and Sorcerous
Burst are not. Membership grants no casting.

**Cantrips (#1766).** A Wizard knows exactly 3 cantrips, 4 from level 4 and 5
from level 10, all from the list at level 0. The Long Rest replacement of one
cantrip is **not played**.

**Spellbook identity (#1767).** The sheet shows a Tiny book, 3 lb, 100 pages,
with the owner's appearance and material text (60 characters or fewer, plain).
It holds spells of level 1 or higher from the list, at least one, with no
cantrips. `Prepared` may hold at most the table's count (4 at level 1, 25 at
level 20) from the book, at a slot level the Wizard has. The 100 pages give no
spell capacity. `srd521.ReadSpellbook` returns the book only to its owner or an
Identify reader; any other reader gets an error. The sheet is the owner's own.

**Scholar (#1779).** From Wizard level 2, `expertise` may hold one skill from
Arcana, History, Investigation, Medicine, Nature and Religion that the build is
also proficient in. The skill doubles the Proficiency Bonus. Two skills, a
repeat, an unproficient skill, Insight and level 1 are refused.

**Evoker identity (#1790).** `subclass: "evoker"` needs Wizard level 3. It lists
Evocation Savant and Potent Cantrip at 3, Sculpt Spells at 6, Empowered Evocation
at 10 and Overchannel at 14. The features' effects are not played. The same
choice is offered as a one-time `choose-subclass` action on the level 3
[creation choice fixture](creation-choices.md).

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
restores none. Spending points (Font of Magic conversions, Metamagic) is **not
played**.

**Innate Sorcery (#1187).** Two uses at every level. On the player's encounter
turn, `combat-innate-sorcery` spends the Bonus Action and one use and saves an
end second 60 seconds after the campaign clock. It is refused outside an
encounter, off the turn, with the Bonus Action spent, with no use left, while
already active, and for any other class. It needs no concentration and starts
none. The sheet lists an active Innate Sorcery. A Long Rest restores both uses;
a Short Rest restores none. The save DC bonus and spell attack Advantage are
**not applied**, because nothing casts yet. The Incarnate two-point alternative
is not played.

**Draconic subclass (#1192).** `subclass: "draconic-sorcery"` needs Sorcerer
level 3. It lists Draconic Resilience and Draconic Spells at 3, Elemental
Affinity at 6, Dragon Wings at 14 and Dragon Companion at 18. Their effects are
not played. The choice is also a one-time `choose-subclass` action on the level
3 creation choice fixture.

**Spell slots.** Both classes project the full caster slot table, and a Long
Rest restores every slot.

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
  one, for the caller to offer when the Sorcerer gains a level. Nothing spends
  points on Metamagic.
- **Sorcerous Restoration (#1194).** At Sorcerer level 5 a Short Rest entry may add
  `restore-N` (`hit-dice-2+restore-2`): when the rest finishes it regains N
  expended Sorcery Points, at most half the Sorcerer level rounded down, and the
  feature is spent until a Long Rest. N above the half, above the expended points
  or a second use refuses the whole rest. The Character tab's action list offers
  the amounts the sheet allows.
- **Sorcery Incarnate (#1196).** At level 7, with no Innate Sorcery use left and 2
  Sorcery Points, `combat-innate-sorcery` costs the Bonus Action and 2 points
  instead of a use. With a use left it never takes points. The other Incarnate
  benefit is not played.
- **Draconic Resilience (#1201).** An unarmored Draconic Sorcerer's Armor Class is
  10 plus its Dexterity and Charisma modifiers, replacing the bound
  `armor_class`. The fixture allows no armor.
- **Elemental Affinity (#1203).** `elemental_affinity` names one of the five types;
  the sheet gains a Resistance source for it (`draconic-elemental-affinity`).
  Other types, an unchosen affinity, level 5 and other subclasses give none. The
  spell damage bonus is not played.
- **Dragon Wings (#1205).** One use, restored by a Long Rest or 3 Sorcery Points.
  `ManifestDragonWings` gives a 60-foot Fly Speed for an hour from the campaign
  clock, `DismissDragonWings` ends it with no action, and an expired or dismissed
  wing leaves the use spent. The sheet lists active wings. These are rule
  functions and a sheet resource: **no encounter action manifests or dismisses
  them yet**, and no movement rule reads the Fly Speed.

## Wizard book rules

These change the saved spellbook only; there is no action for them yet.

- **Initial book (#1768).** `InitialSpellbook`: three cantrips and exactly six
  distinct level 1 Wizard spells. The six suggested spells are never required.
- **Copy own spell (#1771).** `CopyOwnSpell` prices copying a spell the own book
  holds into another book at 1 hour and 10 GP per spell level. A spell the book
  does not hold (found text), or too little time or gold, is refused. The own book
  is unchanged.
- **Preparation (#1773).** `PrepareSpells` replaces the prepared list: distinct
  level 1 or higher book spells, within the table's count, of a level the Wizard's
  own slots reach.
- **Signature Spells (#1787).** `ChooseSignatureSpells` records two distinct level 3
  book spells for a level 20 Wizard, once. They are always prepared and never count
  against the prepared list; a spell in both lists is refused. Casting them and their
  recovery are not played. Spell Mastery (#1784) is a separate item and is not here.
- **Evocation Savant (#1791).** `ChooseEvocationSavant` adds two Wizard Evocation
  spells of level 2 or less to an Evoker's book at no cost, once, from level 3. It
  prepares neither.

## Controls

- **Web.** The Character tab lists the resources, capabilities and, for a
  Wizard, the spellbook. Class features offers Innate Sorcery.
- **TUI.** The sheet shows the same resources, capabilities and spellbook. The
  TUI has no encounter, so Innate Sorcery is web only.

## Not covered

- Memorize Spell (#1783): the Short Rest swap needs a study step and a choice
  action that do not exist yet.
- The Long Rest cantrip replacement (the replacement half of #1766).
- Casting any Wizard or Sorcerer spell, learning spells from found text,
  Arcane Recovery, spending points on Metamagic and Font of Magic conversions.
- Actions, receipts and saved history for the spellbook rules, Metamagic
  selection and Dragon Wings. They are rule functions with unit tests; only
  Sorcery Incarnate and Sorcerous Restoration run through confirmed actions.

## Verification

- `internal/rules/srd521/arcane_fixtures_test.go`: the list, counts, spellbook,
  Scholar, subclasses, Sorcery Points, Innate Sorcery and predicates, with the
  negative cases.
- `internal/handlers/arcane_fixtures_integration_test.go` (PostgreSQL): inert
  preview, rollback at each write, racing and replayed confirmations, rests,
  and the level 3 subclass choices in `creation_choice_integration_test.go`.
- `internal/rules/srd521/{sorcerer_features,wizard_features,caster_proficiencies}_test.go`:
  the items above with their negative cases. The handler integration tests also
  cover Sorcery Incarnate and Sorcerous Restoration (preview, rollback, race,
  replay).
- `tui/character/class_features_test.go` and
  `frontend/tests/{ActionPreview,RulesSheet}.test.tsx`.

No browser or device journey was run for these items.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 64-70 and 77-82; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). The
isolated entitlement, the saved spellbook and the campaign-clock minute are
Edda adaptations. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
