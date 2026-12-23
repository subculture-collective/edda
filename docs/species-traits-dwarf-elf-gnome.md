# Dwarf, Elf and Gnome traits

How Edda plays the traits of these three species (SRD 5.2.1 PDF pp. 83–85).
The rules text is in [srd-5.2.1-species.md](srd-5.2.1-species.md).

Species actions are in the web action menu under **Species traits**. In the
terminal, `/choices` lists them, `/choose NAME` previews one and
`/confirm-choice` takes it.

## Dwarf

**Dwarven Resilience** gives Resistance to Poison damage, and Advantage on a
saving throw to avoid or end the Poisoned condition. Other saves against poison
are ordinary rolls. **Dwarven Toughness** adds 1 Hit Point per level.

**Stonecunning** is a Bonus Action. It gives Tremorsense out to 60 feet for 10
minutes. The uses equal the Proficiency Bonus and come back on a Long Rest.

- It needs an owner ruling that the ground of the whole scene is stone: **GM
  rulings → Ground of the whole scene**, or `/gm ground stone whole-scene`
  (`other` for anything else). The ruling appears only while the acting
  character is a Dwarf. The latest ruling for a location holds.
- It is refused with no ruling, on other ground, while flying or mounted, and
  with no uses left.
- The sheet lists the sense and the time left under **Senses**. On other ground
  the time runs on, but the sense gives nothing. Using it again restarts the 10
  minutes.
- In a fight, a Dwarf can attack a creature it can't see if the creature is
  within 60 feet, is ruled to share the Dwarf's ground path and has no Fly
  Speed. The attack has Disadvantage.
- Tremorsense isn't sight. Spells, reactions and features that need a target you
  can see are still refused, and so is a sight-based Perception check. That
  refusal says when the Dwarf feels the creature.

Limits: Edda has no ruling for touching a stone wall or a single stone object,
or for ground that is only partly stone. A creature that can fly is never
located, even if it is standing, because Edda doesn't record whether it has
landed.

## Elf

**Fey Ancestry** gives Advantage on a saving throw to avoid or end the Charmed
condition. No foe in Edda forces a player to make such a save today. A Sprite's
Enchanting Bow charms without one.

**Keen Senses** gives proficiency in Insight, Perception or Survival, chosen at
creation.

**Trance** finishes a Long Rest in 4 hours. The restored Hit Points, uses and
slots are the same, and so is the 16-hour wait before the next one. A rest can
be recorded as stopped only after 1 to 3 hours. Magic can't put an Elf to sleep:
the Sleep spell and Eyebite's sleep are refused. A Pseudodragon's Sting is
poison, not magic, so it still works. An Elf stays awake, so a Trance doesn't end
Concentration unless the spell runs out first.

### Lineages

| Lineage | Level 1 | Level 3 | Level 5 |
| --- | --- | --- | --- |
| Drow | Darkvision 120 feet, Dancing Lights | Faerie Fire | Darkness |
| High Elf | Prestidigitation | Detect Magic | Misty Step |
| Wood Elf | Speed 35 feet, Druidcraft | Longstrider | Pass without Trace |

Each level 3 and level 5 spell has its own free cast, which comes back on a Long
Rest. A character with spell slots can also cast it with a slot. The spells use
the ability chosen for the lineage.

**High Elf cantrip.** As a Long Rest finishes, a High Elf can replace its
lineage cantrip with another Wizard cantrip. The web Long Rest panel has a list;
the terminal uses `/rest long lineage-cantrip=mage-hand`. One change fits in
each rest. The list holds the Wizard cantrips Edda can cast for the character
that it doesn't have already. Light and Minor Illusion aren't in it, as with
Magic Initiate.

## Gnome

**Gnomish Cunning** gives Advantage on Intelligence, Wisdom and Charisma saving
throws.

**Forest Gnome** has Minor Illusion, and Speak with Animals always prepared. It
casts Speak with Animals without a slot as many times as its Proficiency Bonus
between Long Rests.

**Rock Gnome** has Mending and Prestidigitation, and makes **clockwork
devices**:

- Making one takes 10 minutes and one Prestidigitation effect, chosen then.
  Whatever stops the character casting Prestidigitation stops the making. It is
  refused in a fight.
- A device has Armor Class 5 and 1 Hit Point. Touching it is a Bonus Action and
  produces its effect.
- A Gnome has at most three. Each works for 8 hours, or until the Gnome who made
  it dismantles it with a Utilize action.
- The effects are the ones Edda's Prestidigitation has. As with the spell, the
  result is a line in the history.

Limits: a device stays with the Gnome who made it. Outside a fight, the same
player's other characters in the same place can touch it. In a fight only its
maker can. Foes don't touch or attack devices, so the Armor Class and Hit Point
are only shown. A device doesn't count toward Prestidigitation's limit of three
lasting effects.

## Components of species spells

A species spell still needs its Verbal and Somatic components. If its Material
component has no price, Edda counts it as at hand. Without this, a Wizard,
Warlock or Druid could never cast Darkness, Longstrider or Pass without Trace
from their species, because their class focus doesn't serve a species spell.
