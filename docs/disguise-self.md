# Disguise Self (SRD 5.2.1 p. 124)

> This page is about ruling on the spell by hand. Without such a ruling the storyteller
> plays it, in a fight too: see
> [Older spells the storyteller plays](spell-cohort.md#older-spells-the-storyteller-plays).

Any class that has Disguise Self casts it on itself with an Action, verbal
and somatic components, and level 1 or higher slot; one hour, no concentration
or additional material requirement. The current campaign owner witnesses
the actual body's height and two-arm/two-leg anatomy separately from the
desired apparent body. The visual height difference is at most 12 inches,
the anatomy is unchanged, and apparent build can be unchanged, heavier or
lighter. Actual body, size, HP, ability scores, item properties and weight
are not changed. For this closed-world fixture, unknown anatomy or
unsupported shape transitions are unavailable, not guessed from prose.

Gear appearances name actual owned single item IDs; no object is created,
and ownership is checked again at use. Dropped or transferred items stop
being shown as part of the caster's disguise. The spell is cast on the
actor, not the scene point. Current visual observers and reachable
physical inspectors are separate explicit GM facts. Moving into another
scene requires an audience refresh with the original cast ID, same
duration and appearance. Revocation is explicit and may remove everyone.

Study uses an actual confirmed Intelligence (Investigation) check against
the hidden original caster DC. Explicitly reachable physical inspection
reveals the mismatch without a roll; the apparent body or gear is not
solid. Knowledge is private to that observer and original casting, not
automatic or public. Expiry and recast retire the previous source.
The runtime does not infer NPC beliefs, creature identity, or geometry
outside the explicitly authorized actor/observer fixture.

Web: Disguise Self rulings and observation authorizes actual/body
appearance facts, followed by the normal cast preview/confirmation.
Update or revoke current observers using the original live cast ID
after movement, with separate review/confirm. Read is inert; Study and
physical contact have confirm/cancel and saved receipt recovery.

TUI: /gm disguise-self JSON or /gm disguise-audience JSON then
/confirm-gm; audience is original cast_id, current scene, observers and
touch_observers. /spell disguise-self slot=1; /observe-disguise-self UUID,
/study-disguise-self UUID, /touch-disguise-self UUID with their
matching confirm or cancel commands.
