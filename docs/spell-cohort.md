# Isolated spell cohort fixture

Part of the Paladin, Cleric, Druid and Ranger spell trackers (#2156, #2159, #2157, #2155). One explicitly
entitled test Cleric casts these spells: Sacred Flame, Spare the Dying, Aid,
Mass Healing Word, Detect Magic, Detect Evil and Good, Detect Poison and
Disease, Gentle Repose, Locate Object, Magic Weapon, Warding Bond, Guidance,
Mending, Resistance, Cure Wounds, Revivify, Aura of Life, Death Ward, Mass
Cure Wounds and Greater Restoration. It also casts the Circle of the Land
spells: Acid Splash, Blight, Blur, Burning Hands, Cone of Cold, Fire Bolt,
Fireball, Fog Cloud, Freedom of Movement, Hold Person, Ice Storm, Insect Plague,
Lesser Restoration, Lightning Bolt, Misty Step, Ray of Frost, Ray of Sickness,
Shocking Grasp, Sleep, Sleet Storm, Stinking Cloud and Web. It is a
test fixture: it grants no production class, level or spell eligibility.
The class feature Sorcerer, Wizard and [Paladin](paladin-features.md#spellcasting-855)
cast cohort spells through the same path with their own entitlement and slots;
the Paladin also casts Divine Smite and Divine Favor, which only its list has. The class feature [Cleric](cleric-features.md#spellcasting-556-503) casts with Wisdom from the printed Cleric list and its Life Domain spells. The class feature [Druid](druid-features.md#spellcasting-637) casts with Wisdom from
the printed Druid list and its Circle of the Land spells. The class feature [Bard](bard-features.md#spellcasting-502-503) casts with Charisma from the printed Bard list, with Magical Secrets and Magical Discoveries spells. The class feature [Warlock](warlock-features.md#pact-magic) casts with Charisma
from its Pact Magic slots. A feat selection fixture with the Magic Initiate cast entitlement casts its chosen spells with each selection's ability, with a free cast of the level 1 spell once per Long Rest ([Magic Initiate casting](feat-selection.md#magic-initiate-casting-386)). A character of any class [casts its Magic Initiate spells](feat-selection.md#feats-on-a-class-record) the same way. An
entitled test Ranger casts the [Ranger spells](#ranger-spells) below and any cohort
spell on the Ranger list. The
older level 1 [Cure Wounds fixture](spell-actions.md) is unchanged. The
entitled class feature Sorcerer and Wizard cast the same spells through this
path; see [Wizard and Sorcerer fixtures](wizard-and-sorcerer.md#casting-1179-1777-1785-1788).

Source: SRD 5.2.1 PDF pp. 104-107, 111, 121-123, 135, 137-138, 145-148,
158-159, 163 and 173, and the Circle spell entries on pp. 107-175, CC-BY-4.0; see [the conformance notes](srd-5.2.1-conformance.md). The
trusted facts, restrictions and turn rules below are Edda adaptations.

## Which class can cast a spell

A class casts each spell on its printed list, from the level that has a slot for it. The list
is the only class check: `ClassSpellList` reads it for creation and `CohortEntitledAt` lets a
class cast what it holds. Spells a feature adds, such as
Magical Secrets, Book of Shadows, Druidic Warrior and subclass spells, cast the same way.
Extras stay with their class: Metamagic (Sorcerer), Misty Visions and Mask of Many Faces
(Warlock invocations), and Dragon Companion (Draconic Sorcerer).
`TestEveryClassCastsItsPrintedSpells` and `TestIntegrationEveryClassPreviewsItsPrintedSpells`
check every class and spell; `TestIntegrationSpellsConfirmForNewlyAllowedClasses` confirms casts.

## Entitlement

`stats.srd521.casting.spell_cohort` holds `profile`
(`cleric-spell-cohort-isolated-v1`), `isolated_entitlement`, the entitled
`spells` and nine `slots`. No public API writes it. The character's `level`
(1 to 20) is the total level: it sets Proficiency Bonus, Hit Points, the slot
maximums and cantrip scaling. Beside it only `verbal`, `somatic`, `focus` and
`concentration` may be set. A focus covers a Material component with no stated
cost. The fixture has no rest or recovery.

## Casting

The spell entry is the spell ID, or `ID:option`: `ritual` (Detect Magic, Detect
Poison and Disease, Gentle Repose), `sense` (Detect Evil and Good, Detect
Poison and Disease, Locate Object), `end` (Warding Bond), a skill (Guidance), a
damage type except Force and Psychic (Resistance), `specific` or
`nearest-<kind>` (Locate Object), `charmed` or `hit-point-maximum` (Greater
Restoration), `blinded`, `deafened`, `paralyzed` or `poisoned` (Lesser
Restoration, required), `plant` (Blight), `disperse` (Fog Cloud, Stinking Cloud, Cloudkill, Incendiary Cloud) and `shake`
(Sleep). `sense`, `end` and `disperse` spend nothing; `shake` spends an
action and no slot.

A preview rolls and writes nothing and discloses no sensed or located fact. A
confirmation commits the slot, time, concentration, effects and history in one
transaction under the usual action receipt. Aid, Mass Healing Word, Mass
Cure Wounds and Sleep take `target_ids`, and so do Hold Person from a level 3
slot and Freedom of Movement from a level 5 slot (one more target for each slot
level above the spell's); other casts take `target_id`. An area
spell offers one target, the caster, labelled with what its ruled area holds.

The four shared casting adapters in
[`cast_adapters.go`](../internal/rules/srd521/cast_adapters.go) decide
components, slot cost, casting time and overlapping effects for every cohort
cast:

- **Components.** Verbal needs a voice, Somatic a free hand, and a Material
  component a hand to reach it. A focus replaces only a Material component that
  has no price and isn't consumed. Armor worn without training stops all
  casting. A [Spell Scroll](item-activation.md#casting-from-a-spell-scroll)
  needs the spell on the reader's class list and no Material component. A magic
  item's cast needs only the components the item states; no cohort cast uses
  that channel yet.
- **Slot cost.** In an encounter, only one spell slot can be expended to cast a
  spell on a turn. A known invalid target still costs the slot (see Hold Person
  below).
- **Casting time.** A Ritual needs the Ritual tag, spends no slot, can't be cast
  at a higher level and takes 10 minutes longer. It advances 606 seconds (the
  action plus 10 minutes); Mending advances 60 seconds. A casting of 1 minute
  or longer is a Magic action on each turn while concentrating. If either is
  lost, the spell fails, no slot is spent and it starts over. Outside an
  encounter the confirmation is the whole casting, uninterrupted, and a slot is
  spent only when it completes. An encounter refuses such a casting, because
  it can't hold one across turns yet. Both end current concentration.
- **Overlapping effects.** Effects of the same spell don't combine: the most
  potent one applies, or the latest of equally potent ones. An older one that
  is still live applies again, on its own clock, when a newer one ends. A
  caster can dismiss its own ongoing spell at no action cost, except while
  Incapacitated.

In an encounter only Sacred Flame (against the other creature),
Mass Healing Word and Mass Cure Wounds (the caster and
[allies](multi-creature-encounters.md#allies)), Cure Wounds (the caster, or a creature
within 5 feet of the encounter's current distance), the Circle and first wave spells below and the
Paladin's Divine Smite (the creature the Paladin just hit) and Divine Favor can
be cast. Effects cast earlier still apply there. The Ranger's Poison Spray, Hunter's Mark,
Entangle, Spike Growth, Silence, Conjure Animals, Conjure Woodland Beings and Animal
Friendship can be cast in an encounter; its other spells are outside encounters only.

## Trusted facts

The model can write no `srd521_*` property. Each record needs exactly its
listed fields; a missing, unknown, hidden or foreign-scene record is not used.
The campaign owner writes the caster's own records, and the `srd521_spell_target`
of a character and the `srd521_remains` of a creature, by answering
[what a spell asks about the scene](gm-rulings.md#what-a-spell-asks-about-the-scene).

| Where | Key | Fields |
|---|---|---|
| Creature or other character | `srd521_spell_target` | `profile` (`spell-target-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `line_of_sight`, `cover`, `willing`; a creature adds `max_hp` and `dexterity_save_modifier` |
| The caster | `srd521_spell_point` | `profile` (`sphere-point-v1`), `location_id`, `hidden`, `distance_feet` (at most 60), `line_of_sight`, `creature_ids` (those within 30 feet of the point) |
| Dead creature or character | `srd521_death` | `profile` (`death-v1`), `died_at` (campaign second), `cause` (`damage`, `massive-damage`, `death-saves`, `instant-death`, `old-age` or `dust`, which leaves no body to revive) |
| The caster | `srd521_company` | `profile` (`company-v1`), `location_id`, `pose` and `creatures`: for each creature with the caster outside a fight its `stat_block`, that block's `version`, `distance_feet` and `willing`. The spells read a creature named here as they read a ruled foe in a fight: distance and sight from the ruling, the rest from the stat block. A `srd521_spell_target` on the creature takes precedence |
| Dead creature | `srd521_remains` | `profile` (`remains-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `line_of_sight`, `cover` |
| NPC row | `srd521_sense` | `profile` (`sense-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `direction`, `barrier`, `sense` (`creature-type`, `hallow`, `poison`, `poisonous-creature`, `magical-contagion`), `kind` |
| NPC row for an object | `srd521_locate` | `profile` (`locate-object-v1`), `actor_ids`, `location_id` (the caster's), `kind`, `seen_within_30_feet`, `distance_feet`, `direction`, `moving`, `heading`, `lead_in_path` |
| The caster | `srd521_spell_areas` | One ruling per area spell, keyed by spell ID: `profile` (`spell-area-v1`), `location_id`, `hidden`, `distance_feet`, `clear_path`, `size_feet`, `creature_ids`, `half_cover_ids`, `three_quarters_cover_ids` (both subsets of the creatures), `object_ids`; Web's ruling also states `anchor` (`anchored` between two solid masses, `surface` layered across a floor, wall or ceiling, or `unanchored`), and optionally `sleepless_ids` (creatures that never sleep, for Sleep), `near_ids` (creatures by a Wall of Fire's hot side) and `pose`, a fingerprint of everyone's place that ends the ruling when someone moves |
| Creature | `srd521_spell_defense` | `profile` (`spell-defense-v1`), `armor_class`, `constitution_save_modifier`, `wisdom_save_modifier`, `plant`, `sleeps`, `exhaustion_immune`, and optionally `humanoid` (Hold Person offers a creature that states it, `true` or `false`; one that doesn't state it is not offered) and `construct` (Shatter and Flesh to Stone read it the same way) |
| NPC row for an object | `srd521_object` | `profile` (`object-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `line_of_sight`, `cover`, `armor_class`, `flammable`, `attended` (worn or carried), and optionally `magical` (Shatter damages an object only when it states `false`; a Shatter area that names an object without it is not offered). The storyteller [places objects](scene-objects.md), with Hit Points in `srd521_object_body` |
| NPC row for a plant | `srd521_plant` | `profile` (`plant-v1`), `actor_ids`, `location_id`, `hidden`, `distance_feet`, `line_of_sight`, `cover`, `magical` |
| NPC row | `srd521_senses` | `profile` (`attacker-senses-v1`), `actor_id`, `location_id`, `blindsight_feet`, `truesight_feet`; added to the senses of its pinned stat block |
| The caster | `srd521_teleport` | `profile` (`teleport-v1`), `location_id`, `hidden`, `distance_feet` (at most 30), `seen`, `occupied`, `foe_distance_feet` (the destination's distance from the encounter's focused foe, or `null`) and, with more than one creature in the encounter, `from_feet` (its distance from each, by ID). An answer given in an encounter also has `pose`, which ends it when a creature moves |
| The caster | `srd521_strong_wind` | `profile` (`strong-wind-v1`), `location_id`, `cast_id` (the fog or cloud it reaches) |
| The caster | `srd521_spell_chain` | `profile` (`spell-chain-v1`), `location_id`, `links`: for each creature ID, the IDs of the other creatures within 30 feet of it (never itself, no repeats). Chain Lightning reads the links of its first target, Chromatic Orb those of the prior target. Chain Lightning's links and first target may name objects (`srd521_object` NPC rows) as well. Without it only creatures whose distances from the caster add up to 30 feet or less count, since they stand within 30 feet of each other wherever they stand |
| Item | `srd521_id: black-pearl-powder`, `value_gp` | At least 500, carried by the caster; Circle of Death needs one and keeps it |
| Item | `srd521_magical: false` | Required for Magic Weapon; an unstated weapon is not offered |
| Item | `srd521_damage` | `profile` (`mending-v1`), `damage` (`break` or `tear`), `count` (1), `dimensions_inches` (three, each at most 12) |
| Item | `srd521_id: platinum-ring`, `value_gp` | At least 50: one on each Warding Bond creature, or two with the caster, who puts the second on the target |
| Item | `srd521_id: diamond`, `value_gp` | At least 300, carried by the caster; Revivify consumes one. Chromatic Orb needs one worth at least 50 and keeps it |
| Item | `srd521_id: diamond-dust`, `value_gp` | At least 100, carried by the caster; Greater Restoration consumes one |
| The caster | `srd521_omen` | `profile` (`omen-v1`), `location_id`, `omen` (`weal`, `woe`, `weal-and-woe` or `indifference`): the GM's omen for Augury, shown only when the cast is confirmed |
| The caster | `srd521_divination` | `profile` (`divination-v1`), `location_id`, `answer` (1 to 200 plain characters, no control characters): the GM's truthful reply for Divination, shown only when the cast is confirmed |
| Item | `srd521_id: divinatory-tokens`, `value_gp` | At least 25, carried by the caster; Augury needs one and keeps it |
| Item | `srd521_id: incense`, `value_gp` | At least 25, carried by the caster; Divination consumes one |
| Item | `srd521_id: ruby-dust`, `value_gp` | At least 50, carried by the caster; Continual Flame consumes one |

Edda writes `srd521_death` itself when its SRD damage kills a creature or
character, or a character fails its third Death Saving Throw. A death from
anywhere else has no record, so Revivify can't target it. The consumed item is
the least valuable one that qualifies.

Detect Magic keeps its own [`srd521_magic`](../internal/rules/srd521/detect_magic.go)
records. Gentle Repose takes 2 Copper Pieces from the recorded coin holding.

## Restrictions

Aid, Guidance, Resistance, Death Ward and Greater Restoration affect only the
caster and the campaign owner's other characters, and an Aura of Life's allies
are those characters. Greater Restoration also frees a creature from a Geas, a changed
memory or a Befuddlement. Spare the Dying and Warding Bond affect only those other
characters. Only characters have the saved state these spells change. Sacred
Flame targets only creatures. Another creature's saving throw modifier is never
shown, and its Hit Points are not shown in a healing receipt.

Revivify needs the caster within touch: a character's `srd521_spell_target`
ruling or a creature's `srd521_remains` ruling, at most 5 feet. The death must
be recorded, not from old age, and at most 60 seconds old, not counting Gentle
Repose. Only creature remains can take Gentle Repose. Nothing restores a
missing body part. Whether a body lacks a part it needs to live is the owner's
answer, for the spells that ask.

Mass Cure Wounds uses the ruled point to decide who can be chosen. A
recipient's own distance, sight and cover from the caster are not checked, but
each one other than the caster still needs a `srd521_spell_target` ruling.

Greater Restoration ends exactly one chosen effect on the creature touched:

- the Charmed or the Petrified condition, from every source, through the trusted
  [condition-ending adapter](source-bound-conditions.md). Ending Petrified leaves
  Hit Points as they are;
- one [Exhaustion](exhaustion.md) level;
- one reduction to a Hit Point maximum;
- one [curse](curses.md), or the creature's Attunement to one cursed magic item;
- every [reduction to one ability score](curses.md#ability-score-reductions).

On a creature that isn't a character, outside fights, it ends one of these instead:

- a Geas, with the choice for the Charmed condition;
- what Modify Memory did to its memory;
- a [Befuddlement](befuddlement.md), which also ends when the spell is cast on the
  creature for one of the other two.

The preview offers each curse, cursed item and reduced score as its own target,
so the player picks one. Nothing else on the creature changes. In an encounter
the caster can cast it on itself.

Revivify returns a character that died with Exhaustion with one level fewer.

## Lasting effects

- **Aid** is saved as `stats.srd521_aid`, and the saved Hit Point maximum
  includes it. A repeat heals only an increase. A weaker Aid is offered too: it
  changes nothing while the stronger one lasts and waits in `suppressed`. Both
  campaign clock writers call `db.ExpireAid`, which removes only the ended
  Aid's bonus and then applies the strongest waiting one that is still live,
  on its own clock, without healing.
- **Guidance** adds 1d4 to ability checks that use its skill: sheet checks, the
  Athletics fixture, sight Perception and a fall's water-entry check.
- **Resistance** takes 1d4 from the first damage of its type each turn, before
  halving. Outside encounters one turn is one 6-second span of campaign time.
  It applies to player damage (`damagePlayer`).
- **Warding Bond** works while the caster has Hit Points, both are in the same
  location and the target's ruling is within 60 feet. It adds +1 AC and saving
  throws (including Death Saving Throws) and Resistance to all damage. The
  caster takes the same damage, which nothing reduces again. A drop to 0 Hit
  Points, a dismissal or a new bond on either creature ends it. Dismissing it
  costs no action, and an Incapacitated caster can't.
- **Magic Weapon** is saved on the weapon and adds to the Fighter longsword's
  attack and damage rolls. A recast removes the earlier one.
- **Gentle Repose** is appended to the remains' `srd521_gentle_repose`.
  `srd521.RevivalElapsed` counts revival time without any day twice, and
  Revivify uses it. Edda has no decay or Undead raising. A revived creature
  loses its remains ruling, death record and Gentle Repose.
- **Revivify** leaves the creature at 1 Hit Point. A character's Unconscious
  condition ends and Prone remains.
- **Death Ward** is saved as `stats.srd521_death_ward` for 8 hours. The first
  damage that would drop the character to 0 Hit Points, massive damage
  included, leaves it at 1 and ends the ward; the receipt's `zero_hp` event is
  `death-ward`. `engine.NegateInstantDeath` is the trusted adapter for an
  effect that kills without damage. No Edda effect does that yet.
- **Aura of Life** is the caster's concentration for up to 10 minutes.
  `game.ReadAuraOfLife` reads membership live: the caster, and allies in its
  location whose ruling is within 30 feet without Total Cover. Inside it,
  `damagePlayer` applies Resistance to Necrotic damage, except to Warding Bond's
  shared damage, and `engine.ReduceHitPointMaximum` changes nothing. An ally
  at 0 Hit Points regains 1 where Edda rolls its Death Saving Throw: when its
  encounter turn starts, or on the `death-save` action outside encounters. The
  caster gets no healing from its own aura.
- **Hit Point maximum reductions** are saved in
  `stats.srd521_hp_max_reductions`, and the saved maximum is lowered by them.
  `engine.ReduceHitPointMaximum` is the trusted adapter that adds one. A maximum
  of 0 kills. Greater Restoration removes exactly one chosen reduction without
  restoring current Hit Points, and a completed Long Rest removes all of them, unless a
  Mummy's [curse](curses.md#what-rotting-fists-curse-does-1709) keeps them.

Resistance and Warding Bond appear on the damage receipt's `resistance` record
(`reduced` and `shared`).

## Circle of the Land spells

Edda has no map, so the geometry is a ruling, as it is for Mass Cure Wounds. An
area spell reads the caster's `srd521_spell_areas` entry for that spell. It must
be at the caster's location, not hidden, with a clear path, within the spell's
range (a Cone or Line starts at the caster, so its distance is 0) and exactly
the size the slot gives (Fog Cloud: 20 feet of radius and 20 more for each slot
level above 1). Every creature and object the ruling names must be known and in
the scene; a dead creature is skipped, and a creature that is missing, hidden
or lacks the ruling the spell reads makes the cast unavailable with one generic
reason, so nothing is spared by guesswork and nothing hidden is named. A Cone
or Line can't name the caster. Cover lists give the cover from the area's
origin; it adds to Dexterity saves only.

| Spell | Resolves as |
|---|---|
| Acid Splash, Burning Hands, Fireball, Lightning Bolt, Cone of Cold, Ice Storm | One damage roll for every creature named; each makes its save at the caster's DC. Failure takes it all, success half (rounded down, per damage type), except Acid Splash, which takes nothing. Burning Hands and Fireball set unworn, uncarried flammable objects named burning (`srd521_burning`); the others ignite nothing. A creature Cone of Cold kills is marked `srd521_frozen_statue`; nothing that survives is. Ice Storm's Bludgeoning dice grow with the slot, its Cold dice don't. |
| Blight | One visible creature within 30 feet makes a Constitution save; a Plant (`plant` in its defense) fails without rolling. With `blight:plant` it withers a known nonmagical plant that is not a creature, with no save; a magical plant is not offered. |
| Fire Bolt, Ray of Frost, Shocking Grasp | A spell attack (Wisdom and proficiency) against Armor Class from the creature's defense, pinned stat block or object ruling, plus Shield of Faith and cover. A ranged attack within 5 feet of a foe that can act has Disadvantage in an encounter. Fire Bolt can hit an object: it takes no damage (objects have no Hit Points here) and ignites if flammable and unattended. |
| Blur | The caster's live concentration. In an encounter, every NPC attack roll against the caster has Disadvantage unless the NPC perceives it with Blindsight (within its range, no Total Cover) or Truesight (within range and line of sight), from its pinned stat block or an `srd521_senses` ruling that names it. |
| Misty Step | A Bonus Action to a ruled space that is seen, unoccupied and within 30 feet. Every refusal reads the same. The ruling is spent. In an encounter it sets the distance to the other creature to `foe_distance_feet`, and provokes nothing. |
| Lesser Restoration | A Bonus Action: each instance of the chosen condition on the caster or a character within touch is its own target, and exactly that instance ends. Other instances and conditions stay. |
| Fog Cloud | Concentration up to 1 hour. In an encounter it is a zone whose Heavily Obscured area the [sight rule](#obscured-areas-and-sight) reads. It deals nothing and is no Difficult Terrain. `fog-cloud:disperse` ends it only for a `srd521_strong_wind` ruling that names this cast, and spends no action. |
| Sleep | In a fight, and [outside one](#held-spells). The chosen creatures save (Wisdom); one that doesn't sleep or is immune to Exhaustion succeeds without rolling. A failure is Incapacitated until the end of its next turn, then it saves again; a second failure makes it Unconscious (and Prone) for the duration. Damage ends it on that creature, as does `sleep:shake` within 5 feet. Only Sleep's own condition instances end. |
| Stinking Cloud | Concentration up to 1 minute; a Heavily Obscured 20-foot-radius Sphere, no damage and no Difficult Terrain. A creature ruled inside that starts its turn there makes a Constitution save or has a Poisoned instance from the spell until the end of that turn, and can't take an action or a Bonus Action. It may still move and take a Reaction. A success leaves no condition. Its turns [outside a fight](#riders-and-areas-outside-a-fight). `stinking-cloud:disperse` works as Fog Cloud's. |
| Web | Concentration up to 1 hour; a 20-foot Cube, Difficult Terrain and Lightly Obscured. The ruling's `anchor` decides it: `unanchored` webs collapse, and the spell, its Concentration and the Restrained conditions it gave end at the start of the caster's next turn; `surface` webs are 5 feet deep. A creature ruled inside that enters first on a turn or starts its turn there makes a Dexterity save (once per turn, and not again while the webs hold it) or has a Restrained instance from the spell. It ends when the creature is ruled out of the webs, the spell ends or the creature breaks free: the Escape action takes a Strength (Athletics) check against the caster's spell save DC; the receipt shows the outcome, not the DC. No appearance save. The webs also work [outside a fight](#riders-and-areas-outside-a-fight), and go on holding whom they hold when a fight ends. Fire in one 5-foot Cube of the webs is a ruling on the caster the model can't write (`srd521_web_fire`: `profile` `web-fire-v1`, `location_id`, `cast_id`, `cube_id`, `creatures`). The Cube burns for 1 round: a creature ruled in it takes 2d4 Fire damage once, as it starts its turn, and then the Cube burns away. The creatures ruled in it are out of the webs and no longer Restrained by them; the rest of the Web stays. No spell or attack sets webs alight by itself. |
| Hold Person | In a fight, and [outside one](#held-spells). Concentration up to 1 minute; one Humanoid (its defense ruling says `humanoid`) the caster sees within 60 feet makes a Wisdom save or has a source-bound Paralyzed instance. A creature ruled `humanoid: false` is offered the same way; the cast spends the slot, rolls nothing and reads as a successful save, so the receipt never says why. At the end of each of its turns it saves again; a success ends the spell on it and removes only the spell's own instance, so another source of Paralyzed stays. A new Concentration or its end ends the spell on every target. A slot of level 3 or higher allows one more target for each level. |
| Ray of Sickness | A ranged spell attack within 60 feet: 2d8 Poison damage, 1d8 more for each slot level above 1. On a hit the target also has a Poisoned instance from the spell until the end of the caster's next turn (in an encounter). A miss does neither, and no saving throw is made. A creature immune to Poisoned takes the damage and no condition. |
| Freedom of Movement | No Concentration; 1 hour. Willing creatures the caster touches (the caster and its owner's other characters, one more for each slot level above 4) get `srd521_freedom_of_movement` in their stats. While it is live: Difficult Terrain doesn't slow the creature in an encounter; a spell or other magical effect (a condition instance whose source is a spell) can neither give it Paralyzed or Restrained, and Ray of Frost's slow doesn't reduce its Speed; and in an encounter the Escape action's `free-movement` choice spends 5 feet of movement, with no check and no action, to leave a nonmagical Grappled or Restrained instance. A web is magical, so it is escaped by check alone. A Grappled creature's Speed is 0, so the 5 feet come from the Speed that leaving gives back, and only before the turn's other movement. The Swim Speed isn't modelled: Edda has no water movement. |
| Insect Plague | The appearance save and damage, then a save where each creature ruled inside enters first on a turn or ends its turn, once per turn. |
| Sleet Storm | No appearance save. A creature ruled inside that enters first on a turn or starts its turn there saves (Dexterity) or falls Prone and, if it is the caster, loses Concentration. Named flames are doused. |

## First wave of Sorcerer and Wizard spells

Part of the Sorcerer and Wizard trackers (#2151, #2153). Each is a cohort spell
on both printed lists, so a Sorcerer or Wizard fixture that prepares it casts it
through this path. The Cleric fixture can be entitled to them too.

| Spell | Resolves as |
|---|---|
| Circle of Death (6) | A 60-foot-radius Sphere at a ruled point within 150 feet, like Fireball. Constitution save, 8d8 Necrotic, half on a success; +2d8 for each slot level above 6. Every creature the ruling names is hit, friend or foe. Needs powder of crushed black pearl worth 500+ GP among the caster's items; it is not consumed. |
| Color Spray (1) | A 15-foot Cone from the caster. Each creature ruled inside makes a Constitution save or has a Blinded instance from the spell until the end of the caster's next turn, through the shared condition adapter. It deals no damage. Outside an encounter no turn order ends it, so the receipt says so and nothing is saved, as for Ray of Sickness. |
| Acid Arrow (2, Wizard only) | Encounter only. A ranged spell attack within 90 feet: 4d4 Acid now (a Critical Hit doubles it) and 2d4 Acid at the end of the target's next turn, saved as one pending event that records the slot. Each slot level above 2 adds 1d4 to both. A miss splashes for half of the initial damage and schedules nothing. Needs powdered rhubarb leaf (a focus covers it). The level 3 [Acid Arrow fixture](acid-arrow.md) is separate and still takes a level 2 slot only. |
| Chill Touch | A melee spell attack against a creature within 5 feet: 1d10 Necrotic (2, 3 and 4 dice at total levels 5, 11 and 17). A hit also stops the target regaining Hit Points until the end of the caster's next turn; a healing spell cast on it in that time heals nothing. [Outside a fight](#riders-and-areas-outside-a-fight) the block lasts 6 seconds. |
| Chromatic Orb (1) | A ranged spell attack within 90 feet: 3d8 of a chosen type (`acid`, `cold`, `fire`, `lightning`, `poison`, `thunder`; the choice is required), +1d8 for each slot level above 1. Needs a diamond worth 50+ GP; it is not consumed. The cast takes `target_ids` in order, up to 1 + L creatures for a level L slot. After a hit whose damage dice show the same number twice the orb leaps to the next named creature, which must be within 30 feet of the prior one (`srd521_spell_chain`, or certain from their distances), with a new attack and damage roll. A creature that only a leap reaches needn't be within the caster's own range or sight. A miss or no pair ends the chain and later creatures are untouched. Each creature appears once. |
| Chain Lightning (6) | A visible creature within 150 feet and up to three others within 30 feet of the first (the first's links, not the last's), even beyond the caster's own range and sight. One 10d8 Lightning roll for all; each makes a Dexterity save, half on a success. A slot above 6 adds one more creature, not damage. A target can also be a known object (`srd521_object`) the caster sees within 150 feet, or one in the first target's links: it has no Dexterity score, so it fails the save without a roll and takes the whole roll, as receipt text like Shatter's objects. |
| Blindness/Deafness (2) | In a fight, and [outside one](#held-spells). A creature the caster sees within 120 feet makes a Constitution save or has the chosen Blinded or Deafened instance for 1 minute (10 rounds), with no Concentration. At the end of each of its turns it saves again; a success ends only the spell's own instance. `targets = slot - 1`. |
| Charm Person (1), Charm Monster (4) | In a fight, and [outside one](#held-spells). A Humanoid (Charm Person: the defense ruling must say `humanoid`, as for Hold Person) or any creature (Charm Monster) the caster sees within 30 feet makes a Wisdom save, with Advantage because the caster is fighting it, or has a Charmed instance tied to the caster for 1 hour. It can't attack the caster. Damage to it ends the spell. Once the spell is over the creature knows who charmed it: `srd521_charm_aware` on its row, never in a receipt. The storyteller is told. Charm Person charms L creatures with a level L slot; Charm Monster one, plus one for each level above 4. |

**Not modelled.** Edda has no attitude system, so "friendly" appears only in the
receipt. Only damage dealt through the shared creature damage path ends a charm,
and only the cohort spells word that ending. The pinned Chill Touch (PDF p. 115)
has no Undead rider.

Sleep's states are `source-bound` Incapacitated and Unconscious instances
(see [source-bound conditions](source-bound-conditions.md)), so ending Sleep
leaves any other source of either condition.

In an encounter these are saved on the encounter: Insect Plague, Sleet Storm,
Fog Cloud, Stinking Cloud and Web as its `zone`, Ice Storm's Difficult Terrain
as `hail`, Sleep and Hold Person as `afflictions`, the conditions Ray of
Sickness and Stinking Cloud end on a turn as `timed`, Ray of Frost's slow (`slowed_feet`, `slowed_by`) and Shocking Grasp's rider
(`no_opportunity`) on the actor. The caster's saved Concentration owns each
cast: when it ends, so does the zone or Sleep, and an encounter that starts
under a live zone holds it. Membership is the ruling, narrowed to the
encounter's actors, and is read again at each confirmed action. A creature the
ruling now names that it did not name before has entered, and saves once for
that turn however often it is ruled in and out. Creatures ruled inside pay 5
extra feet for each 5 feet they move.

- Ray of Frost takes 10 feet of Speed until the start of the caster's next
  turn, not the target's.
- Shocking Grasp's rider ends at the start of the target's next turn. Until
  then the target makes no Opportunity Attack when the player retreats out of
  its reach; the player's own Opportunity Attack honours it too.
- Ice Storm's Difficult Terrain ends at the end of the caster's next turn.
- An Incapacitated NPC takes its turn without acting, and a Prone one stands
  up first when it can.

## Second wave of Sorcerer and Wizard spells

Part of the Sorcerer and Wizard trackers (#2151, #2153). Like the first wave,
each is a cohort spell on the printed lists named below, and the Cleric fixture
can be entitled to them too.

| Spell | Resolves as |
|---|---|
| Disintegrate (6) | One creature the caster sees within 60 feet makes a Dexterity save: 10d6 + 40 Force on a failure (+3d6 for each slot level above 6), nothing on a success. Damage that brings it to 0 Hit Points leaves only dust: of the revival spells, only True Resurrection works on it then. The storyteller plays the gear that turns to dust with it. It also destroys [walls of magical force and stone](#walls-and-cages), and with the choice `object` whatever else the player names. |
| Finger of Death (7) | One creature the caster sees within 60 feet makes a Constitution save: 7d8 + 30 Necrotic, half on a success. A higher slot adds nothing. A Humanoid that it kills rises as the caster's [Zombie](summons.md#finger-of-death-1323). |
| Freezing Sphere (6) | A 60-foot-radius Sphere at a ruled point within 300 feet. Constitution save, 10d6 Cold, half on a success; +1d6 for each slot level above 6. It can freeze water, and the caster can hold it back: see [Freezing Sphere](#freezing-sphere). |
| Shatter (2) | A 10-foot-radius Sphere at a ruled point within 60 feet. Constitution save, 3d8 Thunder, half on a success; +1d8 for each slot level above 2. |
| Sunburst (8) | A 60-foot-radius Sphere at a ruled point within 150 feet. Constitution save, 12d6 Radiant and Blinded for 1 minute on a failure, half damage and no condition on a success. In an encounter the Blinded instance is source-bound and the creature saves Constitution again at the end of each of its turns; a success ends only this instance. [Outside a fight](#riders-and-areas-outside-a-fight) it saves every 6 seconds. |
| Vitriolic Sphere (4) | A 20-foot-radius Sphere at a ruled point within 150 feet. Dexterity save: 10d4 Acid now and 5d4 Acid at the end of the creature's next turn on a failure; half of the first damage and nothing later on a success. +2d4 for each slot level above 4, to the first damage only. The later damage is a delayed event in an encounter. Outside a fight it follows at once. |
| Hold Monster (5) | As Hold Person, for any creature, within 90 feet: Wisdom save or Paralyzed, Concentration up to 1 minute, a Wisdom save at the end of each of its turns that ends the spell on it. +1 creature for each slot level above 5. In a fight, and [outside one](#held-spells). |
| Power Word Stun (8) | One creature the caster sees within 60 feet, with no save at first. At 150 Hit Points or fewer it gains a Stunned instance from the spell and saves Constitution at the end of each of its turns, a success ending only that instance; with more, its Speed is 0 until the start of the caster's next turn. The Hit Points are read from the saved creature and never appear in a receipt, though the two outcomes differ. In a fight, and [outside one](#held-spells). |
| Magic Missile (1) | Three darts (+1 for each slot level above 1), each 1d4 + 1 Force, never missing and allowing no save, at creatures the caster sees within 120 feet. See [strikes](#darts-and-rays) below. |
| Scorching Ray (2) | Three rays (+1 for each slot level above 2), each its own ranged spell attack within 120 feet for 2d6 Fire; a Critical Hit doubles that ray's dice. A higher slot adds rays, not damage. A ray at a creature an earlier ray brought to 0 Hit Points is spent with no effect. See [strikes](#darts-and-rays) below. |
| Eldritch Blast (cantrip, Warlock) | One beam, two at character level 5, three at 11 and four at 17 (#1593). Each beam is its own ranged spell attack against a creature or object the caster sees within 120 feet for 1d10 Force; a Critical Hit doubles that beam's die, and the level adds beams, not dice. A beam at a creature an earlier beam brought to 0 Hit Points is spent with no effect. An object takes the damage as receipt text, since objects have no Hit Points here. See [strikes](#darts-and-rays) below. |
| Sorcerous Burst (cantrip, Sorcerer) | A ranged spell attack against a creature or object within 120 feet: 1d8 (2, 3 and 4 dice at total levels 5, 11 and 17) of a chosen type: `acid`, `cold`, `fire`, `lightning`, `poison`, `psychic` or `thunder`; the choice is required. Each d8 that shows an 8, including an extra one, lets the caster roll one more d8 and add it, up to the spellcasting modifier in extra dice for the whole cast; a Critical Hit rolls the dice twice first. An object takes the damage as receipt text only, as with Fire Bolt, and nothing ignites. |
| Black Tentacles (4, Wizard) | A 20-foot square at a ruled point within 90 feet, Difficult Terrain; Concentration up to 1 minute. Its turns [outside a fight](#riders-and-areas-outside-a-fight). Each creature ruled inside makes a Strength save (its modifier must be ruled) or takes 3d6 Bludgeoning and gains a Restrained instance from the spell. A creature saves once per turn when it enters the area or ends its turn there; on a failure it takes the damage again and, if not already held, is Restrained. The restraint ends with the spell or when the creature breaks free with a Strength (Athletics) check against the caster's save DC, as for Web and Entangle; the DC stays hidden. |

### Darts and rays

Magic Missile, Scorching Ray and Eldritch Blast name their targets by strike. A cast names
either one creature, which takes every dart or ray, or exactly one entry for
each (`target_ids` in order), and an entry may repeat a creature. Naming two
creatures for three darts is refused, since the source leaves the split to the
caster. A client that picks only distinct creatures can therefore send one
creature or one for each strike; the preview's `max_targets` is the strike count.

Shatter's Construct Disadvantage and its damage to unworn,
unattended nonmagical objects come from the [third wave](#third-wave-of-sorcerer-and-wizard-spells)'s
`construct` and `magical` rulings.

A creature that casts Magic Missile at the player opens a window for
[Shield](#shield-1399), which keeps the player from all of its damage. A worn Brooch
of Shielding does the same without an answer.

## Phantasmal Killer

Part of the Wizard tracker (#2153; #1927, #1928, #1929). Level 4, Action,
Verbal and Somatic, Concentration up to 1 minute, a creature the caster sees
within 120 feet. It is cast like Hold Monster: the creature needs its ruled
Wisdom save. A failure deals 4d10 Psychic (1d10 more for each slot level above
4) and leaves a [turn effect](turn-effects.md): its attack rolls have
Disadvantage, and at the end of each of its turns it saves again, taking the
damage again on a failure and ending the spell on a success. A first success
halves the damage and ends the spell. Encounter only.

## Temporary Hit Points

Part of #2168 (#2067). A character's pool is saved as `stats.srd521_temp_hp`
(`amount`, `source`, `granted_at`) and shown as the sheet's `temporary_hp`.
It follows SRD 5.2.1 PDF p. 18:

- Damage takes the pool first in the shared player damage path
  (`applyPlayerDamage`), after Resistance; only the rest reaches Hit Points.
  Concentration saves, Warding Bond's shared damage and the receipt still use
  the whole damage. Death Ward and the 0 HP rules see only the rest. A pool
  that reaches 0 is removed.
- Pools never add together, and the creature chooses which to keep. A grant
  to a character with no pool becomes its pool (`kept`: `new`). A grant to a
  character that has one changes nothing yet (`kept`: `pending`): it waits in
  `stats.srd521_temp_hp_offer`, shown as the sheet's `temporary_hp_offer`.
  The action `temp-hp-choice` with `entry_id` `keep` or `replace` settles it
  and records the choice in a `TempHPChoiceReceipt`; a lower pool may replace
  a higher one. The choice takes no action and rolls nothing; in an encounter
  it needs the character's own turn. Until then damage still takes the pool
  held. A newer grant replaces a waiting one, and a completed Long Rest ends
  both. An automatic grant with no decision point, Heroism's at each turn
  start, keeps the higher pool instead (`RefreshTempHP`): asking each turn
  would invent an activation the source does not have. The web action panel offers the choice while one waits; the terminal
  lists it and takes it with `/answer NUMBER`.
- Receiving Temporary Hit Points is not healing: HP, the 0 HP state and
  healing triggers are untouched, and nothing caps the pool at the Hit Point
  maximum. Healing never refills it.
- A completed Long Rest of a class feature fixture removes the pool in its own
  receipt (`temporary_hp_removed`). A stopped Long Rest and a Short Rest keep it.

Only characters have a pool. No creature effect grants one, so the NPC damage
path (`damageCreature`) has none to read.

## Buff spells

Part of the Sorcerer and Wizard trackers (#2151, #2153). These cohort spells
are on both printed lists; the Cleric fixture can be entitled to them too. They
target the caster and the owner's other living characters within touch
(`srd521_spell_target` at 5 feet). In an encounter only the caster.

| Spell | Resolves as |
|---|---|
| False Life (1) | Self. 2d4 + 4 Temporary Hit Points, +5 for each slot level above 1. |
| Mage Armor (1) | A willing creature that wears no armor (its build's `armor` is `none`; a Shield is allowed). Saved in the character's effect store (`srd521_ranger_effects`, which now holds every non-concentration spell effect) for 8 hours. On the sheet the Unarmored base of 10 becomes 13; Dexterity and a Shield still add, and Barkskin's floor still applies after it. A creature has one base formula, so beside Unarmored Defense (Barbarian, Monk) or Draconic Resilience the spell replaces that formula, its ability modifier included, only when its total is higher; a tie keeps the creature's own formula. Casts don't combine. Equipping Chain Mail or a Chain Shirt removes it, and taking the armor off doesn't bring it back. |
| Invisibility (2) | Concentration up to 1 hour; one creature, one more for each slot level above 2. The caster's Concentration lists the recipients, and the Invisible condition is read from it (`game.SpellInvisibility`), never saved on the creature, so it ends with the Concentration. Right after a recipient confirms an attack roll (weapon attack, Unarmed Strike, Opportunity Attack, Quivering Palm detonation) or casts a spell, the spell ends on that recipient only; a cast left with no recipient ends the caster's Concentration. The cast that grants it doesn't end it. A reaction cast (Hellish Rebuke), a Deflect Attacks redirect whose target took damage and a Channel Divinity use that damaged a creature (Divine Spark, Sear Undead) end it too. |
| Greater Invisibility (4) | Concentration up to 1 minute; one creature. The same Invisible condition, which attacks and spells don't end. |
| Fly (3) | Concentration up to 10 minutes; one willing creature, one more for each slot level above 3. The sheet's `fly_speed` is 60 while it lasts, and an encounter started under it gives the larger of the walking and Fly Speed as movement. |
| Gaseous Form (3) | Concentration up to 1 hour; one willing creature, one more for each slot level above 3. The creature is a cloud of mist: see [below](#gaseous-form). |

In an encounter the player actor's `SpellInvisible` is filled from the live
spell each time the encounter is read and before each NPC attack. The shared
attack rule then gives NPC attacks Disadvantage and the player's attacks
Advantage, unless the other creature can see Invisible creatures. A live spell
also gives Advantage on Initiative when the encounter starts. The sheet lists a
live Invisibility as the `spell-invisible` capability.

[Fly endings](declared-fall.md#record-height-during-fly-1336) use the GM's
recorded height and landing to open the Feather Fall reaction window.
Creatures can't be targeted, and the invisible creature's gear is not tracked.
Damage that a spell cast before the Invisibility deals later (Acid Arrow's
second damage) is that earlier cast's, so it ends nothing: an Edda reading of
"deals damage", which the source leaves open.

### Gaseous Form

Part of #2151 (#1340, #1341, #1342). SRD 5.2.1 PDF pp. 134-135, adapted. The spell and the
[Potion of Gaseous Form](item-activation.md#potions-and-oils) turn a character into a
cloud of mist. The rules are in `internal/rules/srd521/gaseous_form.go`, and Edda reads
everything below from the live spell or potion, so it stops when the mist does.

- **Movement.** A Fly Speed of 10 feet replaces every other way to move, also under a
  faster Fly spell or flying item. In a fight the Speed changes at once and comes back
  with the character's own shape. Travel, swimming, jumping, mounting, dropping Prone and
  standing up are refused.
- **Defenses.** Resistance to Bludgeoning, Piercing and Slashing damage, Immunity to
  Prone and Advantage on Strength, Dexterity and Constitution saving throws. A creature
  that was Prone no longer is. Armor Class stays the same, because the armor changes with
  its wearer.
- **What the mist can't do.** Attack, cast, speak or use anything it carries. `mistRefuses`
  (`internal/game/gaseous_form.go`) lists the refused actions, and no window opens for a
  Reaction the mist can't take, such as Shield or an Opportunity Attack. It can still
  direct a spell it cast earlier when that takes no words, gestures or attack.
- **How it ends.** With the caster's Concentration, on a target that drops to 0 Hit
  Points, and on a target that ends it on itself (`end-gaseous-form`): a Magic action for
  the spell, a Bonus Action for the potion. A creature with a
  [recorded height](declared-fall.md#record-height-during-fly-1336) falls then.
- **The story.** The storyteller is told that the character is mist, that it passes
  through narrow openings and other creatures' spaces, and that liquids are solid to it.
  A fight tracks distances, not spaces, so these matter only in the story. A check the
  storyteller asks for can't use the character's gear.

## Third wave of Sorcerer and Wizard spells

Part of the Sorcerer and Wizard trackers (#2151, #2153). Thunderwave, Sunbeam,
Vampiric Touch, Flesh to Stone and Prestidigitation are on both printed lists;
Augury, Divination and Continual Flame are Wizard spells. Each is a cohort spell
and the Cleric fixture can be entitled to them too.

| Spell | Resolves as |
|---|---|
| Thunderwave (1) | A 15-foot Cube from the caster (a ruled area at distance 0, size 15). Constitution save: 2d8 Thunder and a push of 10 feet away from the caster on a failure, half damage and no push on a success; +1d8 for each slot level above 1. Unworn, uncarried objects the ruling names are listed as pushed 10 feet, and the receipt says the boom is heard 300 feet from the caster. In a fight the push moves the creature away from the caster, until a wall or a barrier stops it; outside one it is a line of the receipt. "Unsecured" is the ruling's own judgement. |
| Sunbeam (6) | A 5-foot-wide, 60-foot Line from the caster, Concentration up to 1 minute. Constitution save: 6d8 Radiant and Blinded until the start of the caster's next turn on a failure, half damage and no condition on a success. A higher slot adds nothing. The Blinded instance is source-bound and ends as the caster's next turn starts, in an encounter; elsewhere the receipt says no turn order ends it. The receipt lists the sunlight the caster sheds (Bright 30 feet, Dim 30 feet more) while the spell lasts. `sunbeam:repeat` is the Magic action that makes a new line: no slot, no components, the same damage at the slot the spell was cast with, a new area ruling, and it needs the live Concentration. |
| Vampiric Touch (3) | A melee spell attack within 5 feet, Concentration up to 1 minute: 3d6 Necrotic (+1d6 for each slot level above 3) and the caster regains half of the damage actually dealt, rounded down, so Resistance lowers the healing and a miss heals nothing. `vampiric-touch:repeat` attacks again with a Magic action at the same or another creature, with no slot, at the slot level the spell was cast with, and needs the live Concentration. Healing stops at the Hit Point maximum. |
| Flesh to Stone (6) | One creature the caster sees within 60 feet makes a Constitution save, Concentration up to 1 minute, encounter only. On a failure it gains a Restrained instance from the spell, which ends when the caster's Concentration does; on a success its Speed is 0 until the start of the caster's next turn. A Construct succeeds without rolling and takes the success effect; the creature's `construct` ruling must be stated or it is not offered. The Restrained creature saves again at the end of each of its turns. Successes and failures are counted, not necessarily in a row: three successes end the spell on it; three failures give it a Petrified instance from the spell and stop the saves. If the caster's Concentration ends early, both instances end. If it lasts the whole minute, the Restrained instance ends and Petrified stays until an effect such as Greater Restoration ends it. |
| Shatter (2), completed | Its Construct creatures save with Disadvantage (two d20s, the lower kept) and its ruled nonmagical objects that nobody wears or carries take the whole damage roll with no save, as receipt text. A creature or object that doesn't state whether it is a Construct or magical makes the area not offered, since sparing it would be a guess. |
| Prestidigitation (cantrip) | A Magic action with one required option per cast. Instant: `sensory`, `light`, `snuff`, `clean`, `soil`. Lasting: Minor Sensation `chill`, `warm`, `flavor` and Magic Mark `mark` (1 hour), Minor Creation `trinket` and `image` (until the end of the caster's next turn, which is a round, 6 seconds, outside an encounter). The caster's saved effects list at most three lasting effects; a fourth cast is refused until one ends, and casting again never ends an older effect. Instant effects are not counted. Outside encounters only. |
| Augury (2, Wizard) | A 1-minute casting or a Ritual; the cast reveals the GM's ruled omen (`weal`, `woe`, `weal-and-woe` or `indifference`). Each casting after the first since a Long Rest, Ritual or not, has a cumulative 25 percent chance of no answer: a d100 of 25 or less on the second casting, 50 on the third, 75 on the fourth, always on the fifth. It needs divinatory tokens worth 25 GP or more and uses none up. The castings are counted in the caster's saved ledger, which starts again when the class fixture records a new Long Rest; the isolated Cleric and the Sorcerer-or-Wizard cast fixture have no Long Rest, so there the count never resets. Outside encounters only. |
| Divination (4, Wizard) | An Action or a Ritual; the cast reveals the GM's ruled reply. The same cumulative chance of no answer applies, counted separately from Augury. It consumes incense worth 25 GP or more, even when it gives no answer. Outside encounters only. |
| Continual Flame (2, Wizard) | A flame on one object the caster carries, a single item rather than a stack: Bright Light 20 feet and Dim Light 20 feet more, no heat, no fuel, until dispelled. It consumes ruby dust worth 50 GP or more and is saved on the item. An item that already holds a flame is not offered. Dispelling and objects the caster doesn't carry are not played. Outside encounters only. |

**Not taken from the tracker.** Spells whose effect is Disadvantage on a
creature's attack rolls and ability checks (Phantasmal Killer, Bestow Curse) have
no such effect to attach yet. Slow, Fear, Hypnotic Pattern and Confusion need
the multi-creature area work, and Fly, Haste and Invisibility, Mage Armor and
False Life need buff state. Minor Illusion, Detect Thoughts and Comprehend
Languages needed additional scene rulings in this wave.

The isolated fixture now supports [Knock](operations/knock.md) (#1362).
It opens one mundane obstruction or suppresses Arcane Lock for 10 minutes.
The knock is audible up to 300 feet from the target.

## Paladin tracker spells (wave 3)

Part of the Paladin tracker (#2156). Each is a cohort spell: a caster whose
printed list names it casts it through this path. Paladin-list spells here are
Protection from Evil and Good, Purify Food and Drink, Prayer of Healing,
Protection from Poison, Create Food and Water, Raise Dead, Locate Creature and
Dispel Evil and Good. Commune, Flame Strike and Thaumaturgy are Cleric spells, so the Cleric
fixture casts them. Source: SRD 5.2.1 PDF pp. 112-175, adapted.

| Spell | Resolves as |
|---|---|
| Flame Strike (#953) | Area spell: a 10-foot-radius Cylinder at a ruled point within 60 feet. Dexterity save, 5d6 Fire and 5d6 Radiant, half of each on a success; +1d6 of each for every slot level above 5. Each type meets its own Resistance. A character it catches takes both types as one instance of damage. |
| Thaumaturgy (#959) | Cantrip, Verbal. One option per cast: `eyes`, `voice`, `fire`, `tremors` (1 minute) or `hand`, `sound` (instant). At most three one-minute effects live across casts; a fourth is refused, never swapped for an older one. A live `voice` gives Advantage on Charisma (Intimidation) checks and on no other check. Outside encounters only. |
| Commune (#952) | 1 minute or Ritual, incense (no price). The GM's `srd521_commune` ruling holds one to three answers of at most 80 plain characters; the receipt shows them in order. Each casting after the first since a Long Rest risks no answer, 25 percent more each time, as for Divination. Outside encounters only. |
| Protection from Poison (#927) | Magic action, touch, 1 hour. Ends the Poisoned condition from every source through the shared ending adapter and leaves other conditions. For the hour the target has Poison Resistance on its sheet. The Advantage on saves to avoid or end Poisoned is listed on the sheet and kept in `ProtectionFromPoisonSaveAdvantage`; no Edda path asks a character for a saving throw against Poisoned yet. |
| Raise Dead (#947, #948) | 1 hour, a diamond worth 500+ GP consumed, touch, outside encounters only. The target is a character or remains with a recorded death (not old age) of at most 10 days, not counting Gentle Repose days, and a full `srd521_resurrection` ruling: `undead_at_death` false, `spirit_willing` true, `vital_parts_intact` true. Any other ruling, or none, offers nothing and says no more. It returns with 1 Hit Point, ends the Poisoned condition, restores no body part, and gives a character a -4 penalty (`srd521_raise_dead_penalty`) on every D20 Test, as a term in the modifier like Exhaustion's and never as Disadvantage. Each of that character's own completed Long Rests removes one point, and the key goes at 0. A Short Rest, a stopped rest and another creature's rest change nothing. Death Saving Throws take no penalty, as for Exhaustion. NPC remains return with no penalty, since no NPC rolls are tracked. |
| Prayer of Healing (#925, #926) | 10 minutes (`ten-minutes` casting), Verbal, 30 feet, up to five of the owner's characters. One 2d8 plus casting modifier roll, +1d8 per slot level above 2, heals each. Each recipient gets `srd521_prayer_lock` and can't benefit again until its own Long Rest completes. Each recipient that is a class feature fixture also gets the spell's own Short Rest benefit (`ApplyPrayerRestBenefit`): the recovery event a completed Short Rest publishes, so a Paladin regains one expended Channel Divinity use, not all, and Lay On Hands does not refill. No hour passes beyond the casting, a recipient can spend its Hit Dice as in a Short Rest, and no rest is recorded as finished. The caster's own benefit is saved with its build. A recipient that is not a class feature fixture only heals. Outside encounters only. |
| Protection from Evil and Good (#913), Dispel Evil and Good (#942-#944) | Concentration wards. The first needs a Holy Water item (`srd521_id: holy-water`, 25+ GP) it consumes and names one willing recipient; the second is on the caster and needs no priced component. A foe whose pinned stat block is a listed type (Aberration, Celestial, Elemental, Fey, Fiend, Undead; Dispel Evil and Good omits Aberration) has Disadvantage on its attack roll against the ward's holder, read from the casters' saved Concentration. The Charmed and Frightened refusal is `ProtectionBlocksCondition`. Dispel Evil and Good has two later uses, each a Magic action that ends the spell: see [Break Enchantment and Dismissal](#break-enchantment-and-dismissal). |
| Locate Creature (#941) | Magic action, V S M (bloodhound fur), Concentration up to 1 hour, level 4. The choice is `specific` (a creature familiar to you) or `nearest-<type>` for a creature type you have seen within 30 feet, or `sense` again for free while concentrating. Where a creature is comes from the GM's `srd521_locate_creature` ruling on its NPC (`locate-creature-v1`: actors, scene, kind, `familiar`, `seen_within_30_feet`, `distance_feet`, `direction`, `moving`, `heading`, `lead_in_path`, `different_form`); a ruling with any missing or extra field is not read. The receipt gives only a direction and any heading. Beyond 1,000 feet, behind any lead, in a different form (Polymorph) or for a type never seen up close it finds nothing. A search by type never names the creature it finds. Outside the ruled list nothing is known, so nothing is guessed. |
| Create Food and Water (#933) | Magic action, 30 feet, level 3. Needs the GM's `srd521_placement` ruling (visible, unoccupied, at most 30 feet). The receipt states 45 pounds of food, 30 gallons of water, spoilage after 24 hours and no sale value. Edda tracks neither food nor water, so nothing is saved. |
| Purify Food and Drink (#914) | Magic action or Ritual, 10 feet. Reads the GM's `srd521_provisions` ruling: a Sphere of exactly 5 feet within 10 feet and one to twenty entries (`kind`, `taint`, `magical`). Poison and rot leave nonmagical entries and the ruling is rewritten clean; magical entries and creatures are untouched. |

Geas (#945) is listed with the later items below, and [Wish](#wish) has a section of its own.

**Warding Bond (#931).** The bond already ended at 0 Hit Points and on a
dismissal or recast. It also ends for good, in the same transaction as the next
damage to its target, when the two are in different scenes or the target's ruling
places it more than 60 feet away, so it does not resume when they come back
together. A separation that no damage follows is read live, as before.

### Break Enchantment and Dismissal

#943 and #944. Code: `dispel_evil.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`.

While Dispel Evil and Good lasts, its caster can use either of two Magic actions, in or
outside a fight and with no spell slot. Both end the spell and its Concentration, whatever
comes of them. "Such a creature" below is a Celestial, an Elemental, a Fey, a Fiend or an
Undead.

- **Break Enchantment** (`dispel-evil-and-good:break-enchantment`) touches the caster or
  somebody within 5 feet. Every Charmed or Frightened condition whose creator is such a
  creature ends, one at a time through the shared ending adapter; a condition from any
  other creature stays. Edda finds those by itself. The only possession in Edda's rules is
  a player's own [Magic Jar](#magic-jar), so the storyteller says whom such a creature has in
  its power
  (`stats.srd521_evil_hold`); the answer counts for that moment, and for one round of a
  fight. The story then plays the possession's end.
- **Dismissal** (`dispel-evil-and-good:dismissal`) is on a creature the caster can see
  within 5 feet. It needs a known creature type and Charisma save. On a failed save the
  creature leaves the scene and the fight: an Undead for the Shadowfell, a Fey for the
  Feywild, any other for its home plane. One that is at home already stays. An Undead is
  at home only in the Shadowfell and a Fey only in the Feywild. A Celestial, an Elemental
  or a Fiend is away from home on the Material Plane, in the Shadowfell, the Feywild, on
  the Ethereal Plane or on the Astral Plane; on any other plane the storyteller says who is
  at home there (`stats.srd521_natives`). A creature of another type is offered too and
  seems to succeed on its save, so the offer discloses nothing.

**Not played:** in a fight, touching another player's character.

## Paladin tracker spells (later items)

Part of the Paladin tracker (#2156). Source: SRD 5.2.1 PDF, adapted. Beacon of
Hope is a Cleric spell, so the Cleric fixture casts it, and a Devotion Paladin
always has it [prepared](paladin-features.md#oath-of-devotion-spells-877).

| Spell | Resolves as |
|---|---|
| Shield of Faith (#877) | Bonus Action, V S M (a prayer scroll), level 1, Concentration up to 10 minutes. +2 Armor Class on one creature within 60 feet: the caster, one of its owner's characters or a known creature, and in a fight the caster or an ally. |
| Beacon of Hope (#949) | Magic action, V S, level 3, Concentration up to 1 minute. Any number of creatures within 30 feet: the caster, its owner's characters that are not dead, and ruled creatures; in an encounter, the caster and the allies on its side. Each has Advantage on Wisdom saving throws and Death Saving Throws, and every healing die it regains Hit Points from shows its largest face, with the healer's own modifier. The maximum covers Cure Wounds, Healing Word and their Mass forms, Potions of Healing, Second Wind, Wholeness of Body, Uncanny Metabolism, Divine Spark, Land's Aid, Lifedrinker and a foe's Healing Word. A recipient's sheet lists it, and previews of the rolls it changes say so. Damage, Temporary Hit Points and fixed healing are unchanged. The Advantage counts for every Wisdom save of a spell, Spirit Guardians included. Healing worked out from damage dealt (Vampiric Touch) is not a roll, so the maximum doesn't touch it. |
| Geas (#945) | 1 minute, Verbal, level 5, no Concentration, outside encounters only. The GM's `srd521_geas_ruling` (`geas-v1`) names the creature (`target_id`), the `command` (one line, up to 200 characters) and whether it `understands` and whether the command is `suicidal`; without a full ruling the spell is unavailable, so neither a language nor an intent is guessed. The creature must be seen within 60 feet and have a ruled Wisdom save. One that can't understand succeeds, a suicidal command ends the spell, and a stat block that can't be Charmed takes no Geas, all without dice. A failed save saves `srd521_geas` on the creature: 30 days with a level 5 or 6 slot, 365 days with level 7 or 8, no end with level 9. While it holds, the creature joins an encounter Charmed by the caster, so it does not attack them, and a second Geas is not offered. Greater Restoration (`charmed`) ends it by touch between encounters, and Remove Curse ends it at any time. **Damage (#946):** Edda never decides whether a creature obeys. The GM [declares](gm-rulings.md#an-act-against-a-geas) one act that was directly counter to the command, and the caster resolves it with `geas:disobeyed`, which costs no action or slot: 5d10 Psychic damage, at most once each campaign day (midnight to midnight). The act counts only while the Geas lasts and, in an encounter, while the creature still has its Charmed condition. A [Wish](#wish) that duplicates either of them ends it too. When somebody else's magic ends it, the storyteller calls `end_magic` with the creature's name. **Limits:** a casting takes 1 minute, so there is none in a fight, and only a creature or person of the story can be the target, never a player's character. |
| Remove Curse (#937, #938) | Magic action, V S, level 3, touch. It ends every [curse](curses.md) on one creature: all of those recorded on one of the owner's characters, or a creature's Geas, Hexes and, in an encounter, Bestow Curses. Ending a Hex or a Bestow Curse ends the Concentration that held it. A character is offered only when it is cursed. Every creature the caster can touch is offered, so the list never says which one is cursed, and touching one that isn't spends the slot. A cursed magic item that one of the characters is attuned to is offered too: the item keeps its curse, and only its owner's Attunement ends. |
| Daylight (#934) | Magic action, V S, level 3, 1 hour, no Concentration. The GM's `srd521_daylight_ruling` (`daylight-v1`) states the origin within 60 feet with a clear path, who is within 60 feet of it (`bright_ids`) and who is in the 60 feet beyond (`dim_ids`). With `object_id` the origin is a ruled object nobody wears or carries, and `covered` says whether something opaque blocks its light; the ruling is read each time, so covering it later puts the light out. In an encounter with a scene-light ruling the named creatures' spaces are raised to Bright or Dim Light, never lowered. It is sunlight: in an encounter a creature in the 60 feet around the origin that sunlight weakens has its Disadvantage or takes its damage (`game.Sunlit`). The storyteller reads that the sunlight is there. **Darkness:** `darkness_overlap` says whether the sunlight's area overlaps the caster's own Darkness. An overlapped Darkness made with a slot of level 3 or lower is dispelled, one cast into live sunlight ends at once, and a level 4 or higher slot's Darkness stays. Without that ruling either casting is unavailable. `end_magic` ends a Daylight outside a fight. **Limit:** a caster has one Daylight at a time, the latest, and only the caster's own Darkness is measured against it. |

## Obscured areas and sight

A zone's obscurement is read by the shared sight rule (`srd521.CanSee` and
`ConditionAttack`) through the encounter's `Obscurement`. Sleet Storm, Fog Cloud
and Stinking Cloud are Heavily Obscured; Insect Plague and Web are Lightly
Obscured. A creature ruled inside a Heavily Obscured zone can't be seen, as if
its observer were Blinded when trying to see it:

- an attack against it has Disadvantage, and its own attack has Advantage
  against a creature that can't see it, unless that creature is Blinded, which
  already counts;
- the player's attack, a spell attack, Sacred Flame, Hold Person, Blight and
  Acid Arrow don't offer it as a target ("You can't see this target"), and Dodge gives no
  Disadvantage to an attacker it can't see;
- a creature inside still sees out of the zone.

A Lightly Obscured zone changes no attack roll, and its Disadvantage on
sight-based Perception checks is not read in encounters. Blindsight sees through
an area within its range; Truesight sees in Darkness, not through fog. Membership is the ruling,
as for every zone.

**Not modelled.** A ranged spell attack outside an
encounter has no close-combat Disadvantage, since no foe is known. The damage
areas reach creatures, the caster and the caster's own characters; two damage
types on a character are one instance of damage. A
creature's movement into an area is a ruling change, not a step: Edda has no
coordinates. An attack on an unseen creature is not offered.

## Light and sight

Part of #2154 and #2151. The caster's trusted `srd521_scene_light` ruling
(`profile` `scene-light-v1`, `location_id`, `light`: creature ID to `bright`,
`dim` or `dark`) states the light at each creature's space. The engine reads it
each time it settles the encounter and keeps it as `Encounter.Light`, with:

- the player's carried [Light](spell-actions.md#light-on-a-carried-object-264), which raises the light at the
  player's space to Bright and at a foe's space within its reach;
- the player's Darkvision (its sheet senses, the Darkvision spell or
  `srd521_senses`) and Devil's Sight (#1505);
- each foe's stat block Darkvision (the Wolf's and the Brown Bear's).

Between the player and another creature the shared sight rule then treats
Darkness as Heavily Obscured and Dim Light as Lightly Obscured. Darkvision in
range sees Darkness as Dim Light and Dim Light as Bright. Devil's Sight sees
normally in both within 120 feet. A Darkness spell's zone is Heavily Obscured
magical Darkness: Darkvision can't see into it, and Devil's Sight can. A
creature that can't be seen gets the same treatment as one in fog: attacks
against it have Disadvantage, its attacks have Advantage, spells that need sight don't offer it, and
Hellish Rebuke and Uncanny Dodge can't answer its hits. Casting Darkness with
the caster ruled inside dispels a Continual Flame on an object it carries.

An encounter without the ruling reads no light, so stored encounters play as
before. Between two NPCs Edda keeps no sight ruling, so light doesn't change
their attacks. [Dancing Lights and Mage Hand](wizard-cantrips.md) use
explicit scene positions, for any class that has the cantrip.
Sunburst ends a Darkness that lies within its area (#1413).
Blindsight sees within its range whatever the light, for every creature whose stat block has it. Truesight (True Seeing, or a stat block's) sees in Darkness and magical
Darkness within its range, and See Invisibility and Truesight see Invisible
creatures: see the [second wave](#second-spell-coverage-wave).

## Ranger spells

`stats.srd521.casting.spell_cohort` with `profile` `ranger-spell-cohort-isolated-v1`
on a `ranger` build is the isolated Ranger caster. It is separate from the
[class feature Ranger](ranger.md). Its total level is its Ranger level (1 to 20).
It uses Wisdom, the Ranger's half-caster slots (`srd521.RangerSlots`), a d10 Hit
Die with a fixed 6 per later level, and Strength and Dexterity saves. Every
entitled spell must be on the printed Ranger list (`RangerSpellAccess`). The Druid
cantrip Poison Spray also needs `druidic_warrior: true`, which is allowed from
level 2. So the Ranger casts Cure Wounds, Aid, Fog Cloud and the other cohort
spells that are on its list through the code above, with its own Wisdom and
slots. Entries use the same preview and confirmation path and the four shared
cast adapters.

| Spell | Resolves as |
|---|---|
| Longstrider | Touch one creature for each slot level (yourself and your own characters), +10 feet of Speed for 1 hour, no concentration. Saved as `srd521_ranger_effects` on each recipient; the sheet's Speed reads the one cast that governs. Casts don't stack, and an older live one applies again on its own clock when a newer one ends. |
| Barkskin | A Bonus Action, one willing creature: Armor Class 17 when lower, for 1 hour. Applied last on the sheet, so it never lowers a higher Armor Class. |
| Darkvision | One willing creature: Darkvision 150 feet for 8 hours, listed in the sheet's `senses`. It replaces a shorter range. |
| Enhance Ability | Concentration up to 1 hour; `enhance-ability:<ability>` (not Constitution). Advantage on that ability's ability checks for each target (one more target per slot level above 2). Saves and attacks are unchanged. **Limit:** one ability applies to every target of a cast; the source lets each target have its own. |
| Stoneskin | Concentration up to 1 hour, one willing creature, consumes diamond dust recorded at 100+ GP. Resistance to Bludgeoning, Piercing and Slashing, magical sources included, read live from the caster's concentration in the sheet and in the damage path. |
| Goodberry | Ten separate `srd521_goodberry` items you carry, each lasting 24 hours uneaten from creation. Handing one over doesn't restart it. Eating one (#1060) is a Bonus Action that restores 1 Hit Point and a day's food. |
| Find Traps | Learn that a trap is present and the general nature of its danger, never its place. Reads `srd521_trap` rulings (`trap-v1`: `actor_ids`, `location_id`, `distance_feet`, `line_of_sight`, `kind`, `danger`) within 120 feet in line of sight; a `natural` weakness is not a trap. A preview discloses nothing. |
| Poison Spray | An attack cantrip like Fire Bolt: ranged spell attack within 30 feet, 1d12 Poison, more dice at total levels 5, 11 and 17. |
| Entangle | A ruled 20-foot square within 90 feet, concentration up to 1 minute, Difficult Terrain. Each creature in it when you cast, other than you, makes a Strength save (its `strength_save_modifier` in `srd521_spell_defense` must be ruled) or has a source-bound Restrained instance until the spell ends. The Escape action is a Strength (Athletics) check against your spell save DC, as for Web, also [outside a fight](#riders-and-areas-outside-a-fight). A creature entering later is not restrained. |
| Spike Growth | A ruled 20-foot-radius Sphere within 150 feet, concentration up to 10 minutes, Difficult Terrain in an encounter. A creature ruled inside takes 2d4 Piercing damage for every 5 feet it travels on the ground, each step separately, also when it is pushed or dragged; standing there, being ruled in, jumping or flying takes nothing. [Outside a fight](#riders-and-areas-outside-a-fight) the storyteller says who walks over the thorns and who searches the ground first. |
| Silence | An action or a Ritual (`silence:ritual`: 10 minutes longer, no slot). A ruled 20-foot-radius Sphere within 120 feet, concentration up to 10 minutes. The ruling's `creature_ids` and `object_ids` are those **entirely** inside: leave out anything only partly in. They have Immunity to Thunder damage, the creatures are Deafened, and none of them can cast a spell with a Verbal component, a roster foe included. Subtle Spell and spells without a Verbal component still work. A Cleric casts it the same way. **Not played:** sound that only passes through the Sphere. |
| Conjure Animals | A level 3 slot or higher, concentration up to 10 minutes. The storyteller says who is within 10 feet of the pack and whether the caster is within 5 feet of it. In an encounter, a creature that the pack comes that near, or that comes near it or ends its turn there, makes a Dexterity save, at most once a turn: 3d10 Slashing on a failure, none on a success, +1d10 for each slot level above 3. [Areas that move](#areas-that-move) covers moving the pack and the caster's Advantage. A Blinded caster can't cast it and forces no save. `conjure-animals:spare-creature` and `conjure-animals:force-save` choose who saves, with no action. The caster's allies never save. |
| Conjure Woodland Beings | A level 4 slot or higher, concentration up to 10 minutes, a 10-foot Emanation (`creature_ids` of the area ruling). In an encounter, a creature makes a Wisdom save when it is ruled in or ends its turn there, at most once a turn: 5d8 Force, half on a success, +1d8 for each slot level above 4. A Blinded caster forces no save. `conjure-woodland-beings:spare-creature` and `conjure-woodland-beings:force-save` choose who saves. While the spell lasts, `combat-disengage:conjure-woodland-beings` takes Disengage with a Bonus Action (#1045); it spends the Bonus Action and nothing else, and needs the caster's own live concentration on the spell. The web action panel offers it; the TUI has no Disengage command. |
| Alarm | A 1-minute casting or a Ritual (`alarm:audible`, `alarm:mental`, `alarm:ritual-audible`, `alarm:ritual-mental`; the Ritual takes 10 minutes longer and no slot). The ruled cube is up to 20 feet (`size_feet` 1 to 20) within 30 feet; the creatures it names are designated not to set it off. The ward lasts 8 hours and is saved in the caster's entitlement (`alarms`). `AlarmWard.Trigger` says what a creature touching or entering sets off; **nothing calls it yet**, because Edda has no map to move a creature into the area. |
| Hunter's Mark | A Bonus Action, one visible creature within 90 feet, concentration 1 hour (8 hours with a level 3 or 4 slot, 24 with level 5 or more). Every attack roll that hits it adds 1d6 Force, two dice on a Critical Hit, as a separate damage instance: Unarmed Strike and the spell attack cantrips. Not once per turn. **Not played:** the Advantage to find the creature. Moving the mark is `hunters-mark:move`, below. |
| Animal Friendship | Encounter only. One Beast (one more per slot level above 1) makes a Wisdom save or has a source-bound Charmed instance from you. Damage to it ends it. A creature must state `beast` in its defense ruling; one that doesn't is not offered, and `beast: false` is offered like any other, spends the slot and reads as a successful save. The charm ends with the encounter. |
| Pass without Trace | Concentration up to 1 hour. You and the creatures you chose have +10 on Dexterity (Stealth) while inside a 30-foot Emanation. Membership is read live from each character's `srd521_spell_target` ruling (30 feet, not behind Total Cover). No Hide or Invisible condition; no other check changes. |
| Druidcraft | Druid cantrip (Druidic Warrior). Explicit option: `weather` (a Tiny forecast sign for 1 round, only from a ruled `srd521_weather` forecast), `bloom`, `sensory` or `fire`. No damage, no state. |
| Elementalism | Druid cantrip (Druidic Warrior). Explicit option: `air`, `earth`, `fire`, `water`, or `sculpt-<dirt, sand, fire, smoke, mist, water>`. Receipts only: the effect is harmless, nothing persists, and no stone, metal or held door is touched. |
| Produce Flame | Druid cantrip (Druidic Warrior). Casting is a Bonus Action: a flame in the caster's hand for 10 minutes, saved as `flame` in the entitlement (a new cast replaces it). `produce-flame:attack` is a Magic action ranged spell attack within 60 feet for 1d8 Fire (more dice at total levels 5, 11 and 17); it casts nothing, so it needs no components, and the flame stays. `produce-flame:extinguish` dismisses it with no action unless the caster is Incapacitated. |
| Protection from Energy | Concentration up to 1 hour, one willing creature (yourself or your own characters). `protection-from-energy:<acid, cold, fire, lightning or thunder>`; Resistance to that type, read live from the caster's concentration in the sheet and the damage path. Casts of the spell don't combine: the latest governs. |
| Water Breathing and Water Walk | Up to ten willing creatures you can see within 30 feet (your own characters), 24 hours and 1 hour; a Ritual takes no slot. Saved as `srd521_ranger_effects` and listed on the sheet as capabilities that play nothing: water and liquids are not simulated. |
| Nondetection | One willing creature (yourself or your own characters) for 8 hours; consumes diamond dust recorded at 25+ GP. Listed on the sheet like the water spells. **Not played:** places and objects, and what Divination or scrying would then do. |
| Locate Animals or Plants | Name a kind from a fixed list (`bear boar deer snake spider wolf` and the Plants `fern mushroom oak pine`), as an action or a Ritual (`ritual-<kind>`). Reads `srd521_locate_nature` (`locate-nature-v1`: `location_id`, `finds` of `kind`, `direction`, `distance_feet`) and answers the closest of that kind within 5 miles, or none. It never names an individual, and an unreadable ruling finds nothing. |
| Animal Messenger | Level 2 or Ritual, 30 feet, outside encounters. Reads `srd521_messenger` (`animal-messenger-v1`: `location_id`, `destination_id`, `destination_visited`, `distance_miles`, `recipient`, `message` of at most 25 words) and each Beast's `srd521_messenger_beast` (`size`, `beast`, `challenge_rating`, `charisma_save_modifier`, `flies`). Only visible Tiny Beasts are offered; one above Challenge Rating 0 succeeds. A Beast that fails leaves the scene. `animal-messenger:journey` settles ended journeys: it arrives at 25 miles a day (50 flying) within 24 hours, +48 per slot above 2, and `srd521_messenger_arrival` (`cast_id`, `recipient_id`) names who at the destination matches the description; the message is saved on that creature. A journey that doesn't get there in time is lost and the Beast returns. **Not played:** casting in an encounter, and the recipient acting on the message. |
| Meld into Stone | Level 3 or Ritual, touch, 8 hours, no concentration. Reads `srd521_meld_stone` (`meld-stone-v1`: `location_id`, `stone_id`, `name`, `distance_feet`, `fits_body`, `state` of `intact`, `damaged`, `destroyed` or `transmuted`, `exit`). Entry needs a stone within 5 feet that fits the body. **Inside** (`srd521_melded`): no movement, attacks or sight-based checks; spells target only the caster; Perception checks have Disadvantage; foes find nothing to attack. `meld-into-stone:leave` costs 5 feet of movement and ends the spell. **Expulsion:** when the ruling for that stone says it no longer fits (6d6 Force) or is destroyed or transmuted (50 Force), only `meld-into-stone:expelled` is open; it deals the damage, leaves the caster Prone and names `exit` as the closest unoccupied space. Minor damage does nothing. **Not played:** passing time is not tracked beyond the campaign clock. |
| Plant Growth | Level 3, 150 feet, instantaneous. Reads `srd521_plant_growth` (`plant-growth-v1`: `location_id`, `point_distance_feet`, `areas` of `id`, `name`, `occupants`, and `crops` of `id`, `name`, `harvest_pounds`). **Overgrowth** (Action): the caster chooses which ruled plant areas of the 100-foot-radius Sphere grow; the others are excluded. Each foot an occupant moves in one costs 4 feet, in place of Difficult Terrain. No ruled plants means no cast. **Enrichment** (8 hours, outside fights): each ruled crop yields twice its harvest for 365 days, once a year. The yield is saved on the caster (`srd521_enriched_crops`). The storyteller reads which patches are thick and how much each enriched crop yields for how long, gives the harvest with `give_item`, and calls `end_magic` with a patch's name when somebody cuts it down or burns it. |
| Speak with Plants | Self, 10 minutes. Reads `srd521_plant_facts` (`plant-facts-v1`: `location_id`, `events` of `hours_ago`, `event`) and tells what happened in the past day only, or nothing. While it lasts, `speak-with-plants:part-plants` and `:tangle-plants` change the ruled `srd521_plant_growth` areas marked `in_emanation`: parting makes plant Difficult Terrain (`difficult`, overgrown or tangled) ordinary, and tangling makes ordinary ground with plants Difficult. The ground returns when the spell ends. No ruled plants means nothing to change. |
| Wind Wall | An area spell: a ruled wall up to 50 feet long (`size_feet`) within 120 feet, concentration up to 1 minute. The ruling must also state `grounded: true`, one continuous path along the ground. Each creature ruled in it makes a Strength save (its `strength_save_modifier` must be ruled) for 4d8 Bludgeoning, half on a success, +1d8 for each slot level above 3, once, when it appears. While the caster holds it, an ordinary arrow, bolt, bullet or thrown weapon that crosses it misses, even on a natural 20, both from the caster and from a foe. Who is across it is the caster's `srd521_wind_wall_barrier` ruling (`profile` `wind-wall-barrier-v1`, `location_id`, `behind_ids`). Boulders and spell attacks pass. It can be cast in a fight, or before one, and Concentration carries the wall into it. **What it holds back (#1091):** in a fight neither a flying creature of Small size or less nor one in gaseous form gets past it, in either direction and even when something pushes it (`internal/combat/wind.go`). A creature with a Fly Speed counts as flying, and so does a swarm of small flyers. The storyteller reads that the wall keeps out fog, smoke and gases and lifts loose light material. |
| Ensnaring Strike (#1055, #1056) | Encounter only. A Bonus Action, Verbal only, concentration up to 1 minute, cast right after a weapon attack of yours hit, melee or ranged but never an Unarmed Strike, before any other action or movement (the same window as the smites, opened for a Ranger by any weapon hit). The target's `srd521_spell_defense` must rule its `strength_save_modifier`, and its size must be known (the `size` of its `srd521_target` ruling, or its stat block's only size). It makes a Strength saving throw against your spell save DC, with Advantage if it is Large or larger. A success ends the spell at once, Concentration included; a failure gives it a source-bound Restrained instance, which holds while you concentrate (up to 1 minute). At the start of each of its turns it takes 1d6 Piercing for each slot level (1d6 at level 1), and then it spends its action on a Strength (Athletics) check against the same DC; a success ends the spell on it, a failure leaves it Restrained for another turn. See [turn effects](turn-effects.md). **Limits:** the foe's check adds its ruled `strength_save_modifier`, since Edda keeps no Athletics skill for a foe; a foe without that ruling can't try; and "a creature within reach of the target" breaking it free is not offered, because no ally of the player's takes the action. A creature immune to Restrained ends the spell like a success. |
| Shillelagh (#1079) | Druid cantrip (Druidic Warrior). A Bonus Action; Verbal, Somatic and mistletoe (a Druidic Focus replaces it); 1 minute, no concentration, no slot. Target: an equipped Club or Quarterstaff you hold. Saved as `srd521_shillelagh` on the weapon (`cast_id`, `caster_id`, `started_at`, `expires_at`). While it is live, the shared weapon attack rolls that weapon with your spellcasting ability in place of Strength, for the attack and the damage, when that modifier is higher; its damage die is a d8, a d10 from total level 5, a d12 from 11 and 2d6 from 17, in place of the weapon's own (a Critical Hit doubles it); and `+shillelagh-force` on the attack entry makes the damage Force instead of the weapon's type. Casting it again moves it to the new weapon; the 60 seconds end it; and a weapon dropped because you became Incapacitated loses it. **Limit:** the effect is lost only by those; putting the weapon away outside that path is not tracked. |
| Hunter's Mark, move | `hunters-mark:move`: a Bonus Action, no slot and no components. Available only when the marked creature is at 0 Hit Points and the mark is live; the same reason is given for any other case. It marks one visible creature within 90 feet and keeps the cast, its duration and the concentration. |

Gust of Wind (#1061) has its own section, [Gust of Wind](#gust-of-wind).

New trusted facts: `srd521_trap` (above), an optional `beast` and
`strength_save_modifier` in `srd521_spell_defense`, `grounded` in the Wind Wall ruling, and the
Alarm ruling in the caster's `srd521_spell_areas.alarm` (same fields as the other areas). The
caster's own stats also hold `srd521_weather`, `srd521_locate_nature`, `srd521_plant_facts` and
`srd521_wind_wall_barrier`.

## Warlock spells

Part of the Warlock tracker (#2154). Each is a cohort spell the entitled Warlock
casts with a Pact Magic slot. Source: SRD 5.2.1 PDF pp. 140 and 149, adapted.

| Spell | Resolves as |
|---|---|
| Hex (#1608, #1609, #1610) | A Bonus Action, Verbal, Somatic and the petrified eye of a newt (a focus covers it), one creature you can see within 90 feet, concentration up to 1 hour (4 hours with a level 2 slot, 8 hours with level 3 or 4, 24 hours with level 5 or more; a higher slot adds no dice). The cast names an ability (`hex:strength` and the other five). Every attack roll of yours that hits it adds 1d6 Necrotic, two dice on a Critical Hit, as its own damage instance, for weapon hits, Unarmed Strikes and spell attacks (each Eldritch Blast beam adds its own); Hunter's Mark does the same with Force and the two don't share a creature's mark. The creature has Disadvantage on ability checks with the chosen ability: the one check Edda rolls for a creature is its Strength (Athletics) check to break free of Ensnaring Strike, and a Hex that chose Strength gives it Disadvantage. When the cursed creature is at 0 Hit Points, `hex:move` is a Bonus Action that curses a new creature, with no slot, the same cast, ability and duration, and only on a later turn than the one the creature dropped on: the damage that killed it records its campaign second, and a move needs a later one. A creature that dropped without a record (killed by something Edda does not play) moves at once. |
| Bane (#1581) | An Action, Concentration up to 1 minute: up to three creatures you see within 30 feet, one more for each slot level above 1, make a Charisma save (their ruled `charisma_save_modifier` in `srd521_spell_defense`; a creature without one is not offered). See [turn effects](turn-effects.md). Encounter only. |
| Ray of Enfeeblement (#1631, #1632) | An Action, Concentration up to 1 minute: a creature you see within 60 feet makes a Constitution save; it is not a spell attack. See [turn effects](turn-effects.md). Encounter only. |
| Hideous Laughter (#1611, #1612) | An Action, Concentration up to 1 minute: a creature you see within 30 feet, one more for each slot level above 1, makes a Wisdom save or has the Prone and Incapacitated conditions through a source-bound instance. See [turn effects](turn-effects.md). Encounter only. |
| Hellish Rebuke (#1607) | A Reaction, cast only from the window a foe's damaging hit opens. See [reactions to a damaging hit](damage-reactions.md). |
| Darkness (#1282) | An Action, Concentration up to 10 minutes: magical Darkness in a ruled 15-foot-radius Sphere at a point within 60 feet, held as a zone. See [light and sight](#light-and-sight). Making it from an object is not offered. |
| Mind Spike (#1624) | An Action, Somatic only (no Verbal component), one creature you can see within 120 feet, concentration up to 1 hour. A Wisdom saving throw (its ruled `wisdom_save_modifier`): 3d8 Psychic, half on a success, +1d8 for each slot level above 2. The receipt tells a failed save that you always know its location while you concentrate and the two of you share a plane. **Tracking (#1625):** the sheet names the place where the creature is now, and the storyteller is told that it can't hide from you and gains nothing from being Invisible against you. In a fight, a creature you track that turns Invisible doesn't give your attacks against it Disadvantage or its own attacks against you Advantage. Nothing is told while the two of you are on different planes, while an Imprisonment hides it from Divination magic, or once it is dead. Edda tells planes apart only by the Ethereal Plane, the prisons and creatures without a place. No foe takes the Hide action. |
| Befuddlement (#1582, #1583) | An Action: a creature you can see within 150 feet takes 10d12 Psychic damage, half on an Intelligence save. One that fails can't cast spells or take the Magic action, and repeats the save every 30 days. See [Befuddlement](befuddlement.md). |

## First spell-coverage wave

Part of #2151, #2153 and #2163. Source: SRD 5.2.1 PDF pp. 111, 117, 139, 143,
150, 160, 164 and 168-171, adapted under CC-BY-4.0; see
[the conformance notes](srd-5.2.1-conformance.md). These spells are on several
class lists and had no cohort record, so they could be listed but not prepared.
An entitled caster whose printed list names one casts it through the cohort
path. Nothing here grants production casting.

| Spell | What it does |
|---|---|
| Inflict Wounds (1, Cleric) | An Action: a creature in touch (within 5 feet) makes a Constitution save, taking 2d10 Necrotic damage, or half on a success; +1d10 for each slot level above 1. It is an area-table entry like Blight, so it can be cast in an encounter at the foe the encounter declares within 5 feet. |
| Moonbeam (2, Druid) | An Action, Concentration up to 1 minute: a ruled 5-foot-radius Cylinder within 120 feet, Dim Light (Lightly Obscured). A creature in it makes a Constitution save, taking 2d10 Radiant damage, or half on a success; +1d10 for each slot level above 2. It saves again when it enters first on a turn and when it ends its turn there, once per turn, like Insect Plague. [Areas that move](#areas-that-move) covers moving the beam and what it does to a shape-shifted creature. |
| Heal (6, Cleric and Druid) | An Action: one creature regains 70 Hit Points, 10 more for each slot level above 6, and its Blinded, Deafened and Poisoned conditions end from every source through the [condition-ending adapter](source-bound-conditions.md). It also ends a [Befuddlement](befuddlement.md) on a creature. It rolls nothing. Outside fights it reaches the caster, its owner's other characters and every creature the caster can see within 60 feet; in a fight only the caster. |
| Comprehend Languages (1), Speak with Animals (1), See Invisibility (2), Tongues (3), Telepathic Bond (5), True Seeing (6), Jump (1) | A stored timed effect on each recipient that the sheet lists as a capability, like Water Breathing: 1 hour, except Speak with Animals (10 minutes) and Jump (1 minute). Comprehend Languages, Speak with Animals and Telepathic Bond can be cast as a Ritual. Self spells take the caster alone; Tongues, True Seeing and Jump take the caster and its owner's other characters in touch, and Telepathic Bond up to eight in sight within 30 feet. Jump touches one more creature for each slot level above 1 and is a Bonus Action. True Seeing consumes mushroom powder worth 25+ GP (`srd521_id: mushroom-powder`, `value_gp`). Outside encounters only. **Not played:** languages, written text, telepathy, and sight. See Invisibility and True Seeing are sight in an encounter: see the [second wave](#second-spell-coverage-wave). |

**Jump (#1064, #1146)**. Once on each of their own turns, a recipient can
jump 1 to 30 feet for 10 feet of movement. The encounter records the distance
moved and leaves the range to the foe unchanged. The [Ring of Jumping](thief.md)
uses the same movement rule; everybody else has a
[Long Jump](jumps-and-sleight-of-hand.md#jumps). This fixture excludes mounted jumps, dragging,
jumping from Prone and movement that needs an ice ruling.

Choose **Dismiss Jump** in the web action menu or use `/jump dismiss` and
then `/jump dismiss NUMBER` in the terminal. Only the caster can dismiss a
cast. Dismissal costs no action and is unavailable while Incapacitated.
One dismissal ends the selected cast on every recipient. Other casts keep
their own durations.

A trusted `spell-target-v1` ruling can mark willingness private for Jump
with `willing_hidden: true`. The creature still needs an explicit `willing`
value and must be known and within touch. A private refusal spends the
confirmed slot and has no effect on that recipient. The receipt gives no
reason. Public refusals and missing rulings cannot be selected.

Tests include `spell_coverage_test.go`, `spell_coverage_integration_test.go`
and `jump_integration_test.go`.

## Second spell-coverage wave

Part of #2151, #2153, #2154, #2155, #2156, #2157, #2159 and #2161. Source: SRD 5.2.1
PDF pp. 131, 135-136, 141, 143-144, 160, 163 and 166-171, adapted under CC-BY-4.0; see
[the conformance notes](srd-5.2.1-conformance.md). These spells became castable once
the shared Advantage rider, the foe roll modifiers, light and sight and the
repeated-save turn effects existed. An entitled caster whose printed list names one
casts it through the cohort path. Nothing here grants production casting.

| Spell | What it does |
|---|---|
| Guiding Bolt (1, Cleric) | A ranged spell attack within 120 feet: 4d6 Radiant, +1d6 for each slot level above 1; a Critical Hit doubles the dice. A hit gives the [Advantage rider](turn-effects.md#the-advantage-rider): the next attack roll made against the target before the end of the caster's next turn has Advantage, whoever makes it. Outside encounters no turn order ends the rider, so the receipt says so. |
| Faerie Fire (1, Bard and Druid) | A ruled 20-foot Cube within 60 feet, Concentration up to 1 minute. Each creature in it makes a Dexterity save; on a failure the Advantage rider outlines it: attack rolls against it have Advantage for an attacker that can see it, and it can't benefit from the Invisible condition (the instance stays and applies again when the spell ends). Objects in the Cube are outlined in the receipt. |
| Harm (6, Cleric) | One visible creature within 60 feet makes a Constitution save: 14d6 Necrotic on a failure, half on a success; a higher slot adds nothing. On a failure its Hit Point maximum also falls by the Necrotic damage it took, never below 1, until a Long Rest. A creature's reductions are saved as `srd521_hp_max_reductions` on its NPC row (the same `HPMaxReduction` record as a character's), the ruled `max_hp` less them is its maximum, its current Hit Points are capped there, and in an encounter the actor's maximum falls too. A creature the damage kills keeps no reduction. Creatures only; no Edda effect applies a reduction to a character. No Long Rest removes a creature's reduction. |
| Hypnotic Pattern (3, Bard, Sorcerer, Warlock, Wizard) | A ruled 30-foot Cube within 120 feet, Concentration up to 1 minute, Somatic and Material only. Each creature in it that can see the pattern (a Blinded one makes no save) makes a Wisdom save; on a failure it has the Charmed condition by the caster and, while Charmed, an Incapacitated instance of its own and a Speed of 0 (`Conditions.Effects` reads the spell's Charmed instance). Each condition has its own record, so damage ends the spell on that creature and only it, and so does the `shake` option: an action and no slot that shakes the nearest held foe within 5 feet. Ending the Concentration ends all of them. Encounter only for the held creature's turns; a creature outside the encounter saves and the receipt says no turn order is tracked for it. |
| Fear (3, Bard, Sorcerer, Warlock, Wizard) | A 30-foot Cone from the caster, Concentration up to 1 minute. Each creature in the ruled Cone makes a Wisdom save; on a failure it drops what it holds (Edda tracks no object an NPC holds) and has the Frightened condition, which the caster causes. On each of its turns it takes the Dash action and moves away from the caster by the declared path (as Command's Flee does, with the Dash first), unless there is nowhere to move; at the end of a turn that ends without line of sight to the caster it saves again, a success ending the spell on it and only its own Frightened instance. A Heroism immunity applies. |
| Slow (3, Bard, Sorcerer, Wizard) | Up to six of the creatures in a ruled 40-foot Cube within 120 feet (the `target_ids` name which; the rest are not mandatory), Concentration up to 1 minute. Each makes a Wisdom save; on a failure its Speed is halved (Freedom of Movement keeps it), it takes -2 to Armor Class (every attack roll against it, the spell attack included) and to Dexterity saves, it can't take Reactions (no Opportunity Attack) and a Multiattack makes one attack. At the end of each of its turns it saves again; a success ends the spell on it. Encounter only, and only the encounter's foes: an NPC has no Bonus Action or spell, so the turn limit and the Somatic failure below have nothing to act on there. A Slowed *player* (no player action causes it; a test puts the effect on it) is limited too: see [Slow's turn limits](#slows-turn-limits-1402). |
| See Invisibility (2), True Seeing (6) | Real sight in an encounter, read by the shared sight rule. See Invisibility lists a `see-invisibility` sense and True Seeing a `truesight` sense of 120 feet on the sheet. The encounter reads them each time it settles (`SceneLight.SeesInvisible` and `Truesight`, with no light ruling needed): the creature sees Invisible creatures as if they were visible, so an Invisible foe no longer gives it Disadvantage to attack or gives the foe Advantage; Truesight does so within its range only, and also sees in Darkness and in magical Darkness, as Devil's Sight does, but not through fog. A foe with Truesight in its stat block sees an Invisible player. The Invisible condition itself stays and everyone else still can't see it; Blinded sees nothing. **Not played:** visual illusions, true forms of transformed creatures and the Ethereal Plane. |

**Not done.** Spiritual Weapon needs a Bonus Action repeat variant of the Vampiric Touch path
and the spellcasting modifier on a spell's damage. Daylight is listed under
[Paladin tracker spells (later items)](#paladin-tracker-spells-later-items).

Tests: `spell_coverage2_test.go`, `combat/riders_test.go`, `combat/scene_light_test.go` and
`spell_coverage2_integration_test.go`.

## Third spell-coverage wave

Part of #2151 and #2153. Source: SRD 5.2.1 PDF pp. 112, 117, 129, 132, 139 and 150, adapted under
CC-BY-4.0; see [the conformance notes](srd-5.2.1-conformance.md). These spells are cohort spells that
live in the encounter: a caster whose printed list names one casts it through the cohort path.
Nothing here grants production casting.

| Spell | What it does |
|---|---|
| Mirror Image (2) | Self, 1 minute, no Concentration, **encounter only**. Three duplicates (`TurnEffectMirrorImage`, `Amount` left). Each hit on the player by a foe's attack roll rolls a d6 for each duplicate left; any 3 or higher sends the hit to one duplicate, which is destroyed (`duplicate-hit`, no damage, no Reaction window), otherwise the player takes it. A miss rolls nothing. An attacker that is Blinded or perceives the player with Blindsight or Truesight is not fooled (receipt `bypassed`). The spell ends with the last duplicate; casting it again replaces the earlier duplicates. Area damage and other effects ignore the duplicates. |
| Fire Shield (4) | Self, 10 minutes, no Concentration, **encounter only**; a warm shield (Resistance to Cold, 2d8 Fire eruption) or a chill shield (Resistance to Fire, 2d8 Cold). The Resistance joins the encounter's Resistances in the one damage path (`encounterResistances`). A foe that hits the player with a melee attack roll from within 5 feet (the Bandit's Light Crossbow is not melee), including an Opportunity Attack, takes the eruption through its own Resistances; no Reaction is spent. The light is in the preview text only. |
| Expeditious Retreat (1) | Bonus Action, Concentration up to 10 minutes, **encounter only**. The cast takes the Dash action now (the Speed again in movement, no action spent), and while concentrating the Dash can be taken as a Bonus Action (`dash` intent with entry `expeditious-retreat`, the same cost path as Cunning Action). |
| Haste (3) | The caster (the encounter holds one player), Concentration up to 1 minute, **encounter only**. Speed doubled (`EncounterActor.HasteSpell`), +2 Armor Class on every foe attack roll against it, Advantage on Dexterity saving throws it makes through the shared saver, and one extra action each turn, this turn too (`Budget.HasteAction`): one attack of the Attack action (Extra Attack gives none), Dash, Disengage, Hide or Utilize. A Dash, Disengage, Hide or Utilize spends the extra action first. **Utilize (#1351)** is the one Edda plays: using the Signal Whistle (`item-use`, not Fast Hands, which takes the Bonus Action). The item's other Utilize effects stay unavailable until their owners exist, and the Wand of Magic Detection and a Spell Scroll take the Magic action, which the extra action can't pay. The preview says that Haste's extra action pays (cost `haste-action`). **Lethargy (#1352):** when Haste ends, whether Concentration is lost, ended or replaced by another spell, or the minute runs out, the creature gains an Incapacitated instance from the spell (through the shared condition adapter, so it breaks any Concentration the creature then holds) and a Speed of 0 (`EncounterActor.Lethargic`), until the end of its next turn (`TurnEffectLethargy`). A Haste that runs out as the player's turn starts covers that turn; any other ending covers the player's following turn, even when it came during the player's own turn. Casting Haste again while it lasts is no ending, and an encounter that ends takes the lethargy with it (`EndSpellConditions`). A Dexterity save outside the shared saver, such as a declared saving throw, doesn't read the Advantage. |
| Bestow Curse (3) | Touch (a foe the encounter holds within 5 feet), Concentration up to 1 minute, 10 minutes with a level 4 slot. A Wisdom save (the foe's ruled Wisdom save) or one curse of the caster's choice, a turn effect on the foe (`TurnEffectBestowCurse`): **an ability** (`:strength`, `:wisdom`...), Disadvantage on its saving throws with that ability (Edda rolls no NPC ability check); **`:attack`**, Disadvantage on its attack rolls against the player; **`:dodge`**, a Wisdom save at the start of each of its turns or it takes the Dodge action: no action, and attack rolls against it have Disadvantage and its Dexterity saves Advantage until its next turn; **`:necrotic`**, 1d8 Necrotic more (two dice on a Critical Hit) when the player's weapon attack, Unarmed Strike or spell attack hits it. A level 5 or higher slot (#1844) needs no Concentration and lasts 8 hours (level 5 or 6), 24 hours (7 or 8) or until dispelled (9): `BestowCurseDuration` gives the printed span, the cast keeps the caster's Concentration on another spell and starts none, and the turn effect is not tied to Concentration. Edda holds an effect only for an encounter, so such a curse lasts to the end of the encounter (`bestowCurseForeverRounds` stands for "until dispelled"), and the receipt says so. Dispel Magic ends it, and Remove Curse ends any Bestow Curse on a creature the caster touches. The damage of a saving-throw spell adds no Necrotic yet. |
| Confusion (4) | A ruled Sphere (a 10-foot radius, 5 feet more for each slot level above 4; the `srd521_spell_areas` ruling states it) within 90 feet, Concentration up to 1 minute. Each ruled creature makes a Wisdom save. A foe that fails can't take Reactions (no Opportunity Attack) and rolls a d10 at the start of each of its turns: 1 to 6 no action and no move (a 1 also moves it in a random direction, which Edda has no map to apply), 7 or 8 no move and one attack, if the player is within its reach, otherwise no action, 9 or 10 its usual turn. At the end of each of its turns it saves again; a success ends the spell on it. A creature outside the encounter saves and the receipt says no turn order is tracked for it. An ally within a foe's reach is not a candidate for the 7-8 attack. |

Every class that has Dispel Magic casts it with a level 3 or higher slot. A spell above the slot's
level needs a check with the caster's own spellcasting ability (DC 10 plus the spell's level).

It ends [every kind of ongoing spell](#dispel-magic-on-ongoing-spells), in a fight and outside one.

Enlarge/Reduce has [its own section](#enlargereduce); Counterspell's player trigger
(#1277, #1278) is [its own window](foe-roster.md#spells-you-can-answer), which every
spell with components that a foe casts in Edda opens.

### Shield (#1399)

Part of #2151. Source: SRD 5.2.1 PDF p. 161. A level 1 Reaction for the Sorcerer
and the Wizard, Verbal and Somatic. It is cast only from the window that a foe's
hit or its Magic Missile opens, never with `spell-cast` (the refusal says so).

When a foe's attack roll hits the player (not a miss, and not a hit sent to a
Mirror Image duplicate) and the player has its Reaction, is not Incapacitated,
has no live Shield and could cast Shield (entitled and prepared, a slot of
level 1 or higher, the components), the foe's action stops before any damage and
waits. The encounter saves the hit as `reaction.pending.shield`: the attack, the
attack its action resumes from and the Armor Class its total met. A Deflect
Attacks, Uncanny Dodge or Cutting Words window, which a character that has one of
them is offered first, takes the place of this one: the three hit windows do
not wait together.

| Answer | Action | Cost |
|---|---|---|
| Shield | `combat-shield` with `slot_level` | Reaction and one spell slot |
| Decline | `combat-decline-reaction` | none |

Shield adds 5 to the Armor Class the waiting hit met, so the hit becomes a
miss with no damage when its total is below it, unless the d20 was a natural 20
(and a Prone condition the hit gave is taken back). The bonus is a turn effect
on the player (`TurnEffectShield`, read by `Encounter.ArmorBonus` beside Haste),
and it ends as the player's next turn starts, so it covers the rest of a
Multiattack and later foes' turns. A recast while it lasts is not offered. The
slot is spent through the shared cohort cast (Pact Magic and slot-less rules as
for every spell); the receipt is a cohort cast receipt, and the hit's receipt
carries `shield` (Armor Class before and after, outcome before and after). The
web action menu and the reaction panel offer Shield with the lowest slot level
left; the terminal takes `/fight shield SLOT`.

A foe's Opportunity Attack hit opens the same window, on the player's own turn (see
[opportunity attacks](opportunity-attacks.md#answering-the-hit)).

**Magic Missile.** While a foe's [Magic Missile](foe-roster.md#the-night-hags-magic-missile)
waits, `combat-shield` answers it: the player takes no damage from it, and has the
Armor Class for as long as after a hit. A foe casts no Magic Missile at a player whose
Shield is live.

Tests: `spell_coverage3_test.go`, `shield_spell_test.go`, `shield_integration_test.go`, `haste_utilize_integration_test.go`, `combat/spell_buffs_test.go`, `combat/shield_test.go`, `engine/spell_coverage3_test.go` and
`spell_coverage3_integration_test.go`.

## Fourth spell-coverage wave

Part of #2151, #2153, #2154, #2155, #2156 and #2163. Source: SRD 5.2.1 PDF pp. 113,
129, 130, 132, 141, 165, 174-175 and the entries for Fire Storm, Grease, Meteor
Swarm and Weird, adapted under CC-BY-4.0; see
[the conformance notes](srd-5.2.1-conformance.md). Each is a cohort spell: a
caster whose printed list names one casts it through the cohort path. Nothing
here grants production casting. The wave adds timed ground zones, a blade turn
effect and a soft landing for declared falls.

| Spell | What it does |
|---|---|
| Starry Wisp (cantrip, Bard and Druid) | A ranged spell attack against a creature or object within 60 feet: 1d8 Radiant, one more die at total levels 5, 11 and 17. A hit outlines a creature until the end of the caster's next turn (`TurnEffectOutlined`): it sheds Dim Light in a 10-foot radius and can't benefit from the Invisible condition (the instance stays and applies again afterwards). The rider gives no Advantage. Outside an encounter no turn order ends it, so the receipt says so. |
| Ice Knife (1, Druid, Sorcerer and Wizard) | A ranged spell attack within 60 feet for 1d10 Piercing whatever the slot, then, hit or miss, a burst on the target. The cast needs the ruled attack target and a `srd521_spell_areas` ruling for `ice-knife`: a 5-foot-radius Sphere that names the target and everyone within 5 feet of it. Each makes a Dexterity save and takes 2d6 Cold on a failure and none on a success, 1d6 more for each slot level above 1. No Verbal component. |
| Flame Blade (2, Druid and Sorcerer) | **Encounter only.** A Bonus Action, Concentration up to 10 minutes: a blade fills the free hand and sheds Bright Light 10 feet and Dim Light 10 feet more (`TurnEffectFlameBlade`, `Amount` the slot). `flame-blade:repeat` is the Magic action strike: a melee spell attack within 5 feet for 3d6 Fire plus the spellcasting modifier (not doubled on a Critical Hit), 1d6 more for each slot level above 2, with no slot. `flame-blade:release` lets go of the blade with no action and the spell goes on; `flame-blade:reinvoke` calls it back with a Bonus Action. The effect ends with the Concentration. |
| Fire Storm (7, Cleric, Druid and Sorcerer) | A `srd521_spell_areas` ruling for up to ten contiguous 10-foot cubes within 150 feet; its size is the cubes' edges laid end to end, 10 to 100 feet. Dexterity save, 7d10 Fire, half on a success, nothing for a higher slot. Unworn, uncarried nonmagical objects the ruling names take the damage as receipt text, and flammable ones burn; an object must state `magical`. |
| Meteor Swarm (9, Sorcerer and Wizard) | One ruling names everyone in any of the four 40-foot-radius Spheres within 1 mile, each once. Dexterity save, 20d6 Fire and 20d6 Bludgeoning, half of each on a success. Objects as for Fire Storm. A character it catches takes both types as one instance of damage. |
| Weird (9, Warlock and Wizard) | A 30-foot-radius Sphere within 120 feet, Concentration up to 1 minute. Wisdom save: 10d10 Psychic on a failure, half on a success. A creature that fails and survives also has a Frightened instance from the spell, and at the end of each of its turns saves again (`TurnEffectWeird`): a failure takes 5d10 Psychic, a success ends the spell on it and removes only its own Frightened instance. A creature outside the encounter has no turn to repeat it on, and the receipt says so. |
| Grease (1, Sorcerer and Wizard) | A ruled 10-foot square within 60 feet for 1 minute, no Concentration, Difficult Terrain. Each standing creature makes a Dexterity save when it appears and falls Prone on a failure. A creature that enters first on a turn or ends its turn there saves the same way. The spell ending doesn't stand a creature up. |
| Zone of Truth (2, Bard, Cleric and Paladin) | A ruled 15-foot-radius Sphere within 60 feet for 10 minutes, no Concentration. A creature in it when it appears, that enters first on a turn or that starts its turn there makes a Charisma save (its ruled `charisma_save_modifier` must be stated, or the area is not offered). A failure can't speak a deliberate lie inside; the caster's receipt says who failed. Edda reads no mind: the GM judges what a lie is. |
| Feather Fall (1, Bard, Sorcerer and Wizard) | A Reaction when the caster or a character it sees within 60 feet falls, up to five at once. **Outside encounters only**, where falls are declared: it targets characters with a declared fall waiting to resolve (see [declared fall](declared-fall.md)). Each gets `srd521_feather_fall` for 1 minute. When its declared fall resolves in that minute it lands without rolling: no damage, no Prone from the fall, no water check or Slow Fall, and the effect ends. A fall of more than 600 feet (ten rounds at 60 feet) outlasts the minute and is rolled as usual. |

**Ground zones.** Grease and Zone of Truth are zones no Concentration owns. The
encounter keeps them in `Ground`, beside the Concentration's own `Zone`, each
with its end round and turn. They share the zone rules: membership is the
caster's ruling, read again at each confirmed action; a creature that the
ruling now names has entered and saves once for the turn; Difficult Terrain
costs 5 extra feet. A new cast of the same spell by the same caster replaces
its earlier one. They end when their span runs out; they live in the encounter and nowhere else.

**Not modelled.** Grease and Zone of Truth outside an encounter save once and
are not tracked afterwards. Zone of Truth's lie is the GM's judgement, not an
engine check. Flame Blade's free hand isn't tracked, so casting it with full
hands isn't refused. Weird's and Meteor Swarm's targets come from rulings, not
geometry.

Tests: `spell_coverage4_test.go`, `spell_coverage4_integration_test.go`.

## Fifth wave: Sorcerer spell items (#2151)

Part of the Sorcerer tracker (#2151): #1288, #1307, #1402 and the rule functions
for #1336 and #1345. Source: SRD 5.2.1 PDF pp. 123, 127-128, 133-134, 136-137 and
163, CC-BY-4.0; the facts and restrictions are Edda adaptations (see
[conformance](srd-5.2.1-conformance.md)). The spells are cohort spells, so a
caster whose printed list names one casts it through the spell cohort path. Code:
`spell_coverage5.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`. Nothing here grants production casting, and no player can
reach the isolated fixtures.

| Spell | Resolves as |
|---|---|
| Detect Thoughts (2, Bard, Sorcerer, Wizard) | Concentration up to 1 minute, a Copper Piece from the caster's recorded coins (not used up). The cast is Sense Thoughts: it senses whether thoughts of creatures that know a language or are telepathic are within 30 feet. It reads `srd521_sense` NPC rows with `sense: "thoughts"`, `kind` `language` or `telepathy` (`none` is not sensed), `distance_feet` and a `barrier`: `none`, or `<material>:<inches>`. One foot of stone, dirt or wood, one inch of metal and any thin lead block it; 1 inch of wood does not. An unreadable barrier is not guessed. The receipt says how many creatures, never which, where, or what they think, and the preview discloses nothing. `detect-thoughts:sense` senses again with a Magic action and no slot, while the Concentration lasts. Ending the Concentration ends the sensing and nothing else. [Read Thoughts and probing a mind](gm-rulings.md#detect-thoughts-private-surface-reading) use answers the owner writes. Outside encounters only. |
| Enlarge/Reduce (2, Bard, Druid, Sorcerer, Wizard) | A creature or an object within 30 feet grows or shrinks by one size, with Concentration for up to 1 minute. See [Enlarge/Reduce](#enlargereduce). |

### Slow's turn limits (#1402)

A Slowed creature takes an action or a Bonus Action on its turn, not both, makes
one attack with the Attack action, and a spell of its own with a Somatic component
fails 25 percent of the time (a d100 of 25 or less). No player action slows the
player, since a foe casts no Slow, so this is a rules-only path: a test puts the
effect on the player, and `Encounter.Spend` then refuses the second of the two
(`srd521.SlowTurnRefusal`) and limits the Attack action to one attack. A cast spends
its slot, action and components before the draw. On a failure nothing starts or is
dealt, the Concentration it would have replaced stays, and nothing is refunded; the
receipt keeps the draw (`slow_cast`). A spell without a Somatic component, or one
cast with Subtle Spell, draws nothing. Edda's old d20 next-turn delay is not the rule.

### Rule function with no caller (#1345)

- **Globe of Invulnerability.** `srd521.GlobeBlocks` says a spell of level 5 or less (one more
  for each slot level above 6) cast from outside the 10-foot Emanation does not affect a creature
  inside; a spell cast from inside, a higher spell, an attack that is not a spell and a target
  outside are not stopped. Edda has no map to say who is inside an immobile barrier, so the spell is
  not a cohort spell and nothing calls the function.

True Strike (#1429) makes a weapon attack inside a cast. Any class that has the cantrip uses it, with
its own spellcasting ability and a weapon it is proficient with. A weapon known only through Pact of
the Blade is not accepted yet.

Tests: `spell_coverage5_test.go` and `sorcerer_spells_wave2_integration_test.go`.

## Sixth wave: Wizard spell items (#2153)

Part of the Wizard tracker (#2153): #1896 and #1853. Source: SRD 5.2.1 PDF pp. 118 and 143,
CC-BY-4.0; the facts and restrictions are Edda adaptations (see
[conformance](srd-5.2.1-conformance.md)). The spells are cohort spells, so a caster whose
printed list names one casts it through the spell cohort path. Code: `spell_coverage6.go` in
`internal/rules/srd521` and `internal/game`, `foe_roll_spells.go` and `minor_elementals.go` in
`internal/engine`. Nothing here grants production casting, and no player can reach the isolated
fixtures.

| Spell | Resolves as |
|---|---|
| Irresistible Dance (6, Bard, Wizard), initial and repeated saves (#1896, #1897) | Action, Verbal only, 30 feet, Concentration up to 1 minute, in a fight and [outside one](#held-spells). One creature the caster sees makes a Wisdom saving throw against the spell save DC, like Bane and Bestow Curse (`IsFoeRollSpell`). On a success it dances comically until the end of its next turn and spends all its movement dancing in place. A turn effect (`TurnEffectDance`) and `EncounterActor.Dancing` hold its Speed at 0, so its next turn has no movement, and both end as that turn does. A second cast does not extend it. On a **failed save**, a susceptible foe becomes Charmed by the caster and dances in place. Its attacks and Dexterity saves have Disadvantage. Attacks against it have Advantage. The foe spends its action to repeat the Wisdom save. Success ends the dance and its source-linked charm. The encounter fixture covers concentration replacement and expiry. The isolated Wizard has no voluntary end control. |
| Conjure Minor Elementals (4, Druid, Wizard), extra damage (#1853) | Action, Self, Verbal and Somatic, Concentration up to 10 minutes, **encounter only**. The cast saves the Concentration with the slot level as its `choice`. While it lasts, every attack of the caster that hits a creature within 15 feet (the encounter's ruled distance, 15 feet inclusive) deals an extra 2d8 damage, 1d8 more for each slot level above 4, doubled on a Critical Hit: weapon attacks, spell attack rolls and Unarmed Strikes. The damage is Fire until the caster chooses another type with `conjure-minor-elementals:strike-with-<type>` (Acid, Cold, Fire or Lightning; no action and no slot, as often as they like), which the `choice` keeps after the slot level (`5:cold`). A weapon attack can name its own type (`+elemental-acid`, `+elemental-cold`, `+elemental-fire` or `+elemental-lightning` after the item ID), for that attack only. The extra damage is its own damage part (`minor_elementals` on the receipt of a weapon or Unarmed attack), so the target's Resistance applies to it alone. A type named without a live spell is refused in the preview; a hit outside the Emanation and a miss add nothing. The elemental spirits (#1855) are not shown. The Emanation's [difficult terrain](gm-rulings.md#conjure-minor-elementals-ground-in-the-emanation) is played (#1854). |

Tests: `spell_coverage6_test.go`, `internal/combat/spell_buffs_test.go` and
`wizard_spells_integration_test.go` (PostgreSQL: inert preview, rollback, race, replay).

## Seventh wave: Sorcerer spell items (#2151)

Part of the Sorcerer tracker (#2151): #1299, #1296, #1387–#1390 and #1302. Source: SRD 5.2.1 PDF
pp. 125-126, 144-145 and 154-155, CC-BY-4.0; the facts and restrictions are Edda adaptations (see
[conformance](srd-5.2.1-conformance.md)). The spells are cohort spells, so a caster whose printed
list names one casts it through the spell cohort path. Code: `spell_coverage7.go` in
`internal/rules/srd521`, `internal/game` and (for Prismatic Spray) `internal/engine`; Dominate
reuses the Concentration afflictions of Charm Monster (`confirmAffliction`). Nothing here grants
production casting, and no player can reach the isolated fixtures.

| Spell | Resolves as |
|---|---|
| Dominate Beast (4, Druid, Ranger, Sorcerer), charm (#1047) | Action, V and S, 60 feet, in a fight and [outside one](#held-spells). One Beast the caster sees (a creature with no `beast` statement is not offered; one ruled not a Beast looks like a success, rolls nothing and the slot is spent) makes a Wisdom saving throw with **Advantage**. A failure gives a Charmed instance tied to the caster and the Concentration: 1 minute (level 4), 10 minutes (5), 1 hour (6), 8 hours (7 or higher). Each confirmed action that damages the Beast makes it repeat the save, once, with Advantage; a success ends the charm. It makes no save at the end of its turns. **Commands (#1048),** on your turn with no action: `command-approach` (come within 5 feet of you), `command-away`, `command-halt` and `command-attack` (a chosen creature ruled within 5 feet of the Beast). The Beast follows the command on its next turn. After that it takes the Dodge action until you command it again. `command-reaction` spends your Reaction and the Beast's for one immediate attack on such a creature. These are the only commands in a fight. Outside one the player gives any order in the story. |
| Dominate Person (5, Bard, Sorcerer, Wizard), charm (#1299) | Action, V and S, 60 feet, in a fight and [outside one](#held-spells). One Humanoid the caster sees (a type left unstated is not offered; a ruled non-Humanoid looks like a success, rolls nothing and the slot is spent) makes a Wisdom saving throw, with **Advantage** while the caster or its allies fight it, which an active encounter means (two d20). A failure gives a Charmed instance bound to the cast and to the caster (`Source` Dominate Person, `Creator` the caster), tied to the Concentration. The Concentration and the charm last the span the slot gives: 1 minute (level 5), 10 minutes (6), 1 hour (7), 8 hours (8 or 9). The charm ends with the Concentration, and the Charmed foe takes its turn without attacking its charmer. Its commands (#1300) and the save it repeats whenever it takes damage (#1301) are those of Dominate Beast. |
| Dominate Monster (8, Bard, Sorcerer, Warlock, Wizard), charm (#1296) | The same for any creature, at level 8: no type is needed. 1 hour with a level 8 slot and 8 hours with a level 9 slot; never the 1 minute of Dominate Person. Its commands (#1297) and the save after damage (#1298) are those of Dominate Beast. |
| Prismatic Spray (7, Bard, Sorcerer, Wizard), #1387–#1390 | Action, V and S, Self. Each creature in the ruled 60-foot Cone rolls a d8 and makes one Dexterity save. An 8 selects two rays. See [ruling and resolving Prismatic Spray](operations/prismatic-spray.md). |
| Dragon's Breath (2, Sorcerer, Wizard), grant and breath (#1302, #1303) | Bonus Action, V, S and a hot pepper, Touch, Concentration up to 1 minute. The cast **requires a type**: `dragons-breath:acid`, `:cold`, `:fire`, `:lightning` or `:poison` (Thunder is refused). Choose yourself or a willing owned character in touch range. The recipient uses its own action and the caster's save DC. The type and the recipient are saved in the Concentration (`choice`, `recipient_ids`), so a forged or changed record reads as no breath. `dragons-breath:repeat` is the exhalation: a Magic action, no slot, a ruled 15-foot Cone (`srd521_spell_areas` for `dragons-breath`, distance 0). Each creature the ruling names, a character or not and friend or foe, makes a Dexterity saving throw and takes 3d6 of the chosen type on a failure and half on a success, 1d6 more for each slot level above 2 (the slot of the cast). The type is fixed at the cast; the breath is not free and needs the live Concentration. The Draconic Sorcerer's always-prepared Dragon's Breath casts the same way. |

Levitate (#1364) is **rules-only, with no caller**: `ResolveLevitate`, `LevitateAltitudeChange` and
`LevitateEnds` decide from stated facts. A creature or loose object of 500 pounds or less within
60 feet rises up to 20 feet; an unwilling creature that succeeds on its Constitution save is
unaffected; the caster changes altitude by up to 20 feet on its own turn, a creature's own as part
of its move and another target's with a Magic action while within range; the ending floats gently
to the ground with no fall. Levitate needs its own movement, height and object weight
rulings. The Fly landing ruling does not authorize it.

Flame Blade's manifest (#1327) was already in main (the fourth wave, above): the blade, its Bright
and Dim Light, `flame-blade:release` (no action, the spell goes on), `flame-blade:reinvoke` (a Bonus
Action, no slot) and the Magic action strike with the spellcasting modifier and no invented weapon
proficiency are `spell_coverage4.go` and `confirmCoverage4`, tested by `TestIntegrationFlameBlade`.

Tests: `spell_coverage7_test.go` and `sorcerer_spells_wave3_integration_test.go` (PostgreSQL: inert
preview, rollback, race, replay).

## Find Steed

`find-steed` summons the caster's steed; its choices, the steed's Bonus Action
and Faithful Steed are in [summoned creatures](summons.md#find-steed-918-921-and-faithful-steed-869).
A prepared Paladin casts it; the terminal uses `/spell find-steed:celestial slot=2`.

## Guardian of Faith (#950, #951)

`guardian-of-faith` is a level 4 Cleric spell: an action, Verbal only, 30 feet,
8 hours, no Concentration. The guardian is not a creature, so it has no Hit
Points, Armor Class or attacks and nothing can harm it. It is saved on the
caster with the damage it has dealt; casting it again replaces it.

The GM's ruling, in the caster's stats, says where it goes and who is near it:
`srd521_guardian_scene` is
`{"profile":"guardian-scene-v1","location_id":...,"space":{"distance_feet":N,"line_of_sight":true,"unoccupied":true},"within_10_feet_ids":[...]}`.

In an encounter at its location, an enemy that comes within 10 feet for the
first time on a turn, or starts its turn there, makes a Dexterity save: 20
Radiant damage, or 10 on a success, and only once a turn. Allies and you are
never struck. It vanishes once the damage dealt reaches 60; the last strike is
not reduced to fit. An enemy already beside it when it appears, or when the
encounter starts, has not moved there, but it saves when it starts its turn,
including the encounter's first turn. An enemy whose Dexterity save the GM has
not ruled is noted and not struck. Outside an encounter it strikes nothing.

An [Oath of Devotion](paladin-features.md#oath-of-devotion-spells-877) Paladin has
it always prepared from level 13, with its own save DC.

## Clouds, walls, lightning, suggestions and a floating weapon

Eleven spells that the class lists print and no earlier wave built (#2349 F05 and parts of F08 to
F10; #2151). Source: SRD 5.2.1 PDF pp. 113-114, 116, 124, 142, 148, 164-166 and 172-173, CC-BY-4.0;
the facts and restrictions are Edda adaptations (see [conformance](srd-5.2.1-conformance.md)). Any
caster whose list prints one casts it, in or out of an encounter unless the table says otherwise.
Code: `list_spells.go` in `internal/rules/srd521`, `internal/game` and `internal/engine`.

| Spell | Resolves as |
|---|---|
| Spirit Guardians (3, Cleric) | Concentration up to 10 minutes. The zone follows the caster and reads each foe's distance in the encounter, so it needs no area ruling. Its damage is Radiant, or Necrotic when the character's saved alignment is evil. Allies are always spared. `spirit-guardians:spare-foes` is the same cast with the foes you designate as unaffected. The older [isolated fixture](spirit-guardians.md) keeps its own path. |
| Call Lightning (3, Druid) | Concentration up to 10 minutes. Each bolt has a ruled area of its own. `call-lightning:repeat` calls another with a Magic action and no slot. The area form of the cast asks whether the caster is outdoors in a storm; heavy rain in the [scene's weather](gm-rulings.md) makes that yes until the storyteller says otherwise. If so, this bolt and every later one of the cast deal 1d10 more. |
| Cloudkill (5, Sorcerer, Wizard), Incendiary Cloud (8, Druid, Sorcerer, Wizard) | A Heavily Obscured 20-foot-radius Sphere. It rolls 10 feet away at the start of each of the caster's turns: the game says so and asks the owner who stands in it now, and a creature it rolls onto saves then. `cloudkill:disperse` and `incendiary-cloud:disperse` end the spell once the owner rules that a strong wind reaches it. |
| Wall of Fire (4, Druid, Sorcerer, Wizard) | Creatures in it save as it appears. Later damage allows no save: when a creature enters the wall, and when it ends its turn in the wall or within 10 feet of the hot side. Both can happen on one turn. The owner names the creatures by the hot side (`near_ids`). |
| Blade Barrier (6, Cleric) | Difficult Terrain. A creature saves as it appears, when it enters and when it ends its turn there, once per turn. A higher slot adds nothing. |
| Wall of Thorns (6, Druid) | As Blade Barrier, but each foot through it costs 4 feet of movement, the first damage is Piercing and later damage is Slashing. |
| Dissonant Whispers (1, Bard) | On a failed save the creature also spends its Reaction to move away from the caster, up to its Speed. When that takes a creature 5 feet away out of the caster's reach, the caster is asked about an Opportunity Attack first. |
| Suggestion (2, Bard, Sorcerer, Warlock, Wizard), Mass Suggestion (6, Bard, Sorcerer, Wizard) | In a fight the cast takes `:suggest-leave` (the creature goes away on each of its turns), `:suggest-wait` (it stays put and does nothing) or `:suggest-words`, a suggestion in the player's own words. [Outside a fight](#held-spells) it takes only the last. Damage from the caster ends it on that creature, with no new save. A fight gives no Advantage on the save. |
| Spiritual Weapon (2, Cleric) | A Bonus Action. The weapon attacks a creature up to 65 feet from the caster, and cover from the caster doesn't count. `spiritual-weapon:repeat` moves it and attacks again with a Bonus Action and no slot. While nobody has moved it can attack the same creature. After that the owner says whom it can reach. |

Two answers of the owner are new, both on the caster:

- `near_ids` in a Wall of Fire's `srd521_spell_areas` ruling: the creatures within 10 feet of the hot
  side and not in the wall. A Wall of Fire without it isn't cast.
- `srd521_spiritual_weapon_reach`: `profile` (`srd521-spiritual-weapon-reach-v1`), `location_id`,
  `cast_id`, `pose` and `creature_ids`. Edda itself writes `srd521_spiritual_weapon`, the creature the
  weapon last attacked.

**Not modelled.**

- Any other suggestion, one that is completed before the spell ends, and whether the creature hears
  and understands the caster.
- The sight and cover that the walls block. The owner rules both for each creature.

Tests: `list_spells_test.go` and `list_spells_integration_test.go`.

## A spirit that seizes and a bead that waits

Two areas that force no save when they appear. Source: SRD 5.2.1 PDF pp. 118-119 and 122,
CC-BY-4.0; the facts and restrictions are Edda adaptations. Items: #1850-#1852 and
#1283-#1285. Code: `waiting_spells.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`, and `spell_effects.go` in `internal/combat`.

| Spell | Resolves as |
|---|---|
| Conjure Elemental (5, Druid, Wizard) | Concentration up to 10 minutes. The choice is the element: `elemental-air` (Lightning), `elemental-earth` (Thunder), `elemental-fire` (Fire) or `elemental-water` (Cold). The spirit doesn't move. While it holds nobody, a creature that the caster can see makes a Dexterity save when it enters the spirit's space or starts its turn within 5 feet of it. On a failure it takes 8d8 damage and is Restrained. It saves again at the start of each of its turns: 4d8 damage on a failure, and free on a success. Both gain 1d8 for each slot level above 5. |
| Delayed Blast Fireball (7, Sorcerer, Wizard) | Concentration up to 1 minute. The bead explodes when the spell ends: 12d6 Fire damage within 20 feet, or half on a Dexterity save. It gains 1d6 each time the caster's turn ends, and 1d6 for each slot level above 7. Flammable objects that nobody wears or carries start burning. |

- **The spirit** spares the caster and their allies. `conjure-elemental:spare-creature` also
  spares creatures that the caster names.
- **The bead** has two later uses, both without an action or a slot. `detonate` ends the spell.
  `touch-bead` asks who touches it and what they do with it: on a failed Dexterity save it
  explodes, and on a success the creature leaves it or throws it up to 40 feet.
- **In a fight** the bead also explodes when its caster loses Concentration or its minute runs
  out. Outside a fight it grows by 1d6 every 6 seconds.
- **Features.** Careful Spell, Sculpt Spells and Transmuted Spell are chosen at the cast and
  apply when the bead explodes. Empowered Spell and Heightened Spell are refused, since the
  cast rolls no damage and no save. Empowered Evocation adds to the explosion.
- While a bead glows, its caster can't start another Concentration spell, a Ritual or a long
  casting. They make the bead explode first.

Limits:

- Outside a fight a bead whose spell runs out or is broken explodes only in the story.
- An explosion uses the last ruling of who stands around the bead. In a fight it hurts only
  creatures of that fight, and it doesn't happen when the same action ends the fight.
- A thrown bead's landing asks nobody for cover.
- The spirit's hold has no Escape action, as in the SRD.

Tests: `waiting_spells_test.go` in `internal/rules/srd521` and `internal/combat`, and
`waiting_spells_integration_test.go`.

## Reverse Gravity

Source: SRD 5.2.1 PDF p. 159, CC-BY-4.0; the restrictions are Edda adaptations. Items:
#1391-#1393. Code: `gravity_spell.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`, and `gravity.go` in `internal/combat`.

A level 7 spell of Druids, Sorcerers and Wizards: Concentration up to 1 minute, on a
50-foot-radius, 100-foot-high Cylinder within 100 feet. Its area form asks who is in it,
who of them can reach something fixed to hold on to, and how many feet up the ceiling is
(100 when there is none).

- **Falling up.** Everyone in the area falls up to its top. Whoever can reach something
  fixed makes a Dexterity save first, and on a success holds on and stays. There is no
  save without something to hold on to.
- **A ceiling** deals the damage of a fall from that height, 1d6 Bludgeoning for every 10
  feet, and the creature lands Prone. It can stand up and walk there. At 100 feet nothing
  stops it, and it hangs in the air without taking damage.
- **Falling back.** When the spell ends, whoever is up there falls down and takes the
  damage of that fall. The same happens to a creature that leaves the area, when the
  storyteller rules it again.
- **Later turns.** In a fight a creature that comes into the area falls up too, after the
  same save if it can reach something fixed. A creature that flies doesn't fall then, and
  neither does it fall when the spell ends.
- **Outside a fight** the cast and its damage are played, and so are the falls when the
  caster ends their Concentration. The caster can't start another Concentration spell
  before that.
- A ride ends when something takes the rider or the mount up into the air. This also goes
  for Levitate, Telekinesis and falls.

Limits:

- Who stands in the area, who can reach something fixed and where the ceiling is are the
  storyteller's answers. Loose objects are only told.
- Whoever holds on can't walk without a Fly Speed: they would fall up. This is a reading of
  the spell and not a condition.
- A creature that flies falls up as well when the spell is cast on it, as the SRD exempts
  only those that hold on.
- No Reaction, such as Feather Fall or Slow Fall, answers these falls.
- Outside a fight a spell that runs out or is broken lets everyone fall only in the story.
  So does a fight that ends while the spell lasts.
- Walls and barriers count everyone as standing on the ground.
- Casting it again while it lasts first applies the new ruling to the old area.
- Careful, Empowered and Heightened Spell are refused.

Tests: `gravity_spell_test.go` in `internal/rules/srd521` and `internal/game`,
`gravity_test.go` in `internal/combat`, and `gravity_spell_integration_test.go`.

## Gust of Wind

Source: SRD 5.2.1 PDF p. 138, CC-BY-4.0; the restrictions are Edda adaptations. Item: #1061.
Code: `wind_spell.go` in `internal/rules/srd521`, `internal/game` and `internal/engine`, and
`wind.go` in `internal/combat`.

A level 2 spell of Druids, Rangers, Sorcerers and Wizards: Concentration up to 1 minute, in a
Line from the caster, 60 feet long and 10 feet wide. Its area form asks who is in the Line
and how many lanterns and other protected flames are in it.

- **The push.** Each creature in the Line makes a Strength save when the spell is cast. On a
  failure it is pushed 15 feet away from the caster. In a fight its distance changes, and it
  stops at a wall or a barrier. Outside a fight the push is told.
- **Later turns.** A creature that ends its turn in the Line saves again. Moving closer to
  the caster costs 1 extra foot for each foot. A creature that the wind has blown past 60
  feet is out of the Line.
- **`gust-of-wind:turn-gust`** is the Bonus Action that turns the wind on a later turn. It
  asks who stands in the Line then. The answer changes nothing until the player confirms the
  action. Whoever is in the new Line saves when it ends a turn there.
- **Flames and gas.** Burning objects in the Line stop burning. Each protected flame goes
  out on a d100 of 50 or less. The receipt tells the storyteller that candles go out and that
  gas and vapor disperse.

Limits:

- The Line has no map. Its creatures are the storyteller's answer, and it stays that way when
  the caster moves.
- Only burning objects that Edda knows are put out by name. A torch in someone's hand goes out
  only in the story. Another caster's cloud, such as Fog Cloud, ends when the storyteller
  rules that a strong wind reaches it.
- Careful and Heightened Spell are refused. Sculpt Spells works: the wind doesn't push the
  protected creatures, at the cast or on later turns, but it still slows them.

Tests: `wind_spell_test.go` in `internal/rules/srd521` and `internal/game`, `wind_test.go` in
`internal/combat`, and `wind_spell_integration_test.go`.

## Areas that move

Source: SRD 5.2.1 PDF pp. 117, 132 and 150, CC-BY-4.0; the restrictions are Edda
adaptations. Items: #1330 and, for the pack, #1041 to #1043. Code: `moving_areas.go` in
`internal/rules/srd521`, `internal/game` and `internal/engine`, and `conjure_animals.go`.

The caster of a Flaming Sphere, a Moonbeam, a spectral pack or a
[Gust of Wind](#gust-of-wind) can move it while it lasts. The move has an entry of its own in the action panel. Its form asks who is
where the area goes, and the answer changes nothing until the player confirms the move.

**Flaming Sphere** (level 2; Druid, Sorcerer and Wizard) is a 5-foot-diameter sphere on
unoccupied ground within 60 feet, for up to 1 minute of Concentration.

- **Its heat.** A creature that ends its turn within 5 feet of the sphere makes a Dexterity
  save: 2d6 Fire damage, or half as much on a success. Each slot level above 2 adds 1d6. The
  cast itself hurts nobody. Loose flammable objects that it touches start burning.
- **`flaming-sphere:sphere-roll`** is a Bonus Action that rolls it up to 30 feet, also on the
  turn of the cast. When it is rolled into a creature, that one saves at once and the sphere
  stops there. That save is one of its own, so the creature saves again if it ends its turn
  there.
- **Its light** is asked for only when Edda knows how light the scene is.

**Moonbeam** (level 2, Druid):

- **`moonbeam:move-beam`** is a Magic action on a later turn that moves the beam up to 60
  feet. Whoever it moves onto saves at once, unless it saved against the beam that turn.
- **Shape-shifters.** A creature that fails the save has its true form back, and can't
  shape-shift until it leaves the beam. That ends Wild Shape, Polymorph and a foe's own
  Shape-Shift.

**Conjure Animals** (level 3; Druid and Ranger) is a Large pack of spectral animals, 10 feet
across. Creatures can pass through it, and it can't be attacked.

- **`conjure-animals:move-pack`** moves it up to 30 feet and takes no action. In a fight the
  caster must have moved on this turn, and can do it once a turn. Whoever the pack comes
  within 10 feet of saves at once, unless it saved against the pack that turn or stood that
  near it before.
- **Advantage.** While the caster is within 5 feet of the pack, they have Advantage on
  Strength saving throws. The storyteller says so with the same answer. In a fight it holds
  until the caster moves, whoever else moves; then the storyteller is asked again.
- Its appearance hurts nobody, and it spares the caster's allies by itself.

Limits:

- Edda keeps no map. The storyteller says who is near, and the sphere can be rolled over a
  gap or up a slope only in the story.
- Outside a fight nobody ends a turn, so only the cast of Moonbeam, a ram and a move of the
  beam or the pack hurt somebody. The beam doesn't keep a creature from shape-shifting again there.
- Careful, Empowered and Heightened Spell are refused for the sphere and the beam.
- What the pack looks like is for the player to tell.

Tests: `moving_areas_test.go` in `internal/game`, `moving_areas_integration_test.go` and
`conjure_animals_integration_test.go`.

## Conjured spirits and a giant insect

Source: SRD 5.2.1 PDF pp. 118, 135 and 136, CC-BY-4.0; the restrictions are Edda adaptations.
Item: #2349 F08, with [Planar Ally](#planar-ally). Code: `conjured_spirits.go` and
`giant_insect.go` in `internal/rules/srd521`, `internal/game` and `internal/engine`. All three
spells take Concentration, up to 10 minutes.

**Conjure Fey** (level 6, Druid) works as [Spiritual Weapon](#clouds-walls-lightning-suggestions-and-a-floating-weapon)
does, in a fight. The spirit attacks a creature within 65 feet of the caster: 3d12 plus the
spellcasting ability modifier in Psychic damage, and 1d12 more for each slot level above 6.

- A creature that it hits is Frightened until the start of the caster's next turn, of the caster
  and of the spirit. Edda measures the fear from the caster.
- **`conjure-fey:repeat`** is a Bonus Action on a later turn that teleports the spirit up to 30
  feet and attacks again. Once anybody has moved, the storyteller says whom it can reach.
- Heat Metal's Bonus Action waits for a later turn in the same way.

**Arcane Sword** (level 7, Bard and Wizard) works the same way with a sword of force.
The sword attacks a creature within 95 feet of the caster: 4d12 plus the spellcasting ability
modifier in Force damage. A higher slot adds nothing. Outside a fight it attacks once, as it appears.

- **`arcane-sword:repeat`** is a Bonus Action on a later turn that moves the sword up to 30 feet and
  attacks again, the same creature or another.
- The cast needs a miniature sword worth 250 GP that the caster owns. The spell doesn't use it up,
  and the later attacks don't ask for it.

**Conjure Celestial** (level 7, Cleric) is a pillar of light, a 10-foot-radius, 40-foot-high
Cylinder within 90 feet, in a fight or outside one.

- **Two lights.** The storyteller says who is in the pillar, and the player chooses whom of them
  the Healing Light heals: 4d12 plus the spellcasting ability modifier. The Searing Light shines on
  the others, who make a Dexterity save against 6d12 Radiant damage. Each slot level above 7 adds
  1d12 to both.
- **When.** As the pillar appears, when it moves onto somebody, when a creature enters it and when
  a creature ends its turn in it, once for each creature on a turn.
- **`conjure-celestial:move-pillar`** moves it up to 30 feet, once on each turn on which the caster
  has moved. It takes no action.

**Giant Insect** (level 4, Druid) summons a giant centipede, spider or wasp in a space within 60
feet that the caster names. Its stat block, turns and attacks are in the
[summon notes](summons.md#giant-insect).

Limits:

- Outside a fight nobody ends a turn, so the pillar shines only when it appears or moves.
- In a fight the form for the pillar offers the caster and the foes, and no summoned ally.
- Careful, Empowered and Heightened Spell are refused.

Tests: `conjured_spirits_test.go` in `internal/rules/srd521`, `giant_insect_test.go` in
`internal/combat`, `conjured_spirits_integration_test.go` and `giant_insect_integration_test.go`.

## Freezing Sphere

Source: SRD 5.2.1 PDF p. 134, CC-BY-4.0; the restrictions are Edda adaptations. Items: #1338
and #1339. Code: `freezing_sphere.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`, and `held_globe.go` in `internal/game`.

A level 6 spell of Sorcerers and Wizards.

- **Water.** Its area form asks whether the globe strikes a body of water, and who swims on
  the surface there. The water freezes 6 inches deep over a 30-foot square for 1 minute. In a
  fight a swimmer is Restrained until it makes a Strength (Athletics) check against the
  caster's spell save DC as an action, or the ice is gone. The character uses Escape for
  that. Foes and allies spend their action on it when they can reach the DC at all.
- **`freezing-sphere:hold-globe`** casts the spell and leaves the globe in the caster's hand.
  It hurts nobody yet. It keeps its slot level and its save DC, also those of an item.
- **The sheet** lists what the caster can do with a live globe, without another slot:

| Choice | Does |
|---|---|
| `throw-globe` | The holder throws it up to 40 feet. It shatters as a normal cast would. For the caster in a fight this is an action. An ally throws it as its action, on its own next turn. |
| `give-globe` | A creature within 5 feet takes it. |
| `drop-globe` | The caster sets it down, and it doesn't shatter. |
| `take-globe` | The caster picks it up, or takes it back from a creature within 5 feet. |

- **After 1 minute** the globe explodes where it is. In a fight that is as soon as its
  minute is over. Outside one it is with the next confirmed action, or with the storyteller's tool that
  lets the time pass, whose result tells it (`freezing_sphere`).
- **Who is near it.** While the caster has the globe, Edda goes by the distances from the
  caster. For a globe that somebody else has, or that lies on the ground, a form asks who is
  within 60 feet of it.

Limits:

- The SRD doesn't name the action of throwing. A sling is not offered: its normal range is
  shorter than the throw.
- A caster has one held globe at a time. It takes up no hand.
- Handing the globe over takes no action. In a fight only an ally takes it. An ally throws it
  at the creatures that were ruled near the place when it was told to.
- The caster's own allies in a fight aren't in its area.
- A globe that explodes by itself freezes no water. When its caster has left the place, the
  storyteller is told and plays it.
- A creature with no stat block, or whose distance nobody stated, is left to the storyteller.
- Outside a fight the ice is told and gives nobody a condition.
- Careful, Empowered, Heightened and Distant Spell are refused for a globe that is held back,
  and Sculpt Spells doesn't apply to it. Empowered Evocation does.

Tests: `freezing_sphere_test.go` in `internal/rules/srd521` and `internal/game`, and
`freezing_sphere_integration_test.go`.

## Earthquake

Source: SRD 5.2.1 PDF p. 127, CC-BY-4.0; the restrictions are Edda adaptations. Items:
#1304-#1306. Code: `quake_spell.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`, and `quake.go` in `internal/combat`.

A level 8 spell of Clerics, Druids and Sorcerers: Concentration up to 1 minute, on a
100-foot-radius circle of ground within 500 feet. Its area form asks who is on the ground in
the area, which structures stand there and, from the player, whether fissures open and under
whom.

- **The tremor.** Each creature on the ground in the area makes a Dexterity save when the
  spell is cast and at the end of each of the caster's turns. On a failure it falls Prone and
  loses its Concentration, with no other save. That goes for the caster too, whose failure
  ends the spell. The ground is Difficult Terrain.
- **Fissures.** If the player wants them, 1d6 fissures open at the end of the turn on which
  the spell is cast, and no more after that. Each is 1d10 × 10 feet deep. They open under the
  creatures that the player named, in that order, while there are enough. Such a creature
  makes a Dexterity save or falls in and takes the damage of the fall.
- **Climbing out.** In a fight a creature in a fissure is out of everyone's reach and sight.
  On its turns it stands up and climbs, and it takes the Dash action when it needs to. Each
  foot costs 2 feet of movement without a Climb or Fly Speed. It comes out where it fell in.
- **Structures.** The storyteller names up to three, each with its Hit Points, its height and
  the creatures within half that height. Each tremor deals 50 Bludgeoning damage to them. At
  0 Hit Points a structure collapses: each creature near it takes 12d6 Bludgeoning damage and
  is Prone and buried, or takes half the damage on a successful Dexterity save.
- **Rubble** holds a buried creature Restrained until it makes a DC 20 Strength (Athletics)
  check as an action. The character uses Escape for that. Foes and allies spend their action
  on it when they can reach 20 at all.

Limits:

- Edda keeps no map. Who stands on the ground, who is near a structure and what is under a
  fissure are the storyteller's and the player's answers. A fissure can't open under a
  structure in the SRD, and the player has to keep to that.
- One creature falls into each fissure. The player can't name the caster, nor an ally in a
  fight. A rider counts as standing on the ground.
- "Buried" is the Restrained condition. It ends with the fight.
- Outside a fight the first tremor and the fissures are played at once. Later tremors are
  told, with the time until each structure collapses. A creature that isn't a character isn't
  recorded as Prone or buried there, and a fight that starts later doesn't know who is still
  in a fissure.
- Casting the spell again while it lasts opens no new fissures. End it first.
- Careful, Empowered and Heightened Spell are refused.

Tests: `quake_spell_test.go` in `internal/rules/srd521` and `internal/game`, `quake_test.go`
in `internal/combat`, and `quake_spell_integration_test.go`.

## Storm of Vengeance and Tsunami

Source: SRD 5.2.1 PDF pp. 165 and 171, CC-BY-4.0; the restrictions are Edda adaptations.
Item: #2349 F09. Code: `storm_spells.go` in `internal/rules/srd521`,
`internal/game` and `internal/engine`, and `storm.go` in `internal/combat`.

Two spells of Druids with a range of 1 mile that do something else on each later turn of
their caster. In a fight that turn comes by itself at the start of the caster's turn. Outside
one the player lets it come with `storm-of-vengeance:next-turn` or `tsunami:next-turn`, which
takes 6 seconds and no slot. The area form asks who is under the cloud or in the wave, and
the caster can be among them.

**Storm of Vengeance** (level 9): Concentration up to 1 minute, a cloud with a 300-foot
radius.

| Turn | What happens to everyone under the cloud |
|---|---|
| 1, the cast | A Constitution save, or 2d6 Thunder damage and the Deafened condition until the spell ends. |
| 2 | 4d6 Acid damage. |
| 3 | Up to six creatures that the player chooses take 10d6 Lightning damage, or half on a successful Dexterity save. In a fight the first foes under the cloud are chosen until the player says otherwise. |
| 4 | 2d6 Bludgeoning damage. |
| 5 to 10 | 1d6 Cold damage. The area is Difficult Terrain and Heavily Obscured, and nobody there makes a ranged attack with a weapon. Foes walk up to their enemy instead. |

**Tsunami** (level 8): 1 minute of casting, then Concentration up to 6 rounds. The player
chooses how high the wave rises, up to 300 feet.

- As it appears, each creature in it makes a Strength save against 6d10 Bludgeoning damage,
  half on a success.
- On each later turn the wave and whoever is in it move 50 feet away from the caster. Each
  Huge or smaller creature in it makes a Strength save or takes the wave's damage: 5d10 on
  turn 2 and 1d10 less on each turn after that. A creature that the storyteller puts in the
  wave later saves then, once a round.
- At the end of the turn the wave is 50 feet lower. At 0 feet the spell ends.
- A creature that starts its turn in the wave makes a Strength (Athletics) check against the
  caster's spell save DC. If it fails, it can't move on that turn.

When the caster's own damage breaks its Concentration, the spell ends at once and nobody
stays Deafened by it.

Limits:

- Edda keeps no map. The storyteller says who is under the cloud and who is in the wave or in
  its way. A creature that leaves the wave, and one that falls from it, are the storyteller's
  to play.
- The lightning strikes creatures. Objects that it hits are only told.
- The swim check is rolled at the start of the turn, whether the creature wants to move or
  not. Swim Speeds and the rules for fighting under water aren't applied.
- What the wind does to flames and gas is told, not played.
- Outside a fight the turns follow the campaign's clock. Turns that pass while something else
  takes time don't happen. A Deafened character stays so for the whole minute, even if the
  caster stops earlier, and nobody else is recorded as Deafened.
- Careful, Empowered and Heightened Spell are refused.

Tests: `storm_spells_test.go` in `internal/rules/srd521`, `storm_test.go` in
`internal/combat`, and `storm_spells_integration_test.go`.

## Mass Heal, Regenerate, the Resurrections and Reincarnate

- **Mass Heal** shares 700 Hit Points in the order the creatures are chosen:
  each regains what it's missing until the pool is spent. Whoever regains any
  also loses Blinded, Deafened and Poisoned. In an encounter it reaches only
  the caster.
- **Regenerate** gives 4d8 + 15, then 1 Hit Point at the start of each of the
  target's turns in a fight, or per 6 seconds of campaign time outside one
  (`db.SettleRegeneration`), for an hour. Edda keeps no record of severed parts:
  while the spell lasts, the storyteller is told on whom it works and that a
  severed part grows back after 2 minutes. Dispel Magic ends it.
- **Resurrection** and **True Resurrection** use Raise Dead's death record and
  GM ruling, with limits of 100 and 200 years. True Resurrection also takes an
  Undead or dust death and ends the curses on a character. Remains need a
  recorded maximum in their spell target ruling.
- Raising a creature dead 365 days or longer with **Resurrection** strains the
  caster (`srd521_resurrection_strain`): no spells and Disadvantage on every D20
  Test until they finish a Long Rest. Both sheets say so.
- **True Resurrection** also reaches somebody who died elsewhere and of whose body
  nothing is left. The scene form lists the dead at other places whom the caster
  knows, and the storyteller says who has no body any more
  (`srd521_lost_body`, which holds while the caster stays where that was ruled).
  The creature gets its new body beside the caster. What a character carried
  comes with it.
- **Reincarnate** (5, Druid) takes an hour and consumes `rare-oils` recorded at
  1,000 GP or more. It reaches a Humanoid that died no more than 10 days ago and
  whose soul is willing, also one that died of old age or whose body lacks parts.
  The storyteller names the species of the new body or leaves it to the d10,
  which rolls a 1 again. The player makes the choices of every species before
  the die falls. The new character has all its Hit Points, without a penalty on
  D20 Tests. It loses its old species' traits, skills, spells and Hit Points,
  and gains those of the new one. The conditions of the old body end, but curses
  stay.

Limits of Reincarnate: a creature that turned to dust can't be reincarnated. A
creature that isn't a character keeps its stat block; its description says what
species it is now. One answer about the species covers all remains the caster
touches. A character made before Edda recorded what comes from its species can't
get a new one, and the spell says why. If the character already has the skill the
player chose for an Elf, it gets another of the Elf's three. A Human gets the
first four skills on its list that the character lacks.

Tests: `reincarnate_test.go` and `revival_spells_test.go` in `internal/rules/srd521`,
`reincarnate_integration_test.go` and `revival_spells_integration_test.go`.

## Foresight, Mind Blank, Heroes' Feast, Holy Aura and Spider Climb

Wards that every class list printing them can cast (#2151, #2153, #2154; #2349
F06 and F07). Source: SRD 5.2.1 PDF pp. 131, 138-140, 149 and 168, CC-BY-4.0;
the restrictions are Edda adaptations. Code: `wards.go` in
`internal/rules/srd521`, `internal/game` and `internal/engine`; Spider Climb is
a [buff spell](#buff-spells).

| Spell | Resolves as |
|---|---|
| Foresight (9, Bard, Druid, Warlock, Wizard) | One minute of casting, 8 hours. Advantage on the target's D20 Tests, Disadvantage on attack rolls against it. Casting it again ends the earlier one. |
| Mind Blank (8, Bard, Wizard) | 24 hours. Immunity to Psychic damage and to Charmed; a Charmed condition it already has acts again if the ward ends first. |
| Heroes' Feast (6, Bard, Cleric, Druid) | Ten minutes of casting and an hour to eat, both spent on the campaign clock. Up to twelve guests get Resistance to Poison damage, Immunity to Frightened and Poisoned, and 2d10 more Hit Point maximum and Hit Points, rolled for each, for 24 hours. A second feast doesn't add to the first. It consumes a `gem-encrusted-bowl` recorded at 1,000 GP or more. |
| Holy Aura (8, Cleric) | Concentration up to 1 minute. The chosen creatures have Advantage on saving throws, and attack rolls against them have Disadvantage, while they are within 30 feet of the caster. A Fiend or an Undead that hits one with a melee attack makes a Constitution save or is Blinded until the end of its next turn. It needs a `reliquary` recorded at 1,000 GP or more and keeps it. |
| Spider Climb (2, Sorcerer, Warlock, Wizard) | Concentration up to 1 hour. A Climb Speed equal to the target's Speed; one more target for each slot level above 2. |

The targets are the caster and the owner's other characters. In an encounter,
Mind Blank and Spider Climb reach the caster only. Holy Aura and Beacon of Hope
(#949) take the caster and the allies on its side who are in range and not
behind Total Cover. Foresight and Heroes' Feast take too long to cast in one.

Two parts are text that the narrator applies: Mind Blank's protection from
magic that reads or finds its target, and walking on walls and ceilings under
Spider Climb. Edda does not check that the feast's 10-foot space is free.

Tests: `list_spells2_test.go` and `wards_integration_test.go`.

### Sanctuary

Sanctuary (1, Cleric) is a Bonus Action with a range of 30 feet and lasts 1 minute
(SRD 5.2.1 PDF p. 159). The target is the caster or another character of the owner, and in
a fight the caster only.

- **Before each attack** on the target, an Opportunity Attack too, a foe makes a Wisdom
  save against the DC of the casting. When it fails, it loses that attack. The SRD also lets
  it choose another target, which a foe in Edda doesn't do.
- **Before a damaging spell** at the target, a [Night Hag's Magic
  Missile](foe-roster.md#the-night-hags-magic-missile), the foe makes the same save and loses the
  spell when it fails. Hold Person deals no damage, so Sanctuary doesn't stop it.
- **Areas** still affect the target, as the SRD says.
- **It ends** when the target makes an attack roll, casts a spell or deals damage. The
  preview of such an action says so.

Tests: `barrier_spells_test.go` in `internal/rules/srd521` and
`barrier_spells_integration_test.go`.

## Banishment, Maze, Divine Word, Contagion, Compulsion, Heat Metal and Calm Emotions

Seven spells that decide where a creature is or what it does
(#2153 and #2156; #2349 F07 and F09). Source: SRD 5.2.1 PDF pp. 112, 114,
117, 119, 125, 139 and 148, CC-BY-4.0; the restrictions are Edda adaptations. All
seven are
**encounter only** and take the creatures of the active encounter, except that Heat
Metal can heat [any metal object](#heat-metal-on-any-object) outside a fight too. Code:
`save_spells.go` in `internal/rules/srd521`, `internal/combat`, `internal/game`
and `internal/engine`.

| Spell | Resolves as |
|---|---|
| Banishment (4, Cleric, Paladin, Sorcerer, Warlock, Wizard) | Concentration up to 1 minute, one more creature for each slot level above 4. A banished creature is Incapacitated, keeps its place in the turn order and can't be targeted or reached by an area. It comes back when the spell ends. An Aberration, a Celestial, an Elemental, a Fey or a Fiend that is away for the whole minute leaves the encounter for good. |
| Maze (8, Wizard) | Concentration up to 10 minutes, one creature within 60 feet, no saving throw. The creature is away as with Banishment, but not Incapacitated. On each of its turns it takes a Study action: a DC 20 Intelligence (Investigation) check gets it out and ends the spell. |
| Divine Word (7, Cleric) | A Bonus Action, any number of creatures. A creature that fails suffers the row of the SRD's table for its current Hit Points. A Celestial, an Elemental, a Fey or a Fiend that fails also leaves the encounter. |
| Contagion (5, Cleric, Druid) | The option is the ability whose saves have Disadvantage while the creature is Poisoned: `contagion:wisdom`. It saves again at the end of each of its turns until it has three successes or three failures. |
| Compulsion (4, Bard) | Any number of creatures. `compulsion:compel-away` and `compulsion:compel-toward` are the Bonus Action that names the direction. `compulsion:compel-aside` sends them to one side, which takes a creature farther off as it goes, by the Pythagorean theorem to the nearest 5 feet. Each Charmed creature moves that way on its next turn, saves again and takes the rest of its turn; it can't attack the caster. |
| Heat Metal (2, Bard, Druid) | `heat-metal:heat-weapon` or `heat-metal:heat-armor`; `heat-metal:repeat` deals the damage again for a Bonus Action and no slot. A creature that takes the damage saves or drops the weapon. One that keeps the metal has Disadvantage on attack rolls and ability checks until the caster's next turn starts. `heat-metal:heat-object` heats [anything else made of metal](#heat-metal-on-any-object). |
| Calm Emotions (2, Bard, Cleric) | A ruled area (`srd521_spell_areas`). A foe that fails is Indifferent and stands down until it takes damage or sees an ally take damage. The caster and the Humanoid allies in the area are Immune to Charmed and Frightened, and ones they have are suppressed. The form of the area asks which creatures get the other effect of the two. An ally that is Indifferent stands down too; how an Indifferent caster shows it is up to the player. `calm-emotions:calm-ward` is the same cast around the caster, for its own side only, and needs no area. |

A creature that leaves for its own plane is not defeated: it gives no
Experience Points and drops nothing. Its record loses its location, and nothing
tracks a return.

Contagion also has its target save when an effect would end the Poisoned condition
early. Only a character casts it, on a foe, and nothing in Edda ends a foe's Poisoned
condition early, so the save never comes up.

**Not modelled.**

- `heat-metal:heat-weapon` and `heat-metal:heat-armor` leave out a Shield, and a
  weapon with a wooden shaft or stock. Heat those as an object. A creature picks
  a dropped weapon up again as its turn starts.
- Calm Emotions: calming a creature that isn't in the encounter.
- Banishment: a Sorcerer's Heightened, Extended and Twinned Spell. The preview
  refuses them.

Tests: `save_spells_test.go` in `internal/rules/srd521` and `internal/combat`,
and `save_spells_integration_test.go`.

### Heat Metal on any object

`heat-metal:heat-object` (#2349 F09) heats one manufactured metal object that the caster can
see within 60 feet, in a fight or outside one: a gate, a chain, a creature's shield or a
character's own armor. Code: `heat_object.go` in `internal/game` and `internal/engine`.

- The player names the object. The storyteller says whether the spell can heat it, who is in
  contact with it, who of them holds it and can let go, and who holds or wears it and can't
  be rid of it at once.
- Everybody in contact with it takes the same 2d8 Fire damage, and 1d8 more for each slot
  level above 2. The caster can be one of them, and can lose its Concentration that way.
- Whoever takes the damage and can let go makes a Constitution save or drops the object. One
  that keeps it, or can't be rid of it, has Disadvantage on attack rolls and ability checks
  until the start of the caster's next turn. That goes for a player character too.
- `heat-metal:repeat` burns those who still touch the object. The storyteller can say again
  who that is and whether the object is still within 60 feet. In a fight it is a Bonus Action
  on a later turn. Outside one it takes 6 seconds, and there is time for nine of them.

Limits:

- Edda keeps the names of those in contact and nothing else about the object. A weapon that a
  creature drops this way stays in its attacks, so use `heat-metal:heat-weapon` for a weapon
  in its stat block. A character's own item stays equipped.
- Outside a fight the Disadvantage is told, not applied.

Tests: `heat_object_test.go` in `internal/game` and `heat_object_integration_test.go`.

## Story spells

Twenty spells have no roll and no target that Edda tracks. Edda pays their cost and
keeps their time, and the storyteller plays what they do
([for players](srd-5.2.1-story-turns.md#spells-the-storyteller-plays-out)). Their
contracts are in `internal/rules/srd521/story_spells.go`: the text the preview, the
sheet and the storyteller share, how long the spell lasts, what it asks and its
later uses. Eight more also [move the caster](#travel-spells), and
[three](#etherealness-blink-and-time-stop) take the caster out of reach or out of time.
[Wind Walk](#wind-walk) makes the caster and their company clouds.
[Held spells](#held-spells) use the same record for the creatures they hold.

| Spell | Asks | Lasts | Later uses |
|---|---|---|---|
| Floating Disk | | 1 hour | dismiss |
| Phantom Steed | | 1 hour; the steed fades for a minute after that, or once it takes damage | dismiss; [ride it](riding-horse.md) in a fight |
| Unseen Servant | | 1 hour | command (Bonus Action), dismiss |
| Tiny Hut | | 8 hours, or until the caster is at another location or casts it again | dismiss |
| Magnificent Mansion | | 24 hours | dismiss |
| Rope Trick | | 1 hour | dismiss |
| Demiplane | the surface, and a new room or an earlier one | 1 hour; the rooms stay | dismiss |
| Passwall | the surface and the size | 1 hour | dismiss |
| Mirage Arcane | the terrain and the illusion | 10 days | dismiss; in a fight, [who the terrain slows or stops](#the-ground-of-a-mirage-arcane) (no action) |
| Arcane Lock | the object, who can open it, the password | until dispelled | |
| Sequester | the target, and what ends it | until dispelled | |
| Secret Chest | what goes in, from the inventory or besides | until dispelled; from day 61, 5 percent more each day | recall, send away (Magic action) |
| Creation (one entry for each material) | the object | 24 hours to 1 minute, by material | dismiss |
| Control Weather | the change | concentration, 8 hours | change again |
| Move Earth | the area and its shape | concentration, 2 hours | a new area |
| Find the Path | the location | concentration, 24 hours | |
| Awaken | the Beast or plant, and the language | for good; Charmed for 30 days | |
| Create or Destroy Water (four entries), Fabricate, Stone Shape | what is made | over at once | |

How it works:

- **The answer.** `stats.srd521_story_ruling` holds the player's words and whether it
  can be done. It counts for one spell, option and location, and for one slot level
  where the slot changes the limits (Creation, Create or Destroy Water). A casting
  uses it up. A no refuses the casting and says why.
- **What lasts.** `stats.srd521_story_magic` holds each live casting.
  `stats.srd521_story_here` holds Tiny Hut, and every move to another location
  drops it. `game.StoryMagicOn` leaves out what is over. A concentration spell lives
  as long as the caster's concentration with the same cast ID.
- **The storyteller** reads one Magic line for each live casting. One that lasts until
  dispelled shows only at the location where it was cast. `end_magic` ends one that
  the story breaks.
- **Components.** Arcane Lock, Sequester and Awaken use up theirs. Secret Chest needs
  the chest and its replica. They can be
  [bought or found](srd-5.2.1-story-turns.md#spell-components-with-a-price).
- **In a fight** the ones with an action as casting time can be cast, and the later
  uses cost what the table says. The fight's own rules don't use what they make.
- **In a Secret Chest** (`internal/game/secret_chest.go`) items of the inventory belong to
  nobody while the chest is on the Ethereal Plane, and the casting's `load` lists them.
  Calling the chest back returns them. Sending it away again takes the same things,
  unless the player chooses anew and the storyteller agrees. A chest that is lost takes
  its load with it. `stats.srd521_chest_ruling` holds the choice. [Instant
  Summons](gm-rulings.md#instant-summons-crushing-the-marked-sapphire) takes a marked
  object out of the chest.

Limits:

- Only its caster rides the [Phantom Steed](summons.md#phantom-steed-1931) in a fight. The
  storyteller says how far it carries someone in an hour (13 miles) and that its gear vanishes when
  it is carried more than 10 feet away.
- A Secret Chest takes a whole stack, or nothing of it. Coins, what is worn, held, loaded
  or attuned, and single things out of a Backpack can't go in; a Backpack goes with all
  that is in it. The chest and its replica stay listed in the inventory.
- The day a Secret Chest ends is rolled at the casting and kept secret. The player
  learns of it on reaching for the chest.

### The ground of a Mirage Arcane

Outside a fight the storyteller plays the terrain of a [Mirage Arcane](#story-spells). In a
fight at the location where it was cast, its caster can use
`mirage-arcane:how-they-walk` on their turn, which takes no action. The storyteller answers
three questions (`stats.srd521_mirage_ruling`, valid for that turn):

- who is on ground that is Difficult Terrain in the illusion;
- who is on ground that is really Difficult Terrain, such as ice or undergrowth, and is
  clear in the illusion;
- who is on the other side of something that nobody can cross on foot, such as a wall or a
  crevasse.

Until the storyteller is asked again, steps cost the player and the foes what that ground
costs, and nobody on foot gets nearer to a creature on the other side. Truesight changes
none of this, because the terrain can be felt. When the spell ends, the ground is what it
really is.

Limits: who is where stays as it was said, also after somebody has moved. Only walking is
stopped: attacks, sight and spells cross what is in the way. Difficult Terrain that a
spell made in a zone stays as it is. Code: `mirage.go` in `internal/combat` and
`mirage_arcane.go` in `internal/game` and `internal/engine`.

### Older spells the storyteller plays

31 spells were first built for an owner who rules on every fact by hand. They are now
story spells as well ([for players](srd-5.2.1-story-turns.md#illusions-errands-and-far-sight)):
the player says what they want, the storyteller answers, and Edda pays the cost and keeps
the time. Contracts: `toldSpells` in `internal/rules/srd521/told_spells.go`. Code:
`told_spells.go` in `internal/game` and `internal/engine`, `notices.go` in
`internal/combat`.

| Spell | What the storyteller settles | Later uses |
|---|---|---|
| Dancing Lights, Mage Hand (an empty hand) | nothing | move the lights (Bonus Action) |
| Mage Hand (used at once) | whether the hand can do it | use it again (Magic action), dismiss |
| Message | whether it reaches the creature, and the whispered answer | |
| Mending, Knock | whether it can be done; for Knock, what still holds the object shut | |
| Locate Object, Locate Creature | where it is, or that the spell finds nothing | sense again (no action) |
| Clairvoyance | whether the place can be reached, and what the caster sees or hears | switch the sense (Bonus Action) |
| Arcane Eye | the same, for the eye | move it (Bonus Action) |
| Commune with Nature | what the caster learns of the three things they chose | |
| Legend Lore | whether it is famous, and the lore; a no costs the slot and the incense | |
| Sending | whether the creature is on another plane (then 1 on a d20 loses the message), and the answer | |
| Animal Messenger | which Tiny Beast it is and how many miles its way is | dismiss |
| Magic Mouth, Illusory Script | whether it can be done | dismiss (Illusory Script) |
| Minor Illusion, Silent Image, Major Image, Programmed Illusion, Hallucinatory Terrain | whether it fits the spell's limits; in a fight, [what each enemy makes of it](#illusions-in-a-fight) | move or change the image (Silent and Major Image, Magic action), dismiss |
| Disguise Self, Seeming | the same; for Seeming also who is there and who doesn't want it | dismiss |
| Mislead | in a fight, what each enemy makes of the double | move the double and have it act (Magic action), see and hear through it (no action) |
| Arcanist's Magic Aura | whether the target can be touched and is willing, or isn't worn or carried | |
| Detect Magic | nothing when it is cast | sense the magic around the caster (no action), see one aura (Magic action) |
| Detect Evil and Good, Detect Poison and Disease | what is within 30 feet | sense again (no action) |
| Detect Thoughts | how many minds are within 30 feet, or what one mind thinks | sense again, read a mind, probe deeper (Magic action each) |
| Find Traps | what kinds of traps are in sight, not where | |
| Scrying | how well the caster knows the creature, what they have of it, and what they see | look again (no action) |
| Contact Other Plane | the answers | |

- **Which path plays.** A ruling by hand that makes the casting ready is used as before.
  Without one, or when the ruling lacks something, the storyteller's form takes over
  (`toldPlays`). Later uses follow the casting that is live.
- **The record.** `stats.srd521_story_ruling` gains `told`: the message, the Beast and its
  miles, whom Seeming changes and what the enemies do. A live casting keeps what lasts of
  it under `told` in `stats.srd521_story_magic`, with the caster's spell save DC for an
  illusion and the creatures that know it for one.
- **Rolls.** Edda rolls an unwilling creature's Charisma save against Seeming, the Beast's
  Charisma save against Animal Messenger with the modifier in its stat block (one whose
  Challenge Rating isn't 0 succeeds by itself), and whether a Sending reaches another plane.
- **What the caster only learns by casting** stays out of the form, the preview and the
  character data that the client gets: the answers, and a no for a spell such as Scrying.
- **Detect Thoughts.** A deeper probe needs a mind that the caster read before, in a fight on
  their last turn. Edda rolls the creature's Wisdom save against the caster's spell save DC
  with the modifier the storyteller gives, and its Intelligence (Arcana) check if it fights
  back. A save or a check that succeeds ends the spell.
- **Scrying.** Edda adds the modifiers for knowledge and connection to the creature's Wisdom
  save. A creature that saves can't be scried on for 24 hours: the names are kept in
  `stats.srd521_scrying_resisted`, and the same name is refused. The storyteller judges any
  other wording for the same creature.
- **Contact Other Plane.** Edda rolls the DC 15 Intelligence save. On a failure the caster
  takes 6d6 Psychic damage, is Incapacitated until a Long Rest or Greater Restoration, and
  gets no answer. A Warlock's own patron needs no save.
- **Arcanist's Magic Aura** asks which target it is when an earlier one is recent. 30 days in
  a row on the same one, counted in `stats.srd521_ward_days` as for the
  [warded places](#wards-on-places), make it last until dispelled.
- **An Animal Messenger's way** takes 24 hours for 25 miles, or 50 if the Beast flies. The
  sheet says when it gets there, or that the spell ends before. The storyteller reads in
  its Magic line when the message has been given.
- **Free castings** work the same way: Mask of Many Faces, Misty Visions, Visions of
  Distant Realms, a Spell Scroll, a Wish and the Hat of Disguise. The disguise from the hat
  ends when the hat comes off.
- **Components.** Jade dust, ink and incense are used up. The glass eye, the jeweled horn,
  Programmed Illusion's jade dust and the ivory strips are only needed.
- **Dispel Magic** ends them like the other story spells.

#### Illusions in a fight

Every enemy that could take an illusion for real gets a question when the illusion is cast
or changed: it ignores it, takes it for real, doubts it and studies it, or goes at it. The
answers are kept as `Notices` on the encounter and carried out on that enemy's next turn.

| Answer | On its turn |
|---|---|
| Ignores | it fights on |
| Takes it for real | it spends its turn on it, once |
| Studies it | an Intelligence (Investigation) check against the caster's spell save DC; on a success it knows the illusion |
| Goes at it | it spends its turn and knows the illusion. Not for a sound or a disguise |

- An enemy that knows an illusion isn't asked about it again, also after the image moves.
- An enemy with Truesight isn't taken in by what is only there to see.
- `<spell>:foes-notice` asks again on a later turn and takes no action, such as when the
  enemies reach a Hallucinatory Terrain or set off a Programmed Illusion. An enemy that has
  already spent a turn on the image can then only doubt it or go at it.
- An enemy that is Incapacitated, turned or under a Command does that first.

Limits: outside a fight the storyteller decides who examines an illusion and what they find.
An illusion that was ruled by hand before the fight stays as it was ruled, without
`foes-notice`. An illusion doesn't block a line of sight for the fight's rules: an enemy that
takes a wall for real loses its turn, and one that doesn't can attack through it. An enemy
can't study a Mislead double, because no check shows what it is. A creature whose mind is
probed makes its check at once, also in a fight, and that doesn't cost it its action.

Tests: `told_spells_test.go` in `internal/rules/srd521`, `notices_test.go` in
`internal/combat`, `told_spells_integration_test.go` and
`told_divinations_integration_test.go`.

### Travel spells

Nine story spells also move the caster
([for players](srd-5.2.1-story-turns.md#spells-that-take-you-to-another-place)).
Their contracts and dice are in `internal/rules/srd521/travel_spells.go`, their
questions in `internal/game/travel_spells.go` and the journey in
`internal/engine/travel_spells.go`.

| Spell | Options | Asks the player | Asks the storyteller |
|---|---|---|---|
| Teleport | take up to 8 others within 10 feet; send an object | where to; who comes along, or what is sent | who of them is willing and near; whether the character knows the place and how well; a new place |
| Dimension Door | | the exact spot, elsewhere in the same place or in another; who comes along, one at most | whether the spot is within 500 feet and exact enough; who is willing and within 5 feet; whether a spot is taken; a new place; in a fight, the distances afterwards |
| Plane Shift | | where to, on another plane; who, up to 8 | the same, and whether the forked rod fits the plane |
| Transport via Plants | cast; step through (1 minute) | the two plants and where the second stands; who steps through | whether both plants will do; a new place; who else follows |
| Word of Recall | prepare a sanctuary; return to it | who comes along, up to 5 within 5 feet | who else is willing and near |
| Tree Stride | cast (concentration, 1 minute); go from tree to tree | where to come out | whether both trees will do; in a fight, the distances afterwards |
| Gate | open a portal to a place, or beside a named creature (concentration, 1 minute); go through; send others | where to, on another plane, how wide the portal is and where it stands; or the creature's name | whether a planar ruler prevents it, and what is seen through it; for a creature, whether the name is its own, where it is, its stat block and how far away it comes out; in a fight, how much movement the way through takes |
| Astral Projection | | who comes along, up to 8 | who of them is willing and near; whether it works here; where on the Astral Plane they appear: see [Astral Projection](#astral-projection) |
| Teleportation Circle | draw a circle (1 minute, rare inks worth 50+ GP); step in; send others; study sigils | which known circle it leads to; what the character studies | the two circles learned with the spell; whether a circle can be drawn here; which circle the studied sigils belong to |

- **The answer.** `stats.srd521_travel_ruling` holds where the spell goes and who goes.
  It counts for one spell, option and location, and for one fight or none. Tree
  Stride uses the story ruling above.
- **The company.** The owner's other characters at the location, summoned creatures
  and bound mounts come along when asked, outside a fight. The storyteller speaks for
  everyone else. In a fight only allies within reach can come, and foes never do. A
  form without a question for the storyteller is answered by the player alone.
- **The destination** is a known location, or a new one that the storyteller names and
  describes. A new location is added to the campaign when someone goes there. Teleport
  and Transport via Plants offer the locations on the caster's plane, Plane Shift and
  Gate those on other planes. The form names the Private Sanctums and hallowed or
  forbidden ground that keep such travel out.
- **A way that stays open** is a linked plant, a Gate or a drawn circle. The caster steps
  through with `story-step`. With `send-through` others go and the caster stays; that
  takes no action, and only works outside a fight.
- **Planes.** `properties.srd521_plane` names the plane of a location. Without it the
  location is on the Material Plane. A location the storyteller creates is on the
  plane where the party is.
- **From an item or a scroll**, Plane Shift needs no forked rod, and nothing asks about it.
  The [Amulet of the Planes, the Cubic Gate and the Well of Many
  Worlds](magic-item-powers.md#items-between-planes) use these journeys.
- **The forked metal rod** carries the same key. The first Plane Shift attunes a rod
  that has none to the plane it goes to. From then on it serves that plane only.
- **Teleport's table.** Each mishap deals every traveller 3d10 Force damage of their own
  and rolls again. A similar area is the place the storyteller named for that, or "A
  place much like …". Off target adds a location 2d12 miles away, with a way to the
  destination. The preview shows the chances. When the storyteller knows a destination
  to be false, only the storyteller's side of the answer says so: the preview then shows
  the row for a place viewed once.
- **Dimension Door** always asks for the exact spot in the player's words. When a creature
  is in that spot, or objects fill it, or the same goes for the spot of a companion, the
  storyteller says so with the form. Neither the form, the history nor the preview tells
  the player. The cast then spends the slot, deals each traveller 4d6 Force damage of
  their own, and everybody stays.
- **Dimension Door in a fight** stays in the fight when it ends in the same place. The
  storyteller then also gives the distance to the spot, the distances from it to
  everybody who stays, and the walls in between (`stats.srd521_dimension_door`). They
  count until somebody moves. A companion arrives 5 feet from the caster. A spot in
  another place takes the caster out of the fight.
- **The sanctuary** is `stats.srd521_recall_sanctuary`. Preparing another replaces it.
- **A creature named with Gate** that the story has at a place on another plane comes from
  there: an NPC or one of the owner's other characters. For one that is new, the
  storyteller gives a stat block and the place, and it joins the scene as an NPC with
  that block. The names must match, apart from capitals. Edda gives the caster no control
  over the creature.
- **Teleportation Circle** (`internal/game/circle_scene.go`) keeps the known circles in
  `stats.srd521_teleport_circle`, each with its place and its sigils. The first form asks
  which two came with the spell. A circle that somebody makes for good by drawing it for
  365 days still goes through the [circle
  panel](gm-rulings.md#teleportation-circle-in-the-trusted-tui).
- **Leaving a fight.** The spell ends the encounter for the caster (`Departed`). The foes
  who stay are not defeated and give no XP. Weapons the caster threw and didn't pick up
  are gone.
- **In a fight** stepping through a plant takes 5 feet of movement and a stride 10 feet,
  once on each of the caster's turns. The way through a Gate takes what the storyteller
  said.

Limits:

- A character has one sanctuary, the last one prepared.
- What is teleported as an object is not taken out of the inventory. The storyteller
  does that with `take_item`.
- For Teleport, a known teleportation circle counts as a permanent circle when the
  storyteller says so. Edda does not check the sigils.
- A creature that a Gate brings during a fight takes no part in that fight.
- The way to a portal draws no Opportunity Attacks.
- A Gate can't be opened from the Ethereal Plane.
- A circle drawn after an answer in the story form records no day towards a permanent
  circle.
- Outside a fight, a Dimension Door within the same place leaves the recorded distances
  of the company as they were, as Misty Step does.

### Etherealness, Blink and Time Stop

Three story spells that change what the caster can reach, or when they act
([for players](srd-5.2.1-story-turns.md#the-ethereal-plane-and-stopped-time)). Source:
SRD 5.2.1 PDF pp. 113, 129 and 170. Code: `ethereal_spells.go` in
`internal/rules/srd521`, and `ethereal.go` in `internal/combat`, `internal/game` and
`internal/engine`.

| Spell | Resolves as |
|---|---|
| Etherealness (7, Bard, Cleric, Sorcerer, Warlock, Wizard) | The caster is on the Ethereal Plane for up to 8 hours. A slot above level 7 takes others within 10 feet along: 2 with level 8, 5 with level 9. In a fight it ends the encounter for the caster. |
| Blink (3, Sorcerer, Wizard) | 1 minute. In a fight Edda rolls the d6 as each of the caster's turns ends. On 4 or higher the caster is away until their next turn starts. |
| Time Stop (9, Sorcerer, Wizard) | 1d4 + 1 turns in a row for the caster, after the turn in which they cast it. |

- **Two sides.** `ethereal` in the live casting names who is on the Ethereal Plane.
  While they are there, the previews leave out targets on the other side, and a
  confirmation that names one is refused. Starting a fight, trade, Teleport, Transport
  via Plants and Tree Stride are refused. Plane Shift works, and takes whoever goes
  out of the casting.
- **Coming back.** `stats.srd521_ethereal_return` holds the spot, whether it is free
  and, if not, who comes back in it and how far the nearest free space is. Each of them
  takes 2 Force damage for each foot. It counts for one casting and location.
- **Away under Blink.** `blinked` on the encounter keeps foes, areas and allies from
  reaching the caster. The caster takes no Reaction, and Spirit Guardians and Conjure
  Woodland Beings reach nobody meanwhile. A foe attacks an ally in reach, or holds.
  `budget.returned` marks the turn that brings the caster back. Until they do
  something else, `blink:blink-back` puts them in another space within 10 feet; the
  storyteller gives the distances.
- **Extra turns.** `time_stop` on the encounter counts the turns that are left, and
  `extra_turns` tells them apart from the turn before. The round, the clock and the
  turn order wait. Nobody makes an Opportunity Attack in them. The spell ends when a
  confirmed action changes another creature's Hit Points, conditions, or the effects on
  it. The turn in progress goes on.

Limits:

- A plane the rules don't name is taken to border the Ethereal Plane.
- When Etherealness runs out of time, Edda takes the space to be free.
- There are no fights on the Ethereal Plane, and the storyteller can't stage one.
- Outside a fight Blink isn't rolled, and Time Stop only says how many turns there are.
- An attack that misses, or a saving throw that succeeds against an effect that then
  does nothing, doesn't end Time Stop.
- Edda doesn't measure Time Stop's 1,000 feet. A spell that takes the caster farther
  away also takes them out of the fight, and the extra turns with it.

Tests: `ethereal_spells_test.go`, `internal/combat/ethereal_test.go` and
`ethereal_integration_test.go`.

### Wind Walk

A level 6 Druid spell of 1 minute that turns the caster and up to ten willing creatures
within 30 feet into wisps of cloud for 8 hours
([for players](srd-5.2.1-story-turns.md#travel-as-a-cloud)). Source: SRD 5.2.1 PDF
p. 174. Code: `wind_walk.go` in `internal/rules/srd521`, `internal/db`, `internal/game`
and `internal/engine`.

- **Who.** The storyteller rules who is close enough, as for Etherealness. The caster's
  casting lists them, and each has their own `srd521_wind_walk` with the form they are
  in, because each changes on their own. A new casting takes a creature over from an
  older one.
- **A cloud** has a Fly Speed of 300 feet and hovers, Resistance to Bludgeoning,
  Piercing and Slashing damage, and Immunity to Prone. `cloudGate` and, in a fight,
  `Encounter.Spend` refuse everything that costs an action, a Bonus Action or a Reaction,
  except the Dash and the change of form. Moving, talking and what costs nothing stay.
- **Changing.** `wind-walk-turn` takes a Magic action, and 1 minute later the creature
  has the other form. A cloud that takes its own shape again stays a cloud and is Stunned
  meanwhile, which ends its Concentration. A creature that becomes a cloud again is not
  Stunned.
  - Outside a fight the minute passes at once. With the entry `all`, every companion at
    the same location who is in the same form changes too.
  - In a fight each changes only itself, over ten rounds. If the fight ends while a cloud
    takes its own shape again, the rest of the minute passes.
- **In the air.** Whoever has their own shape again and a recorded height falls, unless
  something else holds them up. When the spell itself ends, a cloud sinks 600 feet
  gently and falls the rest.
- **Ending it.** The caster dismisses it for everybody at no cost. Dispel Magic ends it on
  its target, and so does the storyteller's `end_magic` when it names one creature.
- **Far travel.** The storyteller tells how far they get, at about 30 miles an hour.
  Travel by the hour on foot is refused.

Limits:

- An ally that is a cloud keeps the Speed of its stat block in a fight, and makes no
  attacks.
- A foe that is a cloud isn't played.

Tests: `wind_walk_test.go` in `internal/rules/srd521` and `internal/combat`, and
`wind_walk_integration_test.go`.

### Held spells

Charm Person, Charm Monster, the Dominate spells, Suggestion, Mass Suggestion, Modify
Memory, Imprisonment, Hold Person, Hold Monster, Sleep, Blindness/Deafness, Power Word
Stun and Irresistible Dance can take hold of a creature outside a fight as well as in one
([for players](srd-5.2.1-story-turns.md#spells-that-hold-a-creature)). Source: SRD
5.2.1 PDF pp. 112-113, 125-126, 140-143, 149-150, 154, 163 and 166. Code: `held_spells.go` in
`internal/rules/srd521`, `internal/game` and `internal/engine`, and
`internal/game/imprisonment.go`.

- **Where the hold is kept.** In a fight the encounter keeps an affliction. Outside one
  the caster's `stats.srd521_story_magic` lists the creatures under `held`, each with its
  Wisdom save. A creature is in one place at a time: Initiative moves it into the
  encounter (`materializeHeld`), and the end of the fight moves it back (`carryHeld`).
- **Outside a fight** the spells reach the creatures of the
  [company ruling](gm-rulings.md), with their stat blocks. The save has no Advantage
  there. The storyteller reads whom each spell holds, how such a creature behaves and
  what the player said.
- **Saves on each turn.** Hold Person, Hold Monster, Blindness/Deafness, Power Word Stun
  and Irresistible Dance let the creature save again on each of its turns. Outside a fight
  that is every 6 seconds of campaign time. The saves are rolled as soon as the spell takes
  hold, and `until` keeps the second at which one succeeds. Nobody is told that second:
  the sheet and the storyteller read that the creature saves again, and the action that
  passes it tells that the spell has ended. A fight that starts earlier goes on with a
  save each turn.
- **Sleep** gives its second save at once outside a fight. Whoever fails both sleeps for
  the rest of the minute. A known creature can be shaken awake with `sleep:shake`, or the
  storyteller ends the spell on it.
- **Power Word Stun** has no duration. A creature that fails 1,000 saves in a row can't
  succeed and stays Stunned. Neither its caster nor Dispel Magic can end the spell.
- **Damage** outside a fight is noted on the hold (`HurtHeld`) and answered in the same
  action: a Dominate spell gives the save again, and the charms, the suggestions and Sleep
  end. It doesn't end the spells whose saves come each turn.
- **Own words.** `stats.srd521_held_ruling` holds who, what (up to 25 words for a
  suggestion), whether it can work and what the creature does in a fight: go or stay. It
  counts for one spell, option and location, and for one slot level with Modify Memory.
  A casting uses it up.
- **When a suggestion is carried out**, or the story breaks a hold, the storyteller ends
  it with `end_magic`. `which` can name one of several creatures.
- **A charm that is over** leaves `srd521_charm_aware` on the creature, with the campaign
  second from which it knows. A live Geas and a changed memory reach the storyteller the
  same way.
- **Ending a fight.** `combat-stand-down` ends a fight in which everyone left standing
  is held by one of the player's charms, Dominate spells, suggestions or prisons other
  than the chains, or is Unconscious from their Sleep. Nobody counts as defeated.
- **Stored fights.** An encounter saved before Hold Person and Sleep became afflictions
  still loads: `Encounter.UnmarshalJSON` turns its `hold` and `sleep` into them.

| Spell | Resolves as |
|---|---|
| Modify Memory (5, Bard, Wizard) | A Wisdom save, or the creature forgets an event, recalls it clearly, remembers it differently or remembers one that never happened. The slot sets how old the event can be: 24 hours, then 7 days, 30 days, 365 days, and any time with level 9. Outside a fight the memory takes hold at once. In a fight the creature is Charmed and Incapacitated until the caster ends the concentration on a later turn. Damage to it or another spell cast on it ends the spell and changes nothing. The memory is `srd521_memory` on the creature. Remove Curse and Greater Restoration restore the true one. |
| Imprisonment (9, Warlock, Wizard) | One minute, outside a fight, with a statuette worth 5,000+ GP that the spell doesn't use up. A Wisdom save, or one of five prisons until dispelled or until what the player named happens. A success keeps the spell away for 24 hours (`srd521_imprisonment_immune`). In chains the creature is Restrained and can still fight. In the slumber it is Unconscious. In the other three nobody meets it: no action can target it, and no fight can include it. Scrying, Locate Creature and Detect Thoughts never find it. |

Limits:

- In a fight the three Dominate spells know five orders: approach, go away, halt,
  attack, and attack with the Reaction.
- Remove Curse and Greater Restoration restore every changed memory of a creature. In a
  fight Greater Restoration reaches only the caster.
- Animal Friendship and Banishment don't count for ending a fight.
- In a fight, damage that ends a Suggestion leaves the caster's concentration running, and
  so does a repeated save that frees the last creature.

Tests: `held_spells_test.go`, `internal/combat/depart_test.go`,
`internal/combat/spell_effects_test.go`, `held_spells_integration_test.go`,
`turn_holds_integration_test.go` and `imprisonment_integration_test.go`.

### Riders and areas outside a fight

What a spell leaves on a creature for a round, and what a lasting area does on later turns,
also works between fights (#2349 F02). Source: SRD 5.2.1 PDF pp. 113, 115, 128, 141, 157-158,
162, 164-165, 167, 172 and 174, CC-BY-4.0; the timing outside a fight is an Edda adaptation.
Code: `aftereffects.go`, `zone_holds.go` and `zone_turns.go` in `internal/rules/srd521` and
`internal/engine`, and `internal/game/zone_turns.go`.

**What a hit or a failed save leaves.** The caster's `stats.srd521_story_magic` keeps it
under `held`, as for a [held spell](#held-spells). The storyteller reads it. It goes along
into a fight that starts in time.

| Spell | Outside a fight |
|---|---|
| Ray of Frost | 10 feet less Speed for 6 seconds. |
| Shocking Grasp | No Opportunity Attacks for 6 seconds. |
| Chill Touch | No healing for 6 seconds. A healing spell cast in that time heals nothing. |
| Ray of Sickness | Poisoned for 6 seconds. |
| Sunburst | Blinded for up to 1 minute, with a Constitution save every 6 seconds. |
| Vitriolic Sphere | The later 5d4 Acid damage follows at once. |
| Ice Storm | The ground is Difficult Terrain for 6 seconds, and in a fight that starts by then until the end of the caster's first turn. |

Nobody can dispel or dismiss these.

**What holds a creature.** Whoever Web, Entangle or Black Tentacles takes hold of is
Restrained until it breaks free or the spell ends. Outside a fight it tries every 6 seconds
with a Strength (Athletics) check against the caster's spell save DC. The checks are rolled at
once, and nobody is told the second at which one succeeds. The hold moves into a fight and out
of it. In a fight a foe that the area holds takes its action to break free when it has nobody
to attack. A foe that no roll can free doesn't try.

**The turns of an area.** Outside a fight the caster lets 6 seconds pass with
`<spell>:next-turn`, without an action or a slot. Before each of them the storyteller says who
is in the area, and each of those creatures meets it once.

| Spell | What happens to whoever is there |
|---|---|
| Web | A Dexterity save, or Restrained. Whoever leaves the webs is free. Webs that nothing holds collapse on the first turn. |
| Black Tentacles | A Strength save, or 3d6 Bludgeoning damage and Restrained. |
| Stinking Cloud | A Constitution save, or Poisoned without an action or a Bonus Action for those 6 seconds. |
| Sleet Storm | A Dexterity save, or Prone and no more Concentration. |
| Gust of Wind | A Strength save, or pushed 15 feet away. |
| Cloudkill, Incendiary Cloud | The save and damage of the spell, after the cloud has rolled 10 feet away from the caster. |
| Blade Barrier, Flaming Sphere, Insect Plague, Moonbeam, Wall of Fire, Wall of Thorns | The save and damage that they deal on a later turn of a fight. |
| Spike Growth | 2d4 Piercing damage for every 5 feet it travels over the thorns. |

**Spike Growth** asks three more questions: who travels over the thorns, how many feet, and
who of them didn't see the spell cast and searches the ground first. A searcher that succeeds
on a Wisdom (Perception or Survival) check against the caster's spell save DC notices the
thorns and stays off them. Its stat block's better skill counts, or the Wisdom that the
storyteller ruled. The thorns are on the ground, so a jump or a flight over them does no harm.

Limits:

- An area form lists creatures and the caster. Other characters of the party and the
  caster's own summoned creatures can't be ruled into an area.
- Cover doesn't count for a later save, and a creature that a spell holds saves without the
  Disadvantage or the sure failure that its condition would give.
- What lasts for a round isn't taken out of a fight that ends.
- Emanations around a creature, conjured spirits, Grease and Zone of Truth act turn by turn
  only in a fight. So do the round-long riders of Guiding Bolt, Starry Wisp, Vicious Mockery
  and Color Spray.
- In a fight everyone counts as having seen Spike Growth cast, and foes still take the
  shortest way over the thorns. A foe next to its enemy attacks instead of breaking free.
- A fight's thorns hurt for each 5 feet by themselves. Outside one all the feet of those 6
  seconds are one roll.

Tests: `aftereffects_test.go`, `zone_turns_test.go`, `travel_test.go`,
`after_effects_integration_test.go`, `zone_turns_integration_test.go` and
`zone_escape_integration_test.go`.

### Phantasmal Force

Phantasmal Force (2, Bard, Sorcerer, Wizard; #2349 F10) is a held spell that also hurts
([for players](srd-5.2.1-story-turns.md#a-phantasm-in-one-mind)). Source: SRD 5.2.1 PDF
pp. 151-152. Code: `phantasm.go` in `internal/rules/srd521` and `internal/engine`,
`held_spells.go` in `internal/game` and `afflictions.go` in `internal/combat`.

- **The lists.** The SRD's class lists leave the spell out, but its own entry names all
  three classes, and PDF p. 105 says that the entry tells whose list a spell is on. Edda
  follows the entry. It is the only spell on which the two disagree about these classes.
- **The answer.** `stats.srd521_held_ruling` holds the creature, what it perceives,
  whether that can work, `harm` (harmless, dangerous and standing in its place, or
  dangerous and following the creature) and whether the creature `studies` the phantasm
  in a fight or fights on.
- **The save** is Intelligence, and the spell needs concentration for 1 minute. A
  creature of the company or of the fight whose stat block isn't known can't be named.
- **Damage.** A dangerous phantasm deals 2d8 Psychic at the casting and as each of the
  caster's later turns starts. Outside a fight only the casting rolls; the storyteller
  reads that the phantasm goes on hurting.
- **Getting away.** A phantasm that stands in its place stops hurting once the creature
  has moved more than 10 feet on its own. A creature that can move does so before its
  turn ends. Being pushed or carried doesn't count.
- **Studying it** takes the creature's action: an Intelligence (Investigation) check
  against the caster's spell save DC. A success ends the spell and the concentration.

Tests: `phantasm_test.go` in `internal/rules/srd521` and `internal/combat`,
`held_spells_test.go` in `internal/game` and `phantasm_integration_test.go`.

### Dream

Dream sends a messenger into a creature's sleep
([for players](srd-5.2.1-story-turns.md#dreams)). Source: SRD 5.2.1 PDF p. 126. Code:
`dream.go` in `internal/rules/srd521`, `internal/game` and `internal/engine`, and
`internal/db/nightmares.go`.

- **The answer.** `stats.srd521_dream_ruling` holds whose dreams, who the messenger is,
  the message, and whether the creature is awake, asleep with the hours of sleep left,
  or beyond reach. Anyone the story has shown on the same plane can be named. A message
  for a nightmare has at most 10 words.
- **The trance** is Incapacitated on the messenger, with a Speed of 0. It ends the
  messenger's concentration, and they cast nothing meanwhile. It lasts up to 8 hours. When
  the creature is awake, the messenger waits or leaves, and `dream:enter-dream` asks again
  whether it sleeps.
- **A nightmare** is chosen at the casting. The creature makes a Wisdom save. On a failure
  the creature keeps `srd521_nightmare` with the damage, 3d6 Psychic, and the time it
  wakes. The campaign clock deals the damage then; a fight that includes the creature
  wakes it at once. The storyteller reads that the rest gave no benefit.

Limits:

- Only creatures the story has shown can be the dreamer, not other player characters.
- Edda takes it that the messenger is willing and that the caster touches them, when both
  are in the same place.
- The storyteller can't wake a sleeper early, except with a fight. A second nightmare
  before the creature wakes takes the place of the first.
- Damage that the clock deals doesn't end a charm on the creature.

Tests: `dream_test.go` and `dream_integration_test.go`.

### Wards on places

Glyph of Warding, Symbol, Guards and Wards, Antipathy/Sympathy and Private Sanctum are
story spells that wait where they were cast
([for players](srd-5.2.1-story-turns.md#wards)). Source: SRD 5.2.1 PDF pp. 109, 136, 137,
156 and 166-167. Code: `place_wards.go` in `internal/rules/srd521`, `internal/combat`,
`internal/game` and `internal/engine`, and `internal/tools/spring_ward.go`.

| Spell | Resolves as |
|---|---|
| Glyph of Warding (3, Bard, Cleric, Wizard) | One hour and diamond dust worth 200+ GP. An explosive rune deals 5d8 of one of five damage types, 1d8 more for each slot level above 3, with a Dexterity save for half. A spell glyph [stores a prepared spell](#spells-in-a-glyph) at the glyph's level or lower, for a slot of its own. |
| Symbol (7, Bard, Cleric, Druid, Wizard) | One minute and diamond dust worth 1,000+ GP. Death, Discord, Fear, Pain, Sleep or Stunning, each with its save. It works for 10 minutes once something sets it off. |
| Guards and Wards (6, Bard, Wizard) | One hour, a silver rod worth 10+ GP, 24 hours. The corridors mislead on 1 to 50 of a d100, the webs on the stairs Restrain, and one more effect of five. Each of the four parts can be dispelled alone. |
| Antipathy/Sympathy (8, Bard, Druid, Wizard) | One hour, 10 days. Creatures of one kind are Frightened or Charmed on a failed Wisdom save. A success frees a creature and keeps the spell off it for 1 minute. |
| Private Sanctum (4, Wizard) | 10 minutes, 24 hours. A Cube of up to 100 feet, 100 feet more for each slot level above 4, secured in the ways the caster picks out of six. |

- **What a ward keeps.** The live casting has a `ward` record: the stored spell and its
  slot, the ways Private Sanctum secures the area, when something set it off, the parts
  that ended and who is safe from it for now. `held` lists the creatures it holds.
- **Setting one off.** Outside a fight the storyteller calls `spring_ward` with the
  creatures in the ward and a stat block for each. A ruling of the owner on what a creature
  is comes first. In a fight the player chooses `<spell>:set-off` on their own turn, says
  what the foes do, and the storyteller answers whether that sets the ward off and whom it
  takes in (`stats.srd521_ward_spring`, for that turn). Both run the same rules
  (`wardSpring`): one damage roll for everyone, a save for each, Magic Resistance,
  Evasion, Resistances and condition Immunities.
- **Holds.** On a character the condition is an instance `ward:<cast>` that ends with the
  campaign clock. In a fight the encounter keeps an affliction for each creature besides
  (`materializeWards`, `carryWards`). A creature that Fear or Antipathy frightens runs
  from the caster on its turns. Webs and other bonds are a Strength save at the end of each
  turn in a fight.
- **Discord** is a condition of its own, `discord`, with Disadvantage on attack rolls and
  ability checks.
- **Every day.** `stats.srd521_ward_days` counts the days in a row on which a caster wards
  the same area with Guards and Wards or Private Sanctum. The player says at the casting
  whether it is the same area. On day 365 the ward lasts until dispelled. A new casting on
  an area takes the place of the earlier one.
- **Private Sanctum** stops the sensors of Clairvoyance and Scrying, and a Scrying whose
  target is in it, when the caster chose so. The forms of the travel spells quote the
  sanctums that stop them. The storyteller plays the rest.
- **The end.** The caster can dismiss a ward with a time span, so not a glyph or a symbol.
  Dispel Magic ends a ward, one part of Guards and Wards or its hold on a creature, and
  `end_magic` does the same for the story.

Limits:

- In a fight a ward goes off only on the player's turn, and the only forced movement is
  away from the player's character. The storyteller plays Sympathy's pull, the Gust of
  Wind's push and what Suggestion says.
- Outside a fight a condition lasts its full time: Edda rolls no repeated saves there.
- Player characters other than the acting one can't be named in `spring_ward`.
- Edda doesn't measure areas, or whether a glyph was moved more than 10 feet.
- Spells without a question for the storyteller, such as Misty Step and Blink, don't check
  for a Private Sanctum.

Tests: `place_wards_test.go` in `internal/rules/srd521` and `internal/combat`, and
`place_wards_integration_test.go`.

#### Spells in a glyph

"The spell must target a single creature or an area" (p. 136). Of the 303 spells of level 1
to 9 on the Bard, Cleric, Druid and Wizard lists, a glyph stores 166. The others work on
their caster only, are for several creatures that the caster picks, are for an object, a
corpse or a place, make something that isn't hostile, need their caster to stay with them,
are Reactions, or are wards. `notStored` in `stored_spells_test.go` names each one with its
reason. Code: `stored_spells.go` in `internal/rules/srd521` and `internal/engine`.

- **Casting it.** The form asks for the spell, its slot and its option, such as the damage
  type of Chromatic Orb, and for the words of a Suggestion, a Sending or a Geas. The caster
  needs the spell prepared, a slot for it and its components. A costly one is used up as in
  a cast.
- **Who is hit.** A spell for one creature works on the one that sets the glyph off. An area
  is centered on it, and the storyteller says who else is in it. All rays of Scorching Ray
  and all darts of Magic Missile strike the one creature. Several chosen creatures of a
  higher slot don't come up either.
- **What it does.** `StrikeOf` writes each spell as one `WardStrike`: a save or a spell
  attack at the caster's modifier, damage, a condition or another state, and what follows
  later. In a fight the usual records do the rest: the repeated saves of Hold Person, the
  tally of Flesh to Stone and Contagion, Weird's and Conjure Elemental's repeated damage,
  Slow, Confusion, Command, Dominate Person, Banishment, Maze and so on.
- **How long.** A spell with Concentration lasts its full duration with nobody
  concentrating. One that stays in its place, such as Stinking Cloud, Moonbeam or Spiritual
  Weapon, goes on catching creatures for that long. Fear, Hypnotic Pattern and Entangle
  catch only those who are there when the glyph goes off.
- **Beneficial spells** have their real effect on the glyph's own caster, whose own
  Concentration goes on: Haste and Heroism in a fight, the others anywhere. On another
  creature Edda heals it, ends the conditions and curses, and tells the story the rest. An enemy in a fight isn't willing, so a spell for a willing
  creature does nothing to it.
- **Dispel Magic** in a glyph rolls against every spell on the creature. **Polymorph** gives
  it the Beast's Hit Points, and **Prismatic Spray** rolls a ray for each creature.

Limits:

- In a fight Edda plays the first strike of Call Lightning, Sunbeam and Storm of Vengeance,
  and the storyteller tells the later ones. A Spiritual Weapon, an Arcane Hand or a Fey
  spirit attacks again when the player says that the glyph goes off again.
- A creature that a stored Dominate Person holds only protects itself: nobody is there to
  command it.
- Banishment, Maze and Resilient Sphere don't take the player's own character out of a
  fight, and Slow, Confusion, Dragon's Breath, Sequester and the like on that character are
  told, not applied.
- Outside a fight Edda rolls the repeated saves that decide a spell (Sleep, Flesh to Stone,
  Contagion, Power Word Stun). The others last their full time.
- The damage of a Phantasmal Force on later turns, and shaking a creature awake, are told.
- Imprisonment, True Polymorph and Planar Binding can't be stored, although they target a
  creature: their caster has to choose, or stay, while they are cast.
- A character whom a stored Disintegrate drops to 0 Hit Points makes death saves as usual.
- A stored Freezing Sphere freezes no water, and nobody can hold it back.

Tests: `stored_spells_test.go` in `internal/rules/srd521` and
`stored_spells_integration_test.go`.

### Holy ground

Forbiddance and Hallow ward the ground itself against types of creatures
([for players](srd-5.2.1-story-turns.md#holy-ground)). They are wards on places that nothing
sets off: they work on whoever is there. Source: SRD 5.2.1 PDF pp. 133 and 138. Code:
`holy_ground.go` in `internal/rules/srd521`, `internal/combat`, `internal/game` and
`internal/engine`.

| Spell | Resolves as |
|---|---|
| Forbiddance (6, Cleric; Ritual) | 10 minutes and ruby dust worth 1,000+ GP, for a day. Up to 40,000 square feet, 30 feet high. Nobody gets in by teleportation, a portal or travel between planes. The caster picks the creature types that it hurts out of six: 5d10 Radiant or Necrotic damage when one enters the area for the first time on a turn, and when it ends its turn there. A creature that says the password as it enters takes none. The 30th casting in 30 days on the same area lasts until dispelled, and uses up the dust. |
| Hallow (5, Cleric) | 24 hours and incense worth 1,000+ GP, which it uses up. It lasts until dispelled and reaches up to 60 feet from the point touched. The caster picks the creature types out of six that can't willingly enter, or none. They can't possess, charm or frighten anybody there, and what they did before ends. It has one extra effect. |

Hallow's extra effects:

| Effect | In a fight | Outside a fight |
|---|---|---|
| Courage | The chosen types can't become Frightened there. | The storyteller plays it. |
| Darkness, Daylight | The area is dark or bright. The slot level decides against Darkness, Daylight and other light from spells. | The same, for a spell that reads the light. |
| Extradimensional Interference | The chosen types can't teleport in or out. | The forms of the travel spells quote it. |
| Fear | The chosen types are Frightened while they are there. | The storyteller plays it. |
| Resistance, Vulnerability | To one damage type, for the chosen types. | The storyteller plays it. |
| Peaceful Rest, Silence, Tongues | The storyteller plays them. | The same. |

- **What it keeps.** The `ward` record of the live casting has `ground`: the types, how far
  the area reaches from its middle, and the types and the damage type of the extra effect.
- **In a fight** the player chooses `<spell>:who-is-there`, without an action, and the
  storyteller answers who is on the ground and who said the password
  (`stats.srd521_ground_ruling`, for that turn). The encounter then holds a barrier with
  the ground's middle and follows every step. A willing step of a creature that a Hallow
  keeps out ends at the edge. Forced movement doesn't. The player can say it again at any
  time.
- **Forbiddance's damage** comes once for entering on a turn and once more for ending the
  turn there. It has no save. Whoever stands there when the storyteller first says so
  hasn't entered.
- **Outside a fight** the storyteller calls `spring_ward` for a creature that enters a
  Forbiddance or is still there after 6 seconds. Edda refuses the types that it doesn't
  hurt.
- **Teleportation.** In a fight Misty Step and other teleports can't end on the ground of a
  Forbiddance. Outside one, the forms of Dimension Door, Teleport, Plane Shift and the
  other travel spells name the grounds that stop them.
- **The same ground.** The form names the grounds that are there already, and the
  storyteller says whether the new one touches them. Neither spell works then. A
  Forbiddance on the same area renews the earlier one instead.

Limits:

- In a fight neither spell does anything until the storyteller has said who is on the
  ground. Creatures that join later, and allies that walk, are not followed until the
  player asks again.
- Positions in a fight are on one line, from the caster to the foe. When no middle on that
  line fits who is inside, nobody enters or leaves until the player asks again.
- A charm or a fear that Hallow ends doesn't come back when the creature leaves the ground.
- Foes' own teleports aren't checked against either spell.
- Edda doesn't measure areas or the height of 30 feet.
- The storyteller plays a possession that Hallow stops or ends, since no creature in Edda
  possesses anybody.

Tests: `holy_ground_test.go` in `internal/rules/srd521` and `internal/combat`, and
`holy_ground_integration_test.go`.

### Directed spells

Control Water, Faithful Hound and Project Image are kept like wards on places, and their
caster directs them with a Magic action
([for players](srd-5.2.1-story-turns.md#spells-you-direct)). Source: SRD 5.2.1 PDF pp. 119,
129 and 156. Items: #1860–#1864, #1873–#1876 and #1950–#1952. Code: `directed_spells.go` in
`internal/rules/srd521`, `internal/game` and `internal/engine`, and
`internal/combat/hound.go`.

| Spell | Resolves as |
|---|---|
| Control Water (4, Cleric, Druid, Wizard) | A Cube of up to 100 feet within 300 feet, for 10 minutes with Concentration. The choices are `flood`, `wave`, `part-water`, `redirect-flow` and `whirlpool`. `again-<choice>` repeats an effect or changes it, for a Magic action. |
| Faithful Hound (4, Wizard) | 8 hours. The hound bites one enemy within 5 feet of it at the start of each of the caster's turns: 4d8 Force damage, or none after a Dexterity save. `move-hound` sends it up to 30 feet for a Magic action. |
| Project Image (7, Bard, Wizard) | A statuette worth 5+ GP, up to 500 miles, for a day with Concentration. `direct-image` moves the image up to 60 feet for a Magic action. An Intelligence (Investigation) check sees through it. |

- **The whirlpool** deals 2d8 Bludgeoning damage, or half after a Strength save. Outside a
  fight the storyteller calls `spring_ward` for each creature that enters it or is still
  there after 6 seconds, and with the effect `swim-away` for one that tries to get out with
  a Strength (Athletics) check. In a fight the player chooses `control-water:set-off`, as
  for a ward.
- **The wave** turns a vehicle over on 1 to 25 of a d100. The storyteller says how many it
  strikes, in `vehicles` of `spring_ward`.
- **The hound** is a barrier in the fight that stops nobody: its middle is the hound's
  space, and inside are the creatures within 5 feet of it. The player says beside whom it
  appears or goes. It keeps its place while the others walk.
- **The image** keeps in `ward.saw` who saw through it. The creature can be anywhere, since
  the image is. `end_magic` ends the spell when the image takes damage.

Limits:

- A hound that was there before a fight starts beside the caster. It doesn't bite during
  Time Stop. A foe that Edda knows no saving throws for isn't bitten, and a note says so.
- A fight has no place for the whirlpool, so it pulls nobody closer there. The wave is a
  note at the start of the caster's turns, and what it does is up to the story.
- The storyteller plays the hound's bark and Truesight, and what the caster sees and hears
  through the image. Edda doesn't measure how far the caster is from the hound outside a
  fight.

Tests: `directed_spells_test.go` in `internal/rules/srd521`, `hound_test.go` in
`internal/combat`, `spring_ward_test.go` in `internal/tools` and
`directed_spells_integration_test.go`.

### Contingency

Contingency is kept like a ward, but it is on its caster and goes where they go
([for players](srd-5.2.1-story-turns.md#a-spell-that-waits-for-you)). Source: SRD 5.2.1 PDF
p. 119. Items: #1856, #1857 and #1858. Code: `contingency.go` in `internal/rules/srd521`,
`internal/game` and `internal/engine`.

- **The casting** takes 10 minutes and a statuette worth 1,500+ GP, which the caster keeps.
  The player says what sets it off and picks one of the prepared spells it can hold, with
  its option and its slot. That slot, and Holy Water or diamond dust that the spell
  consumes, are spent with the casting. A scroll of Contingency still spends the slot of
  the second spell, and needs no statuette.
- **What it keeps.** The live casting has a `ward` record with the spell (`stored`,
  `stored_choice` and `stored_slot`) and the statuette (`statuette_id`).
- **Setting it off.** Outside a fight the storyteller calls `spring_ward` with `character`
  true and no creatures. In a fight the player chooses `contingency:set-off` on their own
  turn, and the storyteller answers whether it happened. It takes no action, and works for
  a caster who is at 0 Hit Points or Incapacitated.
- **The spell** resolves as a casting of its own (`releaseHeld`), on the caster alone. It
  spends nothing, needs no components and doesn't count as casting a spell, so
  Invisibility stays. A spell that needs Concentration takes the place of the one the
  caster concentrates on, and ends at once when they are Incapacitated.
- **The end.** Contingency ends once its spell has taken effect, after 10 days, with a new
  casting, and with Dispel Magic. `SettleContingency` ends it after every action and story
  tool that leaves the statuette with somebody else or on a cart.

It can hold Comprehend Languages, Cure Wounds, False Life, Heroism, Longstrider, Mage
Armor, Protection from Evil and Good, Aid, Alter Self, Blur, Darkvision, Enhance Ability,
Enlarge/Reduce, Invisibility, Mirror Image, Pass without Trace, Protection from Poison, See
Invisibility, Spider Climb, Beacon of Hope, Blink, Fly, Gaseous Form, Haste, Nondetection,
Protection from Energy, Tongues, Water Breathing, Water Walk, Death Ward, Fire Shield,
Freedom of Movement, Greater Invisibility and Stoneskin.

Limits:

- It can't hold the other spells with a range of Self or a target the caster could be, such
  as cantrips, Dimension Door, Levitate, Detect Magic, Lesser Restoration, Remove Curse and
  Mass Cure Wounds. They need an answer about the scene when they take effect.
  Alter Self comes without Change Appearance.
- Heroism, Mirror Image, Haste and Fire Shield work only in a fight, so a Contingency that
  holds one goes off only there.
- In a fight it goes off on the caster's turn, not at the moment itself.
- Outside a fight the storyteller has to notice that the trigger happened.

Tests: `contingency_test.go` in `internal/rules/srd521` and
`contingency_integration_test.go`.

### Clone

Clone is over once it is cast, but Edda keeps the duplicate on the caster's sheet like a
lasting spell ([for players](srd-5.2.1-story-turns.md#a-second-body)). Source: SRD 5.2.1 PDF
p. 115. Items: #1848 and #1849. Code: `clone.go` in `internal/rules/srd521`,
`internal/game` and `internal/engine`.

- **The casting** takes an hour, a diamond worth 1,000+ GP and a sealable vessel worth 2,000+
  GP. The diamond is consumed. The vessel leaves the caster's things and stays where the
  clone grows. A scroll needs neither. The player names the creature and where the vessel
  stands, and chooses the age. The storyteller answers whether the creature is alive and
  touched, or a cubic inch of its flesh, and whether it fits in the vessel.
- **What it keeps.** The live casting has a `clone` record: the creature (`of`, `name`,
  `character`, `own`), the second at which the clone is finished (`grown_at`, 120 days
  later) and the vessel (`vessel_id`).
- **Whom.** The caster, the owner's other characters here, and every creature the story has
  shown the caster on this plane. One that isn't here says that a piece of its flesh is
  needed.
- **The death.** `settleClones` offers `clone:wake` when the creature died after the clone was
  finished and no fight is going on. It takes no action, and works for a dead caster. The
  storyteller answers whether the soul is free and willing and the vessel undisturbed.
- **The new body.** A character wakes at the vessel with all their Hit Points. Death,
  conditions, Exhaustion, suffocation, and lowered ability scores and Hit Point maximum stay
  with the old body. Another creature wakes with the Hit Points it had at the casting, or its
  stat block's average if that is more.
- **The belongings** stay with the old body (`LeaveBelongings`): the character's items and coins
  belong to nobody, and the record lists them under `left`. `clone:gather` gives them back
  once the caster and the character are there and the storyteller agrees.
- **The vessel** goes back to the caster if they are where it stands.
- **The end.** The storyteller calls `end_magic` when somebody disturbs the vessel, or takes
  the belongings. Dispel Magic doesn't reach a clone.

Limits:

- An owner's other character has to be with the caster. Edda offers no piece of their flesh.
- A Wizard's spellbook is part of the character's record, so it stays with them.
- Lasting spells on the old body stay listed until they end, and curses go with the soul.
- What is loaded on an animal, a vehicle or a vessel stays there, as does a Secret Chest on
  the Ethereal Plane.
- Edda doesn't track what a creature that isn't a character carries.
- Somebody who takes only some of the belongings is told in the story. The storyteller then
  hands out what is left, instead of `clone:gather`.
- Edda keeps no age, so a younger clone is only a word on the sheet and to the storyteller.

Tests: `clone_test.go` in `internal/rules/srd521` and `clone_integration_test.go`.

### Magic Jar

Magic Jar takes the caster's soul out of their body: into a container, and from there into a
Humanoid ([for players](srd-5.2.1-story-turns.md#in-somebody-elses-body)). Source: SRD 5.2.1
PDF pp. 146–147. Items: #1898–#1902. Code: `magic_jar.go` in `internal/rules/srd521`,
`internal/game` and `internal/engine`.

- **The casting** takes a minute and a gem, crystal or reliquary worth 500+ GP. That is the
  container. It leaves the inventory at once, because it is destroyed when the spell ends. The
  spell lasts until dispelled, without Concentration.
- **What it keeps.** The live casting has a `jar` record: the host, where the container
  stands or that the host carries it, whether the own body is dead, and what lies with it.
  The own body lies where the spell was cast. The character in the campaign is always the
  soul: in the container it is where the container is, in a host it is where the host is.
- **In the container** the character can only possess somebody or return. Every other action,
  a rest and a fight are refused with the reason. Senses and mind still work, so ability
  checks and saving throws can be rolled.
- **Possession** (`magic-jar:possess`, an action) goes for a Humanoid within 100 feet that the
  caster can see and that has a stat block. The company form asks for it. It makes a
  Charisma save. On a success the caster can't try it again for 24 hours
  (`srd521_jar_resisted` on the creature).
- **In a host** `EnterHost` puts the host's Hit Points, Hit Point Dice, Strength, Dexterity,
  Constitution, Speed and senses in place of the caster's, and keeps the caster's in
  `srd521_host`. Class, level, spells, proficiencies, Intelligence, Wisdom and Charisma
  stay. What is about the body stays with it: Hit Points from Aid, conditions, Exhaustion,
  potions. Concentration, curses and lasting spells go with the soul.
- **Belongings.** The caster's things and coins stay with their own body. The host has what its
  stat block lists: armor, weapons and spell components. It wears its armor and holds its
  first weapon. What the host used up doesn't come back.
- **The host's own soul** is in the container. The creature is nowhere in the campaign for
  that long: no spell reaches it and it can't be staged for a fight.
- **The container** stays where it is or goes along (`take-container`, `leave-container`, no
  action). The way back to it (`return-to-container`, a Magic action) works only while it is
  in reach. The host gets its body back with the Hit Points that are left.
- **The host dies** at 0 Hit Points. The caster makes a Charisma save against their own spell
  save DC. On a success they are in the container, if that is in reach. Otherwise they die.
  In a fight, leaving or losing the host ends the fight for the caster.
- **The end.** Returning to the own body, Dispel Magic, or the storyteller's `end_magic` when
  somebody breaks the container. Each soul goes to its own body if that is alive and in
  reach. A soul that can't, dies. `settleHosts` does this after every action and says
  what became of everybody.
- **The own body** can be killed in the story: the storyteller calls `end_magic` with which
  "body". The soul lives on where it is, until the spell ends.

Limits:

- Edda measures the 100 feet by location: what is in the same location is in reach.
- A player's character can't be possessed. Neither can a creature without a stat block, under a
  condition or a lasting spell, or one that serves by a spell.
- Possessing, returning to the own body and moving the container wait until a fight is over.
- The host's gear is what the stat block names, with no ammunition. A Shield counts only
  if the caster is trained with it. The caster's items that raise Constitution give a host no
  Hit Points.
- In a host the caster can't take things from their own body, not even a spellcasting focus.
  They need another one, from a shop or the story.
- Nothing harms the own body while the soul is away, unless the storyteller says that it
  died. What the story does to a character in the container is done to the own body.
- What the character picks up as the host stays with the host, unless the own body lies there
  too.
- Nobody steals the container from the host by the rules. The storyteller tells it, and calls
  `end_magic` if it breaks.
- Antimagic Field can't be cast while the spell lasts.

Tests: `magic_jar_test.go` in `internal/rules/srd521` and `magic_jar_integration_test.go`.

### Astral Projection

Astral Projection sends the astral bodies of the caster and of up to eight willing creatures
to the Astral Plane, and leaves their own bodies behind ([for
players](srd-5.2.1-story-turns.md#on-the-astral-plane)). Source: SRD 5.2.1 PDF
pp. 111–112. Items: #1578–#1580. Code: `astral_projection.go` in `internal/rules/srd521`,
`internal/game` and `internal/engine`.

- **The casting** takes an hour. It consumes a jacinth worth 1,000+ GP and a silver bar worth
  100+ GP for each target, the caster included. The cheapest that will do go first. The spell
  lasts until dispelled, without Concentration.
- **Who goes** is asked in the form of the [travel spells](#travel-spells). The storyteller
  says who is willing and within 10 feet, whether the spell works here, and where on the
  Astral Plane everybody appears. Whoever isn't in their own body and shape can't go, and
  the form says why.
- **The astral form** is the creature's own record, at a place on the Astral Plane: the same
  statistics and possessions. `srd521_astral_form` in it keeps the body: where that lies, its
  Hit Points, Hit Point Dice and conditions, and, for a character, its items.
- **What ends it.** `SettleAstral` runs after every confirmed action, and after every story
  tool outside a fight. It looks at each astral form and decides:

| What happened | What becomes of the creature |
|---|---|
| The form is somewhere that isn't on the Astral Plane | It is in its own body there. What the form found comes along. |
| The form dropped to 0 Hit Points | It wakes in its body where that lies. |
| The body dropped to 0 Hit Points | It is in its body, Unconscious at 0 Hit Points. A creature without a character sheet dies. |
| The cord is cut | It is dead, and lies where the body is. |
| The caster ended the spell, or it was dispelled | It wakes in its body where that lies. |

- **Back in the body** a creature has the Hit Points, Hit Point Dice, conditions, Exhaustion
  and items that the body was left with. What the form picked up stays on the Astral
  Plane, unless the form left the plane itself.
- **The caster ends it** for everybody with a Magic action (`end-for-all`), from wherever they
  are. In a fight, coming back takes the caster out of it.
- **The storyteller** hears where the bodies lie, and calls `end_magic` when something happens
  to one of them. `which` is "Name's body", "Name's cord", or the name alone if the spell
  ends for that creature.

Limits:

- A summoned creature can't get an astral form.
- Nobody can aim at a body that was left behind. The storyteller says what happens to it.
- Even an effect that kills outright only ends an astral form.
- What the form gives away was a copy: the body still has the original.
- Spell slots and other resources, Experience Points, curses and Concentration belong to the
  creature, not to one of its bodies.
- Somebody on the Ethereal Plane can't cast it.
- Magic Jar and Antimagic Field can't be cast by an astral form, and a character can't gain a
  level as one.

Tests: `astral_projection_test.go` in `internal/rules/srd521` and
`astral_projection_integration_test.go`.

### Wish

Wish duplicates another spell or does something greater, which puts its caster under stress
([for players](srd-5.2.1-story-turns.md#a-wish)). Source: SRD 5.2.1 PDF p. 175. Items:
#577 and #583–#591. Code: `wish.go`, `wish_immunity.go`, `wish_learning.go` and
`wish_redo.go` in `internal/rules/srd521`, `internal/game` and `internal/engine`,
`wish_stress.go` and `cleric_wish.go` in `internal/rules/srd521`, and `recent_rolls.go` in
`internal/combat` and `internal/engine`.

Three things cast it besides a level 9 spell slot: a Spell Scroll of Wish, a [Ring of Three
Wishes](item-activation.md#casting-from-an-item), and a level 20 Cleric's [Divine
Intervention](cleric-features.md#greater-divine-intervention-577).

| Use | What it does | Asks the storyteller |
|---|---|---|
| Duplicate a spell | casts any spell of level 8 or lower without its components, casting time or other requirements | what the spell itself asks |
| `object` | makes one nonmagical object worth up to 25,000 GP | whether it can be, what appears, and its name on the equipment list if the caster can carry it |
| `health` | the caster and up to 20 creatures in sight regain all Hit Points, and everything that Greater Restoration ends on them is over | |
| `resistance-<type>` | up to 10 creatures in sight have Resistance to one damage type for good | |
| `immunity` | up to 10 creatures in sight are immune to one spell or other magical effect for 8 hours | (the player names the spell) |
| `learning` | replaces one of the caster's feats with another one that they are eligible for | (the player picks both feats) |
| `redo` | rolls a foe's hit or a failed saving throw of the last round again | (the player picks the roll) |
| `redo-other` | rolls any other roll of the last round again | what was rolled, and what the other outcome does |
| `reality` | anything else that the player words | whether it can be, how it turns out, and what happens |
| `rest-day` | not a casting: a day of rest that takes 2 days off the lowered Strength | |

- **A duplicate is cast like a spell from an item.** The action names the spell in `entry_id`
  and the Wish in `item_id`: `game.WishSource` for the caster's own,
  `game.InterventionSource` for Divine Intervention, or the ID of the scroll or ring. It
  costs an action and the level 9 slot, the intervention, the scroll or a charge, uses the
  caster's save DC and attack bonus, and counts as a level 9 spell where that matters. The spell
  itself is cast at its own level.
- **Which spells.** `WishDuplicates` leaves out the spells that Edda casts only as an answer
  to something: Reaction spells, the ones cast right after a hit, and True Strike.
  `GET /character/wish-spells` lists the rest with their options.
- **A wish that asks** works like the other story spells. The player learns how a `reality`
  wish turns out only from the cast.
- **An object** with the name of equipment gets that record, and a spell component keeps its
  worth. Everything else is an ordinary story object. A magic item is refused.
- **The stress** follows every use but a duplicate. `srd521_wish_stress` on the caster holds
  it:
  - Strength is at most 3 for 2d4 days.
  - A d100 of 33 or less takes Wish away for good.
  - Until the next Long Rest each spell of level 1 or higher deals its caster 1d10 Necrotic
    damage per level, which nothing reduces. A duplicate counts as level 9.
- **Spell Immunity (#587).** Each creature keeps the spell, the cast and the 8 hours in
  `srd521_spell_immunities`. `srd521.ImmunitySpells` are the spells that Edda leaves out for
  an immune creature, whoever casts them:
  - The creature isn't a target, or is left out of the area. The darts, rays and orbs that go
    for it anyway do nothing. A Chromatic Orb doesn't leap on from it.
  - What stays in place spares it on every later turn, such as Cloudkill or Spirit Guardians.
  - A casting that is already on it stops acting while the immunity lasts: its conditions,
    damage and saving throws. They act again if the spell outlasts the immunity. A creature
    that lies on the ground stays there.
  - The spells that foes cast in Edda, Magic Missile and Hold Person, follow the same rule.
- **Another effect** than those spells is a line of up to 80 characters. The storyteller is
  told who is immune to it and plays it.
- **Sudden Learning (#588).** The form lists the caster's [feats](feat-selection.md) and the
  ones that they are eligible for, with the choices that the new one needs.
  - The new feat takes the old one's place on the class record, and `wished_at_level` marks
    it. Everything that the old one gave is gone: its increases, proficiencies, spells and
    Hit Points. What the character has spent stays spent.
  - A Wish isn't bound to what the grant gives at a level, so an Epic Boon can replace a
    background's feat at level 19 or 20. Each feat's own prerequisites count, without the
    feat that goes.
  - A spell cast with the old feat goes on until it ends.
- **Roll Redo (#589)** has two forms. In both a d20 is rolled again with Advantage or
  Disadvantage, whichever the caster wants, and other dice are rolled once more. The better
  of the old and the new roll counts, so Edda doesn't ask which one to use.
  - **`redo`** is for a fight, which keeps the rolls that went against the player's side in
    `rolls`: a foe's attack that hit the caster or an ally, and a saving throw that one of
    them failed against a foe's action. Each stays for a round, the caster's last turn
    included, and only while it still has an effect. Clients never get the list, and how many
    Hit Points an ally lost stays private.
  - A foe's attack is rolled with Disadvantage. A miss takes back what that hit did: the Hit
    Points, Prone, conditions, a lower Hit Point maximum, and a Mummy's curse. Those Hit
    Points were never lost, so nothing that stops healing matters. A hit that is no longer a
    Critical Hit takes back the damage of the extra dice.
  - A saving throw is rolled with Advantage, and a success takes back what the failure did.
    A success against Dreadful Glare also brings its 24 hours of immunity.
  - An ally that died of a hit never died if the hit misses, or if it was a Critical Hit whose
    extra dice killed it.
  - **`redo-other`** is for every other roll, in a fight or outside one. The player says which
    roll it was and whether they want a higher or a lower one. The storyteller gives its dice,
    what it came to, the Armor Class or DC, and what the other outcome costs or gives back.
    Edda rolls again and changes the Hit Points. The ruling lasts for the round it was made in.

Limits:

- `redo` doesn't list saving throws against spells and areas. Use `redo-other` for them.
- What followed from a roll stays: Temporary Hit Points it took, Concentration it broke, damage
  that a Fire Shield dealt back, and what others did because of it.
- Of the rolls against an ally that has died, only the one it died of can be made again.
- `redo-other` changes only Hit Points. Everything else that the new roll means is for the
  storyteller to tell. What it gives back is what the storyteller said, without a Resistance.
- Sudden Learning replaces a feat with a different one, not with the same feat and other
  choices. It doesn't reach the feats of a Warlock's Lessons of the First Ones. An increase
  that would raise a score above the feat's maximum is refused.
- Sudden Learning needs the caster's own body: it is refused in another shape, in Magic Jar's
  host and in an astral form. A character without a class record can't use it, and a new feat
  that changes the Constitution modifier waits until a lowered Constitution is restored.
- Spell Immunity by the rules covers only the listed spells. For others, such as Heat Metal,
  Hex, Polymorph, Spiritual Weapon, the smites and the walls, and for class features and the
  powers of items, the player names another effect.
- An immunity to Befuddlement doesn't let a creature cast that an earlier Befuddlement has
  kept from casting.
- A duplicate can't be cast at a higher level than its own or changed with Metamagic.
- A spell that Edda plays only outside fights can't be wished for in one.
- A duplicated Instant Summons still needs the sapphire, because the spell stays in it.
- In a fight `health` and `resistance` reach only the caster and their allies.
- `health` doesn't free a creature that the caster's own spell charmed outside a fight.
- A wish that fails still causes the stress.

Tests: `wish_test.go`, `wish_stress_test.go`, `wish_immunity_test.go`,
`wish_learning_test.go`, `wish_redo_test.go` and `cleric_wish_test.go` in
`internal/rules/srd521`, `spell_immunity_test.go` and `recent_rolls_test.go` in
`internal/combat`, `wish_integration_test.go`, `wish_immunity_integration_test.go`,
`wish_learning_integration_test.go`, `wish_redo_integration_test.go`,
`greater_intervention_integration_test.go` and `frontend/tests/WishSpells.test.tsx`.

### Polymorph

Polymorph turns a creature into a Beast until the caster's Concentration ends, for up to an
hour ([for players](srd-5.2.1-story-turns.md#another-shape)). Source: SRD 5.2.1 PDF p. 153.
Items: #698, #724 and #725. Code: `polymorph.go` in `internal/rules/srd521`, `internal/game`
and `internal/engine`, `beast_forms.go` in `internal/rules/srd521`, `internal/combat/shape.go`
and `internal/db/polymorphs.go`.

- **The choice.** The spell's option is one of the 84 Beasts in the catalogue
  (`polymorph:<beast>`). Its Challenge Rating can't exceed the target's, or its level for a
  character. The preview gives the Beast's numbers and names the creatures that can't become
  it.
- **The target** is a creature the caster can see within 60 feet. The caster, the owner's
  other characters and a creature that the storyteller ruled willing become the Beast without
  a roll. Anybody else makes a Wisdom save, and keeps its shape if it succeeds.
- **The marker.** A character's is `stats.srd521.polymorph`, and another creature's is
  `properties.srd521_polymorph`: the casting, the Beast with its record's revision, and what
  is left of the Beast's Hit Points. `SettlePolymorphs` removes it when the caster no longer
  concentrates on that casting, when an hour is over, when no Temporary Hit Points are left
  and when the creature dies.
- **The stat block.** `applyPolymorph` gives a character's sheet the Beast's abilities, saves,
  skills, Armor Class, Speeds, size and senses. Class features, feats, species traits, worn
  items, armor and spells are set aside. The creature keeps its Hit Points, Hit Point Dice and
  creature type. What spells and conditions do to it stays.
- **Hit Points.** The Beast's average Hit Points are Temporary Hit Points. A character's go into
  its one pool, so it chooses if it has some already. Damage takes them first. When the last
  is gone, the creature has its own shape again before the rest of the damage counts.
- **In a fight** an actor has a `shape`. A foe keeps its own stat block there and gets it back.
  A hold that it had on somebody ends with the change, and so do a ride and a Rage.
- **The Beast's actions** are `combat-wild-shape` with `form-attack:<action>`, and `+knock-out`
  to spare the creature. A Druid's [Wild Shape form](class-resources.md)
  uses the same ones. A Multiattack makes its attacks in order and leaves out one that doesn't
  reach. Prone, Grappled, Restrained and Poisoned, a charge after a straight run, Pack
  Tactics, Bloodied Fury and a big cat's Nimble Escape work as the stat block says. An
  Opportunity Attack uses the form's first attack with a 5-foot reach.
- **What a character can't do** in the shape: cast, use items or its own abilities, rest or
  travel by the hour. `shapeReason` lists what it can do.
- **Dispel Magic** ends it on the creature.
- **The storyteller** reads who is in which shape and for how long.

Limits:

- A new casting ends the caster's earlier one first. A creature that another caster's Polymorph
  holds can't be a target.
- In a fight, an ally that a spell raised, animated or summoned can't be a target. Nor can a
  creature whose stat block nobody has ruled, anywhere.
- A creature that isn't a character moves with its walking Speed only. A character also flies
  if the Beast does.
- Edda doesn't play Roar, Boulder Toss, Leap, Trample, Ink Cloud, Web, Swallow, Rock, Bubble
  Dash and Rampage. The sheet says so for the form that has one. A foe doesn't use Constrict.
- An ally's walk to its foe is no charge, and a foe never tries to escape a Beast's hold.
- Whether the shape can breathe where it is, and what its hands or paws can do in the story, is
  the storyteller's to say.
- Careful, Empowered and Heightened Spell are refused.
- A defeated creature gives the Experience Points of its own stat block.

Tests: `beast_forms_test.go` and `polymorph_test.go` in `internal/rules/srd521`,
`internal/combat/shape_test.go`, `polymorph_integration_test.go`, `tui/fight_test.go` and
`frontend/tests/BeastShape.test.tsx`.

### Shapechange and Animal Shapes

Both are [story spells](#story-spells) that give creatures the same marker as
[Polymorph](#polymorph) ([for players](srd-5.2.1-story-turns.md#another-shape)). Source: SRD
5.2.1 PDF pp. 107, 108 and 161. Items: #1968 to #1971 for Shapechange, and Animal Shapes from
item F08 of #2349. Code: `shape_spells.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`, `polymorph.go` beside each, and `internal/db/polymorphs.go`.

| Spell | Effect |
|---|---|
| Shapechange (9, Druid, Wizard) | The caster is another creature while it concentrates, for up to an hour. The Challenge Rating can be as high as the caster's level. A Construct, an Undead and a swarm are no choice. It needs a jade circlet worth 1,500 GP, which stays. |
| Animal Shapes (8, Druid) | Any number of willing creatures the caster sees within 30 feet are Beasts for 24 hours, Large or smaller and of Challenge Rating 4 or lower. It needs no Concentration. |

- **The question.** The scene form asks which creature takes which shape. For Shapechange the
  storyteller says whether the character has seen such a creature. A yes is kept in
  `srd521_shapes_seen`, so the same creature needs no second answer. The answer is used up by
  the casting.
- **`change-shape`** is the Magic action that gives other shapes. The Temporary Hit Points of the
  first shape stay as they are. For Animal Shapes a creature in one of its shapes can take it
  too, because it casts nothing.
- **The marker** also names its spell. Neither spell ends when the Temporary Hit Points are gone.
  What is left of them goes when the spell ends.
- **What a creature keeps.** Both spells leave it its Intelligence, Wisdom, Charisma, Hit Points
  and creature type. Shapechange also leaves the caster its proficiencies, its spells and its
  worn magic items. `shapeReason` lists what each of them can do. Casts without a slot that come
  from another feature, such as Spell Mastery, are refused.
- **The gear.** Under Shapechange the caster chooses whether its gear fits the new shape or falls,
  for each shape. Animal Shapes melds it into the Beast, as Polymorph does.
- **The ways out.** The caster of Shapechange ends its Concentration. A character under Animal
  Shapes has `end-animal-shape`, a Bonus Action. Dispel Magic ends Shapechange, and Animal Shapes
  on one creature. The storyteller's `end_magic` ends the whole spell, or Animal Shapes on the
  creature it names.
- **The record** of a live Animal Shapes lists whom it holds. `SettlePolymorphs` takes out those
  who have their own shape again, and the spell with the last one.

Limits:

- The shape's printed Armor Class replaces that of the caster's armor and Shield, and its printed
  attacks are the only ones. The caster can't swing its own weapons in the shape. Bonuses of other
  worn magic items count.
- A Potion of Giant Strength doesn't count in the shape.
- Edda doesn't play all of a stat block. The sheet names what is missing for the shape, such as
  breath weapons, Legendary Actions, spells and Magic Resistance. Ranged attacks have their
  normal range only.
- A creature that isn't a character takes its own shape again only through the caster, Dispel
  Magic or the storyteller.
- A creature without a ruled stat block can't be turned, and neither can one that another spell
  has already given a shape. A character in a Wild Shape form can, and the form waits below.
- A new casting of Animal Shapes ends the caster's earlier one.
- A character in another shape can't travel by the hour. Under Animal Shapes it can rest.

Tests: `shape_spells_test.go` in `internal/rules/srd521` and `internal/game`,
`shape_spells_integration_test.go`, `tui/fight_test.go`, `frontend/tests/SceneForm.test.tsx` and
`frontend/tests/browser/animal-shapes.spec.ts`.

### True Polymorph

True Polymorph (9; Bard, Warlock, Wizard) turns a creature into another creature or an object,
or an object into a creature, for up to an hour of Concentration
([for players](srd-5.2.1-story-turns.md#another-shape)). Source: SRD 5.2.1 PDF pp. 169 and 170.
Items: #1638 to #1642. Code: `true_polymorph.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`, beside the files of [Polymorph](#polymorph), and `internal/db/polymorphs.go`.

| Choice | What it does | Whose answer |
|---|---|---|
| `creature` | The target has another creature's stat block, of a Challenge Rating up to its own or its level. | The caster names the creature. |
| `animate-object` | A nonmagical object that nobody wears or carries becomes a creature no larger than itself, of Challenge Rating 9 or lower. | The caster names both. The storyteller says how large and how far away the object is, or what is wrong with it. |
| `object` | The target becomes a nonmagical object no larger than itself, with its gear. | The caster names the object and its size. The storyteller says which Armor Class and Hit Points it has. |

- **The target** is a creature the caster can see within 30 feet. The caster, the owner's other
  characters and a creature that the storyteller ruled willing don't resist. Anybody else makes a
  Wisdom save, and keeps its shape if it succeeds.
- **Another creature** works like Polymorph, but any kind of creature is a choice. The target
  keeps its Hit Points and Hit Point Dice and has the form's Hit Points as Temporary Hit Points.
  It can't speak or cast, its gear melds, and the spell doesn't end when the Temporary Hit Points
  are gone. A character in the shape can rest.
- **A creature made of an object** is a [summon](summons.md#true-polymorph-1641): it obeys its
  caster for an hour and is Friendly.
- **A creature that is an object** takes no part in a fight, and no action can target it except
  Dispel Magic. The storyteller reads which object it is and that it remembers nothing of the time
  afterwards. When every foe left is an object, the fight can stop without a victory.
- **The marker** is Polymorph's, with the object's name, size, Armor Class and Hit Points when
  there is one. A marker without a form is a creature that is an object. One with both is an
  object that became a creature.
- **After an hour** of unbroken Concentration the shape stays until it is dispelled.
  `SettlePolymorphs` compares the marker's `until` with the campaign clock. The caster can then
  concentrate on something else.
- **The ways out.** The caster ends its Concentration, Dispel Magic ends the spell on one
  creature, and the storyteller's `end_magic` ends it. For a shape that has outlasted its
  Concentration, `which` names the creature. An object that was a creature leaves nothing behind
  except itself: its row loses its location, as an animated object's does.

Limits:

- A character can't become an object, because Edda can't play one.
- Nobody can attack an object. The storyteller plays what happens to it, and ends the spell with
  `end_magic` when it is destroyed.
- An ally that a spell raised, animated or summoned can't be a target. Nor can a creature whose
  stat block nobody has ruled, or one that another casting has already turned.
- What Edda doesn't play of a stat block is the same as for [Shapechange](#shapechange-and-animal-shapes),
  and the sheet names it.
- Careful, Empowered and Heightened Spell are refused.

Tests: `true_polymorph_test.go` in `internal/rules/srd521`, `internal/combat/shape_test.go`,
`true_polymorph_integration_test.go`, `tui/fight_test.go` and `frontend/tests/ActionPreview.test.tsx`.

### Planar Binding and Simulacrum

Planar Binding (5; Bard, Cleric, Druid, Warlock, Wizard) makes a creature serve the caster, and
Simulacrum (7, Wizard) makes a copy of one that does
([for players](srd-5.2.1-story-turns.md#creatures-that-serve-you)). Source: SRD 5.2.1 PDF pp. 152
and 162. Items: #1628 to #1630, #1972 to #1975 and #2004. Code: `service_spells.go` in
`internal/rules/srd521`, `internal/game` and `internal/engine`, and `internal/db/polymorphs.go`.

| | Planar Binding | Simulacrum |
|---|---|---|
| Takes | A Celestial, an Elemental, a Fey or a Fiend within 60 feet, which makes a Charisma save unless it is willing | A Beast or a Humanoid within 10 feet, which makes no save |
| Costs | An hour, and a jewel worth 1,000+ GP | Twelve hours, and powdered ruby worth 1,500+ GP |
| Makes | The creature obeys, and stays the creature it is | A Construct with the creature's statistics and half its Hit Point maximum |
| Lasts | 24 hours, or 10, 30, 180 or 366 days with a slot of level 6, 7, 8 or 9 | Until it has 0 Hit Points, is dispelled, or the caster casts the spell again |

- **The form** (`service`). The caster names the creature and the first order, and says whether
  the servant comes along when the caster leaves. The storyteller says whether the creature stays
  near enough for the whole casting, and for Simulacrum whether there is ice or snow. A creature
  that saves is not bound, and the jewel is gone.
- **The servant.** The casting has a `servant` record, and the creature a
  [summon record](summons.md#planar-ally-planar-binding-and-simulacrum). `SettlePolymorphs` ends each of them
  when the other is gone.
- **The copy** is a new NPC. It takes the stat block and the Hit Points that the original has when
  the casting ends, so nothing that happens to the original later changes it. It is a Construct,
  so Simulacrum can't copy it. The caster can name others whom it is Friendly to.
- **Orders** outside a fight are the later use `order`, without an action. The storyteller reads
  the order and plays it. For a bound creature it reads that the spell makes nobody friendlier, that
  the creature knows only what it is told, and where it goes once it has done everything: to its
  caster, or back to where it was bound when the caster is on another plane.
- **Repair** is the later use `repair`, right after the caster finished a Long Rest. It takes 100
  GP from the caster's coins for each Hit Point. Nothing else heals a simulacrum.
- **The ways out.** The caster can end a Planar Binding (`end`). Dispel Magic and the storyteller's
  `end_magic` end either spell. A simulacrum melts, and leaves a row without a location.
- **Spells reach a servant** once the caster has said that it is near ("Who is with you"). Edda
  knows its stat block and doesn't ask for it.

Limits:

- A player's character can't be copied. The preview says so.
- Edda extends no other spell's duration for Planar Binding. The storyteller is told the rule. An
  ally from [Planar Ally](#planar-ally) that is bound serves for the time of the binding.
- In a fight Dispel Magic can't be cast on a servant that serves as an ally, so it is released by its
  caster, or when its time is up. A bound creature then takes the Dodge action until the fight is
  over, and what it does next is the storyteller's.
- Edda can't give a servant another shape with Polymorph, Animal Shapes or True Polymorph, nor bind
  or copy a creature that is in one.
- A new order needs the servant where its caster is.
- Careful, Empowered and Heightened Spell are refused.

Tests: `service_spells_test.go` in `internal/rules/srd521`, `service_spells_integration_test.go`,
`tui/fight_test.go` and `frontend/tests/ActionPreview.test.tsx`.

### Planar Ally

Planar Ally (6, Cleric) asks a god or another power for help, and that being sends a creature
([for players](srd-5.2.1-story-turns.md#creatures-that-serve-you)). Source: SRD 5.2.1 PDF p. 152.
Item: #2349 F08. Code: `planar_ally.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`, and `internal/db/polymorphs.go`. It takes 10 minutes and no material.

- **The casting.** The caster says whom they beseech, and can name a creature. The storyteller says
  whether anything comes, and which Celestial, Elemental or Fiend with a stat block it is. The
  player reads its name and whether it is a Celestial, an Elemental or a Fiend.
- **It is free** when it appears. The caster's record knows it, and the creature has no
  [summon record](summons.md#planar-ally-planar-binding-and-simulacrum): it obeys nobody and is
  nobody's ally in a fight. It stays where it is when the caster leaves.
- **The bargain** is the later use `bargain`, without an action. The caster says which service they
  ask for and whether the creature comes along. The storyteller says whether it agrees, for how long
  it serves at most (60 minutes, 24 hours or 10 days) and what it wants. The form names the
  SRD's prices: 100 GP a minute, 1,000 GP an hour and 10,000 GP a day, less for a task that suits
  the creature or holds no danger. Edda takes the gold from the caster's coins at once. Anything
  else the creature wants is the storyteller's to collect.
- **Its service** works as Planar Binding's does: the creature fights on the caster's side with an
  Initiative of its own, and takes orders. It never turns against the bargain because of the spell,
  and no save is made.
- **It goes home** when its time is over, when the caster sends it (`end`), and when the
  storyteller ends the spell because the task is done or the two can't agree. Its row stays without
  a location, and it keeps its Hit Points and what it was paid.
- **Planar Binding** can bind it, whether it has agreed to a service or not. It is no ally then.

Limits:

- Dispel Magic does nothing to an ally, because the spell is Instantaneous.
- Bargaining and sending it home wait until a fight is over. When its time runs out in a fight, it
  goes home at once and keeps an empty place in the turn order.
- A bargain can't be extended. Cast the spell again.

Tests: `conjured_spirits_test.go` in `internal/rules/srd521`, `planar_ally_integration_test.go`,
`tui/fight_test.go` and `frontend/tests/ActionPreview.test.tsx`.

### Walls and cages

Wall of Force, Forcecage, Wall of Stone and Wall of Ice are story spells that keep
creatures apart, and Resilient Sphere is one with a target and a saving throw
([for players](srd-5.2.1-story-turns.md#walls)). Source: SRD 5.2.1 PDF pp. 134, 158, 172
and 173. Code: `wall_spells.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`, `internal/combat/walls.go` and `internal/tools/harm_wall.go`.

| Spell | Resolves as |
|---|---|
| Wall of Force (5, Wizard) | A dome (`dome`) or a flat wall (`flat`). It is Invisible, and nothing gets through it, damages it or dispels it. |
| Forcecage (7, Bard, Warlock, Wizard) | Ruby dust worth 1,500+ GP. A cage of bars (`cage`), which let attacks at range and spells through with Half Cover, or a solid box (`box`). A creature makes a Charisma save before it leaves by magic. A failure wastes that magic. |
| Wall of Stone (5, Druid, Sorcerer, Wizard) | Thick (`thick`, 180 Hit Points a panel) or thin (`thin`, 90). Those it would surround make a Dexterity save, and a success takes their Reaction to get out. It stands for good once its caster has concentrated on it for 10 minutes. |
| Wall of Ice (6, Wizard) | A dome or a flat wall. Whoever it cuts through takes 10d6 Cold damage, half on a Dexterity save, and whoever goes through a broken section 5d6, half on a Constitution save, once in a turn. A higher slot adds 2d6 and 1d6 for each level. |
| Resilient Sphere (4, Wizard) | One creature within 30 feet, or an object. An unwilling creature makes a Dexterity save. The one inside takes an action to roll the sphere (`roll-sphere`) at half its Speed. |

- **Whom it keeps apart.** The player says where the wall stands and who is inside it or
  behind it, and the storyteller whether it can. The live casting has a `wall` record with
  those creatures, the Hit Points of the section that is being broken, whether one is
  broken, and whether it stands for good.
- **In a fight** the encounter holds a copy of the record (`walls`) and works out
  `space.behind` for every foe: Total Cover, no sight through stone and ice, and nobody
  comes nearer than the wall lets them. A foe on the other side strikes a wall that it can
  break, and waits otherwise. Creatures inside a dome or a cage have its 20 or 10 feet to
  move in.
- **Outside a fight** the storyteller calls `harm_wall` for damage to a section, for the
  rest of a broken stone wall falling down, and for creatures that get to the other side.
  Edda rolls the saves and the damage.
- **Teleporting out.** The form of Misty Step and of the other teleports in a fight asks
  which walls stand before the space. Magical travel rolls the save of a Forcecage too, and
  Resilient Sphere stops both.
- **Disintegrate** offers these walls of the owner's characters as targets where they
  stand, except Wall of Ice. It destroys them, and opens a 10-foot gap in a Wall of Stone
  or a cage of bars. Its choice `object` hits anything else that the player names, when the
  storyteller says that it can.
- **Dispel Magic** ends Resilient Sphere, Wall of Ice and a Wall of Stone that doesn't
  stand for good yet, in a fight too.

Limits:

- Edda has no map. A flat wall stops everyone where they are, a creature shut in keeps its
  distance to those outside, and a creature is on one side of a wall or the other.
- The player has no attack against a wall, and a foe that can break one is taken to reach
  it.
- Half Cover from the bars of a Forcecage is a ruling of Edda's: the SRD says only what
  fits between them.
- A character isn't rolled out of a Wall of Stone that surrounds them, since the caster
  names who is inside.
- One Charisma save, the caster's, decides for everyone who travels out of a Forcecage
  with them.
- Others can carry a Resilient Sphere only in the story, and a foe inside one waits.
- A new Concentration spell cast in the last seconds of the 10 minutes loses the stone
  wall.

Tests: `wall_spells_test.go` in `internal/rules/srd521`, `walls_test.go` in
`internal/combat`, `harm_wall_test.go` in `internal/tools` and
`wall_spells_integration_test.go`.

### Barriers

Magic Circle, Antilife Shell, Globe of Invulnerability and Antimagic Field reach 10 feet
from their middle and stop some creatures, or some spells
([for players](srd-5.2.1-story-turns.md#walls)). Source: SRD 5.2.1 PDF pp. 109, 136 and
145. Code: `barrier_spells.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`, and `internal/combat/barriers.go`. Antimagic Field also has an
`antimagic.go` in each of these packages and in `internal/db`.

| Spell | Resolves as |
|---|---|
| Magic Circle (3, Cleric, Paladin, Warlock, Wizard) | A minute of casting, 1 hour, and 1 more for each slot level above 3. It uses up powdered silver worth 100+ GP. The caster picks Celestials, Elementals, Fey, Fiends or Undead. The circle keeps them out (`keeps-out`) or in (`keeps-in`). They have Disadvantage on attacks against those it protects, and can't charm or frighten them. One that teleports past it makes a Charisma save first. |
| Antilife Shell (5, Druid) | Concentration up to 1 hour. It moves with the caster and stops every creature but Constructs and Undead. Ranged attacks and spells pass. It ends when its caster moves so that a creature is pressed against it. |
| Globe of Invulnerability (6, Sorcerer, Wizard) | Concentration up to 1 minute. It stays where it is cast. No spell of level 5 or lower cast from outside affects anyone inside, and 1 level more for each slot level above 6. |
| Antimagic Field (8, Cleric, Wizard) | Concentration up to 1 hour. It moves with the caster. Nobody inside casts a spell, takes a Magic action or uses a magic item, and no spell from outside reaches them. |

- **The record.** The live casting has a `barrier` record with the creatures inside it and
  the types that a Magic Circle stops. The player says who is inside a Magic Circle, and the
  storyteller whether that can be.
- **In a fight** the encounter holds a copy (`barriers`) with the creatures it stops and how
  far its middle is from the player. A foe that it stops halts at its edge, and one that has
  no attack at range loses its turn there. Every step of the player and of a foe says who is
  inside from then on.
- **Outside a fight** the storyteller calls `harm_wall` when a creature goes into a Magic
  Circle or leaves it. Edda refuses those that it stops, and rolls the save of one that
  teleports. It calls `end_magic` when an Antilife Shell is pressed against a creature.
- **Protection from Evil and Good** uses the same check now: a Mummy or a Sprite can't
  frighten or charm the target.

Limits:

- Positions in a fight are on one line, from the caster to the foe. Edda works out where
  the middle of a Magic Circle is from who is inside it, and gives up when nobody that it
  stops is in the fight and its caster is outside.
- A creature whose type Edda doesn't know passes.
- An area spell cast on an earlier turn still burns those inside a Globe.
- Outside a fight Edda doesn't ask who else is inside a Globe or an Antilife Shell.
- The circle stops a player's [Magic Jar](#magic-jar). No creature in Edda possesses anybody.

Tests: `barrier_spells_test.go` in `internal/rules/srd521`, `barriers_test.go` in
`internal/combat` and `barrier_spells_integration_test.go`.

#### What an Antimagic Field suppresses

A suppressed effect does nothing, but its time runs on. When the field ends, whatever has
time left works again. Items: #1824–#1827.

- **On the caster.** The cast moves the caster's lasting spells, potions and item powers
  out of the character's records into `srd521_quelled`, so no rule sees them. The Hit Points
  that Aid or Heroes' Feast added go too. Magic items they wear or hold do nothing. The
  preview and the sheet list what is suppressed. `SettleQuelled` puts it all back when the
  Concentration ends, or when the campaign clock passes its end.
- **Actions.** The caster can't cast, take a Magic action, drink a potion, use a magic item
  or step through a portal of their own. A magic weapon hits as an ordinary one.
- **In a fight** the field reaches whoever is within 10 feet of the caster, heights
  included. A foe inside casts nothing. The conditions and effects that ongoing spells gave
  it stop, and come back when it leaves. A Phantom Steed or a Simulacrum vanishes for as
  long as it is inside. Other barriers, zones and holy ground do nothing to a creature in
  the field.
- **What stays.** A spell that is over once it is cast can't be suppressed, so the
  Stunned condition of a Power Word Stun or the blindness of a Sunburst goes on. Whoever
  fell Prone in a spell is still on the ground.
- **Dispel Magic** doesn't offer the field, and two fields don't cancel each other.
- **Outside a fight** the server applies the field to its caster. The storyteller is told
  about it, and plays it for the others who come near.

Limits:

- The caster can't cast it on the Ethereal Plane or while melded into stone, since the
  field would end what keeps them there.
- Hit Points that a magic item adds, such as those of an Amulet of Health, come back with
  the next action when the clock ends the field.
- A Draconic Flight that has started, a permanent change of shape and the ground of a
  Mirage Arcane aren't suppressed.
- A zone that somebody else keeps up goes on around the field's caster outside a fight.

Tests: `antimagic_test.go` in `internal/rules/srd521` and `internal/combat`, and
`antimagic_integration_test.go`.

### Prismatic Wall

Prismatic Wall is a story spell that raises seven layers of light, one behind another
([for players](srd-5.2.1-story-turns.md#walls)). Source: SRD 5.2.1 PDF pp. 155–156. Items:
#1932–#1942. Code: `prismatic_wall.go` and `wall_spells.go` in `internal/rules/srd521` and
`internal/engine`, `internal/game/wall_spells.go`, `internal/combat/layers.go` and
`internal/tools/harm_wall.go`.

It is level 9, for the Bard and the Wizard, and lasts 10 minutes without Concentration. The caster picks a flat wall
(`flat`) or a globe (`globe`), and names those that it spares. It sheds Bright Light for
100 feet and Dim Light for 100 more.

| Layer | To who goes through | Destroyed by |
|---|---|---|
| Red | 12d6 Fire | 25 Cold damage |
| Orange | 12d6 Acid | A strong wind |
| Yellow | 12d6 Lightning | 60 Force damage |
| Green | 12d6 Poison | Passwall, or another portal spell of level 5 or higher |
| Blue | 12d6 Cold | 25 Fire damage |
| Indigo | Restrained, then stone after three failed Constitution saves | The Daylight spell |
| Violet | Blinded, then another plane after a failed Wisdom save | Dispel Magic |

- **The light.** Someone who sees the wall and comes within 20 feet of it, or starts a turn
  there, makes a Constitution save or is Blinded for 1 minute.
- **Going through.** A creature makes one Dexterity save for each layer that is left, in
  order. The first five deal half damage on a success.
- **The layers.** The live casting's `wall` record counts the layers that are gone and the
  damage that the next one has taken. Only the next layer can be harmed. The spell ends
  when none is left.
- **In a fight** nobody sees, attacks or casts through the wall. A foe that isn't spared
  waits on its side, unless its Intelligence is 4 or lower: that one walks into the light. A
  creature that is pushed into the wall goes through it. The caster walks through freely.
- **Outside a fight** the storyteller calls `harm_wall` with damage or another means
  (`strong-wind`, `passage`, `daylight` or `dispel-magic`) for the next layer, with `near`
  for those who come close, and with the creatures that go through. Edda rolls the saves.
- **Indigo and violet** work as in Prismatic Spray. Outside a fight Edda settles the saves
  after the first one at once, and the storyteller says which plane it is.

Limits:

- In a fight nobody breaks layers, and nothing is shot or cast through the wall, however
  many layers are left.
- Positions in a fight are on one line. A flat wall with nobody on its far side has no known
  place, so nobody goes through it and its light blinds nobody.
- A flat wall leaves the nearest creature behind it 5 feet of room. When that creature stands
  next to the caster, the caster can't walk through to it.
- The damage that a layer has taken stays until the wall ends.

Tests: `prismatic_wall_test.go` in `internal/rules/srd521`, `layers_test.go` in
`internal/combat`, `harm_wall_test.go` in `internal/tools` and
`prismatic_wall_integration_test.go`.

### Arcane Hand

Arcane Hand (level 5, Sorcerer and Wizard) makes a Large hand of force that acts for its
caster for up to 1 minute of Concentration. Source: SRD 5.2.1 PDF pp. 110–111. Items:
#1249–#1254. Code: `arcane_hand.go` in `internal/rules/srd521`, `internal/game` and
`internal/engine`, and `internal/combat/hand.go`.

The caster picks what the hand does with the cast. On later turns `hand-again-<choice>`
moves it up to 60 feet and has it act again, as a Bonus Action without a slot.

| Choice | Does |
|---|---|
| `clenched-fist` | A melee spell attack for 5d8 Force damage, and 2d8 more for each slot level above 5. It can knock a creature out. |
| `forceful-hand` | Strength save, or the creature is pushed up to 5 feet plus 5 times the caster's spellcasting ability modifier. The hand goes with it. |
| `grasping-hand` | Dexterity save, or the creature is Grappled. The escape DC is the spell save DC. |
| `interposing-hand` | Half Cover against that creature, and the hand's space is Difficult Terrain for it. |
| `hand-crush` | A Bonus Action while the hand holds a creature: 4d6 Bludgeoning damage plus the modifier, and 2d6 more for each slot level above 5. No save. |

- **The hand** has AC 20 and as many Hit Points as the caster's maximum, whatever the
  caster has left. Poison and Psychic damage do nothing to it. The live casting's `hand`
  record counts its Hit Points, and at 0 the spell ends.
- **Its place** is on the line from the caster to the creature it last went to. It fills no
  space, and it does its work from beside that creature, so the caster's own distance and
  cover don't count.
- **A creature it holds** can still attack whoever is in reach, with Disadvantage. When it
  can attack nobody it uses its action to escape, with the better of Strength (Athletics)
  and Dexterity (Acrobatics), and then moves. It strikes the hand instead when the hand has
  10 Hit Points or fewer, or when no roll could reach the DC.
- **The end** of the spell takes away the hand's own cover, terrain and grapple, and no
  other Grappled condition.
- **Disintegrate** can target the hand and destroys it. Outside a fight the storyteller
  calls `harm_wall` when something damages it.

Limits:

- The hand acts only in a fight, on a foe that the caster can see. It can't be cast
  without one.
- It does one thing at a time. Another gesture lets go of a held creature and ends the
  cover.
- An Interposing Hand counts against one foe. Edda has no other lines of attack to measure.
- It pushes a creature straight away from the caster.
- Foes strike the hand only when it holds them. The caster's area spells don't harm it.

Tests: `arcane_hand_test.go` in `internal/rules/srd521` and `internal/game`, `hand_test.go`
in `internal/combat` and `arcane_hand_integration_test.go`.

### Telekinesis and Levitate

Telekinesis (level 5, Sorcerer and Wizard) and Levitate (level 2, Sorcerer and Wizard) hold
one creature or object by magic for up to 10 minutes of Concentration. Source: SRD 5.2.1 PDF
pp. 167–168 and 144–145. Items: #1414–#1417 and #1364. Code: `lift_spells.go` in
`internal/rules/srd521`, `internal/game` and `internal/engine`, and
`internal/combat/aloft.go`.

| Choice | Does |
|---|---|
| `grip-lift` | Strength save, or the creature goes up to 30 feet into the air and is Restrained until the end of the caster's next turn. |
| `grip-push`, `grip-pull` | The same save. The creature moves up to 30 feet away from the caster, as far as 60 feet, or toward them, and is Restrained. |
| `grip-wrest` | Strength save, or the creature loses the weapon it holds. It lands up to 30 feet beyond it. |
| `grip-story` | An object, or a creature outside a fight. The player says what happens, and the storyteller rules on it. |
| `float-self` | The caster rises up to 20 feet. |
| `float-creature` | Constitution save, or a creature of the fight rises up to 20 feet. |
| `float-story` | A loose object of up to 500 pounds, or a creature outside a fight. |

On later turns `again-<choice>` uses Telekinesis again as a Magic action, on the same
target or another one. `float-shift` and `again-float-story` take what Levitate holds up or
down by up to 20 feet as a Magic action. `float-rise` takes the caster up or down as part of
their move.

- **Height.** An actor of a fight has `height_feet`. How far two creatures are apart is the
  longer of the way along the ground and the difference in height, as on a grid. A creature
  in the air that doesn't fly can't walk, and one on the ground can walk under it.
- **The ceiling.** `stats.srd521_headroom` holds how much open space is above a fight. The
  storyteller is asked once in each fight.
- **A fall.** Telekinesis lets go at the end of the caster's next turn unless another save
  fails before then, when it takes another target, and when it ends. The creature falls for
  1d6 Bludgeoning damage per 10 feet and lands Prone. Under Levitate it floats down unharmed.
- **A lost weapon.** The foe goes after it first on its turn, which can give the player an
  Opportunity Attack, and attacks with what it has left until then.
- **Too big.** Telekinesis refuses a Gargantuan creature.
- **Outside a fight** the storyteller's answer names who resists: the creature, or whoever
  wears or carries the object. That one makes the saving throw, and on a success nothing
  moves. The storyteller is told what Levitate holds and how high.
- **Items.** The Ring of Telekinesis and the Boots of Levitation cast them at will.

Limits:

- Telekinesis moves a creature straight up, away or toward the caster, and Levitate takes
  one as high as it can. In a fight both take hold of foes only, and Levitate of the caster
  too, not of allies.
- Edda takes away only a weapon that the stat block lists as gear and that its foe attacks
  with: the Skeleton's and the Bandit's.
- Nobody in the air can push off a wall or a ceiling to move.
- Rising by Levitate out of a foe's reach gives it no Opportunity Attack.
- Walls and barriers count everyone as standing on the ground.
- What happens to an object in a fight changes the story and not the fight's own rules.
- Of Metamagic only Quickened and Subtle Spell work on them. A Sorcerer can't take Distant
  Spell for any spell on which the storyteller rules.

Tests: `lift_spells_test.go` in `internal/rules/srd521` and `internal/game`, `aloft_test.go`
in `internal/combat`, `lift_spells_integration_test.go` and `EncounterWalls.test.tsx`.

### Dispel Magic on ongoing spells

Dispel Magic ends every ongoing spell that Edda keeps, in a fight and outside one. A
spell cast with a higher slot than Dispel Magic's needs the ability check, DC 10 plus its
level. The level comes from the spell's record or from the receipt of its casting. The
targets are:

- **a character or creature**, for every spell on it: buffs and curses, a shape, a charm,
  a Geas, a condition or a turn effect that a spell gave it;
- **a spell that works where the caster is** (kind `magic-effect`): an area, a wall, a
  ward, Daylight, a Guardian of Faith, or whatever else a character concentrates on that
  is on nobody. A Web or an Entangle is dispelled here and not on the creature it holds, and
  a conjured spirit goes with the spell that called it;
- **an object that a character carries** with a spell on it: Light, Continual Flame, Magic
  Weapon, Shillelagh or Magic Mouth.

Code: `ongoing_spells.go` and `dispel_spells.go` in `internal/game`, and `dispel_low.go` in
`internal/engine`. Identify names the same spells.

- **Imprisonment** ends only with a level 9 slot, cast on the chains or, while the
  caster of the Imprisonment is here with it, on the statuette.
- **Wall of Force, Forcecage** and a Wall of Stone that stands for good can't be dispelled.
- **Out of reach** are Etherealness, Blink and Secret Chest, which are on another plane.
- **Instantaneous spells** leave nothing to dispel: what Power Word Stun, Divine Word,
  Prismatic Spray, Ice Storm or Awaken did stays.
- **Limits.** Haste from a potion is no spell. Alarm, Prestidigitation's marks and the mark
  of Instant Summons aren't offered. An Illusory Script and a known Major Image can be chosen
  outside a fight only.

Tests: `dispel_ongoing_integration_test.go`, `dispel_spells_integration_test.go`.

## Clients and tests

The web action panel offers a spell option, slot level and targets. The TUI
uses `/spell <spell>[:<option>] [slot=<level>]`, then the same with target
numbers, then `/confirm-spell` or `/cancel-spell`. For a [Wish](#wish) the panel also asks
which spell it duplicates; the TUI takes `/spell wish:<spell>[:<option>]`,
`/spell scroll:<item ID>:<spell>[:<option>]` for a scroll of it, or
`/spell item:<item ID>:<spell>[:<option>]` for a Ring of Three Wishes.

Tests: `spell_cohort_test.go`, `life_spells_test.go`, `area_spells_test.go`,
`area_spells_wave2_test.go`, `combat/spell_effects_test.go`,
`combat/spell_zones_test.go`, `circle_wave2_integration_test.go`, `spell_cohort_integration_test.go`,
`spell_life_integration_test.go`, `circle_spells_integration_test.go`,
`arcane_spells_test.go`, `combat/afflictions_test.go`,
`arcane_spells_wave1_integration_test.go`, `buff_state_test.go`, `buff_state_integration_test.go`, `arcane_spells_wave3_test.go`, `arcane_spells_wave3_integration_test.go`, `paladin_spells_wave3_test.go`, `paladin_wave3_integration_test.go`, `ranger_spells_test.go`, `ranger_spells_wave2_test.go`, `ranger_cohort_test.go`, `ranger_spells_integration_test.go`, `ranger_spells_wave2_integration_test.go`, `warlock_spells_test.go`, `warlock_spells_integration_test.go`, `spell_coverage_test.go`, `spell_coverage_integration_test.go`, `spell_coverage2_test.go`, `spell_coverage2_integration_test.go`, `spell_coverage3_test.go`, `spell_coverage3_integration_test.go`, `spell_coverage4_test.go`, `spell_coverage4_integration_test.go`, `spell_coverage5_test.go`, `sorcerer_spells_wave2_integration_test.go`,
`tui/spell_test.go` and `frontend/tests/browser/spell-cohort.spec.ts`.

### Enlarge/Reduce
(#1309) `internal/rules/srd521/spell_coverage5.go`, `internal/game/resize_spell.go`,
`internal/combat/resized.go`. The entries are `enlarge-reduce:enlarge`,
`enlarge-reduce:reduce`, `enlarge-reduce:enlarge-object` and `enlarge-reduce:reduce-object`.
Each needs Concentration and lasts up to 1 minute.

- **Whom it changes.** The caster, or a creature the caster sees within 30 feet: another
  character, a creature the storyteller has ruled on, a foe, and in a fight a creature on the
  caster's side. A Blinded caster can only choose itself. A creature that is Tiny can't shrink
  and a Gargantuan one can't grow. A character's size is the recorded `srd521_size`; a
  character without one isn't offered.
- **The save.** The caster and willing creatures make none. Anyone else makes a Constitution
  saving throw, and a success spends the slot without any effect. Foes count as unwilling. A
  creature's own numbers aren't shown.
- **Size.** Rules that depend on size read the changed one, such as those for pushing and
  Trip, grappling and dragging, carrying, Arcane Hand, Resilient Sphere, Telekinesis and a
  Vorpal Sword. To mount, the mount must be larger than the rider as both are now. A ride
  under way goes on.
- **Strength.** Enlarge gives Advantage on Strength checks and Strength saving throws, and
  Reduce gives Disadvantage. Other rolls stay as they are.
- **Damage.** A hit with a weapon or an Unarmed Strike deals 1d4 more (2d4 on a Critical Hit),
  or 1d4 less down to a minimum of 1. This includes Flurry of Blows, Cleave's second hit,
  thrown weapons, ammunition and the attacks of Wild Shape and Polymorph. Spell attacks don't
  change. Edda counts any Bludgeoning, Piercing or Slashing attack of a stat block as a weapon
  attack.
- **Gear.** What a character wears and carries when the spell takes hold changes with it, and is
  listed in `srd521_resized_gear`. Whatever leaves the character has its own size again: a
  thrown weapon or a piece of ammunition after its hit or miss, or something dropped. Things
  picked up later never change. The preview says when a weapon didn't change size.
- **Objects.** An object that nobody wears or carries is a [story spell](#story-spells): the
  storyteller says whether the caster sees it within 30 feet and how big it is now, and is
  reminded of it for as long as the spell lasts.
- **Told.** The storyteller's notes name every creature the spell holds.

Limits:

- A foe's thrown weapons aren't followed, because Edda doesn't count them. All its hits change
  for as long as the spell lasts.
- Edda doesn't know which piece of a stack leaves first. It takes the changed ones first.
- Edda has no rule for the room a grown creature needs. The storyteller decides that.

Tests: `resize_test.go`, `spell_coverage5_test.go`, `combat/mounted_test.go`,
`resize_spell_integration_test.go`, `reduce_creature_integration_test.go`,
`reduce_unwilling_integration_test.go`, `sorcerer_spells_wave2_integration_test.go` and
`TestIntegrationEnlargedCleave`.
