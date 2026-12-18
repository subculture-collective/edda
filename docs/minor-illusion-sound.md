# Minor Illusion sound (#1375)

Adapted from the SRD 5.2.1 p. 149; attribution and adaptations:
[SRD conformance](srd-5.2.1-conformance.md).

The isolated Sorcerer cantrip supports one sound mode, Somatic and Material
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
scene facts, metamagic, and image mode (#1376) remain unavailable. This does
not modify production caster admission or unrelated spell/class evidence.
