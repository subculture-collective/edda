# Knock (#1362)

The isolated spell fixture casts Knock as a level 2 Action. It has a range of
60 feet, needs a verbal component and targets one visible object whose current
ruling records a barrier to access.

The GM records the object in `srd521_object`. `access_preventers` may list
`locked`, `stuck` or `barred`. Knock changes one listed mundane barrier
to `unlocked`, `unstuck` or `unbarred`. If the object has an active
`arcane_lock`, Knock suppresses that lock for ten minutes and leaves it
recorded. It does not dispel the lock.

Cast with `/spell knock slot=2 1`, select the ruled object, then confirm. The
result records a loud knock that emanates from the target and is audible up to
300 feet. The action does not disclose unseen objects or infer an unrecorded
barrier. Existing Rogue lock checks remain separate.

Adapted from SRD 5.2.1 p. 143 under CC BY 4.0. See the
[attribution and adaptation notice](../srd-5.2.1-conformance.md).
