# Bard casting and College of Lore spells (#502, #503, #505, #506, #513, #523, #524, #528 and #1645)

Part of #2161, and of #2154 for Vicious Mockery (#1645). These run on the
isolated [class feature fixtures](class-features.md): an entitled Bard of any
level from 1 to 20, built as in [class resources](class-resources.md). The [advancement transaction](character-advancement.md)
handles isolated first-class admission, level choices and later-class entry.
Production Bard qualification remains open under #501. Source facts are adapted from SRD 5.2.1 PDF
pp. 31-33, 35, 97-106, 154, 156 and 171.

## Spellcasting (#502, #503)

A Bard of the class feature fixture casts through the same [spell
cohort](spell-cohort.md) preview and confirmation path as the Cleric and the
Druid (see [Cleric features](cleric-features.md#spellcasting-556-503)). The
entitlement is `stats.srd521.casting.spell_cohort` with profile
`bard-cast-isolated-v1`, `isolated_entitlement` and the prepared `spells`,
beside `verbal`, `somatic` and `focus` (the Musical Instrument). It holds no
slots and no public API writes it.

| Rule | Bard |
|---|---|
| Ability | Charisma. Spell attack bonus is Proficiency Bonus plus Charisma; save DC is 8 plus both. |
| Slots | The full caster table in the class feature ledger. |
| List | The printed Bard list: 129 entries, `testdata/bard_spell_list.json`, read from SRD pp. 33-35. Identity is the exact spell ID. Membership is selection data and grants no casting; a listed spell with no cohort effect can't be prepared. The pinned spell records name the Bard in Phantasmal Force's header, but the printed list does not, so it is not a member. A test checks level, school, Ritual and Concentration against every pinned record that has one. |
| Prepared | Distinct cohort spells: 2, 3 or 4 cantrips (levels 1, 4, 10) from the Bard list, and `BardPreparedCount(level)` leveled spells (4 at level 1, 9 at level 5, 22 at level 20), each of a level the Bard has slots for. |
| Focus | The Musical Instrument replaces only a Material component that has no price and isn't consumed. The fixture wears no armor. |
| Rituals | Any prepared spell with the Ritual tag casts as a Ritual: no slot, 10 minutes longer, no upcast. |
| No free casts | Spell Mastery and Signature Spells are the Wizard's, Natural Recovery the Druid's, Divine Intervention the Cleric's. |

Of the 129 listed spells, 38 can be cast here: the cohort spells already on the
list, plus Healing Word, Vicious Mockery, Power Word Heal and Power Word Kill
below. The rest can be listed but not prepared.

## Choosing and changing spells (#513)

The `bard-choice` action changes the saved prepared spells through the same
preview, confirmation and receipt as [creation choices](creation-choices.md).
The entry is composed by the player:

| Entry | Effect |
|---|---|
| `learn-bard-cantrip/<spell>` | know a Bard cantrip while fewer than the table's count are held |
| `learn-bard-spell/<spell>` | prepare a spell of a level the Bard has slots for while fewer than the table's count are held |
| `swap-bard-cantrip/<old>/<new>` | replace one cantrip, once for each Bard level (`bard_cantrip_replaced_at`) |
| `swap-bard-spell/<old>/<new>` | replace one prepared spell, once for each Bard level (`bard_spell_replaced_at`) |
| `learn-discovery/<spell>`, `swap-discovery/<old>/<new>` | Magical Discoveries, below |

There is no whole-list rewrite after a rest. The Bard verbs differ from the
Cleric's so that the entry names its class. A spell that another feature always
prepares is never learned, replaced or counted.

## Magical Secrets (#523)

From Bard level 10, a leveled spell on the Cleric, Druid or Wizard list is a
Bard spell. It can fill a prepared slot the table opened at level 10 or later,
or replace any prepared spell. Edda reads "new prepared spells" as the slots
above the level 9 count of 14. Cantrips stay on the Bard list. A saved build may
hold at most as many such spells as the increases since level 10 plus one
replacement for each Bard level from 10 (`bardSecretsCap`); before level 10 none
is valid. The receipt names Magical Secrets as a source. Levels 12, 14 and 16
add nothing: the Prepared Spells column does not rise there.

## College of Lore: Magical Discoveries (#524)

A College of Lore Bard of level 6 has two spells from the Cleric, Druid or
Wizard list, a cantrip or a spell of a level it has slots for, always prepared.
They are saved in `features.discoveries`, outside both counts, and are Bard
spells. `learn-discovery` chooses them while fewer than two are held, and
`swap-discovery` replaces one once for each Bard level
(`bard_discovery_replaced_at`). A Bard-list-only spell is refused.

## Words of Creation (#528)

At Bard level 20, Power Word Heal and Power Word Kill are always prepared,
outside the 22. The sheet lists them with Words of Creation. **The second
target is not played.** The feature allows a second creature within 10 feet of
the first, and Edda holds no ruling for the distance between two creatures. Each
spell takes one target.

## Spells

All four are Bard-list spells with a Verbal component only.

- **Healing Word.** A Bonus Action: a visible creature within 60 feet regains
  2d4 plus Charisma, and 1d4 more for each slot level above 1. In an encounter
  only the Bard is offered, as for Mass Healing Word.
- **Power Word Heal (#505).** A visible character regains every Hit Point and
  loses the Charmed, Frightened, Paralyzed, Poisoned and Stunned conditions from
  every source, through the shared condition-ending adapter. Other conditions
  stay. A dying character is a valid target. It offers the Bard and its own
  characters only, as the adapter serves characters. The option
  `power-word-heal:stand` also has a Prone target spend its own Reaction to
  stand up; it never stands on its own. It needs an active encounter, where the
  only Reaction tracked is the player character's, so it is offered for the
  Bard itself, Prone and with its Reaction available, and costs that Reaction.
  A target still Incapacitated after the spell takes no Reaction: it stays
  Prone and keeps the Reaction.
- **Power Word Kill (#506).** A visible creature with 100 Hit Points or fewer
  dies, whatever its Resistances or Immunities, recorded as an instant death. One
  with more takes 12d12 Psychic damage after its Resistances. There is no
  saving throw, and no receipt or preview states the creature's Hit Points.
  Creatures only.
- **Vicious Mockery (#1645).** A visible creature within 60 feet makes a Wisdom
  saving throw or takes 1d6 Psychic damage (one more die at total levels 5, 11
  and 17) and has Disadvantage on the next attack roll it makes before the end of
  its next turn. In an encounter the Disadvantage is consumed by its first attack
  roll or ends with its turn (`Encounter.Mocked`). Without an encounter no turn
  order exists, so the receipt states the Disadvantage but nothing carries it. A
  creature the Bard can only hear is not offered: Edda records no hearing.

## Related features

[Countercharm](countercharm.md) uses a Reaction after a recorded failed
save against an effect that applies Charmed or Frightened. It spends no
Bardic Inspiration. [Bard skill choices](bard-skills.md) cover Expertise
and the College of Lore proficiencies. The [feat fixture](feat-selection.md)
handles the four Ability Score Improvement choices and the level 19 Epic Boon.

## Not covered

- Dissonant Whispers and other listed spells without a cohort effect.
- Production Bard and College of Lore eligibility (#501).

## Verification

- `internal/rules/srd521/bard_casting_test.go`: the printed list against the
  pinned records, Charisma casting, the focus, entitlement negatives, Magical
  Secrets and its cap, Magical Discoveries, the choices, Words of Creation and
  the dice.
- `internal/handlers/bard_casting_integration_test.go` (PostgreSQL): casting
  through the cohort path, inert previews, saved choices under rollback, racing
  and replay and stale previews, Healing Word, Power Word Heal and Kill, and
  Vicious Mockery in and out of an encounter.
- `internal/combat/turn_actions_test.go`: the Vicious Mockery lifecycle.
