# Counterspell reaction window (#356)

One prepared level-one Cleric starts the supported Cure Wounds self cast while
one trusted NPC can react with Counterspell. The cast stays pending until an
explicit react or decline. This is an isolated implementation fixture: it adds
no Wizard build, monster spellcasting, NPC AI or production eligibility.

## Trusted reactor ruling

A living, already encountered NPC in the caster's location carries a
`srd521_counterspell` property with exactly twelve fields. The model NPC writer
already refuses every `srd521_*` property, and no API installs it.

| Field | Meaning |
|---|---|
| `profile` | `counterspell-isolated-v1` |
| `actor_ids` | casters this ruling applies to |
| `location_id` | the scene it was adjudicated in |
| `hidden` | a hidden creature is never a reactor |
| `distance_feet`, `line_of_sight`, `cover` | the reactor must see the casting within 60 feet with a clear path |
| `prepared`, `somatic` | Counterspell is prepared and its Somatic component is available |
| `reaction_available`, `level_3_slots` | an unspent Reaction and at least one level 3 slot |
| `save_dc` | the reactor's spell save DC, 1 through 30 |

Cure Wounds' Verbal and Somatic components are the observable casting the
trigger needs; without them the cast is unavailable anyway.

- A fact that is known to rule the reaction out (spent Reaction, no slot, no
  component, unseen, beyond 60 feet, Total Cover, another caster or scene,
  hidden) opens no window, and Cure Wounds resolves as before.
- A missing, extra, null, mistyped or impossible fact, or two eligible
  reactors (their order is not supported), makes Cure Wounds unavailable. The
  reason names no creature and no spell.
- The Cure Wounds preview never says that a creature could react. Its revision
  covers the ruling, so a change after the preview needs a new one.
- Only the self cast can be suspended. A reactor may always decline to react,
  so Cure Wounds on an ally and every other spell resolve without a window.

## Pending attempt

Confirming the cast saves `stats.srd521.casting.pending_cast`: the action ID,
spell, slot level, target, reactor ID and name, and campaign time. It spends the
casting time (the Magic action) and nothing else: no HP, slot, die or reactor
resource. In the two-actor encounter the action budget is spent and the
one-slotted-spell limit is left open.

While an attempt is pending, every other prepared action in the campaign is
unavailable, so the clock, turn and participants cannot move under it. A caster
at 0 HP holds nothing.

A free-text turn waits too. The shared turn path refuses it before the model
runs and saves nothing, and the web story and the TUI show the reason the other
actions give. It does not resolve the window: only an explicit react or decline
does. SRD 5.2.1 campaigns, the only ones that can hold an attempt, already
refuse every free-text turn with a generic guard. This reason replaces it while
the attempt is pending, and it also replaces the
[reason for a character that cannot act](zero-hp.md#free-text-turns), because
the death save that reason points to is held as well.

The campaign owner records the reactor's choice. This is an Edda adaptation:
no NPC behaviour chooses for it. Each decision names the attempt ID, so it can
never apply to a later cast.

| Decision | Reactor cost | Caster |
|---|---|---|
| Decline | none | Cure Wounds resolves once: 2d8 + Wisdom, one level 1 slot |
| React, save fails | Reaction and one level 3 slot | no healing; Magic action wasted; level 1 slot not spent |
| React, save succeeds | Reaction and one level 3 slot | Cure Wounds resolves once and spends the slot |
| Decline with the caster at 0 HP | none | the attempt closes with no healing, die or slot |

The Constitution saving throw takes a live [Bless](bless-recipients.md) d4.
React is unavailable if the reactor stops qualifying while the cast is pending;
decline stays open. Each step commits its costs, dice, state, encounter budget,
history and receipt in one transaction, and a retry with the same action ID
returns the saved receipt.

Receipts show the reactor's name, the save's dice and total, and the outcome.
They omit the reactor's DC, remaining slots and statistics. The reactor's
Reaction does not return by itself; a new trusted ruling is required. The
existing opportunity attack window is unchanged.

A concentration spell would replace the caster's Concentration when casting
starts, even if interrupted. Cure Wounds does not use Concentration, and no
concentration spell can be suspended here.

## Controls

- **Web.** After the cast is suspended, the action menu offers the reactor's two
  choices. Preview, then confirm. A lost response keeps the same request across
  a reload, and the sheet restores the pending attempt.
- **TUI.** `/counterspell react` or `/counterspell decline` previews,
  `/confirm-counterspell` commits and retries with the same action ID, and
  `/cancel-counterspell` drops the preview. The attempt stays pending. If the
  caster is not your current character, the refusal gives the
  [`/as` command](tui-characters.md) to use. The TUI has no Cure Wounds command;
  casts start in the web client.

## Not covered

- The player's own Counterspell against a creature that casts is in
  [the foe roster](foe-roster.md#the-priest-acolytes-healing-word-and-counterspell):
  a Priest Acolyte's Healing Word (#1277, #1278) and a Cultist Fanatic's Hold
  Person on the player. It uses the encounter's reaction window, not this
  pending-attempt fixture.
- A reactor's Counterspell against any cast but the Cure Wounds self cast: the
  window holds one fixed attempt, with no way to resume an arbitrary spell.

## Verification

- `internal/rules/srd521/counterspell_test.go`: suspend without spending, every
  outcome and the refusals.
- `internal/handlers/counterspell_integration_test.go` (PostgreSQL): each
  trigger refusal and unclear ruling, disclosure, stale previews, history
  rollback before and after the decision, racing and replayed confirmations,
  reload, the campaign hold, and the encounter budget.
- `tui/counterspell_test.go` and `frontend/tests/browser/counterspell.spec.ts`
  (1440 and 390 pixels, API doubles, both responses lost).

The browser fixtures do not establish database atomicity, and the phone width is
not a physical phone.

## Source

This adapts the pinned SRD 5.2.1 (PDF pp. 105, 120 and 179; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`).
Counterspell here is the 5.2.1 Constitution saving throw, with no ability check
or automatic success by level. See [the source pin, attribution and
exclusions](srd-5.2.1-conformance.md).
