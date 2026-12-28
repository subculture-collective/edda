# Item actions

Part of #2158. These confirmed actions use the [Thief's item rules](thief.md)
on real item rows: `item-use`, `item-attune` and `item-unattune`. Each takes
`entry_id` set to the item's id. `item-use` also accepts `<id>:fast-hands`. A
preview rolls and writes nothing. A confirmation commits the item row, the
effect, the clock and the history in one transaction, under the usual action
receipt (`srd_item`, `ItemReceipt`).

## Item state

Item state lives in the row's `properties`, beside `srd521_id`.

| Key | Meaning |
|---|---|
| `srd521_item` | the catalogue identity of a magic item, such as `srd-5.2.1:content/items/armor-1-2-or-3/variant/plus-1` |
| `srd521_base` | the identity of the weapon, armor or Shield a magic item is made from |
| `srd521_resistance` | the damage type of a Ring, an Armor or a Potion of Resistance |
| `srd521_attuned` | the owner is attuned to the item |
| `srd521_charges` | a wand's charges. Missing means full, so wands saved earlier load unchanged |
| `srd521_recharged` | the last 8 dawn events that recharged the item |
| `srd521_spent` | the spells the item can't cast again until the next dawn |
| `srd521_dawns_at` | the campaign second up to which the item has had its dawns. Only the server sees it |
| `srd521_cursed` | a Short Rest can't end the attunement; [Remove Curse and Greater Restoration](curses.md#cursed-magic-items) can |
| `srd521_lives` | a Nine Lives Stealer's charges. Missing means not rolled yet |
| `srd521_lit` | a Flame Tongue is burning. The database removes it when the weapon leaves the hand or changes owner |
| `srd521_ready_at` | the campaign second from which Wings of Flying can be used again. Only the server sees it |
| `srd521_used_since_rest` | the Ring of X-ray Vision has worked, or the Hat of Many Spells has given its spell, since the last rest that counts |
| `srd521_parts` | how many beads, patches or other parts of each kind are left |
| `srd521_size` | the size of a Carpet of Flying, as its d100 |
| `srd521_planes` | the planes that the other sides of a Cubic Gate lead to |
| `srd521_stored` | the [spells a ring or a stone stores](magic-item-powers.md#items-that-store-spells), with the values of whoever cast them |
| `srd521_absorbed` | the levels of spells that an Ioun Stone has canceled |
| `srd521_pending` | what a [Wand of Wonder or a Hat of Many Spells](magic-item-powers.md#wands-and-hats-of-chance) has brought up and nobody has aimed yet |
| `srd521_works_as` | the told power that an item is at work with |
| `srd521_open` | a Well of Many Worlds is unfolded |
| `srd521_fades_at` | the campaign second at which an item out of the hat vanishes |
| `srd521_control` | a Dragon Orb obeys its holder, or has them Charmed |
| `srd521_scroll` | a Spell Scroll's `{spell, level}` |
| `srd521_scroll_scribe` | a scribed scroll's saved `{spell, class, character_level, save_dc, attack_bonus}`. A found scroll has none |

The item must be the actor's own, in its campaign, with quantity above 0. The
row's `equipped` flag means worn (rings, cloaks, belts) or held (wands).

## Magic items you wear and hold

Wands of Wonder, orbs, cubes, dusts, flying carpets, bags of holding, items that store
spells and others with a power of their own are on a page of their own:
[Magic items with powers of their own](magic-item-powers.md).

| Item | Attunement | What it gives |
|---|---|---|
| Weapon, +1, +2 or +3 | no | the bonus to attack and damage rolls made with it |
| Named magic weapons | see [the table](#named-magic-weapons) | extra damage and other effects on a hit |
| Armor, +1, +2 or +3 | no | the bonus to Armor Class while worn |
| Shield, +1, +2 or +3 | no | the bonus to Armor Class beside the Shield's own +2 |
| Cloak of Protection, Ring of Protection | yes | +1 to Armor Class and saving throws |
| Bracers of Defense | yes | +2 to Armor Class with no armor and no Shield |
| Gauntlets of Ogre Power | yes | Strength 19, unless it is higher |
| Belt of Giant Strength | yes | Strength 21 to 29 by its giant, unless it is higher |
| Headband of Intellect | yes | Intelligence 19, unless it is higher |
| Amulet of Health | yes | Constitution 19, unless it is higher ([Hit Points](#constitution-and-hit-points)) |
| Belt of Dwarvenkind | yes | +2 to Constitution, up to 20, you know Dwarvish, and you have Advantage on Charisma (Persuasion) checks with dwarves and duergar when the story asks for one. Unless you are a dwarf, also Darkvision out to 60 feet, Resistance to Poison damage, and Advantage on saves to avoid or end the Poisoned condition. At each dawn a d100 roll of 50 or lower grows you a full beard, or a thicker one, if you can grow one |
| Ring of Resistance | no | Resistance to its damage type, which its gemstone shows |
| Armor of Resistance | yes | Resistance to its damage type |
| Ring of Jumping | yes | Jump on yourself, below |
| Ring of Swimming | no | a Swim Speed of 40 feet |
| Ring of Mind Shielding | yes | magic can't read your thoughts, tell whether you lie, or learn your alignment or creature type. A Magic action makes the ring imperceptible, and another ends that |
| Ring of Evasion | yes | success on a failed Dexterity save, for a Reaction and one of 3 charges ([below](#rings-that-act-by-themselves)) |
| Ring of Feather Falling | yes | no damage from a fall ([below](#rings-that-act-by-themselves)) |
| Ring of Free Action | yes | no extra cost in Difficult Terrain, and no Speed reduction, Paralyzed or Restrained condition from magic ([below](#rings-that-act-by-themselves)) |
| Ring of Regeneration | yes | 1d6 Hit Points every 10 minutes, and a lost body part regrows in the story ([below](#rings-that-act-by-themselves)) |
| Ring of Warmth | yes | 2d8 less Cold damage, and no harm from extreme cold ([below](#rings-that-act-by-themselves)) |
| Stone of Good Luck (Luckstone) | yes | +1 to ability checks and saving throws |
| Robe of Stars | yes | +1 to saving throws, [Magic Missile and the Astral Plane](magic-item-powers.md#robes-rods-and-beads) |
| Boots of Elvenkind | no | Advantage on Dexterity (Stealth) checks |
| Cloak of Elvenkind | yes | Advantage on Dexterity (Stealth) checks, and Disadvantage on Wisdom (Perception) checks to perceive you, also a creature's check to find you in a fight |
| Boots of Speed | yes | twice your Speed ([below](#items-with-a-lasting-effect)) |
| Cloak of Displacement | yes | Disadvantage on attack rolls against you ([below](#items-against-attacks-and-magic)) |
| Cloak of Arachnida | yes | Resistance to Poison damage, a Climb Speed equal to your Speed, no web can catch you, and Web [once a day](#casting-from-an-item) |
| Gloves of Missile Snaring, Arrow-Catching Shield | yes | a Reaction to a ranged attack ([below](#items-against-attacks-and-magic)) |
| Mantle of Spell Resistance | yes | Advantage on saving throws against spells |
| Scarab of Protection | yes | +1 to Armor Class, Advantage on saving throws against spells, and success on a failed save against Necromancy or an Undead ([below](#items-against-attacks-and-magic)) |
| Amulet of Proof against Detection and Location | yes | Divination spells can't target you, and scrying sensors don't perceive you |
| Gem of Seeing | yes | Truesight out to 120 feet for 10 minutes ([below](#items-with-a-lasting-effect)) |
| Boots of Striding and Springing | yes | no armor reduces your Speed, and one jump each turn ([below](#items-that-move-you)) |
| Slippers of Spider Climbing | yes | a Climb Speed equal to your Speed, also on walls and ceilings |
| Gloves of Swimming and Climbing | yes | a Climb Speed and a Swim Speed equal to your Speed, and +5 to Strength (Athletics) checks to climb or swim ([when the story asks for one](srd-5.2.1-story-turns.md#checks-the-story-asks-for)) |
| Winged Boots, Wings of Flying | yes | a Fly Speed for up to an hour ([below](#items-with-a-lasting-effect)) |
| Cloak of Invisibility, Ring of Invisibility | yes | the Invisible condition ([below](#items-with-a-lasting-effect)) |
| Bracers of Archery | yes | proficiency with the Longbow and Shortbow, and +2 to damage rolls made with them |
| Robe of Eyes | yes | Darkvision and Truesight out to 120 feet, and Advantage on Wisdom (Perception) checks that rely on sight. Light and Daylight spells can blind you ([below](#items-against-attacks-and-magic)) |
| Eyes of Minute Seeing | no | Darkvision within 1 foot, and Advantage on Intelligence (Investigation) checks to examine something that close when the story asks for one |
| Eyes of the Eagle | no | Advantage on Wisdom (Perception) checks that rely on sight |
| Gloves of Thievery | no | +5 to Dexterity (Sleight of Hand) checks |
| Goggles of Night | no | Darkvision out to 60 feet, or 60 feet farther |
| Periapt of Proof against Poison | yes | Immunity to Poison damage and the Poisoned condition, also one you already had, while you wear it |
| Periapt of Health | yes | 2d4 + 2 Hit Points [once a day](#actions), and Advantage on saves to avoid or end the Poisoned condition |
| Periapt of Wound Closure | yes | a 9 or lower on your Death Saving Throw counts as a 10, and a Hit Point Die gives back twice as much |
| Pearl of Power | yes, by a spellcaster | a spell slot of level 3 or lower [once a day](#actions) |
| Brooch of Shielding | yes | Resistance to Force damage, and Immunity to damage from Magic Missile |
| Boots of the Winterlands | yes | Resistance to Cold damage, no Difficult Terrain from ice and snow, and no harm from extreme cold |
| Ioun Stone of Agility, Fortitude, Insight, Intellect, Leadership or Strength | yes | +2 to its ability score, up to 20 |
| Ioun Stone of Awareness | yes | Advantage on Initiative rolls and Wisdom (Perception) checks |
| Ioun Stone of Protection | yes | +1 to Armor Class |
| Ioun Stone of Mastery, Sustenance, Absorption, Greater Absorption or Reserve | yes | [their own powers](magic-item-powers.md#ioun-stones) |
| Ioun Stone of Regeneration | yes | 15 Hit Points at the end of each hour ([below](#rings-that-act-by-themselves)) |
| Manuals and tomes that raise a score | no | [below](#manuals-and-tomes) |
| Sentinel Shield | no | Advantage on Initiative rolls and Wisdom (Perception) checks |
| Adamantine armor | no | a Critical Hit against you is a normal hit |
| Mithral armor | no | no Strength requirement and no Disadvantage on Stealth |
| Elven Chain | no | +1 to Armor Class, and you count as trained with it |
| Dwarven Plate | no | +2 to Armor Class. When the story pushes you along the ground, you can be moved up to 10 feet less |
| Glamoured Studded Leather | no | +1 to Armor Class, and a Bonus Action gives it another look, or its own back |
| Lantern of Revealing | no | a [lamp](#lamp-and-tinderbox-bounded-exposed-fuel-branch) with a hood. Invisible creatures in its Bright Light can be seen |
| Wand of Magic Missiles | no | [Magic Missile from charges](#wand-of-magic-missiles-2069-2070) |
| Wand of Magic Detection | no | [Detect Magic from charges](#casting-from-an-item) |
| Wand of Binding, Wand of Fear | yes | [spells from charges](#casting-from-an-item) |
| Wand of Fireballs, Lightning Bolts, Paralysis, Polymorph or Web | yes, by a spellcaster | [spells from charges](#casting-from-an-item) |
| Circlet, cape, helms, lenses, medallion, rings, rod, chime, staffs and Crystal Balls | see [the table](#casting-from-an-item) | spells |
| Wand of the War Mage, +1, +2 or +3 | yes, by a spellcaster | held: the bonus to spell attack rolls, which ignore Half Cover |
| Staff of Fire, Staff of Frost | yes, by some classes | held: Resistance to Fire or Cold damage |
| Staff of the Woodlands | yes, by a Druid | held: +2 to spell attack rolls, and +2 to attack and damage rolls made with it |

Magic armor and Shields go on and off [like the ones they are made
from](hands.md), with the same time and training. A magic weapon or a wand is
held and put away like any weapon. A ring, cloak, belt or other worn item goes
on or off outside encounters and takes no time, since the source gives none. Only an
Ioun Stone also goes up and comes down [in a fight](magic-item-powers.md#ioun-stones). You
can wear one cloak, one pair of gloves or gauntlets, one pair of bracers, one pair
of lenses or goggles, one pair of boots and one item of headwear, and have three Ioun
Stones in orbit; the source sets no limit for rings and belts. A Luckstone is put on
like a ring, though you only carry it.

An item can come from the story, a [purchase](coin-actions.md#magic-items) or
[crafting](crafting-actions.md). `ReadMagicItem`
(`internal/rules/srd521/magic_items.go`) reads all of them the same way. The
sheet applies what is worn from `stats.srd521_worn`, which a database trigger
(`migrations/00083_srd521_worn_items.sql`, `00089_srd521_lit_items.sql`) copies from the item rows. So an item
that is taken off, sold or lost stops working at once, whatever removed it.

### Constitution and Hit Points

A higher Constitution modifier adds to the Hit Point maximum for every level, as if
you had always had it. Your current Hit Points stay the same. The extra goes again
with the item, and takes any Hit Points above the new maximum with it.

`player_characters.max_hp` includes that part, and `stats.srd521_item_hp` says how
much it is. `settleItemMaximums` (`internal/engine/ability_items.go`) brings both
into step after each confirmed action, because only a confirmed action puts an item
on or off, changes an Attunement or gains a level. Previews state the change. A new
level and a feat read your own Constitution, without the items. A Wild Shape form
keeps your Hit Points, so nothing moves until the form ends.

An item that raises a score applies before one that sets it: a Belt of Dwarvenkind
adds nothing to an Amulet of Health's 19.

### Manuals and tomes

| Book | Score |
|---|---|
| Manual of Bodily Health | Constitution |
| Manual of Gainful Exercise | Strength |
| Manual of Quickness of Action | Dexterity |
| Tome of Clear Thought | Intelligence |
| Tome of Leadership and Influence | Charisma |
| Tome of Understanding | Wisdom |

Using one spends 8 hours studying it, outside a fight, and moves the campaign clock.
The source asks for 48 hours over 6 days or fewer. Edda counts your sessions from
the last 6 days, so six sessions finish it if the last ends within 6 days of the
start of the first. Your score then rises by 2, to a maximum of 30, for good. The
book loses its magic for a century, for everyone.

The sessions (`srd521_study`) and the time the magic went
(`srd521_magic_spent_at`) are saved on the item, and what you gained is in
`stats.srd521_studied`. A later feat, or Primal Champion, counts what a book gave
towards its own maximum.

### Named magic weapons

Each works only for whoever holds it, and is attuned to it where it needs that.
Until then it is an ordinary weapon of its kind. `weaponItems`
(`internal/rules/srd521/weapon_items.go`) says what each adds, and
`internal/engine/weapon_item.go` plays it.

| Weapon | Attunement | What it does |
|---|---|---|
| Vicious Weapon | no | 2d6 extra damage of the weapon's type on a hit |
| Dragon Slayer | no | +1, and 3d6 extra damage to a Dragon |
| Giant Slayer | no | +1; a Giant it hits takes 2d6 extra damage and makes a DC 15 Strength save or has the Prone condition |
| Mace of Smiting | no | +1, or +3 against a Construct; a natural 20 deals 7 extra Bludgeoning damage, or 14 to a Construct, which is destroyed at 25 Hit Points or fewer |
| Mace of Disruption | yes | 2d6 extra Radiant damage to a Fiend or an Undead; one left with 25 Hit Points or fewer makes a DC 15 Wisdom save or is destroyed, and is Frightened on a success. It sheds light while held |
| Flame Tongue | yes | 2d6 extra Fire damage while it burns, and light |
| Frost Brand | yes | 1d6 extra Cold damage, and Resistance to Fire damage while held |
| Weapon of Warning | yes | while you carry it, Advantage on Initiative rolls for you and for companions within 30 feet, and it wakes you when a fight starts |
| Scimitar of Speed | yes | +2, and one attack with it as a Bonus Action on each of your turns |
| Nine Lives Stealer | yes | +2; a creature with fewer than 100 Hit Points attacked with a natural 20 makes a DC 15 Constitution save or is slain. It has 1d8 + 1 charges and loses one for each creature slain |
| Sword of Life Stealing | yes | a natural 20 deals 15 extra Necrotic damage, and you gain as many Temporary Hit Points as the creature takes |
| Sword of Sharpness | yes | a natural 20 deals 14 extra Slashing damage |
| Sword of Wounding | yes | 2d6 extra Necrotic damage; the creature makes a DC 15 Constitution save or can't regain Hit Points for 1 hour, and saves again at the end of each of its turns |
| Defender | yes | +3 |
| Holy Avenger | yes, by a Paladin | +3, and 2d10 extra Radiant damage to a Fiend or an Undead |
| Vorpal Sword | yes | +3, and it ignores Resistance to Slashing damage; a natural 20 cuts off the creature's head, which kills it, or deals 30 extra Slashing damage |

A bonus is to the attack and damage rolls made with the weapon. A Critical Hit
doubles the extra dice and never the flat damage of a natural 20. Every part has
its own damage type, so the creature's Resistances apply to each. The extra damage
also counts on an Opportunity Attack and on Cleave's second hit.

The source leaves three things about the Vorpal Sword to the GM, and Edda settles
them. A Construct, Elemental, Ooze, Plant or Undead has no head it needs. A Huge or
Gargantuan creature is too big. A creature whose type isn't known keeps its head. No
foe Edda plays has Legendary Resistance, which would let it keep its head.

The Scimitar of Speed's extra attack is `+speed` on a weapon attack. It needs no
earlier attack and doesn't count against the Attack action. It can't be thrown, or
joined with the Light property's extra attack or Nick.

### Magic ammunition

Ammunition, +1, +2 or +3 and Ammunition of Slaying are used from the inventory like
other ammunition (`internal/rules/srd521/magic_ammunition.go`). A weapon shoots
ordinary ammunition unless you choose another stack under **Option** in its preview,
or with `shot-ITEM-ID` after the target in the terminal's `/weapon-attack`.

- The bonus adds to the attack and damage rolls, also to those of a magic weapon.
- A piece that hits is ordinary afterwards. One that misses keeps its magic, and you
  can pick it up like any other.
- Ammunition of Slaying names a creature type. A creature of that type that takes its
  damage makes a DC 17 Constitution save and takes 6d10 more Force damage, or half as
  much on a success.
- A shop sells it in tens, and the storyteller gives up to 20 at once. A bought
  Ammunition of Slaying rolls its creature type; the storyteller names the type it gives.
- It doesn't go into a Pouch, and poison can't coat it.

### Potions and oils

A potion takes a Bonus Action to drink, in or out of a fight, and is used up. An
oil takes the time its description gives, which no fight leaves. `potions`
(`internal/rules/srd521/potions.go`) says what each does, and
`internal/engine/potions.go` plays it. The
[Potion of Healing](consumable-actions.md) has its own action.

| Potion or oil | What it gives | How long |
|---|---|---|
| Potion of Climbing | a Climb Speed equal to your Speed, and Advantage on Strength (Athletics) checks to climb when the story asks for one | 1 hour |
| Potion of Diminution | Reduce | 1d4 hours |
| Potion of Growth | Enlarge | 10 minutes |
| Potion of Flying | a Fly Speed equal to your Speed. A creature ruled to be in the air when it ends falls | 1 hour |
| Potion of Gaseous Form | [Gaseous Form](spell-cohort.md#gaseous-form). You can end it as a Bonus Action | 1 hour |
| Potion of Giant Strength | Strength 21, 23, 25, 27 or 29 by its giant. It is refused if yours is already as high | 1 hour |
| Potion of Heroism | 10 Temporary Hit Points and Bless | 1 hour |
| Potion of Invisibility | the Invisible condition. An attack roll, damage dealt or a spell cast ends it | 1 hour |
| Potion of Invulnerability | Resistance to all damage | 1 minute |
| Potion of Resistance | Resistance to one damage type, rolled on a d10 unless the item names it | 1 hour |
| Potion of Speed | Haste, without the lethargy. Only in an encounter | 1 minute |
| Potion of Vitality | ends Exhaustion and the Poisoned condition. Each Hit Point Die you spend gives its maximum | 24 hours |
| Potion of Water Breathing | Water Breathing | 24 hours |
| Elixir of Health | ends Contagion and the Blinded, Deafened, Paralyzed and Poisoned conditions | at once |
| Potion of Animal Friendship | casts Animal Friendship at level 3, save DC 13 | as the spell |
| Potion of Clairvoyance | casts Clairvoyance | as the spell |
| Potion of Mind Reading | casts Detect Thoughts, save DC 13 | 10 minutes |
| Potion of Longevity | your body is 1d6 + 6 years younger, but never younger than 13. Each one after the first has a 10 percent greater chance to age you instead | for good |
| Philter of Love | the Charmed condition from the first creature you see within 10 minutes | 1 hour |
| Potion of Poison | [below](#potion-of-poison) | |
| Oil of Etherealness | casts Etherealness. Applying it takes 10 minutes | 1 hour |
| Oil of Sharpness | one nonmagical Melee weapon, or up to 20 pieces of nonmagical ammunition, that deals Slashing or Piercing damage becomes +3. Applying it takes 1 minute | for good |
| Oil of Slipperiness | Freedom of Movement. Applying it takes 10 minutes. Poured on the ground with a Magic action, it casts Grease instead | 8 hours |

None needs Concentration, so nothing that breaks Concentration ends one. The
effects are saved on the drinker as `srd521_potions`, each with the action that
drank it and its start and end on the campaign clock. Every change to that clock
removes the ones it has passed. The spell potions are read where the spell's own
effect is, so a creature under both gets the effect once. The same potion drunk
again starts its time over.

The potions and oils that cast a spell are in the
[table of items that cast](#casting-from-an-item): the spell is part of the Bonus
Action that drinks the potion. An oil that covers a creature takes one more vial for
each size above Medium. One piece of a stack is split off when you coat or use it.

The Philter of Love turns to the nearest creature you can see. When there is none, it
waits up to 10 minutes for one to come. The storyteller plays what a longer or
shorter life means for you.

The storyteller can give all of these with `give_item`, by the item's name. A Potion
of Resistance can name its damage type, such as "Potion of Fire Resistance".

#### Potion of Poison

It looks like a Potion of Healing, and the inventory says it is one. The storyteller
knows better and is told to keep the secret. Whoever drinks it takes 4d6 Poison damage
and makes a DC 13 Constitution save, or is Poisoned for 1 hour. The first drink, or
Identify, tells the truth about every vial of that stack.

Once you know what it is, you can give it to an enemy within 5 feet that is
Incapacitated in a fight. Companions never hand over a false potion.

## Actions

- **Attune and end attunement**: one Short Rest (one hour) spent focusing on the
  item. Edda can attune to the items the table above marks. The limit is three
  attuned items, or four for a Thief with Use Magic Device. A second item of a kind, an item that is
  already attuned and a cursed item's ending are refused. The hour recovers
  nothing else; spend Hit Dice through `rest-short`. Not during an encounter.
- **Signal Whistle**: the Utilize action. It is heard out to 600 feet and is not
  used up.
- **Ring of Jumping**: the Bonus Action, worn and attuned. It stores the Jump
  spell's 1-minute effect on the wearer. During that minute, you can jump
  up to 30 feet once per turn for 10 feet of movement. Removing the ring
  prevents another cast and leaves the current effect in place.
- **Flame Tongue**: the Bonus Action, held and attuned. It lights the flames, or
  puts out the ones that burn. They also go out when the weapon leaves your hand. While
  they burn, they shed Bright Light in a 40-foot radius and Dim Light for 40 feet more.
- **Periapt of Health**: the Magic action, worn and attuned, when you are hurt. It
  gives back 2d4 + 2 Hit Points and can't be used again until the next dawn.
- **Pearl of Power**: the Magic action, attuned; you only have to carry it. It gives
  back one expended spell slot, the highest of level 3 or lower, and can't be used
  again until the next dawn. A Warlock's Pact Magic slot counts at its own level, so
  from level 7 on the pearl gives a Warlock nothing.
- **Winged Boots, Wings of Flying, Cloak of Invisibility and Ring of Invisibility**:
  the Magic action, worn and attuned, starts [what they do](#items-with-a-lasting-effect).
  The same action ends it, for what the table there says.
- **Spell Scroll**: a scroll is no item action. Its spell is cast from it, as the
  [next section](#casting-from-a-spell-scroll) says. Using the scroll itself shows
  its save DC and attack bonus, and why the character can't cast it.
- **Fast Hands** (`:fast-hands`): a Thief uses the whistle, the periapt, the pearl or an
  item with a lasting effect with the Bonus Action instead. [Casting from an
  item](#casting-from-an-item) has the same choice.

In an encounter, `item-use` spends from the turn budget. The whistle, the periapt
and the pearl spend the action, and Fast Hands or the Ring of Jumping spends the
Bonus Action.

### Casting from a Spell Scroll

A spellcaster casts most of the spells Edda plays from a scroll, in or out of an
encounter. The spell must be on the character's class list; it doesn't have to
be prepared or known. A Thief with Use Magic Device reads any scroll, with
Intelligence, whether or not they have spells of their own.

- **Cost.** The spell's own casting time, and the scroll. It spends no spell slot
  and needs no Material component, not even a costly one. Verbal and Somatic
  components still apply, and so do Silence and armor without training.
- **Values.** The spell is cast at the scroll's level with the scroll's save DC
  and attack bonus. Healing and damage still add the reader's own modifier. A
  spell that lasts keeps the scroll's save DC and attack bonus for its later saves
  and attacks.
- **Reading check.** A spell above the levels the reader can normally cast needs a
  check with their spellcasting ability, DC 10 + the spell's level. If it fails,
  the action is spent and the spell vanishes from the scroll. A Thief's check is
  Intelligence (Arcana), for every scroll above level 1, and a failure
  disintegrates the scroll.
- **Encounters.** A scroll spends no slot, so it doesn't count toward the one
  spell slot a turn allows.
- **Later uses.** A caster who doesn't have the spell still gets its later uses on
  the sheet while it lasts, such as another Vampiric Touch attack or a hurled
  Produce Flame.
- **GM rulings.** A spell that needs the GM to describe the scene or a creature,
  such as Detect Thoughts, Major Image or Scrying, needs the same answer for a
  scroll. Get the ruling while holding the scroll.
- **Reaction spells.** Shield, Counterspell and Hellish Rebuke answer what waits
  in an encounter, so the reaction opens for a character who carries a scroll of
  the spell, even with no spell slot left. A failed reading spends the Reaction
  and the scroll: the hit lands, or the creature's spell takes effect. Feather
  Fall answers a declared fall.
- **True Strike.** It is still the reader's own weapon attack, so it uses their
  spellcasting ability, their Proficiency Bonus and a weapon they are proficient
  with, not the scroll's attack bonus. This is an Edda ruling: the spell's text
  replaces only the ability.
- **Named components.** A scroll replaces the spell's Material components, even
  where the spell's text names one: Warding Bond needs no ring to be cast, and
  Find Familiar burns no incense. Instant Summons is the exception: it marks its
  sapphire and later needs it, so it still needs one.
- **Light and Bless.** They have controls of their own, and a scroll uses them
  too. A Light scroll takes one of the seven colors and an object. A Bless scroll
  needs no Holy Symbol.

**Not played from a scroll:** Metamagic and Rituals. A spell that Edda doesn't play
yet can't be read either. The preview gives the reason before anything is rolled
or spent.

An `action-preview` request names the spell in `entry_id` and the scroll in
`item_id`. A Reaction spell's request has only the reaction's `kind` and the
`item_id`, and True Strike's is the weapon attack with the `item_id`. The inventory response lists each scroll's spell under `spells`, with
its options and level.

A Cleric reader's Potent Spellcasting applies to a Sacred Flame scroll. The
Improved Blessed Strikes Temporary Hit Points aren't offered.

### Casting from an item

These items cast spells while their owner holds, wears or carries them (SRD 5.2.1
pp. 205–206 and 215–251). The rules are the table `spellItems` in
`internal/rules/srd521/spell_items.go`, which a test compares with the catalogue.

| Item | Attunement | Casts | Save DC |
|---|---|---|---:|
| Wand of Magic Detection | no | Detect Magic for 1 charge | |
| Wand of Binding | yes | Hold Monster for 5 charges, Hold Person for 2 | 17 |
| Wand of Fear | yes | Command (Flee or Grovel only) for 1 charge, Fear in a 60-foot Cone for 3 | 15 |
| Wand of Fireballs | by a spellcaster | Fireball at level 3 for 1 charge, one level higher for each extra charge, up to 3 | 15 |
| Wand of Lightning Bolts | by a spellcaster | Lightning Bolt, the same way | 15 |
| Wand of Paralysis | by a spellcaster | its own ray for 1 charge, below | 15 |
| Wand of Polymorph | by a spellcaster | Polymorph for 1 charge | 15 |
| Wand of Web | by a spellcaster | Web for 1 charge | 13 |
| Rod of Resurrection | yes | Heal for 1 charge, Resurrection for 5 | |
| Rod of Alertness | yes | Detect Evil and Good, Detect Magic, Detect Poison and Disease or See Invisibility at will | |
| Staff of Charming | by a Bard, Cleric, Druid, Sorcerer, Warlock or Wizard | Charm Person, Command or Comprehend Languages for 1 charge | |
| Staff of Fire | by a Druid, Sorcerer, Warlock or Wizard | Burning Hands for 1 charge, Fireball for 3, Wall of Fire for 4 | |
| Staff of Frost | by a Druid, Sorcerer, Warlock or Wizard | Fog Cloud for 1 charge, Ice Storm or Wall of Ice for 4, Cone of Cold for 5 | |
| Staff of Healing | by a Bard, Cleric or Druid | Cure Wounds for 1 charge a level, up to 4; Lesser Restoration for 2; Mass Cure Wounds for 5 | |
| Staff of Swarming Insects | by a Bard, Cleric, Druid, Sorcerer, Warlock or Wizard | Giant Insect for 4 charges, Insect Plague for 5 | |
| Staff of the Woodlands | by a Druid | Animal Friendship or Speak with Animals for 1 charge; Barkskin, Locate Animals or Plants or Pass without Trace for 2; Speak with Plants for 3; Wall of Thorns for 6 | |
| Eyes of Charming | yes | Charm Person at level 1 for 1 charge, one level higher for each extra charge, up to 3 | 13 |
| Medallion of Thoughts | yes | Detect Thoughts for 1 charge | 13 |
| Cloak of Arachnida | yes | Web in two Cubes side by side, once until the next dawn | 13 |
| Wand of Secrets | no | its own [power](#powers-that-are-told) for 1 charge | |
| Wand of Enemy Detection | yes | its own [power](#powers-that-are-told) for 1 charge | |
| Sending Stones | no | Sending to the other stone, once until the next dawn | |
| Potions of Animal Friendship, Clairvoyance and Mind Reading, Oils of Etherealness and Slipperiness | no | [their spells](#potions-and-oils), once: they are used up | 13 |
| Ring of Animal Influence | no | Animal Friendship, Fear (Beasts only) or Speak with Animals for 1 charge | 13 |
| Chime of Opening | no | Knock, 10 times in all | |
| Cape of the Mountebank | no | [Dimension Door](spell-cohort.md#travel-spells), once until the next dawn | |
| Circlet of Blasting | no | Scorching Ray, +5 to hit, once until the next dawn | |
| Helm of Telepathy | yes | Detect Thoughts and Suggestion, each once until the next dawn | 13 for Suggestion |
| Helm of Teleportation | yes | [Teleport](spell-cohort.md#travel-spells) for 1 charge | |
| Boots of Levitation | yes | [Levitate](spell-cohort.md#telekinesis-and-levitate) at will, on yourself | |
| Ring of Telekinesis | yes | [Telekinesis](spell-cohort.md#telekinesis-and-levitate) at will | |
| Ring of Shooting Stars | yes | Dancing Lights or Light at will, Faerie Fire for 1 charge | 15 |
| Ring of Spell Storing, Ioun Stone of Reserve | yes | [the spells stored in them](magic-item-powers.md#items-that-store-spells) | the first caster's |
| Necklace of Prayer Beads | yes | the spell of each bead, once until the next dawn | |
| Robe of Stars | yes | Magic Missile at level 5 for one of its stars | |
| Cloak of the Bat | yes | Polymorph (Bat only) on yourself, once until the next dawn | |
| Cube of Force | yes | Mage Armor or Shield for 1 charge, Tiny Hut for 3, Private Sanctum or Resilient Sphere for 4, Wall of Force for 5 | 17 |
| Amulet of the Planes | yes | [Plane Shift](magic-item-powers.md#items-between-planes) after a check | |
| Cubic Gate | no | [Gate or Plane Shift](magic-item-powers.md#items-between-planes) for 1 charge | |
| Dragon Orb | yes | Cure Wounds at level 9 for 4 charges, Scrying for 3, Death Ward for 2, Daylight for 1, Detect Magic for none, once it [obeys you](magic-item-powers.md#items-with-a-will) | 18 for Scrying |
| Wind Fan | no | Gust of Wind, with a growing chance to [tear](magic-item-powers.md#items-with-a-will) | 13 |
| Wand of Wonder, Hat of Many Spells | yes, the hat by a Wizard | [what chance brings up](magic-item-powers.md#wands-and-hats-of-chance) | 15 for the wand |
| Crystal Balls | yes | Scrying at will | 17 |
| Hat of Disguise | yes | Disguise Self at will, until the hat comes off | |
| Helm of Comprehending Languages | no | Comprehend Languages at will | |
| Ring of Water Walking | no | Water Walk at will, on yourself | |
| Ring of Three Wishes | no | [Wish](spell-cohort.md#wish) for 1 charge, which can duplicate another spell | |

- **Who can use them.** Anyone, unless the table names a spellcaster or classes. The user
  needs no such spell on their class list and no spells of their own. A spellcaster
  is someone who can cast at least one spell with their own traits or features: a
  Fighter with Magic Initiate counts, one without any spell doesn't.
- **Cost.** The spell's own casting time, and what the table says. A cast spends no
  spell slot and needs no component, so Silence doesn't stop it. Armor without
  training still does. A Thief's Use Magic Device keeps the charges on a 6 on 1d6.
- **Fast Hands.** A Thief can use an item or a Spell Scroll with the Bonus Action when its
  use takes the Magic action: tick **Use Fast Hands (Bonus Action)** on the web, or add
  `fast-hands` to `/spell` in the terminal. That leaves out Reactions, spells with
  another casting time, potions and oils.
- **Values.** The spell is cast at its lowest level, or a higher one the charges pay
  for, with the item's save DC and attack bonus. Where the item states none, they
  are the user's own: Edda takes the best of their spellcasting abilities. Someone
  with no spellcasting ability adds +0 and their Proficiency Bonus. A spell that
  lasts keeps its save DC and needs Concentration as usual.
- **Charges.** A wand holds 7 and regains 1d6 + 1 at each dawn that a confirmed
  action takes the campaign clock past. The Medallion of Thoughts holds 5 and
  regains 1d4, the Ring of Animal Influence, the Helm of Teleportation and the Wand of
  Magic Detection 3 and 1d3, the Eyes of Charming 3 and all of them, the Rod of Resurrection 5 and 1. The Staff of the Woodlands holds 6
  and regains 1d6, the other staffs 10 and 1d6 + 4, or 1d8 + 2 for the Staff of
  Charming. The same dawn gives back what is used once a day. Spending the last
  charge of a wand, a staff or the rod rolls 1d20: on a 1 the item is gone, and the
  Staff of the Woodlands stays as an ordinary Quarterstaff. The chime cracks at its
  tenth use, with no roll. The Ring of Three Wishes holds 3 charges and regains none:
  after the last it is an ordinary ring.
- **Staffs in the hand.** A staff is also a Quarterstaff and an Arcane Focus.
- **Who knows the charges.** The owner once attuned, in the inventory
  (`magic_item.charges` and `max_charges`), and whoever casts Identify on it.
  Nobody is attuned to a ring or a chime that needs no attunement, so its preview
  names the cost and not what is left. Edda makes one exception: whoever holds a Wand of
  Magic Detection sees its charges.
- **Paralyzing ray.** It isn't a spell: nothing is cast, and it needs no
  Concentration. The target makes a Constitution save or is Paralyzed for 1 minute,
  and saves again at the end of each of its turns.
- **Later uses.** What a spell lets you do on later turns, and ending its
  Concentration, is on the sheet of whoever cast it from the item, also of a character
  with no spells of its own.
- **GM rulings.** A spell that needs a ruling needs the same one from an item. Get it
  while you hold or wear the item. An item that changes the size of a spell's area
  needs a ruling of its own: the Wand of Fear's Cone is twice as long as the
  spell's, so its form carries the wand in `item_id`.

An `action-preview` request names the spell in `entry_id`, the item in `item_id` and
the level in `slot_level`. The inventory response lists the spells the item can cast
now under `spells`, with their levels in `slot_levels`.

### Scribed Spell Scrolls

A found scroll uses the printed save DC and attack bonus for its spell level, and
its cantrip works at the reader's level. A scroll that a character
[scribed](crafting-actions.md#scribe-a-cleric-scroll) (#2118) uses the values
saved on it instead: the scribe's save DC, attack bonus and, for a cantrip, level.
For example, Sacred Flame scribed at level 5 with DC 14 deals 2d8 for a level 1
reader.

The saved values change nothing else: who can read the scroll, the reading check,
the casting time and the scroll being used up stay the same. Values come only from
the item row. If they don't fit the scroll, it can't be read, and Edda doesn't fall
back to the printed table.

### Copying a scroll into a spellbook

A Wizard copies the spell on a Spell Scroll into their own spellbook (SRD 5.2.1
pp. 77, 244). It costs coins, so it is one of the
[coin actions](coin-actions.md#intents): `spellbook-copy`, with the scroll's ID in
`entry_id`.

- **Which scrolls.** A Wizard spell of level 1 or higher that the book doesn't
  hold yet, of a level the Wizard has spell slots for. A spell that Edda doesn't
  play can be copied too.
- **Cost.** 2 hours and 50 GP per spell level. The spell's own level counts, even
  for a scroll that casts it at a higher one.
- **Check.** Intelligence (Arcana), DC 10 + the spell's level. On a success the
  spell is in the book, and the Wizard can prepare it after the next Long Rest.
- **Failure.** The scroll is destroyed either way. The source doesn't say what
  happens to the time and the coins on a failure, so Edda spends them too. The
  preview says so before anything is rolled.
- **Time.** The hours pass on the campaign clock. A Concentration spell that runs
  out meanwhile ends, and a dawn recharges items.

It is refused in an encounter, while the Wizard is Blinded and while the
spellbook is [somewhere else](wizard-and-sorcerer.md#spellbooks-as-items-1767-1770-to-1772).
That section also covers notes, other Wizards' books and copies of your own. The
inventory response lists what a copy takes under `spellbook_copy`.

### Powers that are told

Some powers show or say something that only the storyteller knows
(`internal/rules/srd521/told_items.go`). You use them on the sheet, which takes the
action and the charge. The storyteller then says what they find or what comes back, as
for a [spell that is told](spell-cohort.md).

| Item | Power |
|---|---|
| Wand of Secrets | points at the nearest secret door or trap within 60 feet |
| Wand of Enemy Detection | for 1 minute, or until you put it away, the direction of the nearest creature within 60 feet that is Hostile to you |
| Sending Stones | a message to whoever bears the other stone, and the answer. The pair is one row in the inventory |
| Crystal Ball of Mind Reading | Detect Thoughts, save DC 17, on creatures the Scrying's sensor sees within 30 feet of it |
| Crystal Ball of Telepathy | telepathy with creatures the sensor sees within 30 feet of it, which takes no action, and Suggestion on one of them, save DC 17, once until the next dawn |
| Crystal Ball of True Seeing | Truesight out to 120 feet from the sensor |

What works through the sensor ends with the Scrying and needs no Concentration of its
own. [Many more items](magic-item-powers.md#items-that-the-storyteller-tells) work this
way.

## Dawn

Dawn is 06:00 campaign time. Every item that a dawn changes gets its dawns with your
next confirmed action: the [wands, staffs and other items that cast](#casting-from-an-item), the periapt, the
pearl, the Winged Boots, the Cloak of Invisibility and the Belt of Dwarvenkind. That
includes the dawns the storyteller passes while you travel or wait. Each item
saves the time up to which it has had them (`srd521_dawns_at`), and an item that is new
to you starts with the action in which you first carry it. `passDawns`
(`internal/engine/missile_recharge.go`) does this. The turn's payload lists
`missile_recharges` and `beards`, and the turn's text tells you when the belt has grown
a beard, and what a Wand of Magic Detection regains. A Robe of Stars regains its stars at
dusk, 18:00, in the same way. On a plane without a dawn no
item regains anything, unless the GM rules that it has one.

## Rings that act by themselves

Each works only while it is worn by whoever is attuned to it, and not while it is
merged into a Wild Shape form.

- **Evasion** joins the [failed save window](failed-save-window.md) of a
  Dexterity save, as `ring-of-evasion`. It regains 1d3 charges each
  dawn. A Thief's Use Magic Device can keep the charge.
- **Feather Falling** resolves a declared fall from any height with no dice, no
  damage and no Prone condition. A live Feather Fall isn't used up.
- **Free Action** gives what Freedom of Movement gives except its Swim Speed and its
  escape from a nonmagical restraint for 5 feet of movement.
- **Regeneration** is paid with the next confirmed action, one 1d6 for each full 10
  minutes since the last payment, whether the action or the storyteller passed the
  time. It stops at the Hit Point maximum. Time at 0 Hit Points, or while the wearer
  can't regain any, gives nothing. The ring's row keeps the campaign second it has
  paid up to (`srd521_regenerated_at`) while it is worn, so time it is off is never
  paid. The Ioun Stone of Regeneration follows the same rules with 15 Hit Points for
  each full hour. The storyteller is told that a lost body part regrows in 1d6 + 1 days.
- **Warmth** rolls 2d8 for each instance of Cold damage and takes it before any
  Resistance halves the rest.

## Items against attacks and magic

`worn_fight.go` (`internal/rules/srd521`), `worn_magic.go` (`internal/combat`) and
`missile_reactions.go` (`internal/engine`) play them.

- **Cloak of Displacement**: every attack roll against you has Disadvantage. When you
  take damage it stops until the start of your next turn, and it doesn't work while
  your Speed is 0.
- **Gloves of Missile Snaring** (`combat-snare-missile`): when a ranged weapon or a
  thrown one hits you and you have a free hand, a Reaction lowers the damage by 1d10 +
  your Dexterity modifier. At 0 you catch the missile.
- **Arrow-Catching Shield** (`combat-catch-arrow`): another +2 to Armor Class against
  ranged attack rolls. When one hits a companion within 5 feet of you, a Reaction makes
  you the target. The same roll then counts against your Armor Class.
- **Scarab of Protection** joins the [failed save window](failed-save-window.md) as
  `scarab-of-protection`, for a save against a Necromancy spell or the harmful effect of
  an Undead. It has 12 charges and crumbles with the last.
- **Advantage against spells**, from the mantle and the scarab, counts for a
  creature's spells, your own area spells, and a save the storyteller says is against
  a spell.
- **Robe of Eyes**: Light cast on the robe, or Daylight cast within 5 feet of it, gives
  you the Blinded condition for 1 minute. You save at the end of each of your turns,
  against DC 11 for Light and 15 for Daylight. Outside a fight the saves are rolled at
  once. The preview warns you before you cast one of them yourself.

A creature with a ranged attack that has no attack on you shoots at the nearest
companion it can see.

## Items that move you

- **Boots of Striding and Springing** stop Heavy Armor from reducing the Speed of a
  character whose Strength is too low for it. They also open `combat-jump` once on
  each turn, for a jump of up to 30 feet that costs 10 feet of movement. A wearer
  under a live Jump spell still has one such jump a turn, not two.
- A **Climb or Swim Speed equal to your Speed**, as the slippers and the gloves give,
  follows the Speed: Longstrider, Large Form and an armor's penalty change them
  together.
- The slippers' walls and ceilings are told on the sheet. Edda has no heights in a
  room, so nothing checks them.

## Items with a lasting effect

`worn_powers.go` (`internal/rules/srd521` and `internal/engine`) plays them. The broom,
the carpet, the bat cloak, the ring of X-ray vision and the rod of alertness
[work the same way](magic-item-powers.md#items-that-fly-and-other-worn-powers).

| Item | What it gives | Charges | How it ends |
|---|---|---|---|
| Winged Boots | a Fly Speed of 30 feet | 4, and regains 1d4 at dawn | after 1 hour |
| Wings of Flying | a Fly Speed of 60 feet | none | after 1 hour, or with a Magic action. They can't be used again for 1d12 hours |
| Cloak of Invisibility | the Invisible condition | 3, and regains 1d3 at dawn | after 1 hour, or when you pull the hood down, which takes no action |
| Ring of Invisibility | the Invisible condition | none | with a Bonus Action |
| Boots of Speed | twice your walking Speed, and Disadvantage on Opportunity Attacks against you | 10 minutes in all until a Long Rest | with a Bonus Action. The minutes left are kept |
| Gem of Seeing | Truesight out to 120 feet | 3, and regains 1d3 at dawn | after 10 minutes |

- The effect also ends when the item comes off or loses its Attunement, and when it
  merges into a Wild Shape form. `settleWornPowers` checks this after each confirmed
  action, and the narrative says what ended. Attacks and spells don't end the
  invisibility.
- The live effect is saved with the potions (`srd521_potions`), with the item's id as
  `item`. Speeds, attack rolls and falls read it where they read the spell or the
  potion.
- In a fight, a Fly Speed above your Speed becomes your movement on the turn it
  starts, and goes again on the turn it ends. A Fly spell cast or ended in a fight does
  the same (`settleFlight`, `internal/engine/dragon_wings.go`).
- Flight and falls: once the GM has ruled how high you are, a flying item can't be
  taken off in the air. When the Wings of Flying end up there, you have a fall to
  resolve. The Winged Boots set you down unharmed when their hour is over. Neither
  item lets you hover.
- The 1d12 hours of the Wings of Flying are rolled when they start, because their end
  can come from the clock alone. The receipt doesn't tell the roll. Ending them early
  brings the wait forward.

## Limits

- What an item gives to checks of one purpose, such as climbing or dealing with
  dwarves, counts only for a check
  [the story asks for](srd-5.2.1-story-turns.md#checks-the-story-asks-for). A check
  you make from the sheet by yourself has no purpose Edda knows.
- The GM can rule a character's height only outside encounters, so a flight that ends
  in a fight makes nobody fall.
- The Ring of Evasion isn't offered on a condition's automatic failure. The Scarab of
  Protection isn't offered on a save against a declared effect.
- Nothing in a fight moves you against your will, so the Reaction of Dwarven Plate
  belongs to the story.
- The paralyzing ray reaches creatures in the active encounter only.
- Some staffs lack a property: the Staff of
  Swarming Insects' Insect Cloud, the Staff of the Woodlands'
  Tree Form, and the Staff of Charming's Reflect Enchantment and Resist
  Enchantment.
- The Helm of Telepathy's telepathy is told to the player and the storyteller. No
  action sends a message by it.
- Metamagic doesn't change a spell cast from an item.
- Some named weapons lack a property: the Frost Brand's light in freezing temperatures
  and its power over nonmagical flames; moving the Defender's bonus to your Armor
  Class; the Holy Avenger's aura; the Sword of Sharpness's Exhaustion and its damage to
  objects.
- The Prone save of a Giant Slayer and the wound of a Sword of Wounding need an
  encounter.
- A Flame Tongue keeps burning when its wielder has the Unconscious condition.
- Signal Whistle range isn't checked against a listener's position.
- Magic items that this page doesn't name have no effect yet. The
  [reconciliation](investigations/issue-278-item-reconciliation.md) lists them.
- You can drink a potion or apply an oil to yourself only. Giving one to another
  creature isn't played, except a Potion of Healing or of Poison.
- Drinking a second potion while the first still works doesn't roll on the Potion
  Miscibility table.
- A Potion of Giant Strength does nothing for a Druid's Wild Shape form.
- A failed reading takes no campaign time outside an encounter.
- A scroll bought through the GM's magic item trade names no spell, so it can't be
  read.

## Controls

On the web, choose **Put on …**, **Take off …**, **Hold …**, **Put away …**,
**Attune to …** or **End attunement …** in the action menu, then preview and
confirm. The inventory shows what each magic item gives and whether it is worn
and attuned.

In the terminal, the inventory lists the command for each item: `/don ITEM-ID`,
`/doff ITEM-ID`, `/hold ITEM-ID` and `/stow ITEM-ID` with `/confirm-equipment` or
`/cancel-equipment`, and `/attune ITEM-ID` and `/unattune ITEM-ID` with
`/confirm-attune` or `/cancel-attune`.

To use an item, open **Magic items** in the web action menu. In the terminal, use
`/item <id>` for the ring, a Flame Tongue, a potion or an oil, then `/confirm-item` or
`/cancel-item`. `/item <id> fast-hands` uses a Thief's Bonus Action, and `/item <id> laden`
flies a heavily loaded broom or carpet. An Oil of Sharpness asks which weapon to coat: choose it under
**Weapon to coat** on the web, or name it with `/item <oil id> <weapon id>`.

A caster's scroll is under **Spells from items** in the web action menu. In the
terminal, the inventory lists its command: `/spell scroll:<item UUID>` lists the
targets, and `:<option>` after the UUID names one of the spell's options. Then use
`/confirm-spell` or `/cancel-spell`.

The spells of a wand or another item are in the same place. **Spell level** sets how many
charges it spends. In the terminal, the inventory lists
`/spell item:<item UUID>:<spell>[:<option>]`, with `slot=<level>` for a higher
level, and `/gm scene <spell> item=<item UUID>` opens the questions about its area.
`into=<item UUID>` casts a spell of your own into an item that stores spells.

A Reaction spell's scroll appears in the web's reaction choice as
**Preview Shield from …**. In the terminal, use `/fight shield`,
`/fight counterspell` or `/fight rebuke` with `scroll:<item UUID>` in place of the
slot. For True Strike, choose the scroll under **Cast True Strike from** in the
web's True Strike controls, or add `+scroll:<item UUID>` to the terminal's
`/weapon-attack WEAPON-ID true-strike-normal`.

To cast Light from a scroll, name its color: `/spell scroll:<item UUID>:<color>`.
See [Light](spell-actions.md) for the active effect controls.

To copy a scroll, choose it under **Copy into your spellbook** in the web action
menu. In the terminal, use `/copy-spell <item UUID>`, then `/confirm-coins` or
`/cancel-coins`. For work with a book, choose it under **Spellbooks** and tick the
spells, or use `/copy-spell <item UUID>=SPELL,SPELL`. `/copy-spell <item UUID>=use`
makes a second spellbook the current one.

### Wand of Magic Missiles (#2069, #2070)

The held, single-item SRD fixture uses the existing item charge record.
The web character sheet and TUI (`/spell wand:<item UUID>:1`, or levels 2 and 3)
prepare an item use. Select one visible target per dart, including repeats.
The TUI also accepts one target for all darts. Use `/confirm-spell` or
`/cancel-spell`. The server spends charges and resolves the existing Magic
Missile effect together. A last-charge roll of 1 destroys the wand after
the cast. Charge counts, private rolls and recharge records stay server-side.

A confirmed action that advances campaign time across dawn recharges
surviving wands by 1d6 + 1, capped at seven. Rest alone leaves charges
unchanged. Use `/rest short` or `/rest long` followed by `/confirm-rest` or
`/cancel-rest` on a supported character. Retry an uncertain delivery with
the same confirmation. Players have no separate recharge action.

The campaign owner can PUT a ruling to
`/campaigns/{id}/missile-wand/dawn` with a fresh UUID in `id` and
`plane_has_dawn` set to false to suppress normal dawn for this source.
An optional `at` schedules one explicit GM event in future campaign
seconds from midnight on day one. A new ruling supersedes the old one.
Set `plane_has_dawn` to true and omit `at` to restore normal dawn.
Rulings never advance time. This fixture adds no learned spell or public rules admission.

## Tool Utilize checks (I07)

Outside encounters, the character sheet and terminal inventory offer the
listed tasks for an owned tool. In the terminal, use `/utilize ITEM-ID N`
with the displayed task number, then `/confirm-utilize` or `/cancel-utilize`.
The item-use entry is the inventory UUID followed by `:utilize-N`. The
server reloads the item and derives the task, ability and DC from the
SRD 5.2.1 tool tables on pages 93–94. A display name alone is insufficient.
A carried tool assigned to transport must be retrieved first.

Exact proficiency grants count once. A named gaming set or instrument
qualifies only its own variant. A family-only selection does not identify
a variant. Existing Expertise grants apply to skills only. Reliable Talent
applies to proficient Rogue tool rolls. The saved receipt reports the check
against the public printed DC. It grants no crafted item, hidden information
or automatic change to an object. The Thief object action keeps its own
trusted target and DC. Craft entries remain under #2121.


## Lamp and Tinderbox: bounded exposed-fuel branch

SRD 5.2.1 pp. 98–100: a Lamp produces Bright Light out to 15 feet
and Dim Light for 30 feet further (outer boundary 45 feet). A flask of Oil
supplies six cumulative burn hours. In the bounded adapter, the first
Tinderbox ignition explicitly consumes one carried canonical Oil flask when
the Lamp is empty; filling it is part of preparing this exposed-fuel
operation, not a separate time or action rule inferred from the source.
A subsequent ignition uses only saved remaining fuel. Ignition takes a
Bonus Action, and extinguishing takes the Utilize action. Extinguishing
does not reset the budget. The clock, not client minutes or wall time,
determines remaining fuel and expiry. A spent Lamp needs another actual
flask before it can light again. No automatic Oil damage is added.

The Lamp is one carried ordinary item, not a spell or a granted light from
catalogue metadata. Its fuel is stored against the item row. Lamp and Light
spell are source-distinct; both can illuminate the same otherwise ruled
space, but neither changes the other's duration or ownership. Loaded
transport cargo is not carried illumination.

Web character sheet: **Lamp fuel**. TUI: `/lamp LAMP-ID ignite` or
`/lamp LAMP-ID extinguish`, followed by `/confirm-lamp` or
`/cancel-lamp`. Both use the shared item-use receipt and same-ID retry.

The owned, carried Lamp path executes #1727, including a Lamp, Oil and
Tinderbox obtained from a Warlock’s confirmed starting Scholar’s Pack.
The other bounded Tinderbox sources are described below.

The same Tinderbox route supports an owned, exposed single Candle or Torch.
Both burn once for one hour without Oil. A Candle sheds Bright Light for
5 feet and Dim Light for 5 feet farther; a Torch sheds Bright Light for 20
feet and Dim Light for 20 feet farther. Either can be put out with the Utilize
action, which keeps the time it has left. A spent item cannot be reignited. A burning
Torch in hand is also [a weapon](adventuring-gear.md#light).

### Backpack capacity (#1725, SRD 5.2.1 p. 96)

[Containers](adventuring-gear.md#containers) says what each container holds and how to
pack one. The whole selected set of items replaces what was in it. A packed Backpack
can be loaded on an animal as a saddlebag: the load counts five pounds for the bag and
its contents once. Unload it before you change what is in it, and take things out
before you sell or equip them. The owner's sheet shows the contents and their exact
total; public history leaves out item IDs, names and measured volumes.

### Oil dousing a known creature or agreed object (#1728)
Replace exactly one ordinary Attack-action attack on your encounter turn with
one owned mundane Oil flask. The confirmed target must be a known positioned
foe within 20 feet with a saved Dexterity saving throw. DC is 8 plus the
thrower's current Dexterity modifier and proficiency bonus. The target rolls
the nonspell save, not an attack roll; success spends the flask but applies
no coating. Failure saves the source's one-minute coating. Actual Fire
damage before it dries receives the extra 5 Fire damage through the
creature's existing immunity/resistance and damage transaction; no extra
damage is created for a miss, zero damage, or an expired coating.
Only an ordinary attack is spent: no Bonus Action, Haste-only attack or
Pact-weapon-only extra attack. Choose the target in the Oil dousing panel,
or use `/oil-douse OIL-ID [KNOWN-TARGET-ID]`, then confirm or cancel.
The same confirmed action accepts one [thing of the scene](scene-objects.md)
that has Hit Points, within reach of the throw and with a clear path. SRD 5.2.1
p. 178 specifies that objects without ability scores fail all saves; this
source has no score, so the DC is recorded and no save die is rolled. Fire
damage from a spell then adds 5 Fire before the coating dries, with no added
roll, even if the thing itself is not flammable. A miss or a hit at the exact
60-second boundary does not add damage. Broken things are not targetable, and
a coated one takes no second coating. Oil-space dousing (#1729) is separate.

### Ground Oil (bounded encounter fixture)

A GM records one known level 5-foot square within 5 feet and its actual occupant set. Pouring an owned flask uses Utilize and consumes one flask; it does not light itself. A fresh current-square ruling and carried Tinderbox allow a separate Bonus Action ignition. Damage is fixed 5 Fire (normal damage handling) on actual entry or creature turn end, at most once per creature per actual turn. The source remains active through the igniter's end of turn two rounds later; the 12-second round-clock boundary at the start of that turn does not extinguish it early. Exposed flame extinguishes in heavy rain. A known stationary foe's own turn end is processed, and each ordinary paid PC step needs a new authoritative membership ruling. No coordinates, NPC repositioning, multi-actor geometry, or out-of-encounter occupancy are inferred. Unsupported movement and overlapping area owners fail closed.


### Tinderbox ordinary fire
A carried, source-identified Tinderbox lights actual exposed fuel as a Bonus Action. The raised Hooded Lantern consumes one owned Oil flask and emits Bright Light 30 feet plus Dim Light 30 feet farther, with the same six cumulative hours and retained unused fuel as a Lamp. Candle and Torch use their own one-hour fuel and source identities. The Bullseye Lantern uses that same fuel owner, but never contributes to the radial carried-light projection. It lights what its bearer looks at, unless the owner has confirmed who stands in its cone; then it lights those: Bright Light through 60 feet and Dim Light 60 feet farther. Targets outside the cone get no light, and spent fuel gives none.

For a separate existing known, ordinary, nonmagical, unattended flammable object within reach, the GM must explicitly adjudicate that actual ready fuel is exposed or is a prepared other fire. The owner declaration is inert and names the exact object and current scene. Confirming ignition of exposed fuel spends the actual Bonus Action; confirming the other fire advances the persisted campaign clock by one uninterrupted minute outside active combat. The actual object becomes burning; the source-specific receipt is recognized by existing fire-contact and weather owners. No generic damage or supposed illumination radius is manufactured from an object fire, and no instant campfire, fuel-less object, arbitrary hidden object, or stale ruling is admitted. Heavy rain blocks new ordinary exposed fire. This qualifies the bounded ignition output #1730, not every broader I10 light interaction or all Warlock equipment.
