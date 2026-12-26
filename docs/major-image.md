# Major Image initial sensory depiction (#1369)

> This page is about ruling on the spell by hand. Without such a ruling the storyteller
> plays it, in a fight too: see
> [Older spells the storyteller plays](spell-cohort.md#older-spells-the-storyteller-plays).

Adapted from SRD 5.2.1 pp. 147–148;
[attribution and conformance](srd-5.2.1-conformance.md).

Any class that has Major Image can cast it with a level 3 or higher slot (Magic action,
V/S/M fleece or qualified unpriced focus). The owner authorizes a known
visible clear-path point within 120 feet, an object/creature/phenomenon
description of explicit dimensions 1–20 feet, a sound, smell and apparent
nonharmful temperature. These are sensory descriptions only: no physical
creature, item, damage, condition, light or obstacle is created. The
committed mark is bound to the actual cast and ten-minute concentration
on the caster; the current observer reader verifies both the private
cast journal and live source. Moving away does not imply a new location
for the fixed depiction. Expiry, replacement or voluntary concentration
ending stops its perception.

The GM explicitly names current owned sensory observers; only those
characters in the same scene receive the described modalities, subject
to their actual Blinded/Deafened conditions. The read-only observer
preview does not identify the source as magical, disclose the caster,
DC or raw record, roll, spend a resource or alter history. No invented
NPC or cross-scene observation is granted. A different nonconcentration
Minor Illusion can coexist.

Web: Major Image rulings and observation, review/confirm the point and
sensory declaration, select Major Image with a level 3 slot and ordinary
confirmation. Enter an explicitly owned observer ID and Read scene
depiction; no confirmation is required for the read-only observation.

Trusted TUI: /gm major-image JSON, then /confirm-gm; /spell major-image
slot=3 1. Use /observe-major-image UUID for the selected observer's
private current sensory read.

A cast with a level 4 or higher slot lasts until dispelled, without Concentration (#1371).
No Full Rules promotion or general production admission.

## Movement and discerning interaction (#1370)

A movement declaration names the original cast ID, the latest committed
action ID (the cast ID for its first movement), current point and exact
current distance from the caster, plus a new destination depiction in
the same explicitly ruled scene. Both distances are 0–120 feet; the new
point differs, and the original kind, dimensions, smell and temperature
remain. The movement can naturally change appearance and authored sound,
including spoken words. An ongoing move may use a GM-known point the
caster cannot see; initial placement's visible clear-path gate is not
invented as a movement requirement.

Confirm the spell's move-image option as one Magic action, no components
or new slot, retaining original cast ID, concentration expiry and DC.
The observer reader checks the original committed source and latest
actual matching movement receipt. Old declarations and observer previews
are stale after movement; a GM authoring draft alone creates no change.

Explicitly owned current observers can use a separate Study action
(Intelligence Investigation versus the original caster DC) or, if the
GM separately attests they can physically reach the current point, an
ordinary object interaction without dice. The interaction goes through
the image. Discerning marks are private per observer and original cast:
that observer sees through it, with present nonvisual qualities faint,
even when the same image later moves. Failure, unrelated observers,
unruled contact, other cast IDs and other scenes get no such benefit.
No physical world/creature, generated audio, pathing or NPC decision
protocol is inferred.

Web: same Major Image control, choose Move live depiction, fill current
cast/action/point and both distances, review/confirm. Select
Major Image: Move image in normal spell action (no slot). Observer
control select Study visible depiction or Physical interaction, then
preview/confirm or cancel; lost delivery recovers the original receipt.

TUI: /gm major-image-move JSON (cast_id, from_action_id, prior_point,
current_distance_feet, destination source ruling) then /confirm-gm;
 /spell major-image:move-image 1. /study-major-image UUID and
/touch-major-image UUID with their matching confirm/cancel commands.
