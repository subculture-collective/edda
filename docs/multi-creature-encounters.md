# Multi-creature encounters

An encounter used to hold exactly two actors: the player and one NPC. It now
holds the player, one or more foes and any allies. This note records the
design, what works today and what is left.

## How foes join

A foe's trusted facts (`npcs.properties.srd521_target`) may declare
`"encounter_group": "<name>"`. Starting an encounter with one member of a
group brings in every other legal member of the same group. A target with no
group starts the old two-actor encounter, so existing fixtures behave as
before.

A creature whose facts also say `"side": "ally"` is a friendly NPC. It is
never offered as a target; it joins the encounter of its group's foes as an
ally.

The owner's [foe initiative ruling](gm-rulings.md#add-foes-to-a-fight)
needs no property. Up to six creatures admitted for a character at its location
join one fight, each with its own stat block, distance, cover and light. Two or
more of them share the group `srd521-admitted-foes`.

Up to three more creatures can be admitted as allies: the owner's ruling and the
storyteller's `stage_fight` both have a side
(`srd521_bandit_admissions.ally`). An ally joins with the foes, is no target of the
player's attacks and gives no XP. Without a foe there is no fight to join.

## Data model

- `Encounter.Actors` holds the player and every foe in initiative order. Each
  foe keeps its own HP, conditions and Speed, as before.
- The encounter's `Space`, `Bandit`, `Beast` and `NPCTactic` are the facts of
  its **focus**: the foe the player's current action targets, or the NPC
  whose turn it is. `Encounter.Focus` names it.
- Every other foe keeps its own facts in `EncounterActor.Foe` (space, stat
  block, tactic). `FocusOn` swaps them. Code written for one foe keeps reading
  `Space` and gets the right foe.
- `Encounter.Target` is the foe the player last aimed at. When the player's
  turn starts, the focus returns to it, or to the first living foe if it is
  down.
- While a foe's turn waits for the player's Reaction, that foe stays the focus,
  so the rest of its turn uses its own attacks and distance.
- Distances stay trusted rulings: one per foe, between that foe and the
  player. Edda still keeps no map. `Space.Near` (`"within_5_feet"`) is the
  declared list of the other creatures (foes and allies) within 5 feet of a
  creature; Cleave, Sneak Attack and ally engagement read it. An ally that went
  to a foe is `EncounterActor.Beside` it and needs no ruling. Creatures have no
  declared distance between them otherwise.
- A two-actor encounter never moves its focus and saves no `focus`, `target`,
  `foe` or `within_5_feet` key, so stored encounters load and play unchanged.
  `ReadEncounter` now accepts two or more actors with exactly one player.

## Allies

- An ally is an actor with `ally: true`. Its facts (space, stat block) stay
  in its `Foe` field; it is never the focus and never a target. `Multi()` is
  true for any encounter beyond the player and one foe, so an ally always
  gives the encounter a focus. A fallen ally does not end the encounter; the
  last foe falling does.
- Only friendly NPCs are allies. Another of the owner's player characters
  does not join: Edda would need a way for the player to act for it, and
  holding its turn would add nothing.
- On its turn an ally attacks the first living foe, in initiative order,
  within 5 feet of it, with its stat block's whole action against that foe's
  Armor Class. With no foe that close it goes to one first (below). When it
  can't act it holds its turn. A Humanoid companion first tends you when you are at 0 Hit
  Points, and then itself: see [Help in a fight](help-in-fights.md#companions-and-the-wounded).
- A foe whose ruled distance to the player is more than 5 feet attacks the
  first living ally within 5 feet of it, where it stands, instead of
  approaching the player. Otherwise it acts as before.
- **Closing in** (`internal/combat/closing.go`). Everyone stands on one line that
  starts at the player, at the distance that is ruled for them. An ally goes along it
  to the nearest foe, 5 feet at a time, and stops within 5 feet, or within the reach of
  its attacks. It takes the Dash action when its Speed isn't enough; then it doesn't
  attack this turn. A Prone ally stands up first. Difficult terrain costs it extra, Spike
  Growth hurts it and walls stop it.
  - It holds its turn when it can't see the foe, a wall or a sphere is between them, or
    the foe frightens it.
  - It keeps its place beside the foe when the player moves. It loses it when the foe
    moves away or is dragged off, and follows on its next turn.
  - Any ruling of who stood near the ally ends when it moves.
  - A Riding Horse and the mount you ride go nowhere by themselves.
- A foe with a ranged attack that has no attack on the player on its turn, because the
  player is out of range or out of sight, shoots at the nearest ally it can see.
- Limits of closing in: foes don't turn aside for an ally they pass, allies make no
  ranged attack, and an ally that walks into or out of a spell's area doesn't change who
  the storyteller ruled inside it.
- No cover ruling exists between two NPCs, so it does not apply to these
  attacks. A foe beast's Pack Tactics reads another living foe ruled within 5
  feet of its target. An allied beast's reads the player, or another ally, within 5
  feet of the foe. Conditions apply as for any attack.
- A creature's own Bless, Bane and
  [Bardic Inspiration](bardic-inspiration.md#companions) change its attack rolls and
  its saves, on either side.
- Cure Wounds, Healing Word, Mass Healing Word, Mass Cure Wounds, Heal and Mass Heal
  reach allies in a fight. [Bless](bless-recipients.md) offers those within 30 feet, and
  Bardic Inspiration those within 60.
- **Rests** (`internal/engine/rest_company.go`). When a character completes a Long
  Rest, the living creatures at its location whose stat block Edda knows regain all Hit
  Points, and a lowered Hit Point maximum returns to normal. A creature under a Mummy's
  [curse](curses.md#what-rotting-fists-curse-does-1709) gets neither. All of them, cursed
  or not, get back what their stat block can do once or twice a day: an Octopus's ink, a
  Priest Acolyte's Healing Word, a Quasit's Scare and a Sphinx of Wonder's Burst of Ingenuity. The stat block comes from the
  ruling that put the creature in a fight, from who is
  [with the character](gm-rulings.md#what-a-spell-asks-about-the-scene) or from the spell
  that summoned it. The note names only creatures the character has met. A Short Rest does
  nothing for them.
- A Paladin's [Aura of Protection](paladin-features.md#aura-of-protection-870) adds to the
  saves of allies within it, and Aura of Courage and Aura of Devotion keep them from being
  Frightened and Charmed.
- Spirit Guardians leaves allies unaffected.
- Sneak Attack (#1104) uses the ally route: a hit without Disadvantage on a
  foe that a living ally, not Incapacitated, is within 5 feet of.
- Sundering Blow (#456) marks the foe (`sundered_by`). The next attack roll
  another creature makes against it, an ally's in practice, adds +5 and
  spends the mark, hit or miss. The mark ends when the Barbarian's next turn
  starts; the Barbarian's own attacks never use it.

## Turns

- Initiative is rolled for the player, then each foe in order. Higher totals
  act first; a tie keeps the player first and the foes in their listed order.
- After the player's action, each following NPC takes its turn with the
  existing NPC attack logic, against the player (or an engaged ally), and
  each ally its own turn, until the player's turn comes, a Reaction waits or
  the encounter ends. Each NPC is the focus during
  its own turn, so a Reaction (Deflect Attacks, an Opportunity Attack) targets
  the right creature.
- A defeated foe takes no turns. The encounter completes when every foe is
  down.

## Player actions

- Weapon attacks and Unarmed Strikes already name a target; the confirmation
  aims at it before spending anything. Previews list every living foe with its
  own distance and reach.
- Approach and Retreat may name the foe they move toward or away from;
  without a target they use the focus. Other foes keep their ruled distances.
- Cleave (#489): add `+cleave-<foe ID>` to a weapon attack's entry. On a melee
  hit, if that foe is still up, within 5 feet of the first by ruling and within
  the weapon's reach, Edda rolls one extra attack against it with the same
  weapon, once per turn and at no attack cost. Its damage omits a positive
  ability modifier. The extra attack is stored on the first attack's mastery
  receipt.

## Spells

- Area spells resolve every creature their trusted area ruling names, each
  with its own save and damage, so a Fireball or Burning Hands over several
  foes hits each of them. A Cone or Line is refused when a ruled foe's own
  distance is longer than the area.
- Spell attacks, Chain Lightning and the afflictions offer each foe by its
  own distance, sight and cover. A Chromatic Orb focuses each foe it leaps
  to, so every attack reads that foe's facts.
- A foe admitted by the owner's ruling carries no spell ruling of its own.
  Spells read its facts from the admission and its stat block, and an area
  without a written ruling needs exactly one creature in reach. With more, the
  preview asks the owner [who is in the area](gm-rulings.md#what-a-spell-asks-about-the-scene).
- Misty Step, Blink Steps and Cloud's Jaunt change the caster's distance from
  each foe, by the owner's answers. Ordinary movement still changes only the
  distance from the focused foe.

## Still single-foe

These read only the focus and need their own work before they treat several
foes correctly:

- Acid Arrow, Hunter's Mark, Produce Flame, Hide's "enemy Blinded" check,
  Stunning Strike and Studied Attacks.
- Spirit Guardians reads each foe's own distance, but its saves and Speed
  notes have only been tested with one foe.
- The Unarmed Strike preview's notes, which describe the focus.
- The web and TUI do not yet offer a Cleave target picker or a target for
  Approach and Retreat; the API accepts both.

## Done since

- [Summoned creatures](summons.md) join as allies with their own stat block:
  Animate Dead's Skeletons and Zombies and Create Undead's Ghouls, Ghasts, Wights and
  Mummies, and the objects of Animate Objects, commanded with a Bonus Action.
- Lay On Hands touches the Paladin or a living ally ruled within 5 feet; see
  [Paladin features](paladin-features.md#lay-on-hands-859).
- [Turn effects](turn-effects.md) act at the start or end of any creature's
  turn (Command, Heroism, Searing Smite, Phantasmal Killer).
- The Light property's extra attack and Nick; see
  [weapon mastery](weapon-mastery-and-dodge.md#light-and-nick-491).

## Next

1. Cover between NPCs, from a trusted ruling.
