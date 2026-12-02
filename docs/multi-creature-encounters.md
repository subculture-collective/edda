# Multi-creature encounters

An encounter used to hold exactly two actors: the player and one NPC. It now
holds the player and one or more foes. This note records the design, what
works today and what is left.

## How foes join

A foe's trusted facts (`npcs.properties.srd521_target`) may declare
`"encounter_group": "<name>"`. Starting an encounter with one member of a
group brings in every other legal member of the same group. A target with no
group starts the old two-actor encounter, so existing fixtures behave as
before.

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
- Distances stay trusted rulings: one per foe, between that foe and the
  player. Edda still keeps no map. `Space.Near` (`"within_5_feet"`) is the
  declared list of other foes within 5 feet of a creature; Cleave reads it.
  Foes have no declared distance between them otherwise.
- A two-actor encounter never moves its focus and saves no `focus`, `target`,
  `foe` or `within_5_feet` key, so stored encounters load and play unchanged.
  `ReadEncounter` now accepts two or more actors with exactly one player.

## Turns

- Initiative is rolled for the player, then each foe in order. Higher totals
  act first; a tie keeps the player first and the foes in their listed order.
- After the player's action, each following NPC takes its turn with the
  existing NPC attack logic, against the player, until the player's turn
  comes, a Reaction waits or the encounter ends. Each NPC is the focus during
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

## Still single-foe

These read only the focus and need their own work before they treat several
foes correctly:

- Spells and features that target a foe other than through a weapon attack
  or Unarmed Strike (Acid Arrow, the area and cohort spells, Spirit
  Guardians, Hide's "enemy Blinded" check, Stunning Strike, Studied Attacks).
  Spirit Guardians reads each foe's own distance, but its saves and Speed
  notes have only been tested with one foe.
- The Unarmed Strike preview's notes, which describe the focus.
- The web and TUI do not yet offer a Cleave target picker or a target for
  Approach and Retreat; the API accepts both.

## Next

1. **Allies.** No ally creature fights on the player's side yet. The natural
   shape is a second player-side actor with its own `Foe`-like facts and an
   ally flag, taking turns from a trusted tactic. Sundering Blow (#456) needs
   this: its +5 applies to the next attack roll by another creature against
   the target, and only foes attack today.
2. **Area and multi-target spells.** Let area spells affect each foe whose
   ruling puts it in the area, and let Chain Lightning and Chromatic Orb leap
   using `srd521_spell_chain`.
3. **NPC-turn hooks.** Command, Heroism and similar effects that act at the
   start or end of a specific creature's turn.
4. **Nick (#491)** and the Sneak Attack ally route, after allies.
