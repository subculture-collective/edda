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

Against another creature, a Wight attacks once with the Sword and then uses Life
Drain, or attacks twice with the Sword when Necrotic damage can't hurt the target.
That goes for a Wight that fights beside you, and for a foe that attacks somebody on
your side.

The Bow's long range (beyond 150, to 600 feet) is not played. An Opportunity
Attack is one Sword attack.

## Life Drain

The target makes a Constitution saving throw against DC 13. You add your Aura of
Protection, Bless and Bane, and Holy Ward. Another creature uses its stat block.
Life Drain is not an attack roll, so it offers no Reaction and nothing that changes
an attack roll applies.

On a failure the target takes 1d8 + 2 Necrotic damage and its Hit Point maximum
decreases by the damage it takes, so Resistance lowers both. An Aura of Life
keeps your maximum, and not yet another creature's. On a success nothing happens.
The turn's receipt (`life_drains`) and narrative show the save, the dice and the
change. The receipt names a `target` that isn't you.

The reduction is saved on your character like other Hit Point maximum
reductions. A completed Long Rest restores it, unless a Mummy's
[curse](curses.md#what-rotting-fists-curse-does-1709) keeps it down.

## A maximum of 0 (#2071)

SRD 5.2.1 p. 17: a creature dies if its Hit Point maximum reaches 0. When the
damage Life Drain deals is at least your maximum, you die in that turn. There is
no Death Saving Throw, Unconscious condition or Stable state, and nothing that
answers a drop to 0 Hit Points applies (Death Ward, Relentless Rage, Gift of the
Protectors). The stored maximum is 0, never below. Revivify and Raise Dead
refuse this death (cause `hit-point-maximum`), and a dead character can't rest.
An Aura of Life keeps the maximum, so it prevents this death.

The rule also sits in `engine.ReduceHitPointMaximum` for any later reducer. A
creature that loses its last Hit Points to Life Drain simply dies.

## The Zombies of a Wight (#1706)

A Humanoid that Life Drain kills rises 24 hours later as a Zombie with 15 Hit
Points, under the Wight's control. This counts when the damage of Life Drain is what
kills it, or when Life Drain takes your maximum to 0. It doesn't count when a Sword
kills it, or when you die later of failed Death Saving Throws.

- **The body.** The one it killed carries the mark `srd521_rises` with the Wight and
  the second it rises (`receipt.rises` is true). The mark goes when the creature lives
  again, when nothing is left of the body, or when the time comes and a Gentle Repose
  still protects it.
- **Rising.** Edda settles it with whatever moves the campaign clock: a confirmed
  action or a story tool. A body whose time comes during a fight rises after it. The
  body is spent, so no spell that needs a body brings the dead back.
- **Twelve at most.** The first to die is the first to rise. A body stays dead when its
  Wight already controls twelve Zombies.
- **Control.** Zombies of a Wight that obeys you through
  [Create Undead](summons.md) obey you as long as it does. They take the same command,
  and don't count as creatures of the spell. When the spell is cast again to keep the
  Wight, it keeps them too. Zombies of any other Wight can be foes in a fight.
- **A destroyed Wight** controls nobody. Its Zombies obey nobody after that, and a body
  whose Wight is destroyed still rises. The SRD doesn't say what becomes of them, so
  this is Edda's choice.
- **In the story.** The storyteller reads which bodies here will rise, when, and which
  Zombies belong to whom. When a body is burned or destroyed, it calls `end_magic` with
  the spell “Life Drain” and the name of the dead. Edda tells who rose only when a
  character is at the body's location.

When you are the one who died, somebody else has to take the campaign past the 24 hours.

## Sunlight

A GM rules sunlight with `"sunlight": true` in the Wight's `srd521_target`
facts. The Wight then has Disadvantage on attack rolls and ability checks,
including Initiative, escaping a restraint and Detect Thoughts' Arcana check.
Its saving throws do not change. Edda reads no passive Perception for a foe.

## Tests

`wight_test.go` in `internal/rules/srd521`, and `undead_actions_integration_test.go` and
`wight_zombies_integration_test.go` in `internal/handlers`.
