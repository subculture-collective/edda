# Channel Divinity, Oath of Devotion and Life Domain (#561, #562, #563, #564, #580, #865, #866, #871, #879, #881, #882, #883)

Part of #2159 (Cleric) and #2156 (Paladin). These run on the isolated [class
feature fixtures](class-features.md): an entitled Cleric or Paladin of any level
from 1 to 20. Characters [made in play](class-creation.md) use the same rules. A Cleric's spellcasting is in [Cleric features](cleric-features.md). Source facts are adapted
from SRD 5.2.1 PDF pp. 36-40 and 53-57.

## The pool (#561, #864)

The Cleric and the Paladin each have one Channel Divinity pool, shared by every
effect of the class. Each effect spends one use. The ledger field is
`features.channel_divinity_spent`.

| Class | Uses |
|---|---|
| Cleric | 2 from level 2, 3 from level 6, 4 from level 18 |
| Paladin | 2 from level 3, 3 from level 11 |

A Short Rest regains one expended use and a Long Rest all of them, on the
shared recharge event ([class resources](class-resources.md)). A ledger above
the pool, below 0 or set before the class gets the feature makes the build
unreadable. A Fighter or any other class has no pool.

## Subclasses on the fixture (#866)

`features.subclass` accepts `life-domain` on a Cleric and `oath-of-devotion` on
a Paladin, from level 3 only. Another class's subclass, a subclass before level
3 and any other value make the build unreadable. The sheet lists the subclass
and each feature at or below the class level. Only the features below have an
effect; the others (the always-prepared spells, Smite of
Protection) are recorded and have no activation yet. The creation-choice
fixture also offers the Paladin the Oath of Devotion at level 3
([creation choices](creation-choices.md)).

## One action

Every effect is the intent `combat-channel-divinity` with an `entry_id`. In a
fight it needs the player's own turn. A Magic action is spent, except for Divine
Sense, which takes a Bonus Action, and Sacred Weapon. Divine Spark's healing,
Preserve Life, Divine Sense and ending a Sacred Weapon also work [outside a
fight](class-actions.md#outside-a-fight). The preview rolls and writes nothing:
it lists each creature the effect may choose, with its distance or the reason it
is out of reach, and the costs (the action and one `channel-divinity`). A
confirmation spends the use and plays the effect in one transaction under the
usual action receipt, so a replayed confirmation returns the saved receipt and a
failure saves nothing. Creatures are named with `target_id` (one) or
`target_ids` (several) and must have been offered. A creature's Hit Points are
never in a receipt or narrative; an ally's healing is the amount rolled or
shared, not what it regained.

| Entry | Class and level | Cost | Creatures |
|---|---|---|---|
| `divine-spark:heal` | Cleric 2 | Magic action | one ally within 30 feet that the Cleric sees |
| `divine-spark:necrotic`, `divine-spark:radiant` | Cleric 2 | Magic action | one foe within 30 feet that the Cleric sees |
| `turn-undead` | Cleric 2 | Magic action | any creature within 30 feet |
| `preserve-life:<creature>=<points>,...` | Life Domain Cleric 3 | Magic action | the Cleric and allies within 30 feet that are Bloodied |
| `divine-sense` | Paladin 3 | Bonus Action | none |
| `divine-sense:look` | Paladin 3, while Divine Sense lasts | none, and no use | none |
| `sacred-weapon:<weapon>` | Oath of Devotion Paladin 3 | part of the Attack action | none |
| `sacred-weapon:end` | the same, while a weapon is imbued | none, and no use | none |
| `abjure-foes` | Paladin 9 | Magic action | up to Charisma modifier (at least 1) visible foes within 60 feet |

**The Holy Symbol.** Divine Spark, Turn Undead and Preserve Life present a Holy
Symbol that the character carries, in any of its forms; without one they are
refused. Abjure Foes takes a Holy Symbol or a weapon in the Paladin's hand
(`srd521.PresentsSymbol`).

**Divine Spark (#562, #563).** It rolls 1d8, plus one more d8 at Cleric levels
7, 13 and 18, and adds the Wisdom modifier (never below 0). Healing restores that
total to the ally. Damage is a Constitution saving throw against the Cleric's
spell save DC (8 plus Proficiency Bonus plus Wisdom): all of the total in the
chosen type on a failure and half, rounded down, on a success. The foe's Constitution
save comes from its trusted rulings, the Resistances of its stat block apply, and
a foe at 0 Hit Points ends the encounter as any damage does. The Cleric cannot
spark itself, heal a foe or damage an ally.

**Turn Undead (#564, #565, #566).** Each chosen creature that is Undead (from its pinned stat
block: a Skeleton or Zombie the player raised with Animate Dead is Undead) makes
a Wisdom saving throw against the same DC. A failure gives it the Frightened and
Incapacitated conditions for 1 minute (10 rounds). Each is its own source-bound
instance, so damage to the creature, which ends the effect early, removes only
these two and leaves every other source of either condition. A chosen creature
that is not Undead is not affected and rolls nothing. The player's own Skeleton
may be chosen, since the effect says each Undead of the Cleric's choice.

On a hostile creature's turn, while it is still turned, it moves as far from the
Cleric as its Speed and the declared path allow and takes no action, as for
Command's Flee (the Cleric's Opportunity Attack decision comes first when it
leaves reach). The effect ends on any damage, after 1 minute, and, when the next
turn starts, if the Cleric is Incapacitated or has 0 Hit Points; only this
effect's two condition instances go.

**Sear Undead (#566).** The entry `turn-undead:sear`, from Cleric level 5, rolls
one shared pool of d8 Radiant damage, as many dice as the Wisdom modifier (at
least 1), with the first Undead that fails its save. Every Undead that fails
takes that roll after its Resistances and before its conditions, so the damage
does not end Turn Undead; later damage does. A creature that succeeds, or is not
Undead, takes none. It costs no extra action or use.

**Preserve Life (#580).** The pool is 5 Hit Points per Cleric level. The entry names
each creature once with a whole number of points; the total may not pass the pool,
no share may exceed half the creature's maximum Hit Points, and a creature is
eligible only while at half its maximum or fewer (Bloodied), which 0 is. Outside a
fight that includes a dying character, who wakes. The creature's
Hit Points stay private: the preview lists who is Bloodied and the receipt the
shares. A creature the Chill Touch keeps from healing gets none.

**Divine Sense (#865).** It lasts 10 minutes (`features.divine_sense_until`) and
ends early when the Paladin is Incapacitated or dies. The Paladin learns where each
Celestial, Fiend and Undead within 60 feet is and which of the three it is, walls or
no walls, and which places and objects there are consecrated or desecrated, as with
Hallow.

- In a fight Edda knows the creatures: each one ruled within 60 feet, with its
  type and distance. The type comes from the creature's pinned stat block, a
  summoned creature's own block, or the type a Find Familiar form replaced Beast
  with, and Nystul's Magic Aura can disguise it.
- The storyteller answers the rest ("What your Divine Sense finds",
  `/gm scene divine-sense`): the consecrated and desecrated places and objects and,
  outside a fight, the creatures. Outside a fight the answer has to come first. In
  a fight it may come later.
- An answer serves one look and stays private until then
  (`game.DivineSenseKey`). While the sense lasts, `divine-sense:look` looks again at
  no cost, with a new answer.
- The storyteller reads that the sense is open, and tells of whatever comes near.

**Abjure Foes (#871).** Each chosen foe makes a Wisdom saving throw against the
Paladin's spell save DC (8 plus Proficiency Bonus plus Charisma). A failure gives
it the Frightened condition from this source for 1 minute or until it takes any
damage; damage ends only this instance. While it lasts, the foe can do only one
of moving, taking an action or taking a Bonus Action on each of its turns, which
the encounter plays with the same one-thing-per-turn rule as Daze.

## Aura of Devotion (#879)

An Oath of Devotion Paladin of level 7 or more, while not Incapacitated, is
immune to the Charmed condition, as Aura of Courage is to Frightened. A Charmed
instance it already holds has no effect while the aura is active and is not
deleted, so it applies again from its own source when the aura goes inactive
(`srd521.DevotionImmune`, `SuppressCharmed`, the encounter actor's `devotion`).
A new Charmed instance is refused. Both cover the Paladin's allies in the aura as well
([Aura of Protection](paladin-features.md#aura-of-protection-870)). A Paladin of level 6, with no oath or with
another oath gets nothing.

## Holy Nimbus (#881, #882, #883)

A level 20 Oath of Devotion Paladin has one Holy Nimbus use
(`features.holy_nimbus_spent`, `holy_nimbus_until`). The intent `combat-holy-nimbus`:

- no entry: a Bonus Action spends the use and the nimbus shines for 10 minutes
  (600 campaign seconds). It is refused while it shines or with no use left.
- `dismiss`: no action; ends the nimbus and keeps the use spent.
- `restore`: no action; expends one level 5 spell slot and gives the use back. It
  needs the use spent and a slot.

A Long Rest restores the use; a Short Rest does not. While it shines and the
Paladin is not Incapacitated, a foe whose turn starts within the aura (10 feet,
30 from level 18) takes Radiant damage equal to the Charisma modifier plus
Proficiency Bonus, after its Resistances.

**Holy Ward** (#882) is automatic while the nimbus shines and the Paladin is
not Incapacitated: a saving throw a Fiend or an Undead forces on the Paladin has
Advantage (`ResolveCheck` with `ForcedByType`, and the shared creature save).
It needs a forcing creature whose type Edda knows, which today is a roster foe
(the Ghoul's Claw); a Humanoid's or a Construct's save, an ability check and a
nimbus that has ended or been dismissed get nothing. The receipt lists
`Holy Ward: Advantage on saves forced by a Fiend or Undead`. See the [foe
roster](foe-roster.md#holy-ward).

**The light (#883).** The aura is Bright Light, and that light is sunlight: a foe in
it counts as standing in sunlight, from the roll for Initiative on. It counts as the
Paladin's own light for what it can see, and the storyteller reads it. It goes out
while the Paladin is Incapacitated.

A Holy Nimbus can also be started, ended or restored [outside a
fight](class-actions.md#outside-a-fight).

## Limits

- A turned Undead that is the player's own ally (the only Undead an encounter can
  hold today) is not made to move; the player directs it. A creature's movement
  is played only on a hostile turn.
- The encounter has no creature types beyond stat blocks: a foe without a pinned
  stat block has an unknown type and is not sensed in a fight, and a creature whose
  distance or sight is not ruled is never offered.
- The light of a Holy Nimbus and of a Sacred Weapon has no direction and passes
  through walls, as every carried light does.
- Disciple of Life, Blessed Healer, Supreme Healing, Divine Intervention and
  Potent Spellcasting are in [Cleric features](cleric-features.md).
- The web and the terminal offer the options in their list of [class
  actions](class-actions.md).

## Sacred Weapon (#878)

The Oath of Devotion's level 3 Channel Divinity option. It is the entry
`sacred-weapon:<weapon item id>` of the `combat-channel-divinity` intent. It
spends one Channel Divinity use and **no action of its own**: it is part of
taking the Attack action, so it needs that action still to be taken or under way
this turn (a Paladin with Extra Attack may imbue between its attacks). The item
must be one of the Paladin's own equipped Melee SRD weapons. A ranged weapon, an
unequipped one, another character's and a missing choice are refused with no
change.

The imbuement is saved on the weapon item as `srd521_sacred_weapon` (caster,
start, 10 minutes). While it is live:

- every attack roll with that weapon adds the Charisma modifier, at least +1, as
  a "Sacred Weapon" term in the modifier. Damage gets nothing;
- a hit deals the weapon's normal damage type, or Radiant when the attack entry
  carries `+sacred-radiant`, chosen for each attack. The option is refused when
  the weapon is not imbued;
- the weapon sheds Bright Light for 20 feet and Dim Light for 20 more while it is
  in the Paladin's hand. It counts as the Paladin's carried light, and the
  storyteller reads it;
- using Sacred Weapon again, on any weapon, ends the earlier imbuement, so only
  one weapon is imbued; so do dropping the weapon through a condition or Wild
  Shape, and the 10 minutes. Putting it away does not: the Paladin still carries it;
- `sacred-weapon:end` ends it with no action, in a fight or outside one.

**Limit.** Imbuing a weapon is part of the Attack action, so it works only in a
fight, on the Paladin's turn. The [class actions](class-actions.md) list one entry
for each Melee weapon in the Paladin's hands.
