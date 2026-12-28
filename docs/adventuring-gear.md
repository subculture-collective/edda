# Adventuring gear

What a character can do with ordinary gear: throw it, lay it on the ground, bind a
creature with it, put things in it, or light the way with it (SRD 5.2.1 PDF pp. 94–100;
see [attribution](srd-5.2.1-conformance.md)). [Magic items](item-activation.md) and
[weapons, armor and what a hand holds](hands.md) have pages of their own.

## Using a piece of gear

The character sheet lists every use of the gear a character has at hand
(`sheet.gear_actions`, action kind `use-gear`, entry `<item ID>:<use>`).

- **Web:** the **Gear** group in the **Character action** menu. Preview the use, choose a
  target if it asks for one, and confirm.
- **Terminal:** `/gear` lists the uses with numbers. `/gear NUMBER` prepares one, and
  `/gear NUMBER TARGET` picks a target from its list. Then `/confirm-gear` or
  `/cancel-gear`.

Gear is at hand when the character carries it and it isn't in a container or loaded on
an animal or a vehicle. Each confirmed use saves one receipt, takes the item or one of
its uses, and spends what the use costs in a fight. Outside a fight it takes only the
time that the rules give it.

| Gear | Use | In a fight | What it does |
|---|---|---|---|
| Acid, Alchemist's Fire, Holy Water | Throw, 20 feet | One attack | Dexterity save against DC 8 + Dexterity modifier + Proficiency Bonus, or 2d6 Acid, 1d4 Fire and burning, or 2d8 Radiant damage to a Fiend or an Undead |
| Net | Throw, 15 feet | One attack | The same save, or Restrained. Huge and Gargantuan creatures succeed automatically |
| Basic Poison | Coat one weapon or up to three pieces of ammunition | Bonus Action | 1d4 more Poison damage once, within 1 minute |
| Antitoxin | Drink | Bonus Action | Advantage on saves against the Poisoned condition for 1 hour |
| Perfume | Apply | Utilize | Helps some Charisma checks for 1 hour |
| Healer's Kit | Stabilize, 5 feet | Utilize | No check; ten uses |
| Rope, Chain, Manacles | Bind, 5 feet | Utilize, with a check | Rope and Chain give Restrained. Manacles give Disadvantage on attack rolls |
| Iron Spikes | Fasten Manacles, jam a door, hold a rope | Utilize; needs something blunt | Ten spikes. A fastened creature is Restrained |
| Ball Bearings, Caltrops, Hunting Trap | Lay on the ground | Utilize | See [Gear on the ground](#gear-on-the-ground) |
| Oil | Pour on the ground | Utilize | Burns once lit |
| Climber's Kit | Anchor | Utilize; undo as a Bonus Action | The character can't fall or move more than 25 feet from the anchor |
| Grappling Hook, Bell, Mirror, Ladder, Shovel, Tent, Lock and the like | What the item is for | As the item says | The check, the time or the noise is played, and the storyteller goes on from there |

Oil thrown at a creature or thing, and the Lamp's fuel, have panels of their own on the
sheet: [Item actions](item-activation.md#oil-dousing-a-known-creature-or-agreed-object-1728).

### Creatures that are held

Rope, Chain and Manacles go on a creature that can't stop it: one that is Grappled,
Incapacitated or Restrained. The preview lists who that is. A creature that gear holds
spends its action on the printed check to get out as long as it has a chance: to slip
out, to burst what holds it, or to cut a Net open when that is likelier. Each failed
check in a Hunting Trap costs it 1 Piercing damage. A creature in Manacles that aren't
fastened keeps fighting.

A character that a creature's gear holds gets the same checks. The character's own
knots and Manacles come off without one.

### Gear on the ground

Ball Bearings cover a 10-foot square, and Caltrops, a Hunting Trap and poured Oil a
5-foot square next to the character. A creature that enters makes the printed Dexterity
save, the first time on each turn:

- Ball Bearings: DC 10, or Prone.
- Caltrops: DC 15, or 1 Piercing damage and a Speed of 0 until its next turn starts.
- Hunting Trap: DC 13, or 1d4 Piercing damage, a Speed of 0, and held by the chain.
- Lit Oil: 5 Fire damage, once a turn, for entering or ending a turn there. It burns
  until the end of the turn two rounds after it was lit.

Edda keeps everyone in a fight on one line from the player, so creatures that close in
come through the gear. The player and companions step around it unless something moves
them by force. Gear laid before a fight still lies there when the fight starts.

Take Ball Bearings, Caltrops or an unsprung trap back from the same menu. Gathering
takes 10 minutes for Ball Bearings and Caltrops. Gear left behind is recorded with its
place, and the storyteller is told about it.

### Burning

A creature hit by Alchemist's Fire takes 1d4 Fire damage at the start of each of its
turns. It puts the fire out with an action when the next burn could drop it to 0 Hit
Points. Nothing burns under water.

## Light

| Light | Bright, then Dim | Lasts | In a fight |
|---|---|---|---|
| Candle | 5 feet, 5 more | 1 hour | Bonus Action to light |
| Torch | 20 feet, 20 more | 1 hour | Bonus Action to light |
| Lamp | 15 feet, 30 more | 6 hours a flask of Oil | Bonus Action to light |
| Hooded Lantern | 30 feet, 30 more | 6 hours a flask of Oil | Bonus Action to light, lower or raise the hood |
| Bullseye Lantern | 60-foot Cone, 60 more | 6 hours a flask of Oil | Bonus Action to light |

Lighting one needs a Tinderbox. Putting one out takes the Utilize action and keeps the
time that is left. Only one candle or torch of a stack is lit at a time.

A burning Torch in hand is a Simple Melee weapon that deals 1 Fire damage on a hit; it
adds no ability modifier. A Bullseye Lantern lights what its bearer looks at, unless the
GM has ruled who stands in its cone. A lowered hood leaves Dim Light for 5 feet.

- **Web:** the **Lamp fuel** panel on the character sheet.
- **Terminal:** `/lamp ITEM-ID ignite`, `extinguish`, `lower` or `raise`, then
  `/confirm-lamp` or `/cancel-lamp`.

## Containers

| Container | Holds |
|---|---|
| Backpack, Sack | 30 lb. within 1 cubic foot |
| Pouch | 6 lb. within 1/5 cubic foot |
| Basket | 40 lb. within 2 cubic feet |
| Bucket | 1/2 cubic foot |
| Barrel | 4 cubic feet |
| Chest | 12 cubic feet |
| Map or Scroll Case | 10 sheets of paper or 5 of parchment |

A Bag of Holding, Handy Haversack, Portable Hole and Efficient Quiver are containers too,
with [rules of their own](magic-item-powers.md#magic-containers).

- **Web:** **Container contents** on the character sheet. Choose the container, select
  everything that should be in it, preview and confirm. Select nothing to empty it.
- **Terminal:** `/backpack CONTAINER-ID [ITEM-ID …]`, then `/confirm-load` or
  `/cancel-load`.

The SRD gives most gear a weight but no size. Edda counts 1 cubic foot for each 30 lb.,
as a full Backpack does, unless the GM has measured the item (**Measure Backpack item
volume**, or `/gm backpack-volume ITEM-ID MILLICUFT`). Gear with a dash for its weight
weighs nothing. Ladders, poles and Heavy or Reach weapons fit in no container. An empty
container can go into another one; a full one can't. A magic weapon or armor weighs what
the ordinary one does, and a magic item without a printed weight counts as weightless.
Something the story gave that isn't in the SRD's lists has no known weight and can't be
packed.

Things in a container have to come out before they are used, worn, held or sold. In a
fight you can take out one thing at a time, with a Utilize action, and put nothing in. A
packed container can be loaded on an animal; it then counts its own weight and its
contents'.

### Water

Barrels, Bottles, Buckets, Flasks, Jugs, Iron Pots, Vials and Waterskins can be filled
with water and emptied from the Gear menu. The player says that there is water to fill
it from. The sheet remembers what each vessel holds, but not its weight. What a character
drinks in a day is still
[recorded on its own](gm-rulings.md#record-completed-water-intake-with-a-waterskin).

## Writing

Writing on Paper or Parchment takes a sheet for each 250 words and ink from a bottle. A
bottle lasts for about 500 pages and is then used up.

## Spellcasting Focus and Component Pouch

A spell with a Material component that has no price and isn't used up needs one of
these at hand:

- the class's Spellcasting Focus. Clerics and Paladins carry a Holy Symbol, Bards a
  Musical Instrument, Rangers a Druidic Focus and Sorcerers an Arcane Focus. Druids,
  Warlocks and Wizards [hold theirs](hands.md). A focus serves only the spells of its
  class;
- a Component Pouch, which serves every spell, including those from feats.

The preview names the one it uses, or says what is missing. This applies to characters
whose starting equipment Edda handed out. For older records a focus counts as always
there.

## Limits

- Laid gear, ropes and nets are placed on the fight's one line, not on a map.
- A creature that a Climber's Kit anchors is always the player's own character.
- How far a Bell or a Signal Whistle is heard is told to the storyteller, who decides
  who hears it.
- Rope, String, Ladder, Pole and the like do what their use says. What that changes in
  the scene is the storyteller's to tell.
