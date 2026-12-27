# Jumps, locks, traps and pockets in a fight (#793, #1126, #1129, #1138)

SRD 5.2.1 PDF pp. 64, 94, 183 and 185 (adapted, see [the source pin and
attribution](srd-5.2.1-conformance.md)). Every character can do these; a Thief
does them better ([Thief](thief.md)).

## Jumps

The sheet shows how far and how high a character jumps, beside the Climb, Swim
and Fly Speeds. `jumpsOf` (`internal/rules/srd521/jump.go`) reads them from the
finished sheet, so magic items, a Wild Shape form and lowered scores count:

- Long Jump: the Strength score in feet. High Jump: 3 + the Strength modifier, at
  least 0. Without a 10-foot run-up each is halved.
- A Thief uses Dexterity when that score is higher. A Beast with Running Leap
  jumps 25 feet after its run-up.

The storyteller reads the same numbers as "Moves" and lets a jump within them
succeed without a check.

**In a fight** a Long Jump (`combat-jump`, entry `long` or `long:<feet>`) costs a
foot of movement for each foot. The full distance needs 10 feet walked right
before it: any other action, a stand-up or movement of another kind ends the
run-up. The jump leaves the range to the foes unchanged, like a jump with the
Jump spell. A jump that ends in Difficult Terrain rolls Dexterity (Acrobatics)
against DC 10 and leaves the character Prone on a failure; a feature that acts on
a failed check can still help. The Monk's paid Step of the Wind doubles the
distance for that turn. It doesn't change the Jump spell's 30 feet. There is no
High Jump in a fight, because nothing in an encounter has a height to reach.

- **Web.** "Long Jump" in the action menu. The preview offers each distance that
  the movement left allows.
- **Terminal.** `/jump long` for the farthest jump, `/jump long FEET` for a
  shorter one.

## Locks, traps and pockets

`combat-sleight-of-hand` (entries `pick-lock`, `disarm-trap`, `pick-pocket`) is a
Dexterity (Sleight of Hand) check. It takes the Utilize action, for which Haste's
extra action can pay, or a Thief's Bonus Action with Fast Hands (`:fast-hands`).
Outside a fight the storyteller asks for the check
([story turns](srd-5.2.1-story-turns.md)).

- **What it takes.** A lock or a trap needs Thieves' Tools that the character
  carries. Proficiency with the tools and in the skill together give Advantage. A
  pocket needs a living foe within 5 feet and no tools.
- **What the storyteller rules.** The player names the lock, the trap or the
  thing in the pocket. The storyteller says whether it can be done, why not, and
  the DC. The answer holds for this fight and for where everybody stands now. The
  form suggests DC 15, or the victim's Passive Perception. The player never reads
  the DC, before or after the check.
- **What a check does.** A failure changes nothing, and another try meets the
  same DC. A success says so and ends the ruling. The storyteller hands over
  what was taken with `give_item` once the fight is over.
- **What helps a failed check** (Tactical Mind, Bardic Inspiration and others)
  waits for the player's choice before the failure counts.

- **Web.** "Locks, traps and pockets" in the action menu, and Fast Hands with the
  class features.
- **Terminal.** `/fight pick-lock`, `/fight disarm-trap` and `/fight pick-pocket`;
  a Thief adds `fast`.

## Verification

Unit: `thief_test.go` and `sleight_test.go` in `srd521`, `jump_test.go` in
`combat`. PostgreSQL: `TestIntegrationLongJump` and the tests beside it, and
`TestIntegrationPickALockInAFight` and the tests beside it, with rollback after
each write, a racing and a replayed confirmation.
