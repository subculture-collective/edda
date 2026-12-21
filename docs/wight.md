# Wight

Source: SRD 5.2.1 p. 341 (see [attribution](srd-5.2.1-conformance.md)). The
Wight is a [roster foe](foe-roster.md), slug `wight`: Undead, Armor Class 14,
82 Hit Points, Necrotic Resistance, Poison Immunity and Sunlight Sensitivity.

## Attacks

It makes two attacks with its Necrotic Sword (+4, 1d8 + 2 Slashing and 1d8
Necrotic, within 5 feet) or its Necrotic Bow (+4, 1d8 + 2 Piercing and 1d8
Necrotic, beyond 5 and within 150 feet).

Within 5 feet of you it attacks once with the Sword and replaces the other
attack with Life Drain. It never uses Life Drain twice in a turn. Life Drain is
not played when its largest result, 10, could leave your Hit Point maximum,
without a live Aid, below 1. The Wight then makes two Sword attacks.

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

## Sunlight

A GM rules sunlight with `"sunlight": true` in the Wight's `srd521_target`
facts. The Wight then has Disadvantage on attack rolls and ability checks,
including Initiative, escaping a restraint and Detect Thoughts' Arcana check.
Its saving throws do not change. Edda reads no passive Perception for a foe.

## Not played

A Humanoid slain by Life Drain does not rise as a Zombie. That needs a 24-hour
campaign event, a body that can be destroyed or restored to life, and a limit
of twelve controlled Zombies.
