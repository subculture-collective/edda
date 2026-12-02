# Narrative combat turns: supported fixture

Issue #66 adds a two-actor ordinary melee encounter to the shared prepared-action
engine. It is explicitly partial SRD 5.2.1 support. Legacy narrative combat keeps
its existing path.

From Character, select **Start ordinary melee encounter** with an equipped,
identified longsword, preview, select a known fixture target, and confirm. The
existing target contract still requires a previously encountered, colocated NPC
with the exact `unarmored-fixture-v1` property assigned to this actor at five feet.
Arbitrary NPCs are unavailable. This change does not seed an encounter into a
production world or expose hidden actors.

The fixture declares the NPC's ordinary Unarmed Strike (+2, 1 bludgeoning on a
hit), AC 10, no conditions, and a 30-foot movement allowance for each actor.
Initiative rolls once: player d20 + projected Dexterity modifier, NPC d20 + 0.
Equal totals put the player first, the fixture's explicit tie choice. A leading
NPC acts immediately; ending the player's turn resolves the next NPC turn and
returns to the player. NPC attacks use the same ordinary attack-roll resolver as
the supported longsword, including natural 1 and 20. Fixed unarmed damage has no
critical damage dice to double.

The saved encounter contains initiative dice/order, round, active actor, HP and
remaining action, bonus action and movement. Longsword Attack consumes one action;
Potion of Healing self-use consumes one bonus action and one owned potion. Dash
consumes an action and adds the actor's current Speed for this turn only (see
[weapon-mastery-and-dodge.md](weapon-mastery-and-dodge.md)). Dodge consumes an
action. Disengage consumes an action and, for the rest of the turn, stops the
player's movement provoking Opportunity Attacks (see
[opportunity-attacks.md](opportunity-attacks.md)). Spend 5 feet consumes movement only; it does
not claim to change a scene position or target range. Ending a turn resets the
next actor's budget; wrapping initiative increments the round. The fixture
completes when the NPC reaches 0 HP or the player dies. A player at 0 HP stays
in it, Unconscious, and makes Death Saving Throws (see [zero-hp.md](zero-hp.md));
encounter rewards are not supported.

Every confirmation reloads the actor, inventory, legal targets and latest saved
encounter under the campaign turn exclusion. Its fingerprint invalidates stale
previews. Mechanics, NPC dice receipts, HP, turn budget and history commit in one
transaction. Retrying the same action ID returns the saved result without rolling
or charging again. Reload reads the latest encounter from full campaign history,
without the recent-context cutoff. Existing save/reset operations include that
history; no migration is needed.

Play uses the saved active encounter to show the combat surface after a result
or reload. Initiative and budget stay visible above the internally scrolling
story/action panel. Choose combat action opens the preview/target/confirm controls
and saved dice results; Read combat story returns to the transcript. Character
exposes the same preparation path. A completed encounter returns to normal play.
Unsupported checks during an active fixture require a different supported action.
SRD campaigns retain the existing guard against legacy model-driven mechanics.
Other reactions, mastery effects, general monster statistics, broader spatial adjudication,
conditions, spellcasting and the wider catalogue remain later roadmap work.

Verification includes deterministic economy/initiative tests, an isolated
PostgreSQL journey for initiative, attacks, potion cost, movement exhaustion,
round advancement, reload and duplicate confirmation, frontend interaction tests,
and isolated Chromium layout/reload checks at 1366×768, 360×800 and 390×844.
These fixtures do not qualify a live provider or a physical phone keyboard.


## Exact spatial rulings (#67)

The `ordinary-spatial-fixture-v1` target profile extends the same two-actor
fixture. Its server-owned `srd521_target` properties declare `actor_id`, exact
`distance_feet`, `line_of_sight` and `cover` (`none`, `half`, `three-quarters`, or
`total`). Missing or invalid facts require clarification in those scene properties
before a roll. The original `unarmored-fixture-v1` declaration at exactly five
feet retains its ordinary clear-sight/no-cover contract. Other distances on that
old profile receive no compatibility defaults.

Previews show player-known targets with distance, five-foot reach and a reason
when an attack is unavailable. Confirmation rechecks current campaign membership,
location, encounter membership, visibility and spatial rulings. Unencountered
NPCs, `hidden: true` targets and private properties are excluded, including from
encounter summaries and accessibility text. Hidden or relocated encounter members
pause the fixture until the scene membership is clarified.

Starting an encounter records the declared spatial ruling with its source hash.
Approach and Retreat each spend five movement feet and change the saved distance
by five feet on the declared unobstructed, visible, no-cover path. The old Spend
5 feet action only spends budget. Distance survives turns and reloads. A changed
server ruling replaces the prior spatial snapshot on the next committed action
and invalidates old previews. No model or client-supplied modifier decides reach.

Ordinary attacks require sight, no total cover and at most five feet of reach.
Half and three-quarters cover add +2 and +5 AC respectively, symmetrically for
this fixture. NPCs hold position and end their turn when a resolved distance,
sight or cover ruling blocks their attack. They do not teleport or invent a path.
Unknown spatial facts pause NPC resolution without rolling. General unseen
attacks, obstacles, asymmetric cover and arbitrary movement remain unsupported.

## Declared light and Darkvision (#145)

A spatial fixture target can also declare `light` at its space (`bright`, `dim`
or `dark`) and `obscurement` from other causes such as fog or foliage (`none`,
`light` or `heavy`). The observing actor's senses are the server-owned
`stats.srd521_senses = {"darkvision_feet": N}`, where `0` means no Darkvision.
The player-stat tool only changes existing integer stats, so it cannot write
the senses object.

`combat.Space.Sight` derives what the actor sees (SRD 5.2.1 Vision and Light,
Darkvision and Blinded). Dim light is lightly obscured and darkness heavily
obscured. Within its range, Darkvision treats dim light as bright and darkness
as dim; it does not reduce fog or foliage. The worse of the light and the
declared obscurement applies. No line of sight, total cover or heavy obscurement
means the target can't be seen.

The sight check intent is `ability-check` with `entry_id`
`sight-perception:<target id>` and no ability, skill or slot. It is available
only outside encounters for a known target from the same list attacks use. A
lightly obscured target gives Disadvantage. An unseen target makes the check
unavailable, because a check that relies on sight automatically fails. The
outcome still needs adjudication. A hidden, unknown or unassigned target gets
the same reason as a random ID and no target label.

When a target declares `light`, ordinary player attacks also require the actor
to see it. Facts without `light` keep the #67 rules, and the sight check asks
for the light to be clarified. Unknown light, obscurement, distance, sight,
cover or, in dim light or darkness, unknown senses make the check unavailable.
The declarations are part of the target's spatial revision and the actor
snapshot, so a changed ruling invalidates an open preview.

The actor's own Light spell (#264, see [spell actions](spell-actions.md#light-on-a-carried-object-264))
raises `light` at the target before `Sight` runs: bright within 20 feet of the
declared distance, at least dim to 40 feet. A Light declared covered raises
nothing. It never lowers a declared level, does not reduce fog or foliage, and
leaves legacy facts without `light` unresolved. Other light sources, other senses, NPC sight of the player, hiding
contests and invisibility remain unsupported.

## An ordinary unlocked door (#146)

A door is an object row in `npcs` at the actor's location, like the objects
Detect Magic reads. Its server-owned facts are `properties.srd521_door`:

```json
{"profile": "ordinary-door-v1", "actor_id": "<pc id>", "hidden": false,
 "state": "closed", "locked": false, "distance_feet": 5}
```

Every field is required. The actor knows the door when campaign history lists
it in `npcs_involved`, its facts name the actor and `hidden` is `false`. Any
other door, including a random ID, gets the same reason and no label. Unknown
fields such as a trap or a stuck door, an unknown state, an unknown lock ruling
and `locked: true` make opening unavailable; Edda never adds a lock or a
secret room. The player-facing tools cannot write `srd521_*` NPC properties.
A row with `srd521_door` is not a character: the NPC list queries, the
model's "NPCs Present" context and the NPC and encountered-NPC API listings
leave it out. Tools and API routes that take an NPC ID treat it as a missing
NPC. Campaign export keeps it. The same applies to a
[Detect Magic](detect-magic.md) object bearer.

The intent is `door-open` with `entry_id` set to the door's ID. It is available
only outside encounters, for a closed door within the actor's 5-foot reach
(SRD 5.2.1 Interacting with Objects, p. 11, and Reach). Outside combat it
takes no action and no campaign time. During an encounter it is unavailable,
because the one free object interaction per turn is not tracked; a pending
reaction is named first. Confirmation sets `state` to `open` only if it is
still `closed` and records a `srd_door` receipt and history in the same
transaction. A repeated action ID returns the saved receipt.

The character sheet lists the known doors at the actor's location as
`sheet.doors`: each has an `id` and a `name`, plus its `state` only when the
facts are those of a supported ordinary door. A client sends the `id` and
never a state, distance or lock ruling.

- **Web.** The Character tab lists the doors, and the action menu offers to open
  each one that is not already open. The preview gives the reason a door cannot
  be opened. The `srd_door` receipt shows in the action panel and the narrative
  feed.
- **TUI.** `/door` lists the known doors by number, and `/door <number>`
  previews opening one. `/confirm-door` commits and retries with the same action
  ID; `/cancel-door` drops the preview. The commands act for the campaign
  owner's first active character.

A spatial target can name the door between it and the actor with
`"door": "<door id>"`; its other facts then describe the path with the door
open. A closed door is total cover with no line of sight, so sight checks and
attacks treat the target as unseen. An unknown door leaves line of sight
unresolved. The door's facts are part of the target's spatial revision, so
opening the door invalidates open attack and sight previews. Closing doors,
locks, traps, breaking doors and object hit points remain unsupported.


## Explicit opportunity attacks (#81)

A spatial fixture target can declare the server-owned `tactic: "withdraw"`.
After its ordinary attack, that NPC attempts one voluntary five-foot retreat on
the fixture's clear path. When that step would leave five-foot reach, the player
is conscious, has a reaction and still has an equipped supported longsword, the
engine saves a pending opportunity-attack trigger **before movement**. The NPC's
already-resolved attack is committed with that trigger. No player roll or reaction
cost happens automatically. Other tactics retain the original stationary behavior.

Play offers **Preview opportunity attack** and **Preview decline** in the current
combat frame. Both open the existing read-only preparation and explicit confirmation
flow. The trigger chooses the known target and supported weapon; there is no
additional dice prompt. The character panel also offers the pending responses after
a preview reads the trigger. Preview and confirmation reject other actions until
the choice is answered. Current NPC HP and unplayed tactics stay out of previews.

Confirming uses the existing longsword resolver and records exactly one reaction
cost, damage and dice receipt. Declining rolls nothing and spends no reaction.
Both resume the suspended movement once and return to the player, whose reaction
recovers at the start of that turn. If a new ruling blocks the retreat path, decline
cancels that step and ends the NPC turn instead of inventing movement. An attack
that defeats the NPC completes the encounter without taking the suspended step.

Trigger identity, eligibility, equipment and the spatial fingerprint are checked
again on confirmation. Stale responses require a fresh preview; a changed weapon
can still be declined. Same-ID confirmation retries and fresh-engine reconnects
return the saved result without repeated attacks, resource use or movement. Legacy
model tools remain blocked from mutating versioned campaigns by the existing
production-tool rules guard; the model cannot consent to a player reaction.

This is one ordinary opportunity-attack fixture, not general NPC movement policy,
Disengage, forced movement, reach weapons, condition handling or other reaction
features. Tests cover saved triggers, acceptance/decline, stale rulings, changed
gear, duplicate/reconnect responses, resource recovery and desktop/phone controls.
