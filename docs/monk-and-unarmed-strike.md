# Unarmed Strike and the first Monk features (#779, #789, #794, #796, #800, #801)

SRD 5.2.1 PDF pp. 49–52 (Monk) and Rules Glossary p. 190 (Unarmed Strike);
adapted, see [SRD 5.2.1 conformance](srd-5.2.1-conformance.md).

## Unarmed Strike

On the player's turn in the ordinary two-actor encounter, any supported
character can choose `combat-unarmed-strike` with `entry_id` `damage`,
`grapple`, `shove-push` or `shove-prone`. The target must be a prepared, known
creature within 5 feet with clear sight. Each choice is one attack of the
Attack action. A player Charmed by the target can choose none of them.

- **Damage:** an attack roll with Strength plus the Proficiency Bonus. A hit
  deals 1 plus the Strength modifier in Bludgeoning damage. A Critical Hit adds
  nothing. Conditions apply as they do to any attack.
- **Grapple** and **Shove:** the target chooses a Strength or Dexterity saving
  throw against 8 plus Strength plus the Proficiency Bonus. Edda's ruling for
  that choice, made before any die: the higher modifier, counting Disadvantage
  as −5 and an automatic failure as lowest; Strength wins a tie. The receipt
  shows the ability, the dice and the outcome. The target's modifier and total
  stay hidden.
- A failed save against **Grapple** applies Grappled through
  `Encounter.Grapple`, in a free hand, with 5-foot reach and that DC as the
  escape DC.
- A failed save against **Shove** pushes the target 5 feet along a clear path
  or knocks it Prone. A push that takes the target out of reach ends the
  grapple.

A Prone NPC now stands as its turn starts, for half its Speed, unless its Speed
is 0. Without this, Shove Prone would last for the rest of the encounter. An
Incapacitated NPC takes its turn without attacking, and an NPC whose Speed is 0
doesn't withdraw.

### Facts a Grapple or Shove needs

Edda records no creature sizes for the player and no Strength or Dexterity
saves for an ordinary NPC. When a fact is missing, the choice is unavailable
and the preview says why. The facts live on the NPC's `properties`:

| Fact | Where | Not needed when |
| --- | --- | --- |
| Player's size | `srd521_target.actor_size` | a Wolf or Brown Bear profile declares `target_size` |
| Target's size | `srd521_target.size` | its stat block has one size (a Bandit has two) |
| Target's saves | `srd521_physical_saves`: `{"profile":"physical-saves-v1","strength":0,"dexterity":0}` | it has a stat block |

No API or model tool writes these facts; only test fixtures declare them.
Damage needs none of them.

For a Grapple, each equipped weapon, a Shield and each grapple already held fill
one hand. An equipped item that may be held or worn needs a ruling when it
decides whether a hand is free. A grappled creature's own sizes are saved on the
encounter so that dragging it can be priced.

## The isolated Monk

A build with `srd521.monk` (profile `monk-features-isolated-v1`,
`isolated_entitlement: true`) is a test Monk of level 1 to 20. No creation,
advancement or import writes it. It has only the features below: no Martial
Arts, Focus, Disciplined Survivor or ability score improvements, so its Unarmed
Strike is the ordinary one.

| Feature | Level | Behaviour |
| --- | --- | --- |
| Unarmored Defense | 1 | Armor Class is one formula: 10 + Dexterity + Wisdom with no armor or Shield |
| Unarmored Movement | 2 | Speed +10 feet, +15 from 6, +20 from 10, +25 from 14, +30 from 18, with no armor or Shield |
| Deflect Attacks | 3 | see below |
| Slow Fall | 4 | resolve a declared fall with `skill` `slow-fall`: the Reaction takes 5 × Monk level from the fall damage, before Resistance |
| Extra Attack | 5 | one Attack action makes two attacks on the Monk's own turn |

With a Shield or chain mail, both Unarmored features are withheld. The Monk has
no Shield training, so a Shield adds nothing to Armor Class. Chain mail also
makes Strength and Dexterity tests unavailable, as for the Barbarian fixture.

**Extra Attack** never stacks: the sheet takes the largest number of attacks any
source gives. Taking a different action gives up an unused second attack.
Opportunity attacks stay a single attack.

**Deflect Attacks:** when an NPC attack roll hits for Bludgeoning, Piercing or
Slashing damage and the Reaction is available, the NPC's action stops before the
damage. The saved encounter holds the rolled hit under
`reaction.pending.deflect`. `combat-deflect` spends the Reaction, rolls 1d10 and
takes the die plus Dexterity plus the Monk level from the damage, before any
Resistance. `combat-decline-reaction` costs nothing. Either one then resumes the
rest of the NPC's action, such as a Brown Bear's second attack. On-hit effects
such as Prone apply with the hit. Every supported NPC attack deals one damage
type, so a mix such as Fire and Slashing can't occur yet. Redirecting a hit that
was reduced to 0 (#797) is not implemented.

## Web and TUI

The web action menu offers the four Unarmed Strike choices, Slow Fall and, for a
waiting hit, Deflect Attacks or decline. The TUI has no encounter actions, so
only Slow Fall is playable there: `/fall slow-fall`, then `/confirm-fall`.

## Not covered

- Acrobatic Movement (#805): Edda has no vertical surfaces, liquids, climbing or
  swimming in its movement model.
- Releasing a grapple, an NPC choosing to escape one, and encounters with more
  than two creatures.
