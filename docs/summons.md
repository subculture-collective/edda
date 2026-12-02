# Summoned creatures

A summoned creature is a creature a spell made. It is bound to its caster and
to the cast that made it, fights on the caster's side, and keeps the stat block
the spell names. Animate Dead is the first spell that makes one. SRD 5.2.1 PDF
pp. 108, 325-326 and 343-344, adapted; see the
[source pin and attribution](srd-5.2.1-conformance.md).

## Data model

- The creature is an ordinary NPC row. Its `srd521_summon` property
  (`srd521.Summon`, profile `summon-v1`) names the kind (`skeleton` or
  `zombie`), the pinned record revision, the source spell, the caster, the
  cast and `controlled_until`, the campaign second the caster's control ends.
  It is read strictly: an unknown field, another source or a stale revision
  fails closed.
- Its `srd521_target` ruling has profile `summon-v1`, `side: "ally"`, the
  caster as `actor_id`, and a distance, line of sight and cover. The GM may add
  `within_5_feet` as for any ally.
- Outside an encounter only the row exists. A creature whose control has ended
  is neither an ally nor a target.

## Encounters

- Starting an encounter brings in every summoned creature at the scene that the
  player still controls, whatever the foes' `encounter_group`. It rolls its own
  initiative with its stat block's modifier.
- It uses the ally route of [multi-creature encounters](multi-creature-encounters.md):
  never a target or the focus, and it attacks only a foe ruled within 5 feet of
  it. It attacks with its own melee attack: the Skeleton's Shortsword or the
  Zombie's Slam.
- With no command it takes the Dodge action. Attacks against a Dodging ally
  have Disadvantage while it is not Incapacitated, its Speed is not 0 and its
  conditions let it see the attacker. Edda keeps no sight ruling between two
  NPCs, so only conditions such as Blinded or Invisible take the benefit away.
- Damage a foe deals to it applies its stat block: the Skeleton's Bludgeoning
  Vulnerability and Poison Immunity, the Zombie's Poison Immunity, then the
  Zombie's Undead Fortitude. The attack receipt records each (`defense`,
  `undead_fortitude`).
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

## Not done

- Find Familiar, Wild Companion, Find Steed, the Summon spells and Animate
  Objects. Each needs its own stat blocks and placement rulings.
- Concentration-bound summons: no supported spell makes one yet.
- The Skeleton's Shortbow is a rule function only: Edda has no ruled distance
  between two NPCs, so an ally attacks only within 5 feet.
- The TUI has no command entry for the Bonus Action command; the web offers it
  to a caster with Animate Dead on its sheet.
