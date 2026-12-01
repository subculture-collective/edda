# Wizard and Sorcerer fixtures (#1764, #1766, #1767, #1779, #1790, #1174, #1183, #1187, #1192)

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

## Controls

- **Web.** The Character tab lists the resources, capabilities and, for a
  Wizard, the spellbook. Class features offers Innate Sorcery.
- **TUI.** The sheet shows the same resources, capabilities and spellbook. The
  TUI has no encounter, so Innate Sorcery is web only.

## Not covered

- Memorize Spell (#1783): the Short Rest swap needs a study step and a choice
  action that do not exist yet.
- The Long Rest cantrip replacement (the replacement half of #1766).
- Casting any Wizard or Sorcerer spell, preparing or learning spells,
  Arcane Recovery, Metamagic, Font of Magic conversions and Sorcerous
  Restoration.

## Verification

- `internal/rules/srd521/arcane_fixtures_test.go`: the list, counts, spellbook,
  Scholar, subclasses, Sorcery Points, Innate Sorcery and predicates, with the
  negative cases.
- `internal/handlers/arcane_fixtures_integration_test.go` (PostgreSQL): inert
  preview, rollback at each write, racing and replayed confirmations, rests,
  and the level 3 subclass choices in `creation_choice_integration_test.go`.
- `tui/character/class_features_test.go` and
  `frontend/tests/{ActionPreview,RulesSheet}.test.tsx`.

No browser or device journey was run for these items.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 64-70 and 77-82; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). The
isolated entitlement, the saved spellbook and the campaign-clock minute are
Edda adaptations. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
