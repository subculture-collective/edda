# Unarmed Strike and the first Monk features (#779, #789, #794, #796, #800, #801, #786, #787, #788, #790, #803, #809, #818, #791, #795, #797, #802, #812, #814, #820)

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
`isolated_entitlement: true`) is a test Monk of level 1 to 20. No creation
or import writes it; the shared [advancement](character-advancement.md) only
moves an existing one up a level. It has only the features below: no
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
| Flurry of Blows | 2 | see Focus choices below |
| Uncanny Metabolism | 2 | see Focus choices below |
| Stunning Strike | 5 | see Focus choices below |
| Disciplined Survivor | 14 | the Focus reroll only; no saving throw proficiencies are added |
| Superior Defense | 18 | see Focus choices below |
| Quivering Palm | 17, Open Hand | see Focus choices below |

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
the reduction took to 0 is described under Focus choices.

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
Monk has neither. Expended points are saved as `monk.focus_spent`. The choices below spend them;
Patient Defense and Step of the Wind (#792, #793) are later items. A completed
Short or Long Rest restores them all.

## Focus choices (#791, #795, #797, #802, #812, #814, #820)

Each choice is previewed first. A preview rolls nothing and writes nothing.
Confirming spends the Focus in one guarded write with the dice, the effect and
the history entry, so a stale or raced confirmation changes nothing. A choice
whose Focus depends on a roll that isn't known yet (a hit, a reduction to 0, a
failed save) is made before the dice, and the preview says when Focus is spent.
Every choice here is for the isolated Monk only.

- **Flurry of Blows** (level 2, `+flurry` on an Unarmed Strike that makes an
  attack roll, such as `martial-arts+dex+flurry`): the Bonus Action and 1 Focus
  Point make two Unarmed Strikes with that choice against the one target, each
  its own attack roll. No Attack action is needed, and a second Bonus Action
  that turn is refused. If the first strike leaves the target at 0 HP the second
  isn't made, and the Focus stays spent. Grapple and Shove can't be made this
  way. `+bonus` and `+flurry` don't combine.
- **Stunning Strike** (level 5, `+stun`): once per turn, the first hit of the
  action spends 1 Focus Point; a miss spends nothing. The target needs a pinned
  stat block, which gives its Constitution save. It saves against the Focus save
  DC. A failure applies Stunned (source `monk/stunning-strike`) until the start
  of the Monk's next turn. A success halves its Speed and gives the next attack
  roll against it Advantage, both until the start of the Monk's next turn. Only
  an Unarmed Strike can carry it: no player attack uses a Monk weapon yet. In a
  Flurry it applies to the first hit, and the second strike then benefits from
  the Stunned condition or the Advantage.
- **Uncanny Metabolism** (level 2, `combat-start` with `entry_id`
  `uncanny-metabolism`): as Initiative is rolled, regain every expended Focus
  Point and heal the Monk level plus one Martial Arts die, up to the maximum. It
  is saved as `monk.metabolism_spent`, shown as a 1-use resource, and a completed
  Long Rest restores it. Its die is rolled after both Initiative dice.
- **Deflect Attacks redirect** (level 3, `combat-deflect` with `entry_id`
  `redirect`): if the Deflect reduction takes the hit to 0, 1 Focus Point is
  spent. The attacker must be in view with no Total Cover: within 5 feet for a
  melee attack, within 60 feet for a ranged one (an NPC attacks in melee at 5
  feet or less and at range beyond that). It needs a pinned stat block for its
  Dexterity save. The Monk rolls two Martial Arts dice plus its Dexterity
  modifier, then the attacker saves against the Focus save DC; a failure takes
  that damage in the attack's type, after its Resistance. If the damage stays
  above 0, nothing is redirected and no Focus is spent.
- **Disciplined Survivor** (level 14, entry suffix `:survivor` on the declared
  saving throw, like Indomitable): if the save fails with a known DC, 1 Focus
  Point buys a new roll that stands even if it is worse. A success or an
  automatic failure spends nothing. Only the reroll is implemented: the
  fixture's saving throw proficiencies don't change.
- **Superior Defense** (level 18, `combat-superior-defense`): at the start of
  the Monk's own turn, before any action, Bonus Action or movement, 3 Focus
  Points give Resistance to every damage type except Force for 10 rounds, or
  until the Monk is Incapacitated. It ends as the Monk's turn in the tenth later
  round starts. It is not chosen again while it lasts.
- **Quivering Palm** (level 17, Warrior of the Open Hand, `+palm`): a hit with an
  Unarmed Strike spends 4 Focus Points and saves vibrations in that creature for
  one day per Monk level (`monk.quivering_palm`, shown on the sheet). Only one
  creature at a time. `combat-end-quivering-palm` ends them with no action and no
  damage; it is offered on the Monk's own encounter turn only. The later
  effects of the vibrations (#821 and after) are not implemented.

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
Force choices the sheet has with their Dexterity and Bonus Action variants, the
Focus choices the Monk has, Wholeness of Body, the rests, Slow Fall, Self-Restoration entries of End turn
and, for a waiting hit, Deflect Attacks or decline. The rules sheet shows Focus
Points and the Focus save DC. The TUI has no encounter actions, so only Slow
Fall is playable there: `/fall slow-fall`, then `/confirm-fall`. Its Character
tab lists Focus Points, the Focus save DC and Wholeness of Body uses.

## Not covered

- The Focus choices have no TUI controls, no browser (Playwright) specs and no
  reconnect fixtures yet; the web client and its unit tests cover them.
- A Quivering Palm can't be ended outside an encounter, or off the Monk's turn.
- Acrobatic Movement (#805): Edda has no vertical surfaces, liquids, climbing or
  swimming in its movement model.
- Releasing a grapple, an NPC choosing to escape one, and encounters with more
  than two creatures.
