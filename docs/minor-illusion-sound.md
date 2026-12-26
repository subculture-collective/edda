# Minor Illusion sound (#1375)

> This page is about ruling on the spell by hand. Without such a ruling the storyteller
> plays it, in a fight too: see
> [Older spells the storyteller plays](spell-cohort.md#older-spells-the-storyteller-plays).

Adapted from the SRD 5.2.1 p. 149; attribution and adaptations:
[SRD conformance](srd-5.2.1-conformance.md).

For any class that has it, the cantrip supports one sound mode, Somatic and Material
(a bit of fleece or the existing qualified unpriced focus), never Verbal,
no slot or concentration. The campaign owner declares a named point at an
exact distance 0–30 feet with a clear path and an authored sound from whisper
to scream. The sound is continuous or has exact discrete offsets (0–59
seconds); it is not generated audio, damage, a physical object, simulated
speech from an unknown voice or an image. The ordinary confirmed cantrip
creates one record for 60 campaign-clock seconds; a new cast replaces that
caster's earlier record. The fixed-point effect does not follow the caster.

The declaration names the existing owned PCs in the same scene who are
authorized as able to hear this sound. It is not generic line-of-sight,
hearing or sound-propagation authority. The server revalidates the observer's
current scene, status and conditions and verifies the actual committed
cast ID and source digest. Only one unambiguous current audible mark is
supported. No raw caster identity, private DC, or hidden sound leaks to
unruled observers or generic character/history projections.

An explicitly selected owned observer (who does not need the spell)
may confirm a Study action outside combat: the shared Intelligence
(Investigation) check with their actual sheet/conditions/resources and
the committed caster DC. Success records a dedicated source-bound faint
mark for that observer alone; failure yields no such mark. The record is
verified against that observer's actual completed Study receipt. New casts
and time expiry invalidate old marks, while separate observers remain
independent. The ordinary out-of-combat action cost is explicitly shown;
the existing outside-encounter adjudication time convention is retained.

Web: GM rulings > Sound rulings and Study. Review and confirm the declaration,
then choose Minor Illusion: Sound in the normal spell control. Enter an
owned observer ID for the separate Study action, preview, confirm, cancel,
or recover a lost delivery by its existing action ID.

Trusted terminal: /gm to load the current caster scene, then
`/gm illusion JSON` with the schema
`{"scene":"UUID","point":"Archway","sound":"Bell","volume":"loud","distance_feet":30,"clear_path":true,"pattern":"discrete","offsets":[0,30],"observers":["UUID"]}`,
/confirm-gm; `/spell minor-illusion:sound 1`. For an owned observer use
`/study-sound UUID`, /confirm-study-sound or /cancel-study-sound.

Unknown geometry, NPC combat Studies, generic acoustic transmission, observers
without current authorization, overlapping ambiguous sounds, cross-owner/
scene facts, metamagic, and NPC or unruled image variants remain unavailable. This does
not modify production caster admission or unrelated spell/class evidence.

## Static object image (#1376)

The same cast owner also accepts one mutually exclusive image declaration.
Choose a static inert object kind (e.g. chest, crate, chair, statue) with
each of three explicit whole-foot dimensions 1–5. The image has no sound,
light, smell or other sensory output, no generated media or world object,
no cover or obstruction, and never deals physical damage. It persists at
the fixed point for the same one minute, including after caster movement.
Any sound/image recast replaces the earlier illusion from that caster.

The declaration now names visible observers; a separately explicit subset
is attested to be within physical reach of the point. A current owned
visible observer may use the separate Intelligence (Investigation) Study
to discern the image, or, only when also authorized to reach it, explicitly
confirm an ordinary physical interaction. Their hand passes through the
image: the interaction rolls no dice, creates no object or damage, and
records that observer alone as discerning the illusion. It does not imply
an Action, an attack, or generic world geometry. Unruled contacts, hidden
or Blinded observers, foreign or stale facts and mixed modes remain unavailable.
The actual source-bound faint mark is verified against the observer's
committed action; other observers and other casts are unchanged.

Web uses the same GM control, selecting Object image, specifying 3 dimensions,
visible and reachable observer IDs, then selecting Minor Illusion: Image
in the spell action. For an observer choose Study visible object or
Physically interact with visible object. TUI uses /gm illusion with an empty
sound/volume/pattern/offsets and
`"image":{"object":"chest","dimensions_feet":[5,5,5],"touch_observers":["UUID"]}`.
Then /spell minor-illusion:image 1, /study-image UUID or /touch-image UUID
and their matching /confirm or /cancel commands.
