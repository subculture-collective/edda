# Creating a level 1 character

A player can make a level 1 character of any of the nine
[species](species.md) and twelve classes of the SRD 5.2.1 in the web guided
setup, in the terminal app or through the API. Each one ends up on
the record that levels 1 to 20 are built on: `srd521.monk` for the Monk and
`srd521.features` (with `srd521.casting` for spellcasters) for the others.
Rules and page references are from the SRD 5.2.1 PDF, pp. 19–23, 28–82 and
83–86; attribution is in [SRD 5.2.1 conformance](srd-5.2.1-conformance.md).

## Steps

1. The player picks a species, a class, a background, an alignment, what the
   species chooses (such as a lineage, a size or a skill) and what the class
   chooses at level 1 (such as skills, spells, a Divine Order or mastered
   weapons).
2. World creation saves the character with those choices and no equipment. The
   class features and spells don't work yet.
3. The player confirms one starting equipment package on the character sheet.
   That adds the items and coins and turns on the class features and spells, in
   one transaction. It can't be changed afterwards.
4. An Acolyte or a Sage then chooses the spells of the background's Magic
   Initiate feat on the character sheet. The choice stays open until it is made,
   and the character can play without it.

Until step 3 is done, the web shows a banner on the play page and a note on the
sheet that both point to the choice. The terminal app says so when the campaign
opens; `/choices` lists the packages.

## Options

`GET /api/v1/campaigns/start/creation-options` (signed in) returns everything a
client needs to draw the form:

- `species`: `id`, `name`, a `summary`, `picks` and, for a Dwarf,
  `hit_points` (what the species adds to the Hit Point maximum at level 1).
  `spells` lists the cantrips a species or one of its lineages always knows, by
  lineage; the key `""` applies to every lineage. A class pick may not repeat
  them.
- `classes`: `id`, `name`, `hit_die`, the suggested `background`, the
  recommended Standard Array in `abilities`, a `summary` and `picks`.
- `backgrounds`: Acolyte, Criminal, Sage and Soldier, each with its `skills`,
  `tool` and three `abilities`.
- `alignments`, `human_skills` and `notes` (what to tell the player).

A pick names the request field it fills (`field`), how many options to take
(`count`) and whether the field is a list (`list`). `within` limits the options
to those already taken in another field; for example, a Wizard prepares spells
from its spellbook. `extra` adds to the count when a certain option is taken:
a Thaumaturge or Magician knows one more cantrip. An option can have a `summary`
that says what it gives; the lineages do.

The terminal app reads the same list from `srd521.CreationOptions()`.

## Request

`POST /api/v1/campaigns/start/world` takes the choices in
`character_profile.rules_choices`:

```json
{
  "rules_version": "srd-5.2.1",
  "character_profile": {
    "name": "Ada",
    "concept": "Tiefling Rogue",
    "background": "Criminal",
    "rules_choices": {
      "origin": "Tiefling",
      "class": "Rogue",
      "background": "Criminal",
      "choices": {
        "alignment": "Neutral Good",
        "species": "tiefling",
        "lineage": "infernal",
        "spell_ability": "charisma",
        "size": "medium",
        "class_skills": ["acrobatics", "athletics", "deception", "perception"],
        "expertise": ["stealth", "sleight-of-hand"],
        "masteries": ["Dagger", "Shortsword"],
        "language": "Draconic"
      }
    }
  }
}
```

`lineage`, `spell_ability` and `species_skill` are for the species that have
those picks; a request that names no `species` makes a Human. The other fields
of `choices` are `style`, `order`, `instruments`, `tool`,
`invocation`, `cantrips`, `book` and `prepared`. A class refuses a field that it
has no pick for. The server checks every choice before it generates or saves
anything, so an invalid selection creates nothing.

Without `choices`, "Human Fighter" with "Soldier" and "Human Cleric" with
"Acolyte" still make the two [fixed characters](character-projection.md#fixed-characters),
and the older `warlock` object still makes a
[Human Soldier Warlock](warlock-native-creation.md). `choices` can't be combined
with `equipment` or `warlock`.

## What the character gets

- The class's recommended Standard Array, with +1 to each of the background's
  three abilities.
- The [traits of the species](species.md).
- The background's two skills and the class skills. A Human also has one skill
  from its species and three from the Skilled feat; the server picks those four
  from the skills the character doesn't have yet. An Elf picks one skill of its
  own.
- Common, Dwarvish and Elvish. A Rogue also has Thieves' Cant and picks one more.
- The class's level 1 features, spells and spell slots.

- The background's Origin feat: Alert for a Criminal, Savage Attacker for a
  Soldier. An Acolyte gets Magic Initiate from the Cleric list and a Sage from
  the Wizard list, and picks its ability and spells on the sheet. See
  [feats on a class record](feat-selection.md#feats-on-a-class-record).

Not granted: the background's own tool and equipment. The form tells the player
this.

Some choices are left out because Edda can't play them for these characters:

- Pact of the Tome, which needs five more choices of its own. A Warlock can
  choose it later, as [its levels](character-advancement.md#warlock-levels-2-through-20-15591577)
  describe.
- Spells the character couldn't cast. The list holds the class's cantrips and
  level 1 spells that the [spell cohort](spell-cohort.md) casts for a level 1
  character of that class, plus Bless for the Cleric and the Paladin.
- Speak with Animals for the Druid and Hunter's Mark for the Ranger, because
  they are always prepared.

## What is saved

World creation saves two objects in the character's `stats`:

- `srd521`: abilities, skills, saves and Hit Points, with the species in
  `species` and the class choices in `creation_choices`.
- `srd521_creation`: `origin`, `background`, `pending_class`, `ability_scores`
  (`method`, `base`, `increases` and `source`) and, for a Monk, `tool`.

Confirming the package replaces `creation_choices` with the class record, saves
the confirmed choices as `srd521_<class>_admission`, and adds the items
(unequipped) and one coin record. It also saves Alert or Savage Attacker in the
record's `feats`, with the grant `background`.

## Tests

- `go test ./internal/rules/srd521 -run TestCreation` checks the options and
  what each class saves.
- `go test -tags integration ./internal/handlers -run TestIntegrationCreation`
  makes all twelve classes through the endpoint, confirms a package for each and
  checks that unlawful choices create nothing.
- `frontend/tests/fixtures/creation-options.json` is the catalogue that the
  browser tests use. After changing the options, refresh it with
  `EDDA_UPDATE_CREATION_FIXTURE=1 go test ./internal/rules/srd521 -run TestCreationOptionsBrowserFixture`.
