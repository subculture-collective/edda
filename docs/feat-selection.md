# Feat selection (#384, #389)

An isolated, explicitly entitled test character selects SRD 5.2.1 feats for
the grants its own class levels, background and species give (PDF pp. 83,
86-88 and each class table). CC-BY-4.0 attribution and Edda's adaptations are
in [SRD 5.2.1 conformance](srd-5.2.1-conformance.md). No creation, advancement
or catalogue path writes the fixture, and it grants no class eligibility.

## The fixture

A build with `srd521.feat_selection` (profile `feat-selection-isolated-v1`,
`isolated_entitlement: true`) is projected only as this fixture, at any level
from 1 to 20. Like the [creation choice fixtures](creation-choices.md), it
derives abilities, saves, skills, Hit Points, Initiative and Hit Dice, and no
Armor Class, attack, spell, rest or advancement. `background` is one of
`acolyte`, `criminal`, `sage` or `soldier`; `species` may be `human`.
`testdata/feat_selection.json` is a level 4 Soldier Human Fighter.

## Grants

Each grant is derived from the fixture, never from the client, and takes one
feat. In order:

| Grant | Source | Feat |
| --- | --- | --- |
| `background` | The background | Its fixed origin feat: Acolyte and Sage Magic Initiate, Criminal Alert, Soldier Savage Attacker |
| `versatile` | Human Versatile | Any origin feat |
| `fighting-style` | Fighter level 1, Paladin or Ranger level 2 | A Fighting Style feat |
| `level-N` | Ability Score Improvement at class levels 4, 8, 12 and 16; Fighter also 6 and 14; Rogue also 10 | Any feat the character qualifies for |
| `level-19` | Epic Boon | Any feat the character qualifies for, including an Epic Boon |

Only the first open grant offers options; later grants say to choose the
earlier one first. A grant with no option shows why.

## Validation

- **Category**: a grant that names a category takes only that category.
- **Prerequisites**: Ability Score Improvement and Grappler need level 4,
  Grappler also Strength or Dexterity 13; Epic Boons need level 19; Fighting
  Style feats need the Fighting Style feature; Boon of Spell Recall needs the
  Spellcasting feature (Bard, Cleric, Druid, Paladin, Ranger, Sorcerer,
  Wizard). A prerequisite that names a feature reads the fixture's own class,
  never a client flag.
- **Repeatability**: Ability Score Improvement and Skilled repeat, Magic
  Initiate only with a different list, every other feat once.
- **Increases**: Ability Score Improvement takes one score +2 or two
  different scores +1, to at most 20. Grappler takes Strength or Dexterity +1,
  to at most 20. Each Epic Boon takes +1 to at most 30, from any ability except
  Irresistible Offense (Strength or Dexterity) and Spell Recall
  (Intelligence, Wisdom or Charisma).

Magic Initiate and Skilled are listed but not offered: each needs several
linked choices (a spell list, ability and three spells; three skills or
tools) that the menus can't make yet. An Acolyte's or Sage's background grant
shows that reason. The legacy Alert in `internal/rules/feats.go` and the
campaign feats in `internal/game/allocations.go` are separate and never stand
for these SRD feats.

Every saved feat is replayed in order each time the sheet is projected. A
saved feat that no longer validates, such as a forged grant, a second use of
a grant or an increase past its cap, makes the sheet fail closed.

## Selection

The sheet lists the options as `creation_choices` with kind `select-feat`.
The entry ID names the grant, the feat and any increases:
`level-4/ability-score-improvement/strength+1,constitution+1`. The ordinary
action preview writes nothing. Confirmation revalidates the option against the
saved state and expected revision, then saves the feat with its grant, the new
maximum Hit Points, the receipt and history in one transaction. A replay of
the same action ID returns the saved receipt; a second confirmation of the
same grant is refused.

An increase changes the derived modifiers, saves and skills. A Constitution
increase changes every level's Hit Points by the new modifier, so the saved
maximum rises once for each level; current HP does not change. A maximum that
Aid or a reduction adjusts is refused.

Only the increases have an effect. Alert, Savage Attacker, the Fighting Style
feats, Grappler's other benefits and the Epic Boons' other benefits are
recorded on the sheet as unplayable capabilities; their effects are their own
items in tracker #2166.

## Clients

The web sheet has a Feats section listing each grant with its saved feat,
`open`, or the reason it is unavailable, and the action menu groups the open
options under "Feats (each grant taken once)". The terminal sheet shows the
same list; `/choices`, `/choose <entry>`, `/confirm-choice` and
`/cancel-choice` select one.

## Tests

Rules tests compare the seventeen feats with the four catalogues and cover
grant order, categories, prerequisites, repeats, every increase cap
(18 to 20, 19/19 to 20/20, a boon 29 to 30; 20 to 21 and 30 to 31 refused) and
the Constitution Hit Point change. Isolated PostgreSQL tests cover rollback at
every write, replay, conflicting and stale requests, two racing confirmations
and reload. Browser tests at desktop and phone width cover the menu, preview,
a lost confirmation and reload; terminal tests cover the sheet and commands.
