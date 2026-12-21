# Pay a named deckhand for one day

This is a signed campaign-owner API workflow. It does not add a Web or TUI
control for authoring named work. Existing anonymous hireling charges
continue to use the [ordinary coin and service workflow](coin-actions.md).

1. **Record the offer.** Send `POST /campaigns/{id}/economy/deckhand-agreements`
   with `actor_id`, `npc_id`, `location_id`, `rate_cp`,
   `accepted_by_npc: true`, and `naval_skill_verified: true`. The role is
   exactly deckhand, for one day. Use a whole rate of at least **200 CP**
   (2 GP), the native skilled-hireling minimum. The selected payer must be
   an active character owned by the caller in that scene. Choose a living,
   conscious NPC with a nonblank name already disclosed to the campaign in
   the same scene. Record the NPC's actual willingness and suitability for
   deckhand work; a price, name, or job label alone does not establish either.
   The response is a `charge_id`. Recording the offer does not pay it.
2. **Review exact terms privately.** Get
   `/campaigns/{id}/economy/deckhand-agreements/{charge_id}?actor_id=…&location_id=…`
   using that same actor and scene. The no-store response contains the NPC
   name, `role`, `price_cp`, and `duration_seconds: 86400`, but no start
   time yet. It is read-only and returns terms only for a still-open, current,
   payable agreement. If the selection is unavailable, do not pay it; review
   the actor, scene and offer again.
3. **Accept by paying.** Use the existing [coin-payment
   preview and confirmation](coin-actions.md#intents) with the charge ID as
   `entry_id` and the payer's actual coins. Confirmation rechecks the offer,
   scene, NPC and existing paid agreements before moving any coins. One paid
   term starts at the campaign time of that confirmation and lasts **86,400
   seconds**. An overlapping paid term for that NPC is refused. An offer is
   payable only on the campaign day it was recorded; stale or withdrawn
   offers are not renewed automatically. Retrying the exact same action ID
   and payload returns the saved result without paying again.

The named terms stay in the private paid receipt. Shared history reports an
ordinary GM charge payment, not the NPC's name, role, or term. Paying does not
credit NPC earnings, assign a vessel or berth, put anyone aboard, prove crew
readiness, or start a sailing hour.
