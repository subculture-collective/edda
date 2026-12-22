# Wight

Source: SRD 5.2.1 p. 341 (see [attribution](srd-5.2.1-conformance.md)). The
Wight is a [roster foe](foe-roster.md), slug `wight`: Undead, Armor Class 14,
82 Hit Points, Necrotic Resistance, Poison Immunity and Sunlight Sensitivity.

## Attacks

It makes two attacks with its Necrotic Sword (+4, 1d8 + 2 Slashing and 1d8
Necrotic, within 5 feet) or its Necrotic Bow (+4, 1d8 + 2 Piercing and 1d8
Necrotic, beyond 5 and within 150 feet).

Within 5 feet of you it attacks once with the Sword and replaces the other
attack with Life Drain. It never uses Life Drain twice in a turn. While a live Aid holds up
your Hit Point maximum, Life Drain is not played when its largest result, 10,
could leave the maximum above 0 only because of Aid. The Wight then makes two
Sword attacks.

The Bow's long range (beyond 150, to 600 feet) is not played. An Opportunity
Attack is one Sword attack. Against an ally it attacks twice with the Sword and
never uses Life Drain.

## Life Drain

You make a Constitution saving throw against DC 13, with your Aura of
Protection, Bless and Bane, and Holy Ward. It is not an attack roll, so it
offers no Reaction and nothing that changes an attack roll applies.

On a failure you take 1d8 + 2 Necrotic damage and your Hit Point maximum
decreases by the damage you take, so Resistance lowers both. An Aura of Life
keeps the maximum. On a success nothing happens. The turn's receipt
(`life_drains`) and narrative show the save, the dice and the change.

The reduction is saved on your character like other Hit Point maximum
reductions. Edda's Long Rest does not restore it yet.

## A maximum of 0 (#2071)

SRD 5.2.1 p. 17: a creature dies if its Hit Point maximum reaches 0. When the
damage Life Drain deals is at least your maximum, you die in that turn. There is
no Death Saving Throw, Unconscious condition or Stable state, and nothing that
answers a drop to 0 Hit Points applies (Death Ward, Relentless Rage, Gift of the
Protectors). The stored maximum is 0, never below. Revivify and Raise Dead
refuse this death (cause `hit-point-maximum`), and a dead character can't rest.
An Aura of Life keeps the maximum, so it prevents this death.

The rule also sits in `engine.ReduceHitPointMaximum` for any later reducer.
No published reducer can take a monster's maximum to 0: Harm stops at 1, and
the Wight drains only you.

## Sunlight

A GM rules sunlight with `"sunlight": true` in the Wight's `srd521_target`
facts. The Wight then has Disadvantage on attack rolls and ability checks,
including Initiative, escaping a restraint and Detect Thoughts' Arcana check.
Its saving throws do not change. Edda reads no passive Perception for a foe.

## Not played

A Humanoid slain by Life Drain does not rise as a Zombie (#1706). The Wight
drains only your character, so the one Humanoid it can slay is you, and a slain
character takes no further action that would pass the 24 hours. Raising the body
needs a campaign event that runs without a living actor, a body record that can
be destroyed or restored to life, and a count of the Wight's controlled Zombies
(at most twelve).
