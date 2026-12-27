# Bless (#352)

A Cleric or Paladin who has Bless prepared casts it on known creatures. Each
affected attack roll and saving throw adds one recorded d4.

- A **class record** casts it with its own spell slots of any level: three
  creatures with a level 1 slot and one more for each slot level above 1. The
  entry is `cleric-bless` or `paladin-bless`. A Life Domain Cleric always has it
  prepared.
- The first release's level 1 Cleric record casts `bless` with a level 1 slot,
  and only with the test entitlement below. It becomes a class record at level 2
  (see [character advancement](character-advancement.md)).

## Entry and authority

- **Entitlement of the first Cleric record.** `stats.srd521.casting.isolated_bless = true`, together with
  the recorded Bless preparation. No public API writes it. Without it the sheet
  keeps Bless recorded and unplayable, which is the state of every created
  Cleric. The Shield of Faith entitlement does not grant it.
- **Material component.** An owned item (quantity above zero) whose properties
  state `"srd521_id": "holy-symbol"`, or the bought item's identity for it. An
  item with no `value_gp` has the listed price, 5 GP for every form of Holy
  Symbol; a recorded `value_gp` must be a whole number of at least 5. An item
  name, an unkeyed item, a text or fractional price and the Spellcasting Focus
  ruling are refused. The item is not consumed.
- **Recipients.** The caster, plus other active characters the campaign owner
  controls and living, already encountered NPCs, all in the caster's current
  location. In a fight they are the caster and the allies within 30 feet who aren't behind
  total cover. Outside one they are the creatures and characters that the owner or the
  storyteller [placed around the caster](gm-rulings.md#what-a-spell-asks-about-the-scene)
  within 30 feet and in sight; the preview asks who is there. A creature can also
  carry its own trusted
  `srd521_bless` ruling (on a character's stats or an NPC's properties) with
  exactly seven fields: `profile` (`bless-isolated-v1`), `actor_ids` (casters it
  applies to), `location_id`, `hidden` (false), `distance_feet` (0 through 30),
  `line_of_sight` (true) and `cover` (any recognized value except total). The
  model NPC writer already refuses every `srd521_*` property. A creature that no
  ruling places is never listed.
- **Selection.** The confirmation carries `target_ids`: one to three distinct
  offered creatures. A duplicate, a fourth, an unlisted ID or a `target_id`
  beside it rejects the whole cast before any write. `target_ids` is refused on
  every other action.
- **Costs.** One spell slot and the Magic action (verbal, somatic). The
  encounter budget enforces one slotted spell per turn.

## Effect

Bless starts Concentration for up to 60 campaign seconds and replaces the
caster's earlier Concentration. Migration `00049` records each cast's spell in
`concentration_casts` and allows several `concentration_recipients` rows per
cast, so one cast identity owns every link. A caster's ending or replacement
removes only that caster's links.

A creature affected by several live casts adds one d4. The latest confirmed
cast supplies it, and an earlier one applies again with its own expiry when the
later one ends first. Reads require `start <= now < expiry` and the caster's
matching saved Concentration. Inside a resolving encounter, `now` includes the
rounds the same confirmation has already advanced.

| Roll | Source of the d4 |
|---|---|
| Sheet saving throw | `srd521.ResolveCheck` (saving throws only) |
| Concentration Constitution save | `srd521.ResolveConcentrationEvents` |
| Death Saving Throw | `srd521.ResolveBlessedDeathSave`: the total must reach 10; a natural 1 or 20 keeps its effect |
| Fighter longsword attack and opportunity attack | `srd521.ResolveLongswordAgainst` |
| NPC attack by a blessed creature, an ally's against a foe included | `IncomingAttack.AttackerBless` and `BeastAttack.AttackerBless` |
| [Spirit Guardians](spirit-guardians.md) Wisdom save by a blessed creature | `srd521.ResolveEmanationSaves` |

Ability checks, including Initiative, Athletics and Medicine, and damage never
add it. A natural 1 on an attack still misses. A preview of a saving throw, a
Death Saving Throw, an attack or an end of turn says Bless applies and
fingerprints the live cast, so a changed effect needs a new preview. No preview
rolls the d4. Each receipt records the cast ID and the die.

## Controls

- **Web.** Choose Bless under Spells, preview, tick one to three recipients and
  confirm. A lost response keeps the same request for retry and reload.
- **TUI.** `/bless` lists the offered creatures, `/bless <number> [<number>]
  [<number>]` previews, `/confirm-bless` commits and retries with the same
  action ID, and `/cancel-bless` drops it. The caster is your current
  character, or the one [`/as` names](tui-characters.md).

## Verification

- `internal/rules/srd521/bless_test.go`: entitlement, component and recipient
  refusals, replacement, reload, expiry, and which rolls take the d4.
- `internal/handlers/bless_integration_test.go` (PostgreSQL): priced component,
  listed and refused creatures, atomic rejection, stale previews, history
  rollback, racing and replayed confirmations, per-recipient reload, two
  overlapping casters, every roll in the table, replacement, ending and expiry.
- `tui/bless_test.go` and `frontend/tests/browser/bless.spec.ts` (1440 and 390
  pixels, API doubles).

The browser fixtures do not establish database atomicity, and the phone width is
not a physical phone.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 105, 106, 113 and 179; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). The
requirement for a stored price, the trusted recipient rulings, the
living-creature restriction and the choice of the latest equal cast are Edda
adaptations. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
