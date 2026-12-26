# Detect Magic through Magic Initiate (#265)

The fixed Human Acolyte Cleric records Magic Initiate (Cleric; Wisdom) with
Detect Magic and one free use (`stats.srd521.casting.choices.magic_initiate_uses`).
This slice makes only that free use playable, outside encounters. Slot casting,
Ritual casting and every other feat stay unavailable. Source: SRD 5.2.1 p. 87
(Magic Initiate) and p. 123 (Detect Magic).

Where the owner recorded no magic, [the storyteller
answers](spell-cohort.md#older-spells-the-storyteller-plays) what the spell shows.

## Actions

| Intent | Cost | Effect |
| --- | --- | --- |
| `spell-cast`, `entry_id: detect-magic`, no `slot_level` | Magic Initiate use 1→0, Magic action, no slot | Starts ten-minute concentration with the action ID; replaces current concentration and unlinks a replaced Shield of Faith recipient. The receipt says only whether adjudicated magic is sensed. |
| `detect-magic-study` | Magic action | Needs live Detect Magic concentration and sensed magic. Shows a faint aura on each visible sensed bearer, with the school only for spell-created effects. |

A `slot_level` on the cast is refused. Without a recorded choice, or with the
use spent, the preview gives the reason. A Long Rest restores the use; ending
concentration, damage saves, expiry and rests reuse the #77 lifecycle.

## TUI

The commands act for your current character, or for the one
[`/as` names](tui-characters.md), through the same preview and confirm flow as
the web client.

| Command | Effect |
| --- | --- |
| `/detect-magic` | Shows any live concentration and its expiry, or why a study is unavailable. Writes nothing. |
| `/detect-magic cast` | Previews the free-use cast. |
| `/study-detect-magic` | Previews the study. |
| `/confirm-detect-magic` | Commits the preview. A retry reuses the action ID. |
| `/cancel-detect-magic` | Drops the preview. |
| `/end-concentration <caster UUID>` | Previews ending the caster's current concentration, whatever the spell. `/confirm-faith` commits it and `/cancel-faith` drops it. |

## Scene facts

Sensing reads only `npcs.properties.srd521_magic` on NPCs at the caster's
location that already appear in the session log. The `srd521_` prefix is
reserved for trusted fixtures, so model-created NPCs cannot set it. Every key
is required and non-null; anything else is skipped and never disclosed:

```json
{"profile":"detect-magic-v1","bearer":"object","actor_ids":["<pc id>"],"location_id":"<location id>",
 "hidden":false,"distance_feet":20,"barrier":"none","visible":true,
 "origin":"spell","school":"abjuration"}
```

- `bearer` is `object` or `creature`. Sensing and studying treat both alike.
  It has no default: Edda cannot tell from the row which one it is, so a fact
  without it is invalid like any other incomplete fact.
- `hidden: true` is rejected: hidden lore is never sensed.
- `barrier` is `none` or one of the source blockers `stone-dirt-or-wood-1-foot`,
  `metal-1-inch`, `lead-thin-sheet`; a blocker hides the bearer.
- Bearers beyond 30 feet are not sensed.
- `origin` is `spell` with a school, or `other` with an empty school.
  An explicitly nonmagical object can use `origin: "none"` and an empty school.
  It is normally not sensed. A live False Aura changes only the apparent aura:
  make an ordinary object appear magical, hide a magical aura, or change a
  magical aura’s apparent school. It never changes the true fact, range,
  barrier, visibility, or who knows about the object.

When nothing is sensed, the receipt says that this does not prove that no magic
is present. Objects without NPC facts, encounter use and other senses remain
unsupported. Preview fingerprints the facts, so a changed ruling requires a
fresh preview.

A row whose fact has `"bearer":"object"` is not a character, like a
[door](narrative-combat-turns.md): the NPC list queries, the model's
"NPCs Present" context and the NPC and encountered-NPC API listings leave it
out. Campaign export keeps it. This test reads only `bearer`, so an object
stays out of the listings even if another key makes Detect Magic skip the
fact. A creature bearer stays listed, as does a row whose `bearer` is missing
or unknown. Add `bearer` by hand to a fact written before the field existed.

## Checks

- `internal/rules/srd521/detect_magic_test.go`: source-record agreement, fact
  validation, cast, study, expiry, Long Rest and damage.
- `internal/handlers/door_npc_listing_integration_test.go` and
  `internal/state/sqlc/scene_objects_test.go`: object bearers stay out of the
  NPC listings and prompt context; creature bearers stay in.
- `internal/handlers/detect_magic_integration_test.go`: PostgreSQL cast and
  study receipts, replacement, replay, rollback, stale facts, reload,
  missing or spent feat use, and the TUI preview.
- `tui/detect_magic_test.go`: command parsing, cast retry, status, study and
  cancel.

This work includes material from the System Reference Document 5.2.1 (“SRD
5.2.1”) by Wizards of the Coast LLC, available at https://www.dndbeyond.com/srd,
licensed under CC-BY-4.0 (https://creativecommons.org/licenses/by/4.0/legalcode).
Spell facts are adapted into Edda's structured rules.

## Doors and barriers

Door state alone cannot determine the barrier for Detect Magic (SRD 5.2.1,
p. 123). An ordinary door records open or closed state, lock status and
distance from the actor. It records neither material nor thickness, and it
does not identify which magical bearers lie behind it. A closed door need
not meet any blocking threshold. Opening one need not clear other barriers.

Keep using the explicit barrier on each bearer. Declaring or opening a door
does not change that fact. The door link used for martial sight establishes
no material or thickness for this spell.
