# Silent Image (SRD 5.2.1, p. 162)

> This page is about ruling on the spell by hand. Without such a ruling the storyteller
> plays it, in a fight too: see
> [Older spells the storyteller plays](spell-cohort.md#older-spells-the-storyteller-plays).

Any class that has Silent Image can cast a visual object, creature or visible
phenomenon no larger than a 15-foot cube at a GM-authorized point within
60 feet, using the actual slot (level 1 or higher, same effect), Action,
V/S/M and fleece component authority. Concentration lasts at most ten
minutes. No sound, scent, tactile impression, physical obstruction,
illumination or creature is created.

The GM specifies actual scene points and sensory/interaction facts for
known independently owned observers. The caster may use a subsequent
Magic action to move the same image to a destination within 60 feet and
alter its appearance for natural movement; no new components, slot or
duration. The original source DC and latest committed receipt are
checked. Old declarations cannot move a newer version of the image.
The source constrains the destination distance, not the prior point.

An observer with separately authorized contact can physically interact
and pass through the image without dice. A Study action rolls actual
Intelligence (Investigation) against the original caster save DC.
Success identifies the illusion and only that observer sees through the
image; the private result persists through movement of the same cast.
Failed Study, other actors, revoked or stale scene authority and another
cast do not confer the benefit. Blinded observers cannot visually inspect
it. Recast, concentration termination and expiry retire the original
source. No unrelated world geometry or NPC decision is inferred.

Web: use the separate Silent Image control to author initial or move
facts, select the spell or Move image in the ordinary spell preview,
then confirm or cancel. Select an owned observer for current read,
Study or physical interaction. Lost responses recover the same receipt.

TUI: /gm silent-image JSON or /gm silent-image-move JSON with the
explicit spell field "silent-image", then /confirm-gm. Use
/spell silent-image and /spell silent-image:move-image 1, and
/observe-silent-image UUID, /study-silent-image UUID or
/touch-silent-image UUID; Study/contact have matching confirmation and
cancel commands. Current implemented scope is explicit scene facts
outside encounters, not implicit combat geometry.
