# Goliath traits (#2102, #2109, #2110)

Rules: SRD 5.2.1, Goliath. These traits work for player characters. Speed 35
and Powerful Build need no action and are not covered here.

## Giant Ancestry

A Goliath has the one benefit it chose at creation. It has as many uses as its
Proficiency Bonus and gets them all back on a Long Rest. Each benefit spends
its own use, after a preview and a confirmation. Another ancestry's benefit is
refused.

### Fire's Burn, Frost's Chill and Hill's Tumble

After you hit a creature and deal damage to it, the story text says the benefit
is ready. Choose it in the action menu, or run `/fight boon` in the terminal
(`/fight boon TARGET-ID` when you hit several creatures). It takes no action.

| Benefit | Effect |
| --- | --- |
| Fire's Burn | 1d10 Fire damage. |
| Frost's Chill | 1d6 Cold damage, and the target's Speed drops by 10 feet until the start of your next turn. |
| Hill's Tumble | A Large or smaller target has the Prone condition. A Huge target, or one whose size is unknown, is refused. |

- It follows weapon attacks, Unarmed Strikes and spell attack rolls. Spells that
  use a saving throw don't count.
- A miss, or a hit that deals no damage, offers nothing and spends nothing.
- The dice double on a Critical Hit. Resistance, Vulnerability and Immunity
  apply to the damage.
- Use it before you do anything else, because the next action closes the offer.
  Casting Divine Smite counts as another action, so use the benefit first. Your
  answer to Savage Attacker, to a failed roll or to a Champion's free movement
  doesn't close it.
- Each damaging hit of one action can take its own use: every blow of a Flurry
  of Blows, every ray, and Cleave's second target.
- When you hit with an Opportunity Attack or Retaliation, the creature's turn
  waits until you use the benefit or decline it. It waits only if the benefit
  can work.
- Two uses of Frost's Chill on one creature don't add up. The second one starts
  the time again.
- It isn't offered outside an encounter, in Wild Shape, or on a creature that
  the hit dropped or knocked out.

### Cloud's Jaunt

A Bonus Action on your own turn: teleport up to 30 feet to a free space you can
see. Use the action menu or `/fight jaunt`. It isn't a spell, so it has no
components and spends no slot. It provokes no Opportunity Attack and spends no
movement.

The GM first rules on the space (see [below](#gm-rulings-on-space)). Without
that ruling the trait is unavailable. It is also refused on a tracked square of
ice or oil, as Blink Steps is on oil.

### Stone's Endurance

A Reaction when a creature's attack hits you. The hit waits before it deals
damage. Roll 1d12, add your Constitution modifier and take the total off the
damage. This comes before Resistance, and the damage can't go below 0. Use the
reaction choice in the combat view or `/fight stones-endurance`, or decline with
`/fight decline`.

If the hit also waits for Shield, Cutting Words, Deflect Attacks or Uncanny
Dodge, you choose one of them. Each takes your Reaction.

### Storm's Thunder

A Reaction after a creature's attack damages you: that creature takes 1d8
Thunder damage, with no attack roll and no saving throw. It must be within 60
feet, and the distance must be known. Use the reaction choice or
`/fight storms-thunder`.

### Damage that offers no Reaction

Both Reactions answer the attacks a creature makes on its own turn in an
encounter. Edda has no reaction step for damage outside an encounter, damage
from an area or a saving throw, or a creature's Opportunity Attack, so neither
Reaction is offered there.

## Large Form

From level 5, a Bonus Action makes you Large for 10 minutes. You can also start
it outside an encounter. Use the action menu or `/fight large-form`. End it
early, with no action, from the same menu or with `/fight large-form end`. You
have one use, and a Long Rest restores it.

While it lasts:

- Your size is Large. Grapple and Shove use that size, and Powerful Build makes
  you carry as a Huge creature: 60 pounds for each point of Strength.
- You have Advantage on Strength checks, but not on Strength saving throws or
  attack rolls.
- Your Speed is 10 feet higher. A Fly Speed from Dragon Wings also rises.
- Your equipment doesn't change.

It ends after 10 minutes or when you end it. It isn't a spell, so nothing else
ends it, and it needs no Concentration. Enlarge on top of it makes you Huge.

The GM first rules that you have room. An unknown or too small space keeps Large
Form unavailable. In an encounter you can't start it while mounted. You can't
start it in Wild Shape.

Edda doesn't track pushing, dragging or lifting weight, so that limit isn't
shown or checked.

## GM rulings on space

Edda has no map, so the GM states these two facts. The ruling moves nobody and
spends nothing. The trait uses it up. A ruling counts only in the scene where it
was made. Moving within that scene doesn't clear it, so the GM should replace it
if the character moves first.

| Fact | Web, GM rulings | Terminal | Body for `PUT /campaigns/{id}/rulings/space` |
| --- | --- | --- | --- |
| A free space the character can see, 5 to 30 feet away | Review teleport space | `/gm teleport FEET [FOE-FEET]` | `teleport`: `distance_feet`, `foe_distance_feet` |
| Room to become Large | There is room, There isn't room | `/gm large-room yes` or `no` | `large_room`: `true` or `false` |

The body also needs `actor_id` and `location_id`. In an encounter a teleport
ruling needs the new distance from the foe. Misty Step reads the same teleport
ruling. The web form appears only for a character with Cloud's Jaunt or Large
Form.

With more than one creature in a fight, the ruling needs a distance from each of
them. `PUT /rulings/space` then refuses the teleport. Preview the trait or spell
and answer [the questions about the scene](gm-rulings.md#what-a-spell-asks-about-the-scene)
instead, or use `/gm scene teleport-space` in the terminal.
