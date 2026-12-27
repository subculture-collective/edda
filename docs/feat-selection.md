# Feat selection and effects (#384, #389, #385, #386, #388, #390, #391, #392, #394, #395, #396, #397, #398, #399, #400, #401)

A character takes SRD 5.2.1 feats for its background and for the class levels
that give one (PDF pp. 83, 86-88 and each class table). They are saved on its
[class record](#feats-on-a-class-record). CC-BY-4.0 attribution and Edda's
adaptations are in [SRD 5.2.1 conformance](srd-5.2.1-conformance.md).

The sections from [The fixture](#the-fixture) on also describe an older test
character that checks every feat grant. No player has one.

## Feats on a class record

A class record is the character that [creation](class-creation.md) makes and
levels 1 to 20 build on. Its feats are saved in `srd521.features.feats`, or
`srd521.monk.feats` for a Monk. The rules below for linked choices and effects
also hold there.

**The background's feat** (PDF pp. 83 and 87) comes before any feat from a level.

| Background | Feat | When the character has it |
| --- | --- | --- |
| Criminal | Alert | When the starting equipment is confirmed |
| Soldier | Savage Attacker | When the starting equipment is confirmed |
| Acolyte | Magic Initiate (Cleric) | When the player chooses its ability and spells |
| Sage | Magic Initiate (Wizard) | When the player chooses its ability and spells |

```json
{"feats": [{"grant": "background", "feat": "alert"}]}
{"feats": [{"grant": "background", "feat": "magic-initiate",
  "magic_initiate": {"list": "cleric", "ability": "wisdom",
    "cantrips": ["guidance", "sacred-flame"], "spell": "cure-wounds"}}]}
```

- **Characters made before this.** The feat follows from the background saved in
  the character's `stats`, in `srd521_creation` or the class admission. Alert and
  Savage Attacker work without being saved. Magic Initiate shows as an open
  choice. A record with no known background gets no background feat.
- **The first Fighter and Cleric records** keep their feats when they
  [move to class records](character-advancement.md). The Cleric's Magic Initiate
  keeps its spells and whether its free cast is spent.
- **Order.** Only the first open feat can be chosen. A feat from a level waits
  until the background's Magic Initiate is chosen.

**Choosing Magic Initiate.** The sheet lists the feat as open. The web action
menu asks for the ability, two cantrips and a level 1 spell. The terminal prints
the spells and the entry to type after `/choose`. Edda offers only the spells it
can cast for that character. A level's feat can be Magic Initiate again, with a
list not yet used.

**Casting.** The spells are always prepared and use the ability chosen with the
feat.

- The level 1 spell is cast once without a slot. A Long Rest gives that cast
  back.
- A class with spell slots, Pact Magic included, can also cast it with a slot.
- A class without Spellcasting has only the free cast. Its record gains a
  `casting` part with no slots when the feat is chosen.
- A raging Barbarian can't cast.
- A spell the class also has prepared is listed once and gains the free cast. It
  uses the class's ability, except for the free cast.

**Changing a spell.** At each new character level the player can change one
Magic Initiate spell for another on the same list. The web offers "Change one
Magic Initiate spell"; the terminal takes the `replace/magic-initiate` entry
described [below](#magic-initiate-casting-386).

**Replacing a feat.** [Wish](spell-cohort.md#wish) can replace a feat from any of these
grants. The saved feat then carries `"wished_at_level"`, the character's level at the time,
and the sheet names its source with "replaced by a Wish".

- The new feat may be of any category and has to meet its own prerequisites. A Fighting
  Style feat still needs the Fighting Style feature.
- A Magic Initiate that came with a Wish can change a spell from the next character level on.
- A Fighter whose Fighting Style feat a Wish replaced has no style to change at later levels.

## The fixture

A build with `srd521.feat_selection` (profile `feat-selection-isolated-v1`,
`isolated_entitlement: true`) is projected only as this fixture, at any level
from 1 to 20. Like the [creation choice fixtures](creation-choices.md), it
derives abilities, saves, skills, Hit Points, Initiative, Hit Dice and Armor
Class, and weapon attacks through the shared attack, but no spell, rest or
advancement. Its entitlement may also carry `armor` (an SRD armor ID the class
is trained in) and `shield`; a Shield alone adds 2, and armor the class can't
wear does not project. `background` is one of
`acolyte`, `criminal`, `sage` or `soldier`; `species` may be `human`.
`testdata/feat_selection.json` is a level 4 Soldier Human Fighter.

## Choosing a background on an isolated first-level sheet

An entitled fixture without a background or prior feats can opt into the SRD
5.2.1 background choice (PDF pp. 19–20, 83 and 94) by including
`"background_choice": {"version":"5.2.1"}` in `feat_selection`. This is a
server-owned fixture setting. Existing characters do not receive a package.

Use the character action menu or `/choices` and preview one entry, for
example `/choose background/soldier/a/dragonchess`. Either package requires
one Gaming Set for a Soldier. Package A supplies the same set. Package B
supplies 50 GP alone. Confirming writes the inventory, coins, source-linked
proficiencies and background in the same transaction. No item is equipped.
The owner can reload the saved choice without granting it again.

Alert and Savage Attacker are recorded immediately. Acolyte fixes Magic
Initiate to Cleric and Sage fixes it to Wizard. The existing linked choice
below still collects the ability and spells in the terminal. Other grants
keep their own list choices. Previously recorded lists remain readable.

## Human choices in the isolated fixture

An entitled first-level fixture can include `"human_choice":{"version":"5.2.1"}`
with no species or size yet. Finish a pending background package first.
Use the action menu or `/choose human/small/insight` to preview one of the
two sizes and one skill. Confirmation records the Human size in `srd521_size`,
grants Skillful once and opens Versatile through the normal feat owner.
It chooses no feat by default. A legacy Human label alone changes nothing.

For Resourceful (SRD 5.2.1 pp. 8 and 86), use the Long Rest action or
`/choose resourceful-rest`. A completed Long Rest grants Heroic Inspiration.
A stopped rest grants none. If already holding one, the character keeps it.
To offer the extra gain, an isolated fixture can declare another owned player
character in the same campaign by storing its UUID in the server-only
`srd521_resourceful_recipient` field at the top level of the actor's stats.
Preview `/choose resourceful-share` or its action menu entry. The preview
names the eligible recipient. The server locks and checks both characters
again at confirmation. No recipient list is exposed. A recipient who already
holds Inspiration cannot receive another. Declining to share loses the excess.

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

Every class with a feat fixture follows these grants: Barbarian, Bard,
Cleric, Druid, Fighter, Monk, Paladin, Ranger, Rogue, Sorcerer, Warlock and
Wizard (#445, #460, #520, #527, #568, #576, #740, #746, #799, #815, #867, #876,
#1110, #1124, #1492, #1495, #1782). The Warlock is held only by this fixture
(d8 Hit Die, Wisdom and Charisma saves); its Pact Magic is not the
Spellcasting feature, so Boon of Spell Recall is refused for it. Level 19 is
never chosen for the character: a class's recommended boon is only a
recommendation.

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

The legacy Alert in `internal/rules/feats.go` and the campaign feats in
`internal/game/allocations.go` are separate and never stand for these SRD
feats.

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

## Linked choices

Skilled and Magic Initiate need several choices made together, so a menu of
single options can't show them. Their entry carries the whole choice as its
third part and the server checks every part:

```text
level-4/skilled/stealth+perception+thieves-tools
background/magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,sacred-flame+spell=bless
```

The preview and the confirmation both run the same checks, so a wrong entry
is unavailable with the rule it broke, and nothing is saved by a preview. The
open grant must be the first one: a later grant waits for it, as it does for
listed options. The choice is saved with its grant and can't be changed.

- **Skilled** takes exactly three different skills or tools. A skill or tool
  the character already has (a saved skill, the class's tool training, the
  background's tool, or one an earlier Skilled gave) is refused, so each
  proficiency adds its bonus once. There is no Expertise. The skill list is
  the eighteen SRD skills; the tool list is the 25 rows of the tools tables
  (`gaming-set` and `musical-instrument` stand for the whole family).
- **Magic Initiate** takes a list (`cleric`, `druid` or `wizard`), an ability
  (Intelligence, Wisdom or Charisma), two different cantrips and one level 1
  spell on that list. Each later selection needs a list not yet used. The
  lists are `testdata/magic_initiate_lists.json`, taken from the pinned spell
  records; a test compares them with those records and the printed Wizard list.

The terminal's `/choose` takes the entry as typed, and the sheet prints the
entry shapes of an open grant. On a class record the web has a form for both
choices. For the fixture it shows only the shapes.

## Effects

A saved feat is replayed on every projection and changes the sheet only through
the shared systems; its effect is never saved on its own, so a reload or retry
can't stack it.

| Feat | Effect |
| --- | --- |
| Ability Score Improvement, Grappler, Epic Boons | The ability score increases above. |
| Alert | Initiative Proficiency: the Proficiency Bonus is added to Initiative, so every Initiative roll at encounter start includes it. |
| Skilled | The three proficiencies are added to the sheet's skills (and to Passive Perception for Perception). Tools are listed with the feat. |
| Magic Initiate | The list, ability and always-prepared spells are recorded and shown with the feat. A fixture with the cast entitlement casts them; see [Magic Initiate casting](#magic-initiate-casting-386). |
| Archery | +2 to attack rolls with Ranged weapons, in the shared weapon attack's modifier. Melee weapons get nothing. |
| Defense | +1 Armor Class while armor is worn; a Shield alone or no armor gets nothing. |
| Two-Weapon Fighting | The Light property's extra attack adds the ability modifier to its damage. Without the feat it adds only a negative one. |
| Savage Attacker | Once per turn, on a weapon hit on the player's own turn, the weapon's damage dice are rolled twice and the player chooses either roll. See [Savage Attacker and Great Weapon Fighting](savage-attacker.md). |
| Great Weapon Fighting | On a Melee weapon with the Two-Handed property, each 1 or 2 on a damage die counts as a 3. See the same page. |
| Grappler | See [Grappler](#grappler-390). |
| Boon of Combat Prowess | Peerless Aim turns a miss into a hit; see [Epic Boons](#epic-boons-395-396-397-398-399-400). |
| Boon of Dimensional Travel | Blink Steps teleport right after an Attack or Magic action. |
| Boon of Irresistible Offense | Overcome Defenses and Overwhelming Strike. |
| Boon of the Night Spirit | Merge with Shadows and Shadowy Form. |
| Boon of Spell Recall | Free Casting: each cast with a level 1 to 4 slot rolls a d4; see [Epic Boons](#epic-boons-395-396-397-398-399-400). |
| Boon of Fate | Improve Fate adds or subtracts 2d4; see [Epic Boons](#epic-boons-395-396-397-398-399-400). |
| Boon of Truesight | Truesight out to 60 feet, listed as a sheet sense. The encounter reads it with a trusted scene light ruling, as it reads True Seeing: a foe in Darkness 60 feet away is seen, one 61 feet away is not. |

The fixture can now start an encounter and attack with a weapon, so these
effects play in the ordinary encounter.

## Alert's Initiative Swap (#385)

When a character with Alert starts an encounter, rolls Initiative and has a
living ally in it, the encounter opens a window before the first turn
(`alert_swap`). Edda's allies are friendly NPCs and the player's summons, which
are always willing. No turn starts while the window is open, even a foe's that
rolled higher, and every other action is unavailable. The player answers with
`combat-alert-swap`: the entry is an ally's ID to swap Initiative totals and
places with it, or `keep`. Neither the player nor that ally may be
Incapacitated, and a fallen ally, a foe or an unknown ID is refused. The
answer costs nothing; the first turn then starts in the new order. Without an
ally, or without Alert, no window opens.

The web shows the window in place of the combat menu, with one preview button
per ally and one to keep the order. The terminal lists the same answers;
`/answer NUMBER` takes one.

## Grappler (#390)

The encounter marks a player with Grappler at the start.

- **Punch and Grab**: the Unarmed Strike entry `damage+grab` (or
  `martial-arts+grab`, `damage+dex+grab`) is an attack of the Attack action on
  the player's own turn. If it hits and the target is still up, the target also
  makes the Grapple saving throw, and a failure grapples it with a free hand.
  It works once per turn, and never with the Bonus Action, a Flurry, Stunning
  Strike, Quivering Palm or Brutal Strike. The Grapple's facts (sizes, saves, a
  free hand) are checked in the preview.
- **Attack Advantage**: attack rolls against a creature the player grapples
  have Advantage. Another creature's grapple gives none.
- **Fast Wrestler**: dragging a grappled creature the player's size or smaller
  costs no extra movement; a larger one still costs 1 extra foot per foot.

The web lists Punch and Grab with the other Unarmed Strike choices.

## Not yet played

These benefits are recorded on the sheet and nothing more:

- Magic Initiate's casting, when the fixture has no cast entitlement.

## Magic Initiate casting (#386)

A feat fixture that also stores `casting.spell_cohort` with the profile
`magic-initiate-cast-isolated-v1`, `isolated_entitlement: true`, no `spells` and
its owned `slots` casts its saved Magic Initiate spells through the
[spell cohort](spell-cohort.md), as the class fixtures do. Without that
entitlement the feats are only recorded. The entitlement names no spell; the
spells are the ones each saved selection chose, always prepared. A spell the
cohort can't cast yet is listed but not playable.

- **Ability.** Each selection casts with its own ability: the save DC and spell
  attack bonus use that ability's modifier. A spell two selections chose uses
  the higher modifier, and a free cast names its selection. An effect that
  outlives the cast (a later turn's area save) reads the first selection's
  ability.
- **Cantrips.** The two cantrips are cast at will, with no slot.
- **Level 1 spell.** `spell:initiate-<list>` (slot level 1) casts it once without
  a slot. Each selection has its own use, saved on the selection and shown as
  the sheet resource `magic-initiate-<list>`. The same spell casts as an
  ordinary casting with any owned slot of level 1 or more, which never spends
  the free use. A spell that needs a choice of its own (Command, Alarm) can't
  carry the free-cast choice and is cast with a slot.
- **Owned slots.** `slots` holds the remaining slots, at most what the fixture's
  class table gives (full casters; Paladin and Ranger half; none for any other
  class). A Warlock's Pact Magic is not owned here.
- **Long Rest.** The fixture rests through the shared Short and Long Rest
  (`FeatureShortRest`, `FeatureLongRest`) and saves its last Long Rest. A
  completed Long Rest recovers every selection's free use and the owned slots
  and ends concentration; a Short Rest, or a Long Rest stopped early
  (`stopped-after-N`), recovers nothing. The rest emits the one recharge event
  that features read (`recoverOnRest`).
- **New level.** `replace/magic-initiate/list=wizard+drop=ID+add=ID` replaces
  one chosen cantrip with another cantrip, or the level 1 spell with another
  level 1 spell, on the same list. A selection may change one spell at each
  character level above the level of its grant and of its last change
  (`replaced_at`). The free use and the ability stay. The sheet shows the shape
  while a change is open. The terminal's `/choose` takes it. On a class record
  the web has a form for it.


## Epic Boons (#395, #396, #397, #398, #399, #400)

Each Epic Boon takes its +1 ability increase as above and, in the isolated
fixture at level 19, adds one effect to the shared systems. Every effect is
replayed from the saved feat on each projection; nothing is stored on the side
except the encounter state named below.

- **Boon of Combat Prowess: Peerless Aim (#395).** `+peerless` on a weapon
  attack entry turns the attack roll into a hit if it misses (a natural 1 is a
  miss too). The option is spent only by a miss: an attack that hits uses
  nothing. The hit is an ordinary hit (the weapon's dice roll once, and only a
  state that forces a Critical Hit doubles them). The use is saved on the
  encounter (`peerless_spent`) and returns when the player's own turn starts, so
  a foe's turn or a round boundary without it gives nothing back. A second
  `+peerless` before then is unavailable. The Unarmed Strike and spell attack
  rolls don't offer it.
- **Boon of Dimensional Travel: Blink Steps (#396).** `combat-blink-steps` costs
  nothing and is available only right after the player's Attack action (a
  weapon, Unarmed or Wild Shape attack) or Magic action (a spell cast with the
  action); a move, a Bonus Action, another action or the end of the turn closes
  the window, so the teleport never stands in for walking away. The destination
  is the trusted `srd521_teleport` ruling Misty Step reads (not hidden, at most
  30 feet, seen, unoccupied, with its distance from the foe). A missing, farther,
  unseen or occupied destination gets the same refusal. No Opportunity Attack
  is provoked, and the ruling is spent with the teleport.
- **Boon of Fate: Improve Fate (#397).** Any ability +1. One use, shown on
  the sheet as `improve-fate`, saved as `fate_spent` on the fixture. It comes
  back when the character rolls Initiative (the encounter start) or finishes a
  Short or Long Rest; a refused or unfinished rest gives nothing back. It is
  not a Reaction and needs at least 1 Hit Point. Edda offers it on these D20
  Tests, besides the player's own [missed attacks and failed checks](failed-roll-window.md):
  - A foe's attack roll that hits the player, from a creature within 60 feet,
    when the d20 is not a 20. The foe's action stops before any Reaction window
    and before damage (`reaction.pending.improve_fate`). `combat-improve-fate`
    with the entry `penalty` rolls 2d4 and subtracts it from the total; below
    the player's Armor Class the hit becomes a miss with no damage, and a Prone
    condition it gave is taken back. `combat-decline-reaction` keeps the use.
    Either way the hit then goes on, and Deflect Attacks, Uncanny Dodge,
    Cutting Words or Shield may still be offered on it. At 61 feet, after a
    miss, or with the use spent, no window opens.
  - The player's failed saving throw: `boon-of-fate` in the
    [failed save window](failed-save-window.md) adds 2d4, which may turn the failure into a success.

  The dice, the spent use and the history commit together; a retry returns the
  saved receipt. Other D20 Tests (the player's own attack rolls and checks, an
  ally's rolls, a foe's saving throws) resolve without it, and the bonus
  direction on a foe's hit and the penalty on the player's own save are not
  offered, since neither can help the player.
- **Boon of Irresistible Offense (#398).** Strength or Dexterity +1. The
  character's own Bludgeoning, Piercing and Slashing damage to creatures ignores
  Resistance, whatever source grants it, while Resistance to any other type
  stays; Immunity is not modelled as Resistance and is never touched. It reads
  the sheet for every damage event of the character's own confirmation, so
  an ally's blow in the same turn does not use it. `+overwhelming` on a weapon
  attack entry adds damage equal to the increased ability's score, not its
  modifier, of the attack's damage type when the d20 is a 20 (a modified 20
  doesn't count); it is a separate damage part, resisted or ignored as the
  attack is, and a Critical Hit doesn't double it. Unarmed Strikes and spell
  attack rolls don't offer it.
- **Boon of Spell Recall: Free Casting (#399).** Intelligence, Wisdom or
  Charisma +1, and the class's Spellcasting feature (the Sorcerer's, the
  Wizard's and the other Spellcasting classes'; Magic Initiate and Pact Magic
  don't supply it). In a fixture that also holds the [Magic Initiate cast
  entitlement](#magic-initiate-casting-386), each cast that expends a spell
  slot of level 1 to 4 rolls a d4 when it is confirmed, right after the slot is
  spent and before any die of the spell. If the d4 shows the slot's level, the
  slot is given back and the receipt says so; otherwise it stays spent. The
  preview rolls nothing and says what confirming does. A cantrip, a Ritual, the
  free casting of a Magic Initiate spell and a slot of level 5 or higher roll
  nothing. The die, the slot level and whether the slot was kept are saved in
  the cast receipt (`spell_recall`), so a retry, reload or reconnect shows the
  same die and never rolls again, and the slot, die and receipt commit or roll
  back together. It applies to every cohort cast the fixture makes, Shield and
  Hellish Rebuke included.
- **Boon of the Night Spirit (#400).** Both effects read a trusted ruling of the
  light at the character's own space (`srd521_scene_light`, raised by a Light the
  character carries). A space the ruling doesn't name has unknown light and gets
  neither effect, and the refusal never says which light is there.
  `combat-night-spirit` (Merge with Shadows, a Bonus Action) gives the Invisible
  condition in Dim Light or Darkness. It ends immediately after the character
  takes any later action, Bonus Action or Reaction; the activation's own Bonus
  Action doesn't end it, and moving or ending the turn does not. Shadowy Form
  gives Resistance to every damage type except Psychic and Radiant while the
  ruled light is Dim or Dark, in the one place damage reaches the player.

## Clients

Both clients list the Boons' actions (`combat-night-spirit`,
`combat-blink-steps`) with the [class features' actions](class-actions.md). The
web action menu offers the weapon attack's `+peerless` and `+overwhelming`
options when the sheet has the feat; the terminal takes them as options of
`/weapon-attack`. The web sheet has a Feats section listing each grant with its saved feat and
choice, `open`, or the reason it is unavailable, and the action menu groups the
open options under "Feats (each grant taken once)". The terminal sheet shows the
same list and the entry shapes of linked choices; `/choices`, `/choose <entry>`,
`/confirm-choice` and `/cancel-choice` select one.

## Tests

Rules tests compare the seventeen feats with the four catalogues and cover
grant order, categories, prerequisites, repeats, every increase cap
(18 to 20, 19/19 to 20/20, a boon 29 to 30; 20 to 21 and 30 to 31 refused) and
the Constitution Hit Point change. They also cover each linked choice and its
refusals (too few, too many, unknown, already held, repeated list, wrong-level
or wrong-list spell, forged saves), the embedded lists against the spell
records, Alert at two Proficiency Bonuses, Defense with every armor category and
a Shield, replay without stacking, Archery on Ranged and melee weapons, and
Two-Weapon Fighting with a positive and a negative modifier. Isolated PostgreSQL tests cover rollback at
every write, replay, conflicting and stale requests, two racing confirmations
and reload; the same fixtures take composed Skilled and Magic Initiate entries
(preview writes nothing, rollback at every write, replay, conflict, a refused
repeat, and the terminal's preview), start an encounter with Alert's Initiative
and attack with Archery. Boon of Spell Recall has rules tests for every slot
level and die face, the cases that roll nothing and the Spellcasting
prerequisite, and PostgreSQL tests for the saved die, replay, rollback at every
write and two racing confirmations. Browser tests at desktop and phone width cover the menu, preview,
a lost confirmation and reload; terminal tests cover the sheet and commands.
