# Druid casting and Elemental Fury (#637, #660, #656, #657, #658, #659, #671, #673, #652, #661)

Part of #2157. These run on the isolated [class feature fixtures](class-features.md):
an entitled Druid of any level from 1 to 20, built as in [class
resources](class-resources.md). Characters [made in play](class-creation.md) use the same rules;
multiclassing isn't open to them.
Source facts are adapted from SRD 5.2.1 PDF pp. 41–46 and 97–106.

## Spellcasting (#637)

A Druid of the class feature fixture casts through the same [spell
cohort](spell-cohort.md) preview and confirmation path as the Cleric, Sorcerer,
Wizard and [Paladin](paladin-features.md#spellcasting-855). The entitlement is
`stats.srd521.casting.spell_cohort` with profile `druid-cast-isolated-v1`,
`isolated_entitlement` and the prepared `spells`, beside `verbal`, `somatic` and
`focus` (the Druidic Focus). It holds no slots and no public API writes it.

| Rule | Druid |
|---|---|
| Ability | Wisdom. Spell attack bonus is Proficiency Bonus plus Wisdom; save DC is 8 plus both. Wisdom 16 at level 5 gives attack +6 and DC 14, never Intelligence or Charisma. |
| Slots | The full caster table in the class feature ledger, with the slots Wild Resurgence and Nature Magician create. |
| Prepared | Distinct cohort spells on the printed Druid list (124 entries, `testdata/druid_spell_list.json`, built from the spell records): at most 2, 3 or 4 cantrips (levels 1, 4, 10) and `DruidPreparedCount(level)` leveled spells (4 at level 1, 9 at level 5, 22 at level 20), each of a level the Druid has slots for. |
| Circle spells | A Circle of the Land Druid's land spells for its level are always prepared, outside both counts, and are Druid spells (the printed list need not name them). A listed spell that is also a land spell is not counted twice. |
| Focus | The Druidic Focus replaces only a Material component that has no price and isn't consumed. |
| Rituals | A prepared spell with the Ritual tag casts as a Ritual: no slot, 10 minutes longer, no upcast. |
| No free casts | Spell Mastery and Signature Spells are the Wizard's. Natural Recovery (below) is the Druid's one. |

Speak with Animals (Druidic) is not a cohort spell yet. The Primal Order's
extra cantrip is below (#642). Choosing and replacing spells is below.

## Primal Order (#642)

`features.primal_order` is `magician` or `warden`, saved on the isolated Druid
fixture only. A Magician prepares one more cantrip than the table gives, at any
Druid level, and adds its Wisdom modifier, at least +1, to Intelligence
(Arcana) and Intelligence (Nature) checks, and to no others. The extra cantrip
is learned and replaced through `druid-choice` like the table's. A Warden can
wear Medium armor ([armor and
Shields](action-previews.md#armor-and-shields)); its weapon training is recorded
and not played. Another value, or the field on another class, is refused. Nothing here
offers the choice at creation; no player can reach it.

## Cantrips and prepared spells (#638)

The `druid-choice` action changes the saved prepared spells through the same
preview, confirmation and receipt as the Cleric's and Bard's
[choices](cleric-features.md). The entry is one of:

| Entry | Effect |
|---|---|
| `learn-druid-cantrip/<spell>` | Prepare a Druid cantrip while fewer than the table's count are held (2, 3 from level 4, 4 from level 10). |
| `learn-druid-spell/<spell>` | Prepare a Druid spell of level 1 or more while fewer than the table's count are held (4 at level 1 to 22 at level 20), of a level the Druid has slots for. |
| `swap-druid-cantrip/<old>/<new>` | Replace one cantrip with another Druid cantrip, once for each Druid level (`druid_cantrip_replaced_at`). |
| `prepare-druid-spells/<a>,<b>,…` | Replace any of the prepared leveled spells after a completed Long Rest, once for each rest (`druid_prepared_rest`); the cantrips are kept. |

The new spell must be a cohort spell on the printed Druid list and not already
prepared. A Circle of the Land spell is always prepared: it is never learned,
replaced or counted, and it stays when the list is replaced. The choice is
saved once with the preview inert, and a stale preview is refused. Nothing
recommends a spell or applies a recommendation on its own.

## Beast Spells (#660)

In a Wild Shape form a Druid below level 18 casts nothing, as before. From level
18 it may cast any entitled spell except one whose Material component has a
cost or is consumed (Greater Restoration, Stoneskin, Revivify, Chromatic Orb…).
Nothing else changes: the slot, the dice, the Verbal and Somatic components and
the Druidic Focus rules are the ordinary ones, and a refused cast spends
nothing. The gate is `BeastSpellsReason`.

## Elemental Fury (#656, #657, #658, #659)

`features.elemental_fury` holds `potent-spellcasting` or `primal-strike`, only
for a Druid of level 7 or more. Each option is a capability row; the other
option has none, and level 15 improves only the chosen one.

- **Potent Spellcasting** adds the Wisdom modifier once to the damage of a
  Druid cantrip's spell attack (Poison Spray, Produce Flame, and a Circle
  Fire Bolt, Ray of Frost or Shocking Grasp) and of a Circle Acid Splash that
  deals damage. A Critical Hit doesn't double it, a miss or a save that stops
  the damage gets none, a negative modifier lowers the damage to at least 0,
  and leveled spells, healing and other classes' cantrips get nothing. Circle
  cantrips count as Druid cantrips. From level 15 a Druid cantrip with a range
  of 10 feet or more gains 300 feet (Touch and Self ranges don't).
- **Primal Strike** adds 1d8 (2d8 from level 15, never 3d8) Cold, Fire,
  Lightning or Thunder damage, chosen on the hit, once on each of the Druid's
  turns. It rides a weapon attack roll (`weapon+primal-fire`) or a Wild Shape
  Beast form's attack (`form-attack:bite+primal-fire`). Misses, saves, an Unarmed
  Strike and another creature's turn don't trigger it. It is a separate
  damage part, doubled on a Critical Hit.

## Circle of the Land (#671, #673)

- **Natural Recovery's free cast** (level 6): `<spell>:natural` casts one
  prepared Circle spell of level 1 or higher with no slot, at its own level,
  once until a Long Rest (`natural_recovery_spent`, resource
  `natural-recovery-cast`). A cantrip, a spell the Druid prepared itself and an
  upcast are refused. A Short Rest does not restore it.
- **Natural Recovery's slot recovery** (level 6, #672): a completed Short Rest
  whose entry ends in `+natural-recovery=1,1,2` (the slot levels to recover, in
  ascending order) gives those expended slots back. Their combined level is at
  most half the Druid level, rounded up, none is level 6 or higher, and each must
  be expended: the rest creates no slot. It is once until a Long Rest
  (`natural_recovery_slots_spent`, resource `natural-recovery-slots`), apart from
  the free cast above. An entry with a level of 6 or more, an unordered list or
  a Long Rest takes no choice, and a rest that does not finish recovers nothing.
  The preview names the levels and writes nothing; the receipt lists each level's
  slots before and after. The web's Short Rest form offers
  it, and the terminal takes `/rest short natural-recovery=1,2`.
- **Nature's Ward** (level 10): immune to the Poisoned condition (a new
  Poisoned instance is refused through the shared condition adapter in an
  encounter; one already held stays) and Resistance to the current land's
  damage: Fire arid, Cold polar, Lightning temperate, Poison tropical. With no
  land chosen there is the immunity and no Resistance.

## Land's Aid (#670)

A Circle of the Land Druid of level 3 or more (`lands-aid`) may use
`combat-lands-aid` as a Magic action, spending one Wild Shape use. The preview
offers every living creature other than the Druid that the encounter rules within
60 feet, friend or foe, each with its own reason when it is out of reach. The
request's `target_ids` are the creatures it chooses to damage: each makes a
Constitution saving throw against the Druid's spell save DC (8 + Wisdom modifier
+ Proficiency Bonus), taking the one 2d6 Necrotic roll on a failure and half,
rounded down, on a success. The entry `heal:<creature>` names the one creature
that regains 2d6 Hit Points (rolled separately): the Druid itself, or an offered
creature, which may or may not be one of those damaged. The dice are 3d6 from
level 10 and 4d6 from level 14, for both. Damage, healing, the Wild Shape use and
the encounter records save in one transaction, and the receipt lists no
creature's Hit Points. Edda keeps no map, so the point and the 10-foot-radius
Sphere are the creatures the encounter rules within 60 feet; nothing is
filtered for friends. It is not the Aid spell. The [class actions](class-actions.md)
list it; the preview offers the creatures to harm and, as other forms of the
action, whom to heal.

## Feat offers (#652, #661)

The [feat selection](feat-selection.md) fixture already offers a Druid its
Ability Score Improvement grants at levels 4, 8, 12 and 16 and an Epic Boon or
other qualified feat at 19. A test now pins those grants for the Druid.

## Wild Companion (#650)

A Druid of level 2 or more with the cast entitlement casts Find Familiar
without its Material component, and pays with one spell slot or one Wild Shape
use. The sheet lists it as *Find Familiar (Wild Companion)*. It is a Magic
action. The familiar is Fey and disappears when the Druid completes a Long
Rest. Its follow-ups are the [Find Familiar](summons.md#find-familiar-17111716)
ones and spend nothing.

## Nature's Sanctuary (#674, #675)

A Circle of the Land Druid of level 14 with a chosen land raises a 15-foot
Cube in an encounter as a Magic action, spending one Wild Shape use. The point
is within 120 feet, on the ground. The Cube lasts 1 minute and ends early when
the Druid is Incapacitated or at 0 Hit Points. The Druid and its allies in the
Cube have Half Cover, and the allies have the Druid's Nature's Ward
Resistance. As a Bonus Action the Druid moves the Cube up to 60 feet.

The GM says who stands in the Cube. The ruling is saved on the Druid as
`stats.srd521_sanctuary`, and the model cannot write it:

```json
{"profile": "natures-sanctuary-v1", "location_id": "…", "point_id": "…",
 "point_distance_feet": 30, "move_feet": 0, "on_ground": true,
 "occupants": ["…"]}
```

To move the Cube the GM rules a new `point_id` with `move_feet` from the old
point. The ruling alone does not move it: the Druid spends the Bonus Action.
In Edda foes attack only the player, so an ally gets the Cover and Resistance
against area effects and saving throws. Both clients list both
[actions](class-actions.md).

## Not covered

- Druidic (#640): not done here.
- Nature's Ward's Poisoned immunity applies to condition instances applied
  during an encounter; the other condition paths keep their own rules.

### Druidic inscriptions

An isolated Druid knows Druidic and always prepares **Speak with Animals**.
That spell does not use one of the Druid's ordinary prepared choices. It can
use a spell slot or the usual Ritual timing. The spell’s effect is distinct
from reading Druidic.

In a known current scene outside an encounter, a character who knows Druidic
can leave a short, hidden message. Other knowers in the same scene can see and
read it without a check. A character who does not know Druidic can confirm an
Intelligence (Investigation) search (DC 15); success shows only the presence of
writing. Edda does not guess whether magic can decipher it. In the terminal
use `/druidic`, `/druidic write MESSAGE`, or `/druidic search`; the latter two
require `/confirm-druidic` and can be canceled with `/cancel-druidic`.

The author, location, and reader are bound by the server. Generic history and
other actors' receipts contain neither the message nor who found it.

### Archdruid body age

The isolated level 20 Druid can record one GM-confirmed baseline: current
actual age, current bodily age, and the campaign’s fixed days per year. The
server anchors it to the existing saved campaign clock. It does not infer a
birth date, change the clock, or apply the benefit retroactively. Calendars
without a fixed year length are outside this fixture.

The character sheet projects actual and bodily age separately. Ten elapsed
campaign years add ten actual years and one bodily year. Partial spans carry
forward without rounding early. This adds no immunity, resurrection, or
change to a character's health or death state. In the terminal, use
`/body-age` to read it or `/body-age ACTUAL BODY DAYS-PER-YEAR` to prepare
the immutable baseline; then use `/confirm-body-age` or `/cancel-body-age`.

### Speak with Animals: ruled conversations

For ten minutes after a qualified self-cast, a known and visible Beast in the
current scene can share GM-authorized observations made within the past day,
provided the GM has ruled two-way speech possible. There is no new monster
type or casting entitlement. This conversation fixture runs outside active
encounters and never moves or commands the Beast.

The campaign owner records a private ruling via
`PUT /campaigns/{id}/character/beast-speech` with `actor_id`, `target_id` and
a `ruling` containing `mutual_speech`, `voluntary_disclosure`, `attitude`,
`perceptions` (each with a `campaign_second` and `text`), and `influence`
options (each with the skill ID, a player-known `request` and the Beast's
`posture`: willing, unwilling, or hesitant). Only exact roster Beasts already
known to the selected character are eligible; the skill options are grounded
in the SRD 5.2.1 Influence action. An Influence success only grants this
ruling's permission to share the authored observations, not obedience or
other behavior. A failed Influence approach cannot be retried for 24 hours.

The character sheet shows supported conversations while the spell lasts.
In the terminal use `/beast-speech` to list choices, then `/beast-speech NUMBER`
or `/beast-speech NUMBER SKILL`, with `/confirm-beast-speech` or
`/cancel-beast-speech`. Exact observations appear only in the confirmed
actor's private receipt, not generic history.
