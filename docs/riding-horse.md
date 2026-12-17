# Riding Horse encounter fixture (#2076)

This isolated rule uses SRD 5.2.1 pages 15–16, 100 and 360. See
[attribution and adaptations](srd-5.2.1-conformance.md).

An encounter starts against a visible foe with an explicit encounter group.
One visible NPC in that group may be declared as a Riding Horse ally. The
server reads the actor-bound ordinary spatial fixture and its distance, sight
and cover, plus `side: ally` and a `riding_horse` object. Its `form` is the
complete pinned Large Riding Horse snapshot from #1999. The other fields are
`willing` and `appropriate_anatomy`. Both must be true to mount. The rider's
size comes from the character's declared `srd521_size`. See `horseTable` in
the PostgreSQL integration tests for an executable example. No purchase,
owned animal, spell steed, other species or client-supplied facts qualify.

Start the encounter, then on the rider's turn use **Riding Horse** in the
character action menu or preview one of the following in the trusted TUI.

- `/mount ride` takes control. The domesticated Riding Horse is trained.
- `/mount independent` leaves the ally on its existing initiative and turn.
- `/mount move` spends five feet of the controlled horse's movement without
  changing the declared distance, like the ordinary encounter movement step.
- `/mount dash`, `/mount disengage` and `/mount dodge` use the horse's action.
- `/mount dismount` leaves the horse. Mounting and dismounting each cost
  half the rider's current walking Speed, rounded down.

Use `/confirm-mount` or `/cancel-mount` after preview. If delivery is uncertain,
retry the same confirmation. Reloading the encounter restores the relation
and turn resources. A mounted horse gets no separate controlled attack.
Falling off, saddle rules and forced movement are outside this fixture.
