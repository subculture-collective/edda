# Halfling traits

A Halfling has four species traits (SRD 5.2.1 PDF p. 84). Brave gives Advantage
on saving throws to avoid or end the Frightened condition. The other three are
described here. The rules code is in `internal/rules/srd521/species_halfling.go`
and `internal/combat/between.go`.

## Luck

When a Halfling rolls a 1 on the d20 of a D20 Test, Edda rerolls that die and
uses the new roll. The player isn't asked, because the new roll is never lower
than a 1. The result says so, for example "Luck: 1 rerolled to 14", in the web
app and in the terminal. The receipt stores the reroll in `luck`, and the die
list holds the new face.

- One D20 Test has one Luck reroll. With Advantage or Disadvantage only one die
  that shows a 1 is rolled again. A second 1 stands.
- Luck acts on the die as rolled, before anything else looks at it: Heroic
  Inspiration, Indomitable, Reliable Talent, Bardic Inspiration and the other
  choices after a roll see the new face.
- A die that replaces an earlier one, such as Heroic Inspiration's, belongs to
  the same D20 Test. It gets Luck only if that test hasn't used it.
- Damage dice, dice that other creatures roll and other rolls on a d20 keep
  their 1s.
- When another player's Halfling makes a saving throw against your spell, you
  see that its Luck rerolled a 1 but not the new roll.
- A Druid in a Beast form has no species traits until the form ends.

`rollD20s` is the only place that applies Luck. Every d20 that Edda rolls:

| Roll | Luck |
| --- | --- |
| Ability checks, including Hide, Escape, tools, Help, contests, Influence, Study, Dispel Magic and Counterspell (`check.go`) | Yes |
| Saving throws in and out of a fight, Concentration, and Indomitable's new roll (`check.go`, `save_damage.go`, `indomitable.go`) | Yes |
| Weapon attacks, reactions and extra attacks (`weapon_attack.go`, `attack.go`) | Yes |
| Unarmed Strikes, Martial Arts and Alter Self attacks (`martial_arts.go`, `alter_self.go`) | Yes |
| Spell attacks, Acid Arrow and Seeking Spell's new roll (`attack.go`, `acid_arrow.go`, `seeking_spell.go`) | Yes |
| Death Saving Throws (`death_saves.go`) | Yes |
| The Halfling's Initiative (`initiative_roll.go`) | Yes |
| The Halfling's own saving throw in an area spell or Spirit Guardians, and Countercharm's reroll for it (`area_spells.go`, `spirit_guardians.go`, `countercharm.go`) | Yes |
| Dice rolled again for Heroic Inspiration and the choices after a failed roll (`heroic_inspiration.go`, `roll_window.go`) | Yes, if that test hasn't used Luck |
| Attacks, saving throws and Initiative of foes, allies, summons and mounts (`combat/foes.go`, `beasts.go`, `foe_roster.go`, `zombie.go`, `unarmed.go`, `ranger_spells_wave2.go` and others) | No: another creature rolls |
| The helper's Medicine check on a dying character (`ally_aid.go`) | No: the helper rolls |
| Attacks in a Beast form (`wild_shape.go`) | No: the form has no species traits |
| A Wand of Magic Missiles' last charge and a Sending to another plane (`missile_wand.go`, `sending.go`) | No: not a D20 Test |
| Campaigns that don't use the SRD 5.2.1 rules (`internal/tools`, `combat/initiative.go`) | No: they have no species traits |

## A creature in the way

Naturally Stealthy and Halfling Nimbleness both need to know which creature
stands between the Halfling and its foes. Edda keeps distances, not a map, so
the campaign owner rules on it. Without a ruling both traits stay unavailable
and the preview says to ask the GM.

The ruling is offered on the Halfling's own turn, in a fight with at least two
other creatures.

- **Web:** GM rulings → Creature in the way. Choose the creature and the foes
  behind it, review, then confirm.
- **Terminal:** `/gm` numbers the creatures. Use
  `/gm between NUMBER FOE-NUMBER[,FOE-NUMBER...] [SIZE]`, then `/confirm-gm`.
  `/gm between none` withdraws the ruling.
- **HTTP:** `POST /campaigns/{id}/rulings/creature-between`.

The size comes from the creature's record. The owner picks one only when the
record allows two. The ruling is for the current positions: it ends when anyone
moves or falls, or when the round ends. It says that the creature is the only
thing in the way, and it changes nothing for other attacks or cover.

### Naturally Stealthy

A Halfling can Hide when a creature at least one size larger stands between it
and every foe that could see it. Otherwise Hide needs Three-Quarters or Total
Cover, or a foe that can't see. The check is the usual Dexterity (Stealth)
check against DC 15.

A foe in the way still sees the Halfling on its own side. So the creature in
the way must be an ally, or a foe that can't see the Halfling for another
reason.

### Halfling Nimbleness

With a ruling, the Halfling's Approach step goes through the space of a creature
at least one size larger and ends beyond it. Without the trait or the ruling, a
foe behind Half Cover can't be approached.

- The step goes through the whole space plus 5 feet: 10 feet for a Medium
  creature, 15 for a Large one.
- Another creature's space is Difficult Terrain, so the feet inside it cost
  double. An ally's space doesn't, and neither does any space under Freedom of
  Movement.
- The Halfling can't stop inside. The step is refused when movement runs out
  first, or when there is no room between the creature and the foe.
- The Halfling must be within 5 feet of the creature before the step.
- The creature's Half Cover against the foe ends once the Halfling is past it.

## Limits

- Only the ordinary walking Approach step passes through a creature. Climbing,
  swimming, ice, jumps, mounted movement, dragging a creature and movement that
  another feature grants don't.
- After the step the creature that was passed is 5 feet away.
- With several foes behind the creature, a step toward the creature itself goes
  toward the first of them.
- Passing through an ally's space is not offered to other species.
