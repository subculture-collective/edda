# Unarmed Strike and the first Monk features (#779, #789, #794, #796, #800, #801, #786, #787, #788, #790, #803, #809, #818)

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
advancement or import writes it. It has only the features below: no
Disciplined Survivor or ability score improvements.

| Feature | Level | Behaviour |
| --- | --- | --- |
| Martial Arts | 1 | see below; withheld with armor or a Shield |
| Unarmored Defense | 1 | Armor Class is one formula: 10 + Dexterity + Wisdom with no armor or Shield |
| Unarmored Movement | 2 | Speed +10 feet, +15 from 6, +20 from 10, +25 from 14, +30 from 18, with no armor or Shield |
| Deflect Attacks | 3 | see below |
| Monk's Focus | 2 | see below |
| Slow Fall | 4 | resolve a declared fall with `skill` `slow-fall`: the Reaction takes 5 × Monk level from the fall damage, before Resistance |
| Extra Attack | 5 | one Attack action makes two attacks on the Monk's own turn |
| Empowered Strikes | 6 | see below |
| Self-Restoration | 10 | see below |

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

## Martial Arts (#786)

The die is owned by the Monk class table and read from the Monk level, never
the character level or a subclass: d6 at levels 1 to 4, d8 from 5, d10 from 11
and d12 from 17 (`srd521.MartialArtsDie`).

On the Monk's Unarmed Strike, the `martial-arts` choice replaces the 1 of the
ordinary strike with the die and keeps the Strength modifier once. A hit by a
Monk with Strength 16 and a d6 face of 4 deals 4 + 3 = 7, where the ordinary
strike deals 1 + 3 = 4. A Critical Hit rolls the die twice and doubles no
modifier. The ordinary `damage` choice stays, so the normal damage is always a
choice. Martial Arts needs no armor and no Shield (the capability is withheld
otherwise) and refuses while a weapon is equipped, because no record states
whether an equipped weapon is a Monk weapon. Dexterity in place of Strength and
the Bonus Action strike are below.

`srd521.MonkWeapon` says which weapons count: a Simple melee weapon, or a
Martial melee weapon with the Light property. `srd521.MartialArtsWeaponDie`
picks the die of one weapon attack. A two-handed Spear keeps its d8 when the
Monk chooses not to use Martial Arts, and takes the Monk's d6 when it does. No
player attack in Edda uses a Monk weapon yet (the only weapon attack is the
Longsword, which is neither), so that rule has unit tests only.

### Dexterity and the Bonus Action strike (#787, #788)

An Unarmed Strike entry may add modifiers in this order: `+dex`, then `+bonus`,
as in `martial-arts+dex+bonus` or `grapple+dex`. Both need Martial Arts: no
armor, no Shield and no equipped weapon.

- `+dex` uses Dexterity in place of Strength for the attack roll, the damage
  and the Grapple or Shove DC. A Monk with Dexterity 16, Strength 10 and
  Proficiency Bonus 2 has DC 13. Nothing forces it: the plain entries still use
  Strength. A Reckless Attack can't use it.
- `+bonus` makes the strike with the Bonus Action, without an earlier Attack
  action. It uses none of the Attack action or Extra Attack, and a second
  Bonus Action that turn is refused.

## Monk's Focus (#790)

From Monk level 2 the sheet lists Focus Points equal to the Monk level and a
Focus save DC of 8 + Wisdom + Proficiency Bonus (`focus_save_dc`). A level 1
Monk has neither. Expended points are saved as `monk.focus_spent`; nothing
spends them yet, since Flurry of Blows, Patient Defense and Step of the Wind
(#791–#793) are later items. A completed Short or Long Rest restores them all.

The isolated Monk now takes the class feature fixtures' [Short and Long
Rests](barbarian-rage-and-rest.md), with d8 Hit Dice, and saves its last Long
Rest as `monk.last_long_rest`. Only the rest's recharge event restores Focus
and Wholeness of Body.

## Wholeness of Body (#818)

A Monk of level 3 or more may carry `monk.subclass:
"warrior-of-the-open-hand"`. From Monk level 6 it has Wholeness of Body:
`combat-wholeness-of-body` spends the Bonus Action on the Monk's encounter turn,
rolls the Martial Arts die and heals the Monk by the roll plus Wisdom, at least
1, up to its maximum HP. It never targets another creature. Its uses equal the
Wisdom modifier, at least 1, saved as `monk.wholeness_spent`; only a completed
Long Rest restores them.

## Empowered Strikes (#803)

From Monk level 6, each Unarmed Strike that deals damage may deal Force damage
instead of its normal type. It replaces the type and adds no damage: the choices
`damage-force` and `martial-arts-force` deal the same amount as `damage` and
`martial-arts`. It never changes a weapon's damage.

## Self-Restoration (#809)

From Monk level 10, as the Monk's own turn ends, the Monk may remove one of
Charmed, Frightened or Poisoned from itself. The end-turn action takes the
condition as its entry (`combat-end-turn` with `entry_id` `poisoned`); a plain end
of turn removes nothing. It removes every instance of that one condition, as any
removal of a condition does, and nothing else, and never affects another
creature. An Exhaustion condition is not touched.

The food and drink exemption is `srd521.ForgoingFoodAndDrinkCausesExhaustion`.
It is false for a Monk with the feature and true otherwise. Edda has no hunger,
thirst or Exhaustion, so nothing asks it yet; a future consumer must, and the
exemption must neither remove Exhaustion nor stop another cause of it.

## Web and TUI

The web action menu offers the four Unarmed Strike choices, Martial Arts and
Force choices the sheet has with their Dexterity and Bonus Action variants,
Wholeness of Body, the rests, Slow Fall, Self-Restoration entries of End turn
and, for a waiting hit, Deflect Attacks or decline. The rules sheet shows Focus
Points and the Focus save DC. The TUI has no encounter actions, so only Slow
Fall is playable there: `/fall slow-fall`, then `/confirm-fall`. Its Character
tab lists Focus Points, the Focus save DC and Wholeness of Body uses.

## Not covered

- Acrobatic Movement (#805): Edda has no vertical surfaces, liquids, climbing or
  swimming in its movement model.
- Releasing a grapple, an NPC choosing to escape one, and encounters with more
  than two creatures.
