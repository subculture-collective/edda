# Spirit Guardians fixture (#2058, #2059)

One explicitly entitled level 5 or level 7 Cleric casts Spirit Guardians in an
encounter. Edda tracks the creatures left unaffected, membership of the 15-foot
Emanation, the three triggers, the once-per-turn Wisdom save with its damage,
and the halved Speed. This is an isolated implementation fixture: it adds no
production eligibility, Cleric casting mode, other spell, start-of-turn
scheduler, ordering choice or monster spellcasting.

A Cleric of a class build casts the spell through the
[spell cohort](spell-cohort.md#clouds-walls-lightning-suggestions-and-a-floating-weapon)
instead. This page is about the fixture.

## Entry and authority

The character is projected only from a stored test build. No creation,
advancement, import or public API writes it, and catalogue records grant
nothing. `stats.srd521` is a `cleric` build with a `casting` object that holds
`spirit_guardians` and no other casting resource:

| Field | Meaning |
|---|---|
| `profile` | `cleric-spirit-guardians-isolated-v1` |
| `isolated_entitlement` | must be `true` |
| `alignment` | `good` or `neutral` deals Radiant, `evil` deals Necrotic; `unaligned`, empty or any other value keeps the cast unavailable |
| `spell_save_dc` | the bound DC, 1 through 30; Edda does not derive it |
| `level_3_slots`, `level_4_slots` | level 5 has up to 2 and 0; level 7 up to 3 and 1 |

The fixtures are
[`cleric5_spirit_guardians.json`](../internal/rules/srd521/testdata/cleric5_spirit_guardians.json)
and
[`cleric7_spirit_guardians.json`](../internal/rules/srd521/testdata/cleric7_spirit_guardians.json).
The sheet offers this one spell. Verbal, somatic and material components, the
prayer scroll and its replacements, and the free hand are not checked; the
existing one-slotted-spell-per-turn budget still applies. Ending concentration
and waiting a quiet minute are the only lifecycle actions: rests are refused.

A creature's Wisdom saving throw modifier comes from its pinned Bandit, Wolf or
Brown Bear stat block. An ordinary fixture NPC needs the reserved property
`srd521_wisdom_save`, exactly
`{"profile":"wisdom-save-isolated-v1","modifier":N}` with `N` from -5 through
30. The model NPC writer already refuses every `srd521_*` property, and no API
installs it.

## Cast and designation

The cast needs the caster's turn in an active encounter, because only movement
steps and turn ends force the save and Edda tracks those only there. It spends
one slot of level 3 or higher and the Magic action, starts concentration for up
to 600 campaign seconds and replaces the earlier concentration. It rolls
nothing, and a creature already inside makes no save.

The confirmation's `target_ids` names the creatures left unaffected: any number,
including none. Only creatures the encounter already shows the player are
offered, so the list never reveals a hidden one (an Edda disclosure
adaptation). A hidden, unmet, unknown or repeated ID rejects the whole cast
without saying which. The set is saved with the cast. `target_ids` is refused on
every later action, so nothing can change it.

The caster is never in the area. The source lets the creator include the
origin; Edda does not offer that choice. The preview lists the caster as an
unavailable choice with the reason, and the intent
`spirit-guardians:include-caster` returns the same reason.

One Spirit Guardians is tracked per encounter. A second cast while one is
active is unavailable.

## Membership and triggers

A creature is inside when its exact distance from the caster is 15 feet or less
and its cover is not total. Edda stores no grid, so this distance test is an
adaptation. Unknown distance, line of sight or cover keeps movement and turn
ends unavailable with a reason.

| Trigger | Committed by |
|---|---|
| The Emanation reaches a creature | the caster's 5-foot approach |
| A creature enters it | a 5-foot step of that creature's approach, resolved before its next step |
| A creature ends its own turn inside | the confirmation that ends that turn, including after a reaction is taken or declined |

Nothing else forces a save: not the cast, any turn start, the caster's turn end
or staying inside on another turn. A new scene ruling that changes a position is
not a movement, so it forces no save; neither does starting a new encounter
with a creature already inside. Forced movement and teleportation are not
supported as entries.

A creature saves at most once per turn. Migration `00051` adds
`emanation_saves`, with one row for each cast, creature, encounter and turn
sequence; the row also records the round and turn owner. Creatures forced by one
step share one damage roll (3d8, plus 1d8 per slot level above three) and each
rolls its own save, with a live [Bless](bless-recipients.md) d4. A success takes
half, rounded down. A damaged character takes the usual concentration and 0 HP
consequences. The two-actor encounter holds one other creature; the trusted
adapter `engine.ApplyEmanationTrigger` resolves more of them in isolated state.

A preview of a step or a turn end lists the saves it will force and rolls
nothing. If a save would fall at the same moment as another effect on that
creature, such as a pending Acid Arrow, the action is unavailable: Edda has no
way to choose the order. Ending concentration stays open.

The effect ends with the caster's concentration (a failed save after damage,
Incapacitated, 0 HP, death, a new concentration spell or the player's choice) or
after ten minutes. Ending refunds nothing and reverses no damage.

## Halved Speed

While a creature that was not designated is inside, its Speed is half, rounded
down, and so is every special speed. The halving is derived from the live cast
and the current position each time it is read. It is never saved, so it cannot
apply twice or outlast the effect, and base Speed never changes.

The source does not say how to count movement when Speed changes during a move.
As an Edda adaptation of the rule for switching between Speeds, each 5-foot step
is checked against the Speed in force in the space the creature is leaving,
minus the movement already spent this turn. With Speed 30, a creature that
walked 10 feet and is inside has 15 - 10 = 5 feet left; one that spent 20 has
none. A refused step reports the feet left. The movement receipt names this
adaptation in its Speed derivation.

Only the creature's side of the two-actor encounter can be halved. The player
is the caster there, so Dash and Stand Up are unchanged.

## Receipts and disclosure

A public save receipt shows the creature's name, the caster's DC, the outcome,
the damage dice and the damage. It omits the creature's die, modifier, total and
Hit Points; those stay in the private `emanation_saves` record. A creature whose
Speed was halved gets a movement receipt with base and projected Speed, special
speeds, distance moved and feet left.

Each confirmation commits its costs, movement, membership, saves, damage, save
records and history in one transaction. A retry with the same action ID returns
the saved receipt without rolling.

## Controls

- **Web.** On your encounter turn choose Spirit Guardians under Spells, pick the
  slot level, preview, tick any creatures to leave unaffected and confirm. Use
  the existing encounter movement and End turn entries. A lost response keeps
  the same request for retry and reload. Encounters start in the web client.
- **TUI.** `/spirit-guardians <slot>` lists the choices,
  `/spirit-guardians <slot> none` or `/spirit-guardians <slot> <number>...`
  previews the cast, and `/spirit-guardians include-self` shows why the caster
  cannot be included. `/guardians approach|retreat|move|end-turn|decline`
  previews an encounter action. `/confirm-spirit-guardians` commits and retries
  with the same action ID, and `/cancel-spirit-guardians` drops the preview. The
  caster is your current character, or the one
  [`/as` names](tui-characters.md), and needs the entitlement.

## Verification

- `internal/rules/srd521/spirit_guardians_test.go`: both fixture levels,
  entitlement and cast refusals, damage type and damage, the shared roll,
  once-per-turn identity, speed halving and concentration endings.
- `internal/combat/emanation_test.go`: membership, unknown facts, and the
  halved-movement accounting, including reload and ending mid-turn.
- `internal/handlers/spirit_guardians_integration_test.go` (PostgreSQL): the
  triggers, designation and disclosure refusals, forged fields, rollback after
  each write, racing and replayed confirmations, reload, the reaction pause,
  Wolf entry and defeat mid-approach, a carried-over cast, level 7, and the
  multi-creature adapter with a damaged concentrating character.
- `tui/spirit_guardians_test.go` and
  `frontend/tests/browser/spirit-guardians.spec.ts` (1440 and 390 pixels, API
  doubles).

The browser fixtures do not establish database atomicity, and the phone width is
not a physical phone.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 5, 16, 21-22, 36, 105-106, 164-165,
177, 179, 181, 187 and 188; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). The
encounter-only cast, the known-creature designation list, the caster
restriction, the distance test, the single tracked cast, the refusal of
same-moment effects, the stored save modifier ruling and the switching-Speed
accounting are Edda adaptations. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
