# Source-bound conditions (#960, #961, #962, #488, #504, #778)

SRD 5.2.1 Rules Glossary pp. 177–191 (Blinded, Charmed, Deafened, Frightened,
Grappled, Invisible, Paralyzed, Poisoned, Prone, Stunned); adapted, see
[srd-5.2.1-conformance.md](srd-5.2.1-conformance.md).

## The model

`srd521.Conditions` keeps its `prone`, `incapacitated` and `unconscious` flags
and gains `instances`. Each `ConditionInstance` records:

- `id`, unique on its holder;
- `condition`: one of blinded, charmed, deafened, frightened, grappled,
  incapacitated, invisible, paralyzed, petrified, poisoned, restrained, stunned,
  unconscious;
- `source`: the trusted effect key that applied it (`srd-5.2.1:` keys only);
- `creator`: the creature it is tied to, required for Charmed, Frightened and
  Grappled and refused for the others;
- for Grappled only: the grappler's `hand` (`main` or `off`), `reach_feet` and
  `escape_dc`, from the grappler's record.

Two sources of one condition are two instances. Ending one leaves the other.
No instance has a duration of its own. The strict decoder refuses an unknown
condition, a source-free instance, a duplicate ID and two grapples in one
hand. Spells, monster actions and class features that apply a condition build
the instance as trusted callers. The Unarmed Strike's Grapple is the one that
does so today ([Unarmed Strike](monk-and-unarmed-strike.md)), through the
encounter's `Grapple` method.

## Applying and expiring one instance (#727, #777)

`engine.ApplyConditionInstance` gives a player character, or the NPC of the
active encounter, one trusted instance inside the caller's transaction. It reads
the creature's condition immunity at every application: an NPC's comes from its
encounter stat block, and no supported player record has one. A character who
becomes Incapacitated loses Concentration, and any grapple it holds ends.
`engine.ExpireConditionInstance` ends one instance for the source that applied
it; every other contribution stays. Neither reads client input, and no instance
gets a duration of its own. Grapples go through `Encounter.Grapple` instead.

## Consequences

`srd521.ConditionAttack` applies both creatures' conditions to one attack roll.
The ordinary encounter uses it for the player's attacks, opportunity attacks
and NPC attacks.

| Condition | Effect |
|---|---|
| Blinded | own attacks Disadvantage; attacks against it Advantage; checks that need sight fail |
| Deafened | checks that need hearing fail; nothing else |
| Invisible | own attacks Advantage and attacks against it Disadvantage, unless the other creature can see it; Advantage on Initiative |
| Charmed | can't attack the charmer; the charmer has Advantage on social checks against it (`CharmerSocialAdvantage`) |
| Frightened | Disadvantage on attacks and ability checks while a source is in sight; can't approach that source |
| Poisoned | Disadvantage on attacks and ability checks |
| Prone | unchanged: crawl, stand for half Speed, attack Advantage and Disadvantage by distance |
| Grappled | Speed 0; Disadvantage on attacks against anyone but the grappler |
| Paralyzed | Incapacitated, Speed 0, Strength and Dexterity saves fail, attacks against it Advantage, a hit within 5 feet is a Critical Hit |
| Petrified | Incapacitated, Speed 0, attacks against it Advantage, Strength and Dexterity saves fail, Resistance to all damage (halved once), immune to Poisoned. Weight, gear and aging have no Edda state |
| Restrained | Speed 0; own attacks Disadvantage; attacks against it Advantage; Disadvantage on Dexterity saves |
| Stunned | Incapacitated, Strength and Dexterity saves fail, attacks against it Advantage |

Sight is decided per observer. A Blinded creature sees nothing. An Invisible
creature is unseen unless the observer has a sense that sees Invisible
creatures; no supported record grants one yet. Scene line of sight and cover
apply on top. A Frightened creature whose source has no resolved sight ruling
fails closed. Dodge now also needs the player to see the attacker.

`ResolveCheck` applies conditions to ability checks when the caller passes the
roller's conditions. The caller marks which checks need sight or hearing in
`Check.Senses`; no existing check sets either yet. An automatic failure rolls
no dice and the receipt names it in `automatic_failure`. Disadvantage from
conditions is named in `disadvantage_from`. Saving throws, including the
ordinary saving throw action, fail without a die when `AutoFailsSave` says so,
and Restrained gives Dexterity saves Disadvantage.

Incapacitated from any source, including a Paralyzed or Stunned instance,
blocks actions, Bonus Actions and Reactions. A saving throw is not an action, so
it stays open, as does movement unless Speed is 0. An Incapacitated NPC takes
its turn without attacking.

## Grappled in the encounter

- A Grappled actor's Speed is 0, so it can't move, Dash adds nothing and it
  can't stand up from Prone.
- `combat-escape` spends the action and rolls Strength (Athletics) or
  Dexterity (Acrobatics), chosen in the intent's `skill`, against the escape DC.
  The DC stays hidden; the outcome is shown. A success ends that grapple.
- A grappler that moves drags the creature it grapples: the distance between
  them stays the same and each foot costs 1 extra foot, unless the grappled
  creature is Tiny or two or more sizes smaller. Unknown sizes refuse the move.
- A grapple ends when its grappler is Incapacitated or defeated, or the
  distance exceeds its reach. The encounter checks this after each spent
  resource, at each turn change and after HP changes.

A Charmed NPC takes its turn without attacking the player who charmed it. A
player Charmed by the NPC can't attack it.

## Ending conditions through a trusted effect

`engine.EndConditionsByEffect` removes every instance of the conditions a
trusted `ConditionEndEvent` names. Power Word Heal is listed for Charmed,
Frightened, Paralyzed, Poisoned and Stunned, and Greater Restoration for
Charmed and Petrified. Lesser Restoration is listed for Blinded, Deafened, Paralyzed and
Poisoned, and is the one effect that ends a single instance: its event names an
`InstanceID` and only that instance ends. An `InstanceID` on any other effect,
or none on Lesser Restoration, is refused. Other sources, and other conditions,
are refused. An Incapacitated flag or instance from another source stays. The
[spell cohort](spell-cohort.md)'s Greater and Lesser Restoration call this
adapter. The Power Word Heal spell itself is not implemented; it will call it
too.

Lay On Hands is listed for Poisoned and removes every Poisoned instance on its
target (the Paladin pays the 5 pool points). Restoring Touch is listed for
Blinded, Charmed, Deafened, Frightened, Paralyzed and Stunned (#963, #964, #874)
and, like Lesser Restoration, ends exactly one named instance per event: a
foreign or missing instance, no instance, two conditions, any other condition
(Restrained, Poisoned) and a source that is not listed are refused. Another
source's Blinded or Deafened stays, so sight and hearing come back only when the
last contribution ends. The caller owns the target, the action and the payment:
the [Paladin's Lay On Hands](paladin-features.md#restoring-touch-874) chains one
event per named instance, 5 pool points each, in one receipt.

## Aura of Courage

A Paladin of level 10 or more is immune to Frightened inside its aura, and a
Frightened instance already held has no effect there. The instance is kept, not
ended, so it applies again from its own source when the Paladin leaves the aura
or the aura goes inactive. `srd521.SuppressFrightened` gives that view, and
`engine.ApplyConditionInstance` refuses a new Frightened instance. Allies in the aura
have the same immunity in a fight. See [Aura of
Courage](paladin-features.md#aura-of-courage-872).

## Sleep

Sleep (in the spell cohort) holds its states as an Incapacitated and then an
Unconscious instance with source `srd-5.2.1:content/spells/sleep`.
`IsUnconscious` and `IsIncapacitated` read the flags and the instances, so
attacks, saves, Speed and the turn follow them. An Unconscious instance needs
Prone, which Sleep sets and leaves when it ends. Ending Sleep removes only its
own instances, so a creature that is Unconscious or Incapacitated from another
source stays so.

## Spells that apply conditions

Hold Person (Paralyzed), Ray of Sickness and Stinking Cloud (Poisoned) and Web
(Restrained) give instances through `engine.ApplyConditionInstance`, so a
creature's immunity is read at each application. Each instance has its spell's
`source`, and the spell ends only that one: Hold Person on a successful repeated
save or when its Concentration ends, Web when the creature is ruled out of the
webs, breaks free or the spell ends, and the timed ones at the end of the turn
the spell names (Stinking Cloud's, the creature's current turn; Ray of
Sickness's, the caster's next). Another source of the same condition stays. See
the [spell cohort](spell-cohort.md).

A Poisoned instance from Stinking Cloud also takes the creature's action and
Bonus Action while it lasts (`Conditions.CantTakeActions`); it may still move and
take a Reaction. Freedom of Movement makes a character immune to a Paralyzed or
Restrained instance whose source is a spell. A Heavily Obscured area makes its
occupant unseen, which `CanSee` and `ConditionAttack` read like an Invisible
creature that no observer can see.

## Knocking out a creature (#2066)

SRD 5.2.1 pp. 17, 184, 187 and 191. A player who hits with a melee attack may
leave the creature at 1 Hit Point instead of 0. It is then Unconscious and
starts a 1-hour Short Rest.

This is not Cunning Strike's [Knock Out](rogue.md). That one costs Sneak Attack
dice, allows a saving throw and lasts 1 minute. Each has its own `source`, and
ending one never ends the other.

### The attack

The choice is part of the attack: add `+knock-out` to its `entry_id`. It can't
be made after the roll. These accept it:

- weapon attacks made in melee, in or out of an encounter;
- an Unarmed Strike for damage, Martial Arts strikes included, in an encounter;
- the melee weapon attacks of an Opportunity Attack and a Berserker's
  Retaliation;
- a Wild Shape form's attack, for example `attack:bite+knock-out`;
- the spells that attack in melee: Chill Touch, Shocking Grasp, Vampiric Touch,
  Arcane Sword and the strikes of a Flame Blade, later attacks included, for
  example `vampiric-touch:repeat+knock-out`.

One choice covers every melee attack of the confirmation: the second attacks of
Cleave and Horde Breaker, each attack of a Multiattack, and a spell attack that
waits for a Seeking Spell or Empowered Spell decision.

The preview says what the choice does and refuses it for a ranged or thrown
attack, and for a spell that makes no attack roll. The choice matters only when
the hit would take the creature from at least 1 Hit Point to 0:

- The creature is left at exactly 1. The rest of that hit's damage, such as
  Sneak Attack or Hex, is discarded.
- It gets Prone and one Unconscious instance with source
  `srd-5.2.1:content/rules-glossary/knocking-out-a-creature`. A creature already
  knocked out gets a new instance and a new rest in place of the old ones.
- A creature immune to Unconscious stays conscious at 1 Hit Point and starts no
  rest. The preview says so for every creature; the receipt says when it
  happened.
- It counts as defeated. An encounter ends when every foe is dead or knocked
  out, and each one gives its XP. Allies leave it alone.

A miss, or a hit that leaves the creature above 0, changes nothing else.

### How it ends

The rest is saved on the NPC in `properties.srd521_knock_out`: its start on the
campaign clock, its state, and what ended the condition. The API does not
return it. The Unconscious instance ends in one of three ways, and the creature
stays Prone each time:

| Ending | When |
|---|---|
| Short Rest | the campaign clock reaches the start plus 3,600 seconds and nothing interrupted the rest |
| Healing | the creature has more than 1 Hit Point. Healing does not interrupt the rest |
| First aid | a player succeeds on the check below |

Initiative interrupts the rest when the creature is part of the encounter, and
so does damage. At 1 Hit Point most damage kills the creature; a Zombie's Undead
Fortitude can keep it alive. An interrupted rest can no longer wake the
creature, and no new one starts by itself, so it stays Unconscious until it is
healed or gets first aid. It is still Unconscious when it joins an encounter,
and rolls Initiative with the Disadvantage that Incapacitated gives.

### First aid

`first-aid` costs an action on your own turn in an encounter, or 6 seconds
outside one. It needs you within 5 feet of a creature that was knocked out this
way. Roll Wisdom (Medicine) against DC 10. A success wakes the creature. A
failure changes nothing, and the action or the time is spent. After a
fight you may also tend the foes knocked out in it while you stay at that
location, because nothing stops you from walking to them.

### Web and terminal

- Web: the action menu shows "Knock the creature out instead of killing it
  (melee only)" for the attacks above, and has a First aid group. The separate
  panels for Dagger, True Strike, Tactical Master and Conjure Minor Elementals
  attacks show the same choice, except for a throw.
- TUI: `/weapon-attack ITEM-ID TARGET-ID knock-out`,
  `/unarmed TARGET-ID knock-out` and `/first-aid [TARGET-ID]`. Each
  shows a preview first. Use `/confirm-first-aid` or `/cancel-first-aid`, and
  the matching pair for the attacks.

### Limits

- Only an attack roll's own hit can knock out. Damage that a miss still deals
  (Graze, Potent Cantrip) and Superior Hunter's Prey, which makes no attack,
  can't.
- A smite cast after a hit is its own confirmation and can't knock out.
- The TUI has commands for weapon attacks and the Champion's Unarmed Strike only.
  It has none for other Unarmed Strikes, Reaction attacks, Wild Shape or these
  spells, so it can't offer the choice for them.
- Only a player gives first aid, not an ally. Class features that change a failed
  check are not offered for it.
- A finished rest only wakes the creature. It gives no Hit Dice and recharges
  nothing.
- Edda shows no message when a creature wakes outside an encounter.
- A GM has no ruling that ends the condition.

## Not covered

- The web panel offers Escape; the TUI has no encounter actions, like the rest
  of this fixture.
- Acid Arrow reads only Disadvantage from conditions, not Advantage.
- No release action or multi-creature encounter.
