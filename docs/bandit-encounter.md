# Explicit Bandit encounter fixture (#148)

This fixture executes one selected Bandit weapon action in the existing two-actor
encounter. Its source is the Bandit block on PDF page 261 of the
[pinned SRD 5.2.1](srd-5.2.1-conformance.md), SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`.
The existing typed transcription retains the source attribution and CC-BY-4.0
notice. This runtime adapts those mechanical fields into attack resolution.

## Explicit instance contract

An NPC participates only through `properties.srd521_target`, with profile
`bandit-v1`, the controlling player's `actor_id`, exact `distance_feet`, explicit
`line_of_sight` and `cover`, and a `bandit` object. The object has `version`, the
content revision returned by `srd521.BanditRecord()`, and `action_id`, either
`scimitar` or `light-crossbow`. The revision hashes the entire validated block,
including required mechanics. A name such as Bandit never selects this profile.
No production data is seeded or migrated.

The campaign owner can also rule an existing NPC to be a Bandit through the
[foe initiative ruling](gm-rulings.md#admit-foes-for-initiative), which keeps
the choice in a private table and writes no `srd521_target`.

The existing campaign, player, location, prior encounter, hidden-NPC, ownership,
turn and spatial checks still apply. The instance retains its stored HP; public
previews omit NPC HP and private tactics. AC 12, initiative +1, walk speed 30,
and both named weapons come from the pinned record. Changes to its profile
require adjudication rather than silently changing an active encounter's rules.

Starting the encounter needs a current profile (revision and a supported
`action_id`) and declared facts: exact distance, line of sight and cover. A
missing or unrecognized fact refuses the start before any roll. No weapon has to
be legal at the starting distance, because the Bandit picks one on its turn.
As with the ordinary fixture, declared facts such as an unseen target or total
cover do not block the start. Within 80 feet the start preview lists both named
actions with their eligibility at the declared geometry. Beyond 80 feet it
instead says the Bandit moves closer on its turn, with its 30-foot speed, or
that it stays where it is when the path is not clear. It shows the Light
Crossbow's 80-foot normal range as the target's reach.

Scimitar requires visible melee reach within 5 feet. Light Crossbow requires a
visible target beyond 5 feet and within its normal 80-foot range. Half and
three-quarters cover use the existing symmetric AC bonus. The fixture does not
model Disadvantage for the Bandit, so it never makes a ranged attack within
5 feet or at long range (81 to 320 feet).

On its turn the Bandit picks its weapon from the declared distance, whichever
action was configured:

- Within 5 feet it attacks with the Scimitar.
- Beyond 5 feet and within 80 feet it shoots the Light Crossbow from where it
  stands. Its stat block gives it a ranged weapon, so it does not need to close
  to melee.
- Beyond 80 feet it first walks up to its 30-foot speed toward the player in
  5-foot steps on a clear path, the same approach the Beasts use. If it ends
  within 80 feet it shoots; otherwise it takes its turn without attacking.
- With no legal attack (an unseen target, total cover, a blocked path beyond
  80 feet) it takes its turn without attacking and the encounter continues.

The End turn preview names the movement and the weapon. Unresolved distance,
sight or cover facts still refuse the turn before any roll. The existing
explicitly configured withdrawal/reaction path remains separate from weapon
selection.

## Persistence and presentation

Confirmation first checks the durable action receipt. New confirmations
revalidate the snapshot before rolling. Weapon damage, concentration effects,
turn budgets, encounter cursor, clock, receipt and history remain under the
existing transaction. A failed die or history write commits none of them;
retrying a failed attempt can roll again, while replaying a completed identity
returns its saved result without rolling.

Both weapons produce the existing typed AttackReceipt with their name, +3
modifier, exact damage dice and modifier, damage type and Bandit source ID.
Ordinary hits roll 1d6+1 slashing or 1d8+1 piercing; critical hits double only
the dice, and misses deal zero. Shared web resolution events and the TUI's
engine narrative use those receipts. The web receipt displays actual rolled
values without assuming every die is a d8.

## Verification and limits

Deterministic rule and geometry tests cover both weapons, ordinary/critical/miss
outcomes, invalid dice, stale revisions, unsupported actions and unsupported
geometry. PostgreSQL fixtures cover HP, AC, initiative, budgets, failed dice,
history rollback and retry, completed receipt replay/reload, hidden or relocated
NPCs and changed ownership/profile. Existing generic encounter and reaction
fixtures remain regression checks. Desktop and phone Chromium fixtures exercise
explicit confirmation, a lost response, receipt reload and socket reconnect for
both weapons. Browser fixtures use mocked API contracts; durable effects are
proved separately against isolated PostgreSQL.

This is not arbitrary monster execution, Multiattack, adjacent species, general
ranged combat, monster AI or full catalogue qualification. `Monster.Available()`
retains its conservative catalogue boundary; only the explicit Bandit fixture
uses the bounded runtime. The monster family coverage register is unchanged.
