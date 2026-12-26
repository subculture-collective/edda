# Seeming (SRD 5.2.1 p. 160)

> This page is about ruling on the spell by hand. Without such a ruling the storyteller
> plays it, in a fight too: see
> [Older spells the storyteller plays](spell-cohort.md#older-spells-the-storyteller-plays).

Any class that has Seeming casts it with a level 5 or higher slot, an Action
and verbal/somatic components, no material or concentration. The eight-hour
appearance has no slot scaling. GM-witnessed actual bodies and per-recipient
visual appearances use the same exact body and on-person gear validation as
Disguise Self: one foot taller/shorter, same basic two-arm/two-leg arrangement,
apparent heavier/lighter only, no stat, actual body, equipment or weight change.

The recipient selection is independent from the witness declaration. Actual
known visible owned characters within 30 feet are selectable, never everybody
in the scene by default. The chosen willing recipients do not roll. Each chosen
unwilling recipient uses its actual Charisma saving throw; a success leaves
its appearance unchanged. Saves, dice (including modifiers' dice), slot ledger
and separate committed source markers are atomic. No unknown NPC targeting,
body plans or unqualified shape transitions are inferred.

The visual observer has already established current same-scene authority
for that recipient. Only current authorized appearance is visible, not
the hidden DC, cast identity or other observers' information. Multiple
live equal Seeming effects on a recipient use the latest valid one, not
combined alterations. Ordinary source expiry is exact. Study (actual Intelligence Investigation
against the hidden original caster DC) and explicitly reachable physical
inspection bind the observer to one selected recipient of one specific cast,
not everyone affected by that spell. A different observer or recipient is
unaffected. Private knowledge persists on that source when a recipient's
current scene audience is separately refreshed. A new cast does not inherit
prior discernment. Physical inspection does not create a tangible object
or alter the creature's real body.

The original caster can voluntarily dismiss a selected still-live cast
without spending an action, slot or time, including an ordinary active
encounter (no unresolved pending decision). Incapacitation blocks it.
Only that cast's recipient markers end; an older still-live equivalent
cast resumes, with its own existing observer knowledge. A completed
ending is checked against the actual journal and cannot reappear.

Web: Seeming rulings and observation, authorize recipient appearances,
review/confirm or cancel, then choose the actual spell and its explicit
recipients. The independent read-only observer control never commits.
TUI: /gm seeming JSON then /confirm-gm; use /spell seeming slot=5
with the offered recipient numbers, and /observe-seeming UUID to read
known current appearances.

Web: update one recipient's current audience (original cast ID; current
recipient scene is read from authoritative owner surface). Choose Study,
physical inspection or own-cast dismissal in the observation panel with
explicit actor and recipient/cast UUID, preview and confirm/cancel.
TUI: /gm seeming-audience JSON as affected recipient; /study-seeming
OBSERVER_UUID RECIPIENT_UUID, /touch-seeming OBSERVER_UUID RECIPIENT_UUID,
or /dismiss-seeming CAST_UUID, followed by matching confirm/cancel.
