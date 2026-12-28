# Foe roster

Any of the 330 stat blocks of SRD 5.2.1 can fight. The Bandit, the Wolf, the
Brown Bear and the creatures of this table have rules written for them, special
actions and traits included. Edda reads [every other stat
block](#every-other-stat-block) from its printed text and says what it leaves
out.

| Slug | Creature | Type | What it plays |
|---|---|---|---|
| `skeleton` | Skeleton (PDF pp. 325-326) | Undead | Shortsword within 5 feet, Shortbow beyond 5 and within 80 feet |
| `lemure` | Lemure (PDF p. 304) | Fiend | Vile Slime within 5 feet |
| `priest-acolyte` | Priest Acolyte (PDF p. 316) | Humanoid | Radiant Flame beyond 5 and within 60 feet; Divine Aid's Healing Word on itself |
| `zombie` | Zombie (PDF pp. 343-344) | Undead | Slam within 5 feet; Undead Fortitude |
| `ghoul` | Ghoul (PDF p. 288) | Undead | Claw (a Constitution save for Paralyzed) while you are not Paralyzed, otherwise two Bites (Piercing and Necrotic) |
| `ghast` | Ghast (PDF p. 287) | Undead | Claw (a Constitution save for Paralyzed) while you are not Paralyzed, otherwise one Bite (Piercing and Necrotic); [Stench](ghast-stench.md); Necrotic Resistance, Poison Immunity |
| `wight` | [Wight](wight.md) (PDF p. 341) | Undead | Two Necrotic Sword or Necrotic Bow attacks; Life Drain in place of one Sword attack, and the Humanoids it slays rise as Zombies; Sunlight Sensitivity |
| `mummy` | [Mummy](mummy-glare.md) (PDF p. 309) | Undead | Two Rotting Fists and Dreadful Glare within 5 feet, otherwise Dreadful Glare alone |
| `imp` | Imp (PDF p. 300) | Fiend | Sting (Piercing and Poison); Magic Resistance; Invisibility and Shape-Shift |
| `quasit` | Quasit (PDF p. 317) | Fiend | Rend; Magic Resistance; Invisibility, Scare and Shape-Shift |
| `sprite` | Sprite (PDF p. 329) | Fey | Needle Sword within 5 feet, Enchanting Bow beyond; Invisibility and Heart Sight |
| `pseudodragon` | Pseudodragon (PDF p. 316) | Dragon | Sting while you are not Poisoned, otherwise two Bites; Magic Resistance |
| `cultist-fanatic` | Cultist Fanatic (PDF p. 278) | Humanoid | Hold Person on you as its Action; Pact Blade (Slashing and Necrotic) |
| `animated-armor` | Animated Armor (PDF p. 259) | Construct | Two Slams |

Each record is checked against its printed numbers before any roll
(`internal/rules/srd521/foe_roster.go`); a drifted record fails closed.

## Every other stat block

`internal/rules/srd521/creature_forms.go` and `creature_hits.go` read the attack
rolls, the Multiattack and what a hit does from the printed text. The same code
plays the Beasts of Wild Shape and Polymorph.

**What a creature plays:**

- **Attack rolls.** Each melee and ranged attack with its bonus, reach or range
  and damage. A weapon that can be thrown is a melee and a ranged attack.
- **Multiattack.** All its attacks in one action. When the text gives a choice,
  the creature takes the option with the most likely damage against Armor Class
  15 that works from where it stands. The Tarrasque uses its Claws or its Tail,
  a Hydra always has five heads, and a Roper only bites.
- **What a hit does:** more damage of another type, Prone, a hold (Grappled, and
  Restrained where the text says so), conditions that last until a creature's
  next turn, a lower Hit Point maximum, more damage on a charge or when the roll
  had Advantage, and less damage from a Bloodied swarm.
- **Advantage from the stat block:** Pack Tactics, Bloodied Fury, Blood Frenzy,
  against a creature it holds, against one missing Hit Points, and in the first
  round of a fight. A Bugbear that holds you strikes you instead of grabbing you
  again.
- **Traits:** Magic Resistance, Sunlight Sensitivity and Undead Fortitude.
- **Defenses:** its Resistances, Immunities and Vulnerabilities, Condition
  Immunities, creature type, senses, saving throws and size. A creature that
  hardly walks closes in with its Fly Speed.

**What it doesn't play:** actions that aren't attack rolls (a dragon's breath,
spellcasting), Bonus Actions, Reactions, Legendary Actions, and the other traits,
such as Regeneration and Legendary Resistance. About 50 attacks have a part Edda
doesn't play either, such as an infernal wound or lycanthropy; the attack still
deals its damage. `TestEveryStatBlockCanFight` lists them.

`CreatureForm.Unplayed` names all of this for a creature. The fight's preview, the
owner's list of stat blocks (`not_played`) and the storyteller's answer
(`fight_leaves_out`) show it, so nobody builds a scene on a breath that never
comes. The Seahorse and the Shrieker Fungus have no attack at all.

A fight [underwater](underwater-combat.md) changes how a creature swims and how its
weapons work. There an Octopus releases its Ink Cloud.

## Ruling

A living, already encountered NPC in the player's location carries an
`srd521_target` ruling with the profile `stat-block-v1`:

```json
{"profile": "stat-block-v1", "actor_id": "<player>", "distance_feet": 30,
 "line_of_sight": true, "cover": "none",
 "foe": {"slug": "priest-acolyte", "version": "<content revision>"}}
```

`version` is the revision `srd521.FoeRecord` returns. A ruling with an unknown
slug or a stale revision is not offered as a target. The other target facts
(`tactic`, `encounter_group`, `side`) work as for the Bandit. An Imp, Quasit or
Sprite also takes a `tactic` that names one of its
[special actions](familiar-creature-actions.md).

The campaign owner can also give an existing NPC a roster stat block through the
[foe initiative ruling](gm-rulings.md#add-foes-to-a-fight). That keeps the
choice in a private table, writes no `srd521_target`, and uses no `tactic`.

## In the encounter

- Initiative, Speed and Armor Class come from the stat block. A foe that
  joins wounded keeps the stat block's average Hit Points as its maximum, so
  healing can restore it.
- On its turn the foe walks toward the player until one of its attacks
  reaches, then makes the first attack it can make without Disadvantage. A
  ranged attack within 5 feet, an unseen target and Total Cover need rulings
  Edda does not make, so it does not attack then.
- Its stat block's damage Immunities, Vulnerabilities and Resistances apply to
  every damage it takes, alongside any ruled Resistances. Its Condition
  Immunities apply to conditions the encounter gives it.
- Its creature type answers every rule that reads one: Divine Smite's extra
  die, Turn Undead and Sear Undead, Divine Sense, Protection from Evil and Good
  and Dispel Evil and Good, and Hold Person. Its Armor Class, saving throws,
  creature type and Exhaustion immunity replace the values of its spell
  defense ruling.
- It makes Opportunity Attacks with its first melee attack. It attacks an ally
  with its first melee attack whose save rider can add something: a Ghoul or a
  Ghast bites an Undead or a Paralyzed creature. A Multiattack's count applies.
  The Priest Acolyte plays no melee attack, so it makes neither.
- A foe whose attack has Multiattack makes it that many times when it picks the
  attack: two Bites for the Ghoul, two Slams for the Animated Armor. A reaction
  that waits mid-sequence resumes with the same attack.

## Traits

- **Two damage types.** A hit's further damage parts, read from the record (the
  Ghoul's Bite adds 1d6 Necrotic, the Ghast's Bite adds 2d8 Necrotic,
  the Imp's Sting 2d6 Poison, the Cultist's
  Pact Blade 2d6 Necrotic), are rolled after the weapon part, with doubled dice
  on a Critical Hit. On you they are one damage instance: each type meets your
  Resistances, and the Concentration save and the 0 Hit Points event come once.
  Uncanny Dodge halves each part, and Deflect Attacks' reduction goes on to the
  further parts once the weapon part is spent. A hit on an ally deals each part
  as its own instance.
- **Save rider (Ghoul's and Ghast's Claw).** A hit forces a Constitution
  saving throw, DC 10. On a failure the target has the Paralyzed condition
  until the end of its next turn. The save is rolled after the damage and is
  not rolled when the hit left the target at 0 Hit Points. You save with your
  Aura of Protection, Bless and Bane, and Holy Ward. A creature saves with its
  stat block, and an ally with the Paladin's
  [Aura of Protection](paladin-features.md#aura-of-protection-870) when it is in it; one without a stat block is not paralyzed, and the turn says the
  condition needs a ruling. Neither Claw forces the save on an Undead. The
  Ghoul's also spares an elf; Edda's only species is Human, so no character is
  spared. Poison Immunity does not stop the condition.
- **Undead Fortitude (Zombie).** Damage that would reduce it to 0 Hit Points
  rolls a Constitution saving throw (DC 5 + the damage) and leaves it at 1 on a
  success, unless the damage is Radiant or from a Critical Hit. It applies to
  every source of damage in a confirmation (weapons, spells, zones), and the
  receipt (`foe_fortitude`) and narrative show the roll.
- **Magic Resistance (Imp).** Its saves against a spell have Advantage: the
  shared save for area spells, Hold Person, Blight and the other cohort spells.
  A class feature's save (Stunning Strike) is not a spell and has none.
- **Construct (Animated Armor).** Its stat block states the type, so Shatter's
  Constitution save has Disadvantage against it (#1398).
- **Pack Tactics between NPCs.** A Pack Tactics beast (the Wolf) in a
  multi-creature encounter has Advantage when another living foe that isn't
  Incapacitated is within 5 feet of its target: of you by that foe's declared
  distance, of an ally by a `within_5_feet` ruling. A declared `pack_ally` is
  still read first, and a group of beasts that start together need not declare
  one.

## The Priest Acolyte's Healing Word and Counterspell

At the start of its turn, a Priest Acolyte that is missing Hit Points and has
not used Divine Aid in this encounter casts Healing Word on itself with its
Bonus Action. It regains 2d4 + 2 Hit Points, up to its maximum.

When the player could answer with Counterspell, the spell waits for that
decision (#1277). The player qualifies when it has Counterspell, a level 3 or
higher slot, its Reaction, and is not Incapacitated or at 0 Hit Points, and
sees the Acolyte within 60 feet. Nothing heals or is spent while the spell
waits, and every other action is refused until the decision.

| Decision | Player cost | Acolyte |
|---|---|---|
| Decline | none | Healing Word takes effect |
| Counterspell, save fails | Reaction and the chosen slot | no healing; its Bonus Action is wasted |
| Counterspell, save succeeds | Reaction and the chosen slot | Healing Word takes effect once |

The Acolyte's Constitution save (+1) is against the player's spell save DC.
Divine Aid's use is spent whatever the outcome: Counterspell spares only a
spell slot, and Divine Aid uses none (#1278). After the decision the
Acolyte's turn goes on with its movement and attack.

In the web client the reaction window offers **Preview Counterspell** and
**Preview decline**. In the terminal, use `/fight counterspell SLOT` or
`/fight decline`.

## The Cultist Fanatic's Hold Person

At the start of its turn a Cultist Fanatic with its 1/Day use unspent casts Hold
Person on you as its Action when you see it within 60 feet, are above 0 Hit
Points and are not already Paralyzed. Edda records no species, so you count as
a Humanoid. A player's Counterspell can answer it exactly as it answers
Healing Word: the spell waits, and the Cultist's Constitution save (+1) decides
it. A countered cast wastes its Action; the use is spent either way.

When it takes effect you make a Wisdom saving throw against DC 12, with your
Aura of Protection, Bless and Bane. On a failure you have the Paralyzed
condition (not under Freedom of Movement) and save again at the end of each of
your turns, for up to a minute. The spell lasts while the Cultist
concentrates: its defeat ends it at once, and it ends at your next repeat save
if the Cultist is down or Incapacitated by then. Your own Concentration never
ends it. The Cultist casts and makes no attack that turn. With Hold Person
spent, a Pact Blade hit on you while you are Paralyzed within 5 feet is an
automatic Critical Hit.

## The Night Hag's Magic Missile

Of the source's stat blocks the Night Hag has Magic Missile at will, as a level 4
spell. On its turn, when it sees you within 120 feet and none of its attacks reaches
you from where it stands, it casts the spell at you as its Action and stays there: six
darts of 1d4 + 1 Force damage each, with no attack roll and no saving throw. They
strike at the same time, so they are one instance of damage: one Concentration save,
one Death Saving Throw failure at 0 Hit Points, and one Hellish Rebuke. Within reach it
uses its Claws. In a fight with several foes, each hag does this on its own turn.

It doesn't cast into a Shield, a Globe of Invulnerability or past a wall, and not while
it is in a Silence, under Slow or Charmed by you. A foe that saw a Brooch of Shielding
stop its darts casts no more of them in that fight.

## Spells you can answer

Three foes cast a spell with components, and each one waits for your answer when you
have one: the Priest Acolyte's Healing Word, the Cultist Fanatic's Hold Person and the
Night Hag's Magic Missile. Counterspell answers all three. Shield answers Magic Missile
and keeps you from all of its damage. The Invisibility of an Imp, a Quasit or a Sprite
needs no components, so nothing answers it.

| Decision on Magic Missile | Player cost | Result |
|---|---|---|
| Decline | none | the darts strike |
| Shield | Reaction and a spell slot or a Spell Scroll | no damage, and +5 Armor Class until your next turn starts |
| Counterspell, save fails | Reaction and a spell slot or a Spell Scroll | no damage; its Action is wasted |
| Counterspell, save succeeds | the same | the darts strike |
| [Ioun Stone of Absorption](magic-item-powers.md#ioun-stones) | Reaction | the spell is canceled, with no save |

A magic item that casts Shield or Counterspell answers like a Spell Scroll, for its own
cost. Counterspell cast with a spell slot needs a free hand.

A foe with Magic Resistance, such as the hag, rolls its save against Counterspell with
Advantage.

A foe that casts Magic Missile at you while you have
[Sanctuary](spell-cohort.md#sanctuary) makes the spell's Wisdom save first, and loses
its spell on a failure. Hold Person deals no damage, so Sanctuary doesn't stop it.

## Holy Ward

A save a roster Fiend or Undead forces on you, such as a Claw or Life Drain, gives a Paladin
with a shining Holy Nimbus (Oath of Devotion, level 20) Advantage while its aura
is active, that is, while it isn't Incapacitated (#882). A save a Humanoid forces,
the Cultist's Hold Person, gets none. The receipt names Holy Ward.

## Not covered

- The Cultist's Light, Thaumaturgy, Command and Spiritual Weapon, and the
  Ghoul's Multiattack as a separate action are retained and never run. The Ghoul
  picks Claw or Bite itself.
- The Priest Acolyte's Mace, Light, Thaumaturgy, Bless and Sanctuary, and the
  Lemure's Hellish Restoration, are retained and never run.
- Divine Aid and Hold Person are tracked per encounter, not per day.
- The Cultist's Hold Person is played against the player only.
- The other spells in the stat blocks' Spellcasting are not cast. The preview of a
  foe's fight says which of its actions Edda does not play.
- Stone's Endurance is offered when an attack hits, not against the darts. The source
  lets it answer any damage.

## Verification

- `internal/rules/srd521/foe_roster_test.go` and `foe_traits_test.go`: pinned
  records, drift, attacks, second damage parts, the Claws' rider, Hold Person,
  Magic Resistance, Holy Ward and the Ghoul's statistics (#1696, #1697).
- `internal/combat/foe_traits_test.go`: Claw or Bite, who casts Hold Person,
  the end of a foe's spell, Pack Tactics between NPCs, and who casts Magic Missile.
- `internal/rules/srd521/foe_missiles_test.go` and
  `internal/handlers/foe_missiles_integration_test.go` (PostgreSQL): the Night Hag's
  darts, and Shield, Counterspell, a Brooch of Shielding, Hellish Rebuke and Sanctuary
  against them.
- `internal/handlers/foe_roster_traits_integration_test.go` (PostgreSQL): the
  Claw and its Paralyzed span, two damage types, Multiattack, Undead
  Fortitude, Magic Resistance, Shatter against a Construct, a foe's Hold
  Person with and without Counterspell, and Holy Ward.
- `internal/rules/srd521/ghast_test.go` and `wight_test.go`: the Ghast's and
  Wight's records and attacks, Life Drain and the Claws' exemptions.
- `internal/handlers/undead_actions_integration_test.go` (PostgreSQL): the
  Ghast's Claw, an allied Ghoul's Claw, and the Wight's attacks, Life Drain and
  sunlight.
- `internal/handlers/rotting_fist_integration_test.go` (PostgreSQL): the Mummy's
  Multiattack, its curse and its dust ([more](mummy-glare.md)).
- `internal/handlers/foe_roster_integration_test.go` (PostgreSQL): the
  Counterspell window, its preview, each outcome, replay and the spent use;
  Healing Word without a reactor; Protection from Evil and Good, Fire Immunity
  and creature types; Hold Person; Divine Smite on a Lemure; Turn Undead on a
  Skeleton.
- `internal/rules/srd521/creature_forms_test.go`: every stat block has an attack,
  the Multiattacks, what a hit does, what is left out and unknown names.
- `internal/handlers/ruled_foes_integration_test.go` and
  `every_creature_integration_test.go` (PostgreSQL): all 330 stat blocks start a
  fight and attack; a Bugbear's hold, an Assassin's poison, a Specter's Life
  Drain, an Ogre Zombie's Undead Fortitude and Pack Tactics between Hobgoblins.
- `frontend/tests/browser/reactions.spec.ts` (1366 and 360 pixels, API
  doubles).

## Source

Adapted from the pinned SRD 5.2.1 (Counterspell PDF p. 120, Healing Word
and the stat blocks listed above; SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`). See [the
source pin, attribution and exclusions](srd-5.2.1-conformance.md).
