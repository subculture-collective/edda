# Befuddlement: bounded damage and Magic restriction

Adapted from SRD 5.2.1, p. 112; see [conformance and
attribution](srd-5.2.1-conformance.md).

A qualified caster's level 8 Befuddlement targets one known visible actual
roster spellcaster within 150 feet in an active one-foe encounter (Cultist
Fanatic or Priest Acolyte). It requires the normal Action and components and
uses the standard source-specific casting entitlement, including an actual
Warlock's level 8 Mystic Arcanum. The target's Intelligence saving modifier
comes only from its pinned roster block. Exactly 10d12 Psychic damage is
rolled; an Intelligence save succeeds for half damage and no new restriction.
A failed save also saves the source restriction on that same NPC.

The source holds the actual cast ID, caster and target and is validated
against the same-campaign committed failed-save receipt. It is re-read on
reconnect/previews and locked again by the real NPC turn owner. It is not a
generic condition or spend of the NPC's spell use. Hold Person and Healing
Word cannot be cast while the restriction is present; normal weapon attacks,
movement, reactions unrelated to casting and other ordinary actions remain.
No raw source state, private identity or hidden defense statistic is included
in the shared encounter projection or action preview.

The exact initial Intelligence die(s) and result and original damage dice
are retained in the confirmed action receipt. The 30-day repeated save and
restoration mechanisms belong to the separate #1583 slice and are not played.
No arbitrary expiry or automatic removal is invented. Unknown creatures,
unqualified non-encounter or multi-creature targeting, and other NPC action
types are not admitted by this adapter.
