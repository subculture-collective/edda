# Unarmed Strike and the first Monk features (#779, #789, #794, #796, #800, #801, #786, #787, #788, #790, #803, #809, #818, #791, #795, #797, #802, #812, #814, #820, #806, #810, #811, #813, #816, #817, #821)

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
ability score improvements other than Body and Mind.

| Feature | Level | Behaviour |
| --- | --- | --- |
| Martial Arts | 1 | see below; withheld with armor or a Shield |
| Unarmored Defense | 1 | Armor Class is one formula: 10 + Dexterity + Wisdom with no armor or Shield |
| Unarmored Movement | 2 | Speed +10 feet, +15 from 6, +20 from 10, +25 from 14, +30 from 18, with no armor or Shield |
| Deflect Attacks | 3 | see below; any damage type from level 13 |
| Monk's Focus | 2 | see below |
| Slow Fall | 4 | resolve a declared fall with `skill` `slow-fall`: the Reaction takes 5 × Monk level from the fall damage, before Resistance |
| Extra Attack | 5 | one Attack action makes two attacks on the Monk's own turn |
| Empowered Strikes | 6 | see below |
| Evasion | 7 | on a Dexterity save for half damage, take none on success and half on failure unless Incapacitated |
| Acrobatic Movement | 9 | cross a declared wall or liquid surface on the Monk's turn without falling during movement |
| Deflect Energy | 13 | Deflect Attacks can answer any damage type |
| Self-Restoration | 10 | see below |
| Heightened Focus | 10 | Flurry of Blows makes three strikes (see Focus choices) |
| Flurry of Blows | 2 | see Focus choices below |
| Uncanny Metabolism | 2 | see Focus choices below |
| Stunning Strike | 5 | see Focus choices below |
| Disciplined Survivor | 14 | proficiency in every saving throw, and the Focus reroll |
| Perfect Focus | 15 | see Focus choices below |
| Superior Defense | 18 | see Focus choices below |
| Quivering Palm | 17, Open Hand | see Focus choices below |
| Open Hand Technique | 3, Open Hand | see Focus choices below |
| Body and Mind | 20 | Dexterity and Wisdom each +4, at most 25 |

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
otherwise), and every weapon in hand must be a Monk weapon; otherwise the refusal
names what to put away. Dexterity in place of Strength and
the Bonus Action strike are below.

`srd521.MonkWeapon` says which weapons count: a Simple melee weapon, or a
Martial melee weapon with the Light property. A weapon attack with one needs no
option (`srd521.MonkAttack`): it rolls the larger of the weapon's own die and the
Martial Arts die, and uses the higher of Strength and Dexterity. A level 1 Monk's
Greatclub keeps its d8 and its Dagger deals a d6. `+finesse-strength` still
chooses Strength for a Finesse weapon. The preview says when Martial Arts
applies. Beside a Longsword, a Quarterstaff is an ordinary weapon again.

### Dexterity and the Bonus Action strike (#787, #788)

An Unarmed Strike entry may add modifiers in this order: `+dex`, then `+bonus`,
as in `martial-arts+dex+bonus` or `grapple+dex`. Both need Martial Arts: no
armor, no Shield and nothing but Monk weapons in hand.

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
Monk has neither. Expended points are saved as `monk.focus_spent`. The choices below spend them. A completed
Short or Long Rest restores them all.

## Patient Defense (#792)

From Monk level 2, `combat-disengage` with the entry `patient-defense` takes
Disengage with the Bonus Action and costs no Focus. The entry
`patient-defense-focus` spends 1 Focus Point for a Bonus Action that takes both
Disengage and Dodge: the Monk's movement provokes no Opportunity Attacks for the
turn, and attack rolls against it have Disadvantage until the start of its next
turn. Both are refused once the Bonus Action is spent; the free variant never
adds Dodge, and neither charges the action as well as the Bonus Action. The paid
receipt records the Focus change.

**Heightened Focus (#807).** From Monk level 10 the paid variant also rolls two
Martial Arts dice (2d8 at level 10, 2d10 from level 11, 2d12 from level 17) and the Monk
gains that many Temporary Hit Points. The free variant and a Monk below level 10
gain none. Pools never add together: a Monk that already has Temporary Hit
Points keeps them, and the new ones wait as an offer to keep or replace (the
`temp-hp-choice` action). It is not healing and restores no consciousness at 0
Hit Points. The points last until depleted or a completed Long Rest. The preview
names the dice and writes nothing; the receipt records the rolls and the grant.
This is rules-only: no player has the Monk at level 10.

## Step of the Wind (#793)

From Monk level 2, `combat-dash` with the entry `step-of-the-wind` takes Dash
with the Bonus Action and costs no Focus. The entry `step-of-the-wind-focus`
spends 1 Focus Point for a Bonus Action that takes both Disengage and Dash:
the turn's movement grows by the current Speed, and the Monk's movement
provokes no Opportunity Attacks until the turn ends. The paid variant also
doubles the distance of a [Long Jump](jumps-and-sleight-of-hand.md#jumps) that turn.

**Passenger (#808).** From Monk level 10 the paid variant may carry one willing
creature along (`target_id`). The preview offers each living ally with its own
availability: it must not be Incapacitated, must be ruled within 5 feet of the
Monk, and must have a stat block that declares a size of Large or smaller (a
Huge, Gargantuan or undeclared size is refused). A foe, the free variant and a
Monk below level 10 can't take a passenger. The creature is saved on the turn
(`budget.passenger`) until the turn ends, and the receipt names it; its movement
provokes no Opportunity Attacks.

**Fleet Step (#819).** A level 11 Warrior of the Open Hand may use Step of the
Wind (free or paid) right after a Bonus Action other than Step of the Wind, with
no Bonus Action of its own. The window (`budget.fleet_step`) opens when such a
Bonus Action is spent (for example Wholeness of Body) and closes at once with
any other spend, so a move or a later action ends it. It is used once: Step of
the Wind never opens a window itself, so there is no chain, and the Bonus Action
is not given back. The paid Step still spends its Focus Point.

## Focus choices (#791, #795, #797, #802, #812, #814, #820)

Each choice is previewed first. A preview rolls nothing and writes nothing.
Confirming spends the Focus in one guarded write with the dice, the effect and
the history entry, so a stale or raced confirmation changes nothing. A choice
whose Focus depends on a roll that isn't known yet (a hit, a reduction to 0, a
failed save) is made before the dice, and the preview says when Focus is spent.
Every choice here is for the isolated Monk only.

- **Flurry of Blows** (level 2, `+flurry` on an Unarmed Strike that makes an
  attack roll, such as `martial-arts+dex+flurry`): the Bonus Action and 1 Focus
  Point make two Unarmed Strikes with that choice against the one target, or
  three from Monk level 10 (Heightened Focus: three instead of two, not three
  more, for the same 1 Focus Point). Each is its own attack roll. No Attack
  action is needed, and a second Bonus Action that turn is refused. If a strike
  leaves the target at 0 HP the rest aren't made, and the Focus stays spent.
  Grapple and Shove can't be made this way. `+bonus` and `+flurry` don't
  combine.
- **Open Hand Technique** (level 3, Warrior of the Open Hand): each `hand-` part
  after `+flurry` is the effect for the next strike of the Flurry, one per
  strike and at most the number of strikes: `+hand-addle`, `+hand-push` (up to 15
  feet; `+hand-push5` and `+hand-push10` for less), `+hand-topple` or
  `+hand-none` to leave a strike plain. A strike adds its effect only if it hits,
  and never two on one hit. Push is a Strength saving throw and Topple a
  Dexterity saving throw, both against the Focus save DC and both needing the
  target's saves (a pinned stat block or a physical-saves ruling). A failed Push
  moves the target straight away, so a push beyond 5 feet leaves the later
  strikes out of reach and they aren't made. A failed Topple makes it Prone.
  Addle stops its Opportunity Attacks until the start of its next turn (the same
  mark as Shocking Grasp), so the target makes no Opportunity Attack when the
  Monk retreats out of its reach. It doesn't block other Reactions.
- **Stunning Strike** (level 5, `+stun`): once per turn, the first hit of the
  action spends 1 Focus Point; a miss spends nothing. The target needs a pinned
  stat block, which gives its Constitution save. It saves against the Focus save
  DC. A failure applies Stunned (source `monk/stunning-strike`) until the start
  of the Monk's next turn. A success halves its Speed and gives the next attack
  roll against it Advantage, both until the start of the Monk's next turn. A
  weapon attack takes the same `+stun` with a Monk weapon. An Opportunity Attack
  can't carry it yet. In a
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
  above 0, nothing is redirected and no Focus is spent. From Monk level 13 the
  Deflect Attacks Reaction itself answers a hit of any damage type, not only
  Bludgeoning, Piercing or Slashing; the redirect keeps the attack's type.
  A saving throw effect is never deflected.
- **Disciplined Survivor** (level 14, `disciplined-survivor` in the [failed save
  window](failed-save-window.md)): when a save fails, 1 Focus Point buys a new roll
  that stands even if it is worse. An automatic failure can't be rerolled. The Monk is also proficient in every saving
  throw. Strength and Dexterity keep the Monk class's proficiency, so the
  Proficiency Bonus is added once; the other four save derivations show
  Disciplined Survivor as the source. There is no Expertise.
- **Perfect Focus** (level 15): as Initiative is rolled, a Monk that isn't using
  Uncanny Metabolism and has 3 or fewer Focus Points regains them until it has 4.
  With 4 or more nothing changes, and with Metabolism's entry on the same roll
  Metabolism alone applies. It needs no choice: the start preview says so, and
  the receipt records the change (`focus`).
- **Superior Defense** (level 18, `combat-superior-defense`): at the start of
  the Monk's own turn, before any action, Bonus Action or movement, 3 Focus
  Points give Resistance to every damage type except Force for 10 rounds, or
  until the Monk is Incapacitated. It ends as the Monk's turn in the tenth later
  round starts. It is not chosen again while it lasts.
- **Quivering Palm** (level 17, Warrior of the Open Hand, `+palm`): a hit with an
  Unarmed Strike spends 4 Focus Points and saves vibrations in that creature for
  one day per Monk level (`monk.quivering_palm`, shown on the sheet). Only one
  creature at a time. `combat-end-quivering-palm` ends them with no action and no
  damage; in a fight it is offered on the Monk's own turn only. The same intent
  with `entry_id` `detonate` takes the action, and with `detonate-attack` forgoes
  one attack of the Attack action (the Attack action itself if none is under way,
  leaving the others of Extra Attack). The target, chosen from the preview, must
  be the creature under the vibrations. It makes a
  Constitution saving throw against the Focus save DC. The save is rolled first,
  then ten d12 of Force damage, all of it on a failure and half, rounded
  down, on a success, after the target's Resistance. No Focus Point is spent, the
  vibrations end either way, and a second detonation is refused. There is no
  zero Hit Point rule.
  The creature need not be in the fight, and no fight is needed: `detonate`
  reaches it anywhere on the Monk's plane, as long as it is alive and its
  location is known. The planes come from the locations' `srd521_plane`.
  `detonate-attack` needs a fight. The creature's Constitution save is noted
  privately (`srd521_palm_save`) when the vibrations start.

The isolated Monk now takes the class feature fixtures' [Short and Long
Rests](barbarian-rage-and-rest.md), with d8 Hit Dice, and saves its last Long
Rest as `monk.last_long_rest`. Only the rest's recharge event restores Focus
and Wholeness of Body.

## Wholeness of Body (#818)

A Monk of level 3 or more may carry `monk.subclass:
"warrior-of-the-open-hand"`. From Monk level 6 it has Wholeness of Body:
`combat-wholeness-of-body` spends the Bonus Action on the Monk's encounter turn (it
also works [outside a fight](class-actions.md#outside-a-fight)),
rolls the Martial Arts die and heals the Monk by the roll plus Wisdom, at least
1, up to its maximum HP. It never targets another creature. Its uses equal the
Wisdom modifier, at least 1, saved as `monk.wholeness_spent`; only a completed
Long Rest restores them.

## Body and Mind (#816)

At Monk level 20 the sheet adds 4 to Dexterity and Wisdom, at most 25
(`srd521.BodyAndMindScore`; a score above 25 is never lowered). The saved scores
are unchanged and the increase is derived each time, so it can't be added twice.
Saved scores stay at most 20, so the fixture reaches 24 at most. The modifiers,
Armor Class, Initiative, saves, skills, the Focus save DC and Wholeness of Body's
uses all use the raised scores. Strength is untouched.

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

Going without food or drink gives this Monk no Exhaustion. A [day of food and
water](gm-rulings.md) that would call for the malnutrition save or give a level
says so and rolls nothing. Exhaustion the Monk already has stays, and every other
cause of it still counts.

## Acrobatic Movement (#805)

An unarmored Monk of level 9 or higher without a Shield can cross a 10-foot
vertical surface or liquid on their turn. The GM declares a crossing that
ends on safe ground using [Next movement step](gm-rulings.md#climbing-and-swimming).
The player previews the cost with Move or `/step` and confirms the crossing.
A wall costs 20 feet without a matching Climb Speed. A liquid surface costs
10 feet. Difficult Terrain adds another 10 feet in either case. The exception
to falling lasts only during the crossing. It grants neither flight nor a
place to stand on liquid.

## Web and TUI

The web action menu offers the four Unarmed Strike choices, Martial Arts and
Force choices the sheet has with their Dexterity and Bonus Action variants, the
Focus choices the Monk has, Wholeness of Body, the rests, Slow Fall, Self-Restoration entries of End turn
and, for a waiting hit, Deflect Attacks or decline. The rules sheet shows Focus
Points and the Focus save DC. The TUI supports Acrobatic Movement through
`/step` and Slow Fall through `/fall slow-fall`, then `/confirm-fall`. Its Character
tab lists Focus Points, the Focus save DC and Wholeness of Body uses. `/feature`
uses the Focus choices, Wholeness of Body, Superior Defense and Quivering Palm
([class actions](class-actions.md)).

## Not covered

- The browser tests show Focus and confirm Wholeness of Body. Flurry of
  Blows, Patient Defense and Step of the Wind have no browser reconnect tests.
- In a fight, a Quivering Palm can only be ended or set off on the Monk's turn.
- Releasing a grapple, an NPC choosing to escape one, and encounters with more
  than two creatures.

## Level 1 first-class admission (#823)

`srd521.AdmitMonk` previews the one legal first-class transition: a new
character's Monk level 1. It applies exactly the Monk table's row 1: Hit Die d8
(Hit Points 8 + Constitution, at least 1), Martial Arts die d6, no Focus Points,
no Unarmored Movement, and Martial Arts and Unarmored Defense once each. The
Proficiency Bonus (+2) and the XP (0, next level 300) come from the
character-advancement table at the total character level after the transition,
never from the Monk table's own column. It refuses a stale revision, any
existing class level (a later Monk level is an adjacent transition and a later
class is the [multiclass entry](character-advancement.md#multiclass-entry-431-509-555-636-822-1219)), another class,
an unknown origin, an unknown Constitution score and a feature already granted.
It writes nothing, stores no character, grants no class eligibility and
implements no feature behaviour.
