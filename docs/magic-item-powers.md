# Magic items with powers of their own

This page covers the magic items that do more than give a number or cast one listed
spell: wands of wonder, orbs, cubes, dusts, flying carpets, bags of holding, Ioun Stones
and the like (SRD 5.2.1 pp. 209–253; see [attribution](srd-5.2.1-conformance.md)).
[Item actions](item-activation.md) covers attunement, charges, dawn and the items not
listed here.

What each item gives is also in the inventory, on the web, in the terminal and in what
the storyteller knows (`MagicItem.Gives`).

## Who decides what

| Part | Who |
|---|---|
| charges, dice, saving throws, damage, conditions, durations, Speeds, coins, what is in a container | the server |
| what you aim at, whom you choose, how many charges or beads you spend | you, on the sheet |
| whether a wall is thick enough, what stands behind it, where a tower fits, what a conjured thing does | the storyteller |

For the last row, the sheet shows a short form after you choose the use: you write what you
do, and **Ask the storyteller** gets the answer. Then you preview and confirm. An item that
stays at work, such as an open bottle or an unfolded boat, is told to the storyteller on
every turn until you end it. Its later uses are listed with the item, or under
**Spellcasting** for its owner. An item at work can't be given away, sold or used a second
time.

## What a found or bought item holds

Some items come with a rolled content. A shop rolls it when you confirm the purchase, and
the offer says so. For a gift, Edda rolls it when the storyteller hands the item over.

| Item | Rolled |
|---|---|
| Bag of Beans, Beads of Force, Deck of Illusions, Dust of Dryness, Marvelous Pigments, Necklace of Fireballs, Sovereign Glue, Universal Solvent | how many are left |
| Carpet of Flying | its size |
| Cubic Gate | the planes of its other five sides |
| Manual of Golems | the golem it describes |
| Mysterious Deck | 13 or 22 cards |
| Necklace of Prayer Beads | its beads |
| Robe of Useful Items | the extra patches |

A record made without a roll holds the printed maximum of the ordinary parts and none of
the rare ones.

## Items that strike

Each of these uses the same rules as a spell of that shape
(`internal/rules/srd521/item_strikes.go`), but isn't a spell: Counterspell doesn't stop it,
and Advantage on saving throws against spells doesn't help against it.

| Item | What you do |
|---|---|
| Gem of Brightness | a beam at one creature within 60 feet for 1 charge, or a 30-foot Cone for 5: Blinded for up to 1 minute. It can also shine; using a charge puts that light out. The spent gem is worth 50 GP |
| Horn of Blasting | a 30-foot Cone, 5d8 Thunder. On a d100 of 20 or lower it also explodes, which deals you 10d6 Force damage and destroys it |
| Pipes of Haunting, Mace of Terror | creatures of your choice within 30 feet are Frightened for up to 1 minute |
| Rod of Rulership | creatures of your choice within 120 feet are Charmed for 8 hours |
| Robe of Scintillating Colors | creatures within 30 feet that see you are Stunned, and attackers have Disadvantage, until the end of your next turn |
| Ring of the Ram | an attack roll with +7 for 1 to 3 charges: 2d10 Force damage and 5 feet of push for each |
| Ring of Shooting Stars | up to three motes in one turn, 1 charge each; or 1 to 4 lightning spheres |
| Necklace of Fireballs | 1 to 5 beads at once, up to 60 feet away |
| Bead of Force | a 10-foot-radius Sphere, 5d4 Force damage. Whoever fails is held in a sphere of force for 1 minute |
| Decanter of Endless Water | the geyser is a 30-foot Line that knocks Prone |
| Iron Bands | an attack roll: Restrained until you release it or it breaks the bands (DC 20) |
| Rope of Entanglement | a Dexterity save: Restrained until you release it or it gets out (DC 15) |
| Feather Token (Whip) | a floating whip that lashes with your Bonus Action for 1 hour |
| Talisman of Pure Good, Talisman of Ultimate Evil | a fissure that destroys whoever fails a Dexterity save |
| Dust of Disappearance | Invisible for 2d4 minutes, each until it attacks, deals damage or casts |
| Dust of Sneezing and Choking | Incapacitated and suffocating until a save succeeds |

- A creature that withstands the pipes is immune to them for 24 hours.
- The lightning spheres count as clear of everybody until your Bonus Action sends them. All
  of them strike one target together, or each strikes another.
- The sneezing dust looks like Dust of Disappearance, and the storyteller can hand it over as
  that. Edda then shows the false name until it is used. Outside a fight it reaches
  everybody within 30 feet that you name, and your company. Suffocation gives 1 Exhaustion
  level for each failed repeat of the save, and those levels go when breathing starts again.
- The rope and the bands stay in the inventory, which says whom they hold. The rope lets go
  when it leaves your hand or you fall Unconscious. After an escape you call it back with
  your Reaction. Bands that are broken are gone.
- A Talisman counts as a Holy Symbol while you are attuned to it. The evil one is neither
  given nor sold, because touching it would kill most characters.

## Items that the storyteller tells

Apparatus of the Crab, Bag of Beans, Bag of Devouring, Deck of Illusions, Dimensional
Shackles, Eversmoking Bottle, the other Feather Tokens, Folding Boat, both kinds of
Horseshoes, Immovable Rod, Instant Fortress, Iron Flask, Marvelous Pigments, Mirror of Life
Trapping, Mysterious Deck, Rod of Security, Rope of Climbing, Sovereign Glue, Sphere of
Annihilation and Universal Solvent (`told_items.go`, `wonders.go`).

- **Doses** count down in their own unit: beans, cards, pinches, pots, ounces. The item is
  gone with the last one.
- **Tables** are rolled when you confirm: what a bean grows into, which illusion a card
  shows, and which card you draw from the Mysterious Deck. You say beforehand how many cards
  you will draw, and each is a use of its own.
- **Putting on four horseshoes** takes 1 minute.
- **Sphere of Annihilation:** taking control is a DC 25 Intelligence (Arcana) check, with
  Advantage for the bearer of its Talisman. While you control it, a Bonus Action moves it, also
  into a creature in the fight, which makes a Dexterity save.
- **Rod of Security** takes you and your company out of a fight, and rests for 10 days.
- What these items do to a person, such as the good or ill of a card, is the
  storyteller's to tell. Edda has no action that changes a score or a level because of it.

## Wands and hats of chance

`internal/rules/srd521/wild_magic.go` holds the tables.

- **Wand of Wonder.** You name a point within 120 feet, spend 1 charge and 1d100 decides.
  Some results happen at once: you are Stunned or shrink, rain falls, butterflies or a
  Rhinoceros appear. Others are a spell or a ray that the wand now holds: aim it before your
  turn is over, with no further action. What you don't aim is lost.
- **Hat of Many Spells.** Once between rests, a Wizard can try to pull out a Wizard spell that
  isn't in their spellbook or prepared. It takes a spell slot of the spell's own level and an
  Intelligence (Arcana) check, DC 10 + that level. A failure rolls on the hat's own table. A
  spell with a component above 1,000 GP, a Reaction spell and Wish can't be pulled. A magic item
  from the hat vanishes after 1 hour and can't be sold.

## Items between planes

`internal/rules/srd521/planar_items.go` and [the travel spells](spell-cohort.md#travel-spells)
play these.

- **Amulet of the Planes:** Plane Shift after a DC 15 Intelligence (Arcana) check. On a
  failure, you and everybody within 15 feet arrive at an unknown place on a rolled plane, which
  ends a fight for you.
- **Cubic Gate:** Gate or Plane Shift, to the planes of its sides only.
- **Well of Many Worlds:** the storyteller decides in secret where the cloth leads. The portal
  is open both ways until somebody folds it up, and rests for 1d8 hours from its opening.
- **Cube of Force:** Mage Armor, Shield, Tiny Hut, Private Sanctum, Resilient Sphere or Wall of
  Force, for its charges. Its Shield is a Reaction, like the spell.

No item's Plane Shift needs the forked metal rod.

## Robes, rods and beads

- **Robe of the Archmagi:** without armor, your base Armor Class is 15 plus your Dexterity
  modifier. Your spell save DC and spell attack rolls are 2 higher. The higher DC also counts
  where a feature uses it, such as Channel Divinity.
- **Robe of Stars:** each star is a Magic Missile at level 5. It regains 1d6 at dusk, 18:00.
  Its trip to the Astral Plane is told and ends a fight for you.
- **Necklace of Prayer Beads:** each bead casts its spell with your Bonus Action, once until the
  next dawn, with your own save DC.
- **Rod of Alertness:** it casts its four spells at will. Planted for 10 minutes, it stays in the
  inventory but out of your hand, sheds light, and gives you and allies within 60 feet +1 to
  Armor Class and saving throws. It ends when you leave the place or pull it out.
- **Robe of Useful Items:** a patch that shows gear becomes that gear in your inventory; a horse
  and mastiffs join your animals, and a rowboat your vessels. The door, the pit and the window
  are told.

## Items with a will

- **Dragon Orb.** Your Magic action takes hold of it with a DC 15 Charisma save. On a success you
  control it until your attunement ends: it casts its spells for you, and can call chromatic
  dragons, which is told. On a failure you are Charmed by it while you are attuned; the
  storyteller is told and speaks for the orb.
- **Wind Fan.** Each use after the first before the next dawn adds a 20 percent chance that
  nothing happens and the fan tears for good.
- **Manual of Golems.** A caster with two level 5 spell slots or better pays the supplies from
  recorded coins and works for the printed days, which pass at once. The golem is told, and
  can't fight yet. Anybody else who reads the book takes 6d6 Psychic damage.

## Items that fly, and other worn powers

These follow [items with a lasting effect](item-activation.md#items-with-a-lasting-effect).

| Item | What it gives |
|---|---|
| Broom of Flying | a Fly Speed of 50 feet, or 30 feet with more than 200 pounds on it |
| Carpet of Flying | a Fly Speed of 30 to 80 feet by its size, and half that above its normal load |
| Cloak of the Bat | a Fly Speed of 40 feet while you hold its edges in Dim Light or Darkness, Advantage on Stealth, and the shape of a Bat once a day in which you keep your mind |
| Cloak of the Manta Ray | you breathe underwater and swim 60 feet |
| Necklace of Adaptation | you breathe anywhere, so the GM's ruling that there is no air doesn't reach you |
| Ring of X-ray Vision | 1 minute of sight through matter. Again before a Long Rest: a DC 15 Constitution save, or 1 Exhaustion level |

- A broom or a carpet is taken out before use and put away after it. Getting off takes no
  action. You say yourself when it carries more than the lighter load: **Use … with more than …
  pounds on it** on the web, `/item ITEM-ID laden` in the terminal.
- Sending the broom alone and calling it back is told.
- The bat cloak is refused only where the GM has ruled that the light is Bright.

## Magic containers

They work like any [container](adventuring-gear.md#containers), with these differences
(`magic_containers.go`).

| Container | Holds | Taking something out in a fight |
|---|---|---|
| Bag of Holding | 500 pounds within 64 cubic feet | Utilize action |
| Handy Haversack | 200 pounds in each side pouch and 500 in the middle | Bonus Action, or the Utilize action when that is spent |
| Portable Hole | about 282 cubic feet | Utilize action, once it is unfolded with a Magic action |
| Efficient Quiver | 60 Arrows, Bolts or Needles, 18 Javelins and 6 long things | drawn like a weapon at your side |

- The bag, the haversack and the quiver keep their own weight, whatever is in them.
- A Bag of Holding, a Handy Haversack or a Portable Hole put into another one destroys both
  with everything in them and takes you and everybody around you to the Astral Plane. The
  preview warns you. The Mirror of Life Trapping does the same.
- An overloaded or torn bag and creatures inside one belong to the story.
- A **Bead of Nourishment** is eaten as the food of a day.

## Ioun Stones

You toss a stone up with a Magic action and take any number of them down with one Utilize
action. Only somebody attuned to a stone can toss it up, up to three at a time. It falls when
the attunement ends.

- **Mastery** raises everything that uses your Proficiency Bonus, also the uses of species
  traits.
- **Sustenance:** a day without food or water does you no harm.
- **Absorption, Greater Absorption:** when a creature you can see casts a spell of level 4, or 8,
  or lower in a fight, Edda stops and offers your Reaction to cancel it. After 20 levels of
  spells the stone is a dull gray one.
- **Reserve** stores spells, below.

## Items that store spells

A Ring of Spell Storing holds 5 levels of spells, an Ioun Stone of Reserve 4
(`spell_storing.go`).

- **To store**, cast a spell of your own with a spell slot and choose the item: **Cast it into …**
  on the web, or `/spell ENTRY into=ITEM-ID`. The slot is spent and the spell has no other
  effect. Anybody who carries the item can do that. Storing a spell with Concentration ends the
  Concentration you have. Cantrips, Rituals, free casts and Metamagic can't be stored. A
  Reaction spell can be stored outside a fight.
- **To cast** a stored spell, be attuned to the item and wear it. The spell appears under
  **Spells from items**, and its options are chosen then. It uses the save DC, the attack bonus and
  the ability of whoever stored it.
- A bought one is empty. For a found one, the storyteller names the spells in it, and a person
  in the scene can cast one into it for you.

## For clients

- `item-use` with `entry_id` `<item ID>:laden` flies a heavily loaded broom or carpet. It is
  worth offering when `magic_item.heavy_load` is there.
- `into_item` on a `spell-cast` names the item that takes the spell. `magic_item.stores`
  has its `levels`, the `room` left and the names of its `spells`.
- `fast_hands: true` on a `spell-cast` with an `item_id` uses the item with a Thief's Bonus
  Action. The preview names the action it takes.
- A power is a spell of the item: `spell-cast` with the power's ID from the item's `spells` as
  `entry_id`. Later uses have entries such as `folding-boat:power-fold` and no `item_id`.

## Not played

- Items can't be aimed by, or used on, a companion where the table says "you".
- A creature that breaks out of the rope or the bands does it alone; nobody can help it.
- Creatures that an item conjures don't fight: the golems, the beasts of the Wand of Wonder, and
  the bats and beasts of the hat are told. See [Summoned creatures](summons.md) for the ones that do.
- Lesser Restoration doesn't end the sneezing dust's effect.
- An Ioun Stone in the air has no Armor Class or Hit Points of its own.
