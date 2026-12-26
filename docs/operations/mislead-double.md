# Mislead on an isolated casting fixture

In a campaign the storyteller plays the double instead, as for
[the other illusions](../spell-cohort.md#older-spells-the-storyteller-plays). This page is
about a double whose exact place the owner records.

Only the authenticated campaign owner who also owns the active caster can stage
control for that caster's live Mislead. Use the normal authenticated
`PUT /api/v1/campaigns/{campaign_id}/character/mislead-operation` service route.
Send JSON with the caster's `actor_id` and **one** of these `ruling` shapes:

- `{"route":{"cast_id":"…","location_id":"…","from_point_id":"…","to_point_id":"…","distance_feet":60}}`.
  This is the GM's current point-to-point distance ruling, not a measurement
  inferred from locations or player input. Zero feet permits performance at the
  current point. The confirmation limits movement to twice the caster's Speed.
- `{"behavior":{"gesture":"…","speech":"…","behavior":"…"}}`.
  The acting player supplies their performance separately. Empty strings omit a
  gesture, speech or behavior. Words are not movement, a spell, or a physical
  interaction; the double never becomes a targetable creature.
- `{"perception":{"cast_id":"…","location_id":"…","point_id":"…","visible":"…","audible":"…"}}`.
  The GM supplies only what this caster can actually see and hear at that
  point; an empty string explicitly omits that sense. The caster's own
  location doesn't substitute for the double's point.

Staging is revision-bound to the live cast, its current point, the campaign
clock and confirmed turn. It doesn't move the double or reveal observations.
Use the Mislead spell's **Move or direct your double** or **See and hear through
your double** action in the web character panel; in the trusted TUI prepare
with `/spell mislead:move-double 1` or `/spell mislead:see-hear 1` and use
`/confirm-spell` (or `/cancel-spell`). Directing spends a Magic action and no
slot; seeing/hearing spends neither. After changing point or turn, stage new
facts. A receipt can be recovered after reconnect without doing the action
again. No public campaign history contains the staged text or observations.
