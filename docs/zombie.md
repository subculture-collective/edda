# Bounded Zombie (#1445, #1446)

SRD 5.2.1 PDF pp. 343-344 (adapted, see [the source pin and
attribution](srd-5.2.1-conformance.md)). `srd521.ZombieRecord` loads the pinned
Zombie from `monsters_178.json` and refuses any drift from the printed block:
Medium Undead, AC 8, HP 15 (2d8 + 6), Speed 20, Initiative -2, the six scores,
Wisdom save 0, Poison damage and the Exhaustion and Poisoned conditions
immune, Darkvision 60, Passive Perception 8, CR 1/4 and one Slam. It runs
neither the Ogre Zombie nor any other Undead.

- **Slam (#1445).** `ResolveZombieSlam`: a melee attack of +3 (the record's own
  bonus, never a caster's spell attack modifier) for 1d8 + 1 Bludgeoning; a die
  of 4 deals 5. It runs only the pinned revision and the `slam` action.
  `ZombieImmuneTo` says the Zombie ignores Poison damage, Exhaustion and
  Poisoned; `ZombieCanSpeak` is false, so it takes no verbal command.
- **Undead Fortitude (#1446).** `ResolveUndeadFortitude` applies to one damage
  event: if it would reduce the Zombie to 0 Hit Points, a Constitution saving
  throw (+3) against DC 5 plus the damage; success leaves 1 Hit Point. Radiant
  damage and a Critical Hit skip the save and roll no die. Damage that leaves it
  standing rolls nothing. One save is rolled per damage event.

Animate Dead raises a Zombie from a corpse ([summoned creatures](summons.md)).
In an encounter it attacks with Slam, and Undead Fortitude applies to the
damage a foe's attack deals it. [Finger of Death](summons.md#finger-of-death-1323) raises one too.
