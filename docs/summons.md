# Summoned creatures

A summoned creature is a creature a spell made. It is bound to its caster and
to the cast that made it, fights on the caster's side, and keeps the stat block
the spell names. Animate Dead, Animate Objects, Create Undead, Find Familiar, Find Steed,
Finger of Death, Giant Insect, Phantom Steed and Summon Dragon make them. SRD 5.2.1 PDF pp. 108-109, 121-122, 130, 131, 152, 166, 287-288, 300, 309, 316, 325-326, 341, 343-344 and
345-364, adapted; see the
[source pin and attribution](srd-5.2.1-conformance.md).

## Data model

- The creature is an ordinary NPC row. Its `srd521_summon` property
  (`srd521.Summon`, profile `summon-v1`) names the kind (`skeleton`, `zombie`,
  `ghoul` and so on), the pinned record revision, the source spell, the caster, the
  cast and `controlled_until`, the campaign second the caster's control ends.
  It is read strictly: an unknown field, another source or a stale revision
  fails closed.
- Its `srd521_target` ruling has profile `summon-v1`, `side: "ally"`, the
  caster as `actor_id`, and a distance, line of sight and cover. The GM may add
  `within_5_feet` as for any ally. A creature that Create Undead made also has a
  `foe` block, because its statistics are those of the [foe roster](foe-roster.md).
- Outside an encounter only the row exists. A creature whose control has ended
  is neither an ally nor a target.
- The character sheet lists raised undead that obey the character
  (`undead:animate-dead` and `undead:create-undead`), with the time left. Animated objects
  are listed the same way (`undead:animate-objects`). Finger of Death's Zombies obey for
  good, so they have no time left to list.
- **When control ends** the creature stays. It loses its bond the next time the
  storyteller starts a fight or moves the character away, and can then be a foe. The
  storyteller is told which undead still obey the character and which don't.

## Encounters

- Starting an encounter brings in every summoned creature at the scene that the
  player still controls, whatever the foes' `encounter_group`. It rolls its own
  initiative with its stat block's modifier.
- It uses the ally route of [multi-creature encounters](multi-creature-encounters.md):
  never a target or the focus. It goes to the nearest foe and attacks it
  with its own melee attack: the Skeleton's Shortsword, the
  Zombie's Slam, an [invested familiar's](#investment-of-the-chain-master-1546-1548-1550)
  attack, the attacks of an undead that [Create Undead](#create-undead-1586-1589) made, or
  the Slam of an [animated object](#animate-objects-1243-1246).
- With no command it takes the Dodge action. Attacks against a Dodging ally
  have Disadvantage while it is not Incapacitated, its Speed is not 0 and its
  conditions let it see the attacker. Edda keeps no sight ruling between two
  NPCs, so only conditions such as Blinded or Invisible take the benefit away.
- Damage applies its stat block, whoever deals it and with whatever: the Skeleton's
  Bludgeoning Vulnerability and Poison Immunity, the Zombie's Poison Immunity. Its stat
  block's condition immunities count too. A creature's blow also meets the Zombie's Undead
  Fortitude; a spell's damage doesn't. The attack receipt records each (`defense`,
  `undead_fortitude`).
- A creature that joins a running fight, or leaves it, moves the others in the turn order.
  What waits for a later creature's turn moves with that creature.
- At 0 Hit Points it dies like any NPC and takes no more turns. A fallen ally
  does not end the encounter.

## Animate Dead (#1820-#1823)

- Cohort spell `animate-dead`: level 3, Cleric and Wizard lists, 1 minute,
  10 feet, V, S, M. A Wizard casts it from its book; a Cleric cohort fixture
  from its prepared list.
- **Creation.** Targets are dead NPCs with a `remains-v1` ruling within 10 feet,
  and a trusted `srd521_animate_remains` ruling
  (`{"profile":"animate-remains-v1","remains":"bones"|"corpse","creature_type":"humanoid","size":"medium"|"small"}`).
  Remains under a live Gentle Repose are not offered. Bones become a Skeleton
  (13 HP), a corpse a Zombie (15 HP). The row becomes alive with that HP, its
  name gains the creature's name, and the dead creature's own rulings (remains,
  death record, resistances, saves, spell target) are removed.
- **Upcast.** One creature, plus two for each slot level above 3.
- **Control renewal.** The `reassert` choice targets the caster's own Animate
  Dead creatures within 10 feet whose control has not ended: up to four, plus
  two for each slot level above 3. Each gets another 24 hours from the end of
  the cast.
- **Command.** `combat-command-undead` with entry `attack` or `dodge` is a Bonus
  Action on the player's turn. It gives the same command to every one of the
  player's Animate Dead creatures in the encounter ruled within 60 feet. The
  command lasts until the encounter ends. General commands outside an
  encounter, such as guarding a corridor, are not modelled.

## Create Undead (#1586-#1589)

- Cohort spell `create-undead`: level 6, for the Cleric, the Warlock and the Wizard.
  1 minute, 10 feet, V, S, M: one black onyx stone worth 150+ GP for each corpse. The
  stones aren't used up. A scroll needs none.
- **Night.** It can be cast only from 18:00 to 06:00 on the campaign clock.
- **Creation.** Its targets are corpses of Medium or Small Humanoids within 10 feet, with
  the same questions about the remains as Animate Dead. Bones, dust and remains under a
  live Gentle Repose are not offered. Each corpse becomes a creature with the Hit Points
  and stat block of the foe roster.

  | Slot | Ghouls | Ghasts (`raise-ghasts`) | Wights (`raise-wights`) | Mummies (`raise-mummies`) |
  |---|---|---|---|---|
  | 6 | 3 | – | – | – |
  | 7 | 4 | – | – | – |
  | 8 | 5 | 2 | 2 | – |
  | 9 | 6 | 3 | 3 | 2 |

- **Control renewal.** `reassert` targets the caster's own Create Undead creatures within
  10 feet: up to three of any kind, or as many Ghouls as the slot raises. Each gets
  another 24 hours from the end of the casting. A creature whose control ends during that
  minute can still be chosen, because control counts from when the casting begins. The
  same goes for Animate Dead.
- **Command.** `combat-command-undead` with entry `create-undead:attack` or
  `create-undead:dodge` is a Bonus Action for every Create Undead creature within 120
  feet. Animate Dead's creatures take a command of their own.
- **What they do in a fight:**
  - A Ghoul or a Ghast makes one Claw attack, which paralyzes a foe that fails its save.
    It bites a foe that is Paralyzed or Undead: a Ghoul twice, a Ghast once.
  - A Wight makes a Necrotic Sword attack and uses Life Drain. A Humanoid that it drains to
    death rises 24 hours later as a [Zombie](wight.md#the-zombies-of-a-wight-1706) that
    obeys the Wight, and so its master. The Zombie obeys the command of this spell.
  - A Mummy uses two Rotting Fists and its Dreadful Glare on a foe beside it. A foe that a
    Fist kills turns to dust, and one that lives has its
    [curse](curses.md#what-rotting-fists-curse-does-1709).
  - A Ghast's [Stench](ghast-stench.md) reaches everyone who starts a turn beside it, its
    own master included.

Limits: an ally makes no ranged attack. A general command, such as guarding a
corridor, isn't modelled.

Tests: `create_undead_test.go` in `internal/rules/srd521`, `mummy_test.go` in
`internal/combat` and `create_undead_integration_test.go`.

## Finger of Death (#1323)

- A Humanoid that Finger of Death kills rises as a Zombie with 15 Hit Points. In the
  caster's own fight it rises at the start of the caster's next turn, where the body lies.
  Otherwise, and when the fight is over, it rises at once.
- **Control** never ends, so nothing renews it. The body is spent: nobody can raise it or
  bring it back to life with a spell that needs a body.
- **Orders.** `combat-command-undead` with entry `finger-of-death:attack` or
  `finger-of-death:dodge` is a spoken order to every such Zombie within 60 feet. It costs no
  action.
- A Finger of Death in a Glyph of Warding does the same for the glyph's caster.

Limits: a player character that the spell kills doesn't rise. The SRD names no distance for
an order: 60 feet is Edda's choice, and so is that the Zombie acts right after the caster.
Without an order it takes the Dodge action, like other summoned creatures.

Code: `finger_zombie.go` in `internal/rules/srd521` and `internal/engine`. Tests:
`finger_zombie_test.go` and `finger_zombie_integration_test.go`.

## Animate Objects (#1243-#1246)

- Cohort spell `animate-objects`: level 5, for the Bard, the Sorcerer and the Wizard. An
  action, 120 feet, V, S, Concentration up to 1 minute.
- **The objects.** The player names them on the spell's scene form, and the storyteller or
  the GM says what each one is: its size and distance, or that it is Gargantuan, magical,
  worn or carried, fixed to a surface, or out of reach. One that the spell can't animate
  refuses the cast before the slot is spent. An answer serves one casting. In a fight it
  also lapses when anybody moves.
- **How many.** As many as the spellcasting ability modifier. A Large object counts as two
  and a Huge one as three.
- **Stat block.** AC 15, Speed 30 feet, immune to Poison and Psychic damage and to Charmed,
  Exhaustion, Frightened, Paralyzed and Poisoned. Slam uses the caster's spell attack
  modifier and deals Force damage:

  | Size | Hit Points | Slam | Each slot level above 5 |
  |---|---|---|---|
  | Medium or smaller | 10 | 1d4 + 3 | 1d4 |
  | Large | 20 | 2d6 + 3 + spellcasting ability modifier | 1d6 |
  | Huge | 40 | 2d12 + 3 + spellcasting ability modifier | 1d12 |

- **Turns.** The objects share the caster's Initiative count and act right after the
  caster, whether the spell was cast before the fight or in it. They roll no Initiative.
- **Command.** `combat-command-undead` with entry `animate-objects:attack` or
  `animate-objects:dodge` is a Bonus Action for every object within 500 feet. All of them
  get the same command. With no command they take the Dodge action.
- **How it ends.** An object at 0 Hit Points is an ordinary object again, and Edda says how
  much damage was left, because that damage carries over to it. All of them turn back when
  the Concentration or the minute ends. In a fight such an object keeps its place in the
  turn order at 0 Hit Points and does nothing. Its NPC row stays without a location, marked
  `srd521_reverted_object`, and no list of creatures shows it.

Limits: Edda doesn't track the object itself, so the storyteller says what the carried-over
damage does to it. The objects go only where a fight takes them: other commands, such as
carrying something, belong to the story.

Tests: `animate_objects_test.go` in `internal/rules/srd521` and `internal/engine`,
`join_test.go` in `internal/combat` and `animate_objects_integration_test.go`.

## Giant Insect

- Cohort spell `giant-insect`: level 4, for the Druid (#2349 F08). An action, 60 feet, V, S,
  Concentration up to 10 minutes. The choice is `centipede`, `spider` or `wasp`. The
  [Staff of Swarming Insects](item-activation.md) casts it too.
- **The space.** The storyteller or the GM says where the Large insect appears. In a fight it joins
  right after the caster.
- **Stat block** (SRD 5.2.1 PDF p. 136). AC 11 + the spell's level. 30 Hit Points, and 10 more for
  each level above 4. Speed and Climb Speed 40 feet, and a wasp also has a Fly Speed of 40 feet.
- **Orders.** `combat-command-undead` with entry `giant-insect:attack` or `giant-insect:dodge` is a
  spoken order within 60 feet. It costs no action. Without an order the insect takes the Dodge
  action.
- **Attacks.** Half as many as the spell's level, rounded down, with the caster's spell attack
  modifier. Poison Jab reaches 10 feet: 1d6 + 3 + the spell's level Piercing damage and 1d4 Poison
  damage. A spider stays where it is while it sees a foe within 60 feet, and fires Web Bolts at one
  out of its reach: 1d10 + 3 + the spell's level Bludgeoning damage, and the target's Speed is 0
  until the start of the spider's next turn. A web brings down a creature that flies.
- **Venomous Spew.** A centipede uses its Bonus Action after its attacks on the foe it struck, or on
  the nearest one within 10 feet. A foe that fails a Constitution save against the caster's spell
  save DC is Poisoned until the start of the centipede's next turn.
- **How it ends.** The insect disappears at 0 Hit Points, and when the Concentration or the time
  ends. In a fight it keeps its place in the turn order at 0 Hit Points and does nothing. What it did
  to a foe still ends when its next turn would have started.

Limits: the SRD names no distance for an order, so 60 feet is Edda's choice. When its target drops,
the insect makes no more attacks on that turn. Spider Climb has no effect of its own, because Edda
keeps no map.

Code: `giant_insect.go` in `internal/rules/srd521`, `internal/game` and `internal/engine`, and
`closing.go` in `internal/combat`. Tests: `conjured_spirits_test.go` in `internal/rules/srd521`,
`giant_insect_test.go` in `internal/combat` and `giant_insect_integration_test.go`.

## Summon Dragon (#1437-#1443)

- Cohort spell `summon-dragon`: level 5, for the Wizard and the Draconic Sorcerer. An action, 60
  feet, V, S, M, Concentration up to 1 hour. [How to cast it](operations/summon-dragon.md) has the
  choices, the object it needs and what Dragon Companion changes.
- **The space.** As for a giant insect. A Sorcerer with Distant Spell may name one up to 120 feet
  away. In a fight the spirit joins right after the caster.
- **Stat block** (SRD 5.2.1 PDF p. 166). AC 14 + the spell's level. 50 Hit Points, and 10 more for
  each level above 5. Speed 30 feet, Fly Speed 60 feet, Swim Speed 30 feet. Its Proficiency Bonus
  is the caster's. It resists Acid, Cold, Fire, Lightning and Poison damage and is immune to
  Charmed, Frightened and Poisoned. Blindsight 30 feet, Darkvision 60 feet.
- **Orders.** `combat-command-undead` with entry `summon-dragon:attack` or `summon-dragon:dodge`,
  under the same rules as for a giant insect.
- **Attacks.** Half as many Rends as the spell's level, rounded down, with the caster's spell
  attack modifier: reach 10 feet, 1d6 + 4 + the spell's level Piercing damage.
- **Breath Weapon.** On the same turn, after its Rends, it breathes a 30-foot Cone. Each foe in it
  makes a Dexterity save against the caster's spell save DC: 2d6 damage of the chosen type, half
  on a success. The damage is rolled once. A breath is no spell, so Magic Resistance doesn't help.
  With no foe in reach of a Rend the spirit flies to within 30 feet and only breathes, and when
  that is too far it takes the Dash action.
- **The caster's Resistance** lasts until the spell ends, also when the spirit is gone.
- **How it ends.** The spirit disappears at 0 Hit Points, when the Concentration ends and when the
  time is over.

Limits: Edda keeps no map, so a Cone covers one side of the spirit on the line from the player: the
side with more foes, or else the one away from the player. The spirit always aims past the player
and everyone who fights beside them. A spirit that Dragon Companion calls for a minute can't be
sent away early.

Code: `summon_dragon.go` in `internal/rules/srd521`, `internal/game` and `internal/engine`, and
`closing.go` in `internal/combat`. Tests: `summon_dragon_test.go` in `internal/rules/srd521` and
`internal/combat`, `summon_dragon_integration_test.go` and `dragon_companion_integration_test.go`.

## True Polymorph (#1641)

- An object that [True Polymorph](spell-cohort.md#true-polymorph) turns into a creature gets an
  NPC row with the marker of the spell and a summon record. Its stat block is any creature of
  Challenge Rating 9 or lower that is no larger than the object.
- **Turns.** It joins a fight right after its caster. Without an order it takes the Dodge action.
- **Orders.** `combat-command-undead` with entry `true-polymorph:attack` or
  `true-polymorph:dodge` is a spoken order within 60 feet. It costs no action.
- **Control** ends after an hour. The creature then loses its summon record and is an ordinary
  creature of the scene, which Dispel Magic still turns back into the object. How it feels about
  the caster is the storyteller's to say.
- **How it ends.** At 0 Hit Points, and when the spell ends, it is the object again. Its row stays
  without a location, marked `srd521_reverted_object`.

Limits: the SRD names no distance for an order, so 60 feet is Edda's choice. The creature makes the
attacks that an ally of its stat block can make, which leaves out ranged attacks.

Tests: `true_polymorph_test.go` in `internal/rules/srd521` and
`true_polymorph_integration_test.go`.

## Planar Ally, Planar Binding and Simulacrum

- A creature that [Planar Ally](spell-cohort.md#planar-ally),
  [Planar Binding or Simulacrum](spell-cohort.md#planar-binding-and-simulacrum)
  puts in a caster's service has a summon record with that spell as its `source` and the casting
  as its `cast_id`. `controlled_until` is the end of a binding or of an ally's service, and 0 for a
  simulacrum. `max_hp` is a simulacrum's Hit Point maximum. An ally gets the record when it agrees
  to a service.
- **Turns.** An ally and a bound creature roll their own Initiative. A simulacrum acts right after
  its caster. Without an order all three take the Dodge action.
- **Orders.** `combat-command-undead` with the spell and `attack` or `dodge`, such as
  `planar-ally:attack`, is a spoken order within 60 feet. It costs no action.
- **`stays`** in the record keeps a servant where it is when its caster goes elsewhere. Every other
  summoned creature goes along, whether the storyteller moves the caster or the player travels from
  the character sheet.
- **How it ends.** A simulacrum melts at 0 Hit Points. Its row stays without a location, marked
  `srd521_reverted_object`. A bound creature loses its summon record and is an ordinary creature of
  the scene. An ally goes home: it loses its record and its location, and lives on.

Limits: the SRD names no distance for an order, so 60 feet is Edda's choice. A servant makes the
attacks that an ally of its stat block can make, which leaves out ranged attacks.

Tests: `service_spells_test.go` and `conjured_spirits_test.go` in `internal/rules/srd521`,
`service_spells_integration_test.go` and `planar_ally_integration_test.go`.

### A creature named with Gate (#1344)

[Gate](spell-cohort.md#travel-spells) can bring a creature that the caster names. It isn't
a summoned creature: it obeys nobody, stays when the spell ends and has no
`srd521_summon` property. A new one becomes an NPC with the stat block that the
storyteller chose, and stands in the scene like any other. When it turns on the party, the
story [brings a fight](srd-5.2.1-story-turns.md#fights-the-story-brings).

## Small creatures (#1648-#1673, #1675-#1677)

`internal/rules/srd521/small_creatures.go` pins 28 stat blocks: the 24
Challenge Rating 0 Beasts of Find Familiar (Baboon, Badger, Bat, Cat, Crab,
Deer, Eagle, Frog, Giant Fire Beetle, Goat, Hawk, Hyena, Jackal, Lizard,
Octopus, Owl, Piranha, Rat, Raven, Scorpion, Seahorse, Spider, Vulture and
Weasel), the Imp, the Pseudodragon, the Venomous Snake and the Sphinx of
Wonder. A table holds each block's printed
values; the record loads only when it matches them and every mechanic key it
requires is either run or listed as deferred. The Octopus releases its
[Ink Cloud](underwater-combat.md#ink-cloud) in a fight underwater, as a foe, a
companion or a familiar. The Imp's Invisibility and Shape-Shift and the Pseudodragon's Sting run
only for a [roster foe](familiar-creature-actions.md).

- `ResolveCreatureAttack` rolls one attack at an actual Armor Class. It reads
  only facts the caller states: an ally ruled within 5 feet for Pack Tactics,
  the target's Hit Points for the Piranha, how far the Goat charged. A Scorpion,
  Spider or Imp hit also returns its separate poison damage, and a Sphinx of
  Wonder's Rend its separate Radiant damage.
- `Creature` methods answer the traits: Damage (Resistance halves, rounded
  down; Immunity), `Perceives`, `JumpFeet`, `ProvokesOpportunityAttack`,
  `BreathesAir`, `SqueezesThrough`, `LightAt`, `Mimic` and `BubbleDash`.
- As familiars, the Find Familiar forms use the record's initiative, Speed and
  damage defenses in an encounter. Every block here can also fight as a
  [foe](foe-roster.md) with the attacks it has.

## Find Familiar (#1711-#1716)

- Cohort spell `find-familiar`: level 1, Wizard list, 1 hour or as a Ritual
  (1 hour 10 minutes, no slot), 10 feet, V, S, M (burning incense worth 10+ GP,
  consumed). A Wizard casts it from its book, prepared or as a Ritual.
- **Form.** The choice is a pinned Beast form (`bat`), optionally with a creature
  type that replaces Beast (`bat.fey`; Celestial, Fey or Fiend), and a `ritual-`
  prefix for the Ritual. Another creature, such as a Snake, has no pinned owner
  and is not offered.
- **Where it appears.** A trusted `srd521_familiar_space` ruling in the
  caster's stats
  (`{"profile":"familiar-space-v1","location_id":...,"distance_feet":N,"line_of_sight":true,"unoccupied":true}`)
  for the caster's scene. It is a standing ruling like the other scene
  rulings, so the GM updates it when the space is taken. The cast needs it
  within 10 feet; Reappear within 30.
- **One familiar.** The first cast adds an NPC row (recorded as met, so it joins
  encounters) with its bond and an ally ruling. A cast while the caster has a
  familiar in any state (present, dismissed or at 0 Hit Points) changes that
  row: the new form's printed Hit Points, no old form or type.
- **Encounters.** It rolls its own initiative and takes the Dodge action on its
  turn. Without Investment of the Chain Master it can't attack: no command
  reaches it, and `ResolveSummonAttack` refuses it. Damage to it uses its stat
  block.
- **0 Hit Points.** It dies like any NPC and stays dead until the spell is cast
  again; Reappear does not bring it back.
- **Follow-up choices** cast nothing: `familiar-senses` (Bonus Action) shares
  its special senses until the start of the caster's next turn and says
  whether its ruled distance is within 100 feet for telepathy, and nothing of
  what it sees; `familiar-dismiss` (Magic action) sends it to a pocket
  dimension (the row has no location) and `familiar-reappear` (Magic action)
  brings it back; `familiar-dismiss-forever` removes the bond. Anything it
  wore or carried is not tracked: Edda keeps no inventory for an NPC.
- **Touch delivery** (#1714). In a fight the familiar delivers a touch spell to a creature
  beside it with its Reaction: see
  [Help in a fight](help-in-fights.md#a-familiars-help).

### Wild Companion (#650)

A [Druid](druid-features.md#wild-companion-650) casts Find Familiar with no
Material component for a spell slot or a Wild Shape use. The familiar is Fey,
is marked `wild_companion`, and disappears when the Druid completes a Long
Rest.

## Find Steed (#918-#921) and Faithful Steed (#869)

- Cohort spell `find-steed`: level 2, an action, 30 feet, V and S, instantaneous.
  The choice is the steed's creature type (`celestial`, `fey` or `fiend`).
- **Where it appears.** A trusted `srd521_steed_scene` ruling in the caster's
  stats, for the caster's scene. `space` is the unoccupied space the caster can
  see, within 30 feet:
  `{"profile":"steed-scene-v1","location_id":...,"space":{"distance_feet":N,"line_of_sight":true,"unoccupied":true}}`.
- **Stat block** at the slot spent: AC 10 plus the level, Hit Points 5 plus 10
  per level, Speed 60 feet and Fly 60 feet from a level 4 slot. Otherworldly
  Slam uses the caster's spell attack bonus, reaches 5 feet and deals 1d8 plus
  the slot level: Radiant (Celestial), Psychic (Fey) or Necrotic (Fiend).
  In a fight it uses the faster of its Speeds when it moves by itself.
- **One steed.** A cast while you have one moves it to the new space at full Hit
  Points. A `new-` choice (`new-fiend`) replaces it with a different steed.
- **Encounters.** It shares your initiative, takes its turn right after yours
  and goes to the nearest foe and attacks it. While you are Incapacitated it
  picks a foe that is beside you. You can ride it with the
  [mount choices](riding-horse.md), as a controlled or an independent mount.
- **Life Bond.** Hit Points a spell of level 1 or higher restores to you also
  go to the steed while it is within 5 feet.
- **It disappears** at 0 Hit Points or when you die. Anything it wore or carried
  is not tracked: Edda keeps no inventory for an NPC.
- **Bonus Action** (`steed-bonus`), once until your Long Rest, chosen by the
  steed's type. It costs you no action or slot, and only on your turn. Using it
  and then recasting does not give it back.
  - Fiend, **Fell Glare**: in an encounter, a creature the steed sees within 60
    feet makes a Wisdom save against your DC or is Frightened until the end of
    your next turn. The scene ruling's `creatures` lists what it sees
    (`{"target_id":...,"distance_feet":N,"line_of_sight":true}`), and the
    creature needs its save ruled, as for other saves.
  - Fey, **Fey Step**: the steed, and you if you ride it, teleport to the
    ruling's `step`
    (`{"distance_feet":N,"caster_feet":N,"unoccupied":true}`), at most 60 feet.
  - Celestial, **Healing Touch**: you or a creature within 5 feet of the steed
    regains 2d8 plus the slot level Hit Points.
- **Faithful Steed.** From Paladin level 5, Find Steed is always prepared and
  does not count against prepared spells. A `faithful-` choice casts it at level
  2 with no slot, once per Long Rest; the casting time and components still
  apply.
- Not modelled: the steed's own ability checks and proficiency-based saves
  beyond its printed modifiers, and its telepathy (it is only in the stat data).

## Phantom Steed (#1931)

A level 3 [story spell](spell-cohort.md#story-spells): 1 minute or a Ritual, V and S, for 1
hour. Code: `phantom_steed.go` in `internal/rules/srd521` and `internal/engine`.

- **The steed** appears in a free space beside the caster, with the Riding Horse stat block
  and a Speed of 100 feet. It is an NPC row bound to the cast.
- **In a fight** it has its own initiative and takes the Dodge action on its turn. It
  doesn't attack. Its caster can ride it with the [mount choices](riding-horse.md).
- **It fades** for a minute when the spell ends: after its hour, when it is dismissed or
  dispelled, or as soon as the steed takes any damage. A rider can stay on it for that
  minute, but nobody mounts it any more. Then it is gone, and its rider is on foot. A steed
  that drops to 0 Hit Points is gone at once.
- Each casting makes another steed.
- **Not played:** another creature as its rider in a fight. The storyteller lets others
  ride it in the story, and says how far it goes (13 miles in an hour) and that its
  saddle, bit and bridle vanish more than 10 feet away from it.

## Pact of the Chain special forms (#1535, #1536)

Pact of the Chain casts Find Familiar as a Magic action with no slot. Besides the
Beasts it offers the seven special forms of the SRD:

- the Venomous Snake and the Sphinx of Wonder (`chain-sphinx-of-wonder`; #1686,
  #1687), a Tiny Celestial with AC 13, 24 Hit Points, Resistance to Necrotic,
  Psychic and Radiant damage, and Rend (+5, 1d4+3 Slashing plus 2d6 Radiant);
- the Imp, Pseudodragon, Quasit, Skeleton and Sprite (`chain-imp` and so on), with
  their stat blocks from the [foe roster](foe-roster.md): Armor Class, Hit Points,
  Resistances, Immunities, saving throws and traits such as Magic Resistance.

Code: `chain_forms.go` in `internal/rules/srd521`, `familiar.go` in
`internal/combat`, `chain_master.go` in `internal/game` and
`familiar_actions.go` in `internal/engine`.

**Orders.** A familiar can't attack, but it takes other actions and always obeys.
`combat-order-familiar` tells it what to do on its next turn and costs nothing. Its
turn takes the action once, then it Dodges again. `help` and `stay` last until you give another
order, and may name the foe. The entry is one of these, or `dodge` to take an order back:

| Entry | Familiar | On its turn |
|---|---|---|
| `help` | all | goes to a foe and takes the [Help action](help-in-fights.md#a-familiars-help) |
| `stay` | all | goes beside a foe and Dodges there, ready to deliver a touch spell |
| `sting` | Pseudodragon | goes to the nearest foe it can reach in one turn and stings it |
| `scare` | Quasit | goes within 20 feet of the nearest foe it sees and uses Scare, once until its Long Rest |
| `heart-sight` | Sprite | goes to the nearest foe it can reach, once in a fight, and tells you its alignment |
| `invisibility` | Imp, Quasit, Sprite | casts Invisibility on itself |
| `shape-shift-…` | Imp, Quasit | takes that form, or its true one, with the form's Speed |

[Familiar creature actions](familiar-creature-actions.md) has the rules of each
action. An order that can't be carried out yet is refused with the reason. One that
became impossible by the familiar's turn is told, and the familiar Dodges.

**The exchange.** When you take the Attack action, `combat-familiar-attack` forgoes
one of your attacks, and the familiar makes one attack with its Reaction at a foe
you choose. Any familiar of a Warlock with Pact of the Chain can do it. The foe is one
beside the familiar. With nobody beside it, a familiar with a ranged attack may shoot.
It is refused when the familiar's Reaction is spent, when you have no attack left and
when the familiar can reach nobody from where it is. It never gives two attacks.

Outside a fight the storyteller tells what the familiar does.

## Investment of the Chain Master (#1546–#1550)

A level 5 invocation that needs Pact of the Chain. With it, every Chain casting
names a movement (`chain-bat@fly` or `@swim`) and the familiar has that Speed at
40 feet, or keeps its own if faster. A familiar cast before the Warlock took
the invocation gets nothing until it is cast again.

- **Command.** `combat-command-familiar` with entry `attack`, `attack-necrotic`
  or `attack-radiant` is a Bonus Action on the player's turn. The familiar takes the
  Attack action of its stat block on its turn, so a Pseudodragon bites twice, and the
  command is then over. It goes to a foe it can get to in one turn. Only when there is
  none does it shoot from where it is. The command replaces an order; after it, an order
  is refused until the familiar has attacked. A Seahorse has no attack. Pack Tactics and
  other attack traits of the Beast forms are not applied.
- **Damage type.** The two changed entries replace only Bludgeoning, Piercing or
  Slashing damage, for the command and for the exchange. A second damage part, such as
  Rend's Radiant damage, keeps its type.
- **Save DC.** Sting, Scare and Heart Sight use your spell save DC in place of the
  printed one.
- **Resistance.** When a foe's attack hits the familiar, the hit waits before
  its damage. `combat-familiar-ward` spends the player's Reaction and halves
  each part the stat block doesn't already resist; `combat-decline-reaction`
  keeps the Reaction. Damage from areas, saving throws and lasting effects does
  not open this choice.

## Clients

The sheet's `familiar` lists the name, the `orders` (`id` and `what`) and the `strikes` of
the familiar at the character's scene. The web's action list offers them during a fight.
In the terminal:

- `/fight familiar ORDER` or `/fight familiar dodge`, and `/fight familiar help|stay [TARGET-ID]`;
- `/fight familiar attack [necrotic|radiant]` and `/fight familiar ward`, with Investment
  of the Chain Master;
- `/fight familiar strike [necrotic|radiant] [TARGET-ID]` for the exchange.

Both clients also command raised undead and animated objects: the web's action list,
and `/fight animate-dead attack|dodge`, `/fight create-undead attack|dodge`,
`/fight animate-objects attack|dodge`, `/fight giant-insect attack|dodge`,
`/fight summon-dragon attack|dodge`, `/fight true-polymorph attack|dodge`, `/fight planar-ally attack|dodge`,
`/fight planar-binding attack|dodge` and `/fight simulacrum attack|dodge`.

## Not done

- The player chooses the foe only for `help` and `stay`. For any other order, and for a
  commanded attack, the familiar takes the nearest.
- An animated Skeleton makes no ranged attack: only a familiar shoots.
- Heart Sight tells the alignment. The emotions are left to the story.

## Offline spell-created creature catalogue (#184)

`LoadSpellCreatures` reads the versioned spell batches in
`internal/rules/srd521/testdata`. Each record keeps the original spell and
its required mechanics. The block adds dependencies for the caster and cast,
shared initiative, control, actions, traits and end conditions. The four
records adapt the [pinned SRD 5.2.1](srd-5.2.1-conformance.md) under CC BY 4.0.

| Creature | PDF page | Spell batch | Slot levels | Source of the mechanical block |
| --- | ---: | ---: | --- | --- |
| Animated Object | 109 | 196 | 5–9 | Objects.AnimatedObject with size costs and extra Slam dice in Objects |
| Otherworldly Steed | 131 | 205 | 2–9 | OtherworldlySteed with type and lifecycle in Steed |
| Giant Insect | 136 | 207 | 4–9 | Insect.GiantInsect with cast-time forms in Insect |
| Draconic Spirit | 166 | 221 | 5–9 | SummonDragon.StatBlock with casting and commands in SummonDragon |

`CheckInputs` verifies the slot level and presence of caster numbers needed
by the whole block. A zero modifier is distinct from an absent modifier.
Find Steed is instantaneous. Its companion persists under the disappearance
and replacement rules, independently of the three concentration durations.
The catalogue creates no action, NPC, encounter, spell or campaign state.
Find Steed above has its own block in `srd521`. #185 owns the lifecycle planning.

## Burst of Ingenuity

A Sphinx of Wonder familiar can add 2 to its Warlock's ability check or saving
throw (#1688). The choice is made on the preview, before any die: tick "Add
Burst of Ingenuity" on an ability check, a saving throw or a declared saving
throw. The sphinx must be alive, within 30 feet and able to act. It has two uses
a day, and they come back only when the sphinx itself completes a Long Rest
after them, which it does when it rests
[beside the Warlock](multi-creature-encounters.md#allies). Dawn and a new day
return nothing. A save that fails without a die spends none.

Not covered: the sphinx's own checks and saves, other characters' rolls,
checks and saves inside an encounter, and the named checks with their own
command (such as Study and sight-based Perception). Outside an encounter there
is no Reaction to track, so only the daily uses limit it.
